package authoring

import (
	"errors"
	"fmt"
	"reflect"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/matrix"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
)

// SingleTextureMaterial identifies the stock materials used by Stage drops.
func SingleTextureMaterial(id string) bool {
	switch id {
	case assets.MaterialDefinitionBasic, assets.MaterialDefinitionBasicTransparent,
		assets.MaterialDefinitionUnlit, assets.MaterialDefinitionUnlitTransparent:
		return true
	}
	return false
}

func (d *Document) editAppearance(e *entity, a args) error {
	if a["textures"] == nil && a["shader"] == nil {
		return nil
	}
	if e.Mesh == "" {
		return errors.New("appearance requires a mesh")
	}
	if val, ok := a["textures"]; ok {
		list, ok := val.([]any)
		if !ok {
			if obj, isMap := val.(args); !isMap || len(obj) != 0 {
				return errors.New("expected an array of texture IDs")
			}
		}
		if SingleTextureMaterial(e.Material) && len(list) > 1 {
			return errors.New("material accepts only one texture")
		}
		if e.Material == assets.MaterialDefinitionPBROpaque && len(list) > 4 {
			return errors.New("opaque PBR material accepts at most four textures")
		}
		if len(list) > 0 && e.Material != "" && !SingleTextureMaterial(e.Material) && e.Material != assets.MaterialDefinitionPBROpaque {
			if cc, err := d.asset(e.Material, "Material"); err == nil {
				var mat rendering.MaterialData
				if err := d.readAssetDocument(cc, &mat); err != nil {
					return err
				}
				if mat.Program != nil && len(list) > mat.PublicTextureCount() {
					return fmt.Errorf("material exposes %d texture slots, received %d overrides", mat.PublicTextureCount(), len(list))
				}
			}
		}
		e.Textures = make([]string, len(list))
		for i, raw := range list {
			id, _ := raw.(string)
			if id != assets.TextureSquare {
				cc, err := d.asset(id, "Texture")
				if err != nil {
					return err
				}
				id = cc.Id()
			}
			e.Textures[i] = id
		}
	}
	if val, ok := a["shader"]; ok {
		if e.Material != assets.MaterialDefinitionBasic {
			return d.editProperties(e, val)
		}
		obj, ok := val.(args)
		if !ok || len(obj) != 1 {
			return errors.New("shader must specify Color only")
		}
		values, ok := obj["Color"].([]any)
		if !ok || len(values) != 4 {
			return errors.New("Color requires four RGBA values")
		}
		var c matrix.Color
		for i, raw := range values {
			n, err := number(raw)
			if err != nil {
				return fmt.Errorf("Color[%d]: %w", i, err)
			}
			c[i] = float32(n)
		}
		field, _ := reflect.TypeFor[shader_data_registry.ShaderDataStandard]().FieldByName("Color")
		e.ShaderData = []stages.EntityDescriptionShaderDataField{{Name: "Color", Index: int32(field.Index[0]), Value: c}}
	}
	return nil
}

// Resolve the material's saved schema, without compiling sources or creating
// GPU resources. This path is shared by offline and live stage transactions.
func (d *Document) propertyInstance(e *entity) (rendering.DrawInstance, error) {
	lookup := func(id, kind string, target any) error {
		cc, err := d.asset(id, kind)
		if err != nil {
			return err
		}
		return d.readAssetDocument(cc, target)
	}
	var m rendering.MaterialData
	switch e.Material {
	case assets.MaterialDefinitionPBROpaque:
		m.Shader = "pbr_opaque.shader"
	case assets.MaterialDefinitionBasic, assets.MaterialDefinitionBasicTransparent:
		m.Shader = "basic.shader"
	case assets.MaterialDefinitionUnlit, assets.MaterialDefinitionUnlitTransparent:
		m.Shader = "unlit.shader"
	default:
		if err := lookup(e.Material, "Material", &m); err != nil {
			return nil, err
		}
	}
	var sh rendering.ShaderData
	if m.Program != nil {
		if err := m.ValidateProgram(); err != nil {
			return nil, err
		}
		sh = m.Program.Surface.Shader
	} else {
		// Project materials may use engine shaders with no project Shader
		// asset. Only resolve known layouts, never the registry fallback.
		var layout string
		switch m.Shader {
		case "basic.shader":
			layout = "basic"
		case "unlit.shader", "unlit_transparent.shader":
			layout = "unlit"
		case "pbr.shader", "pbr_opaque.shader", "pbr_transparent.shader", "pbr_masked.shader":
			layout = "pbr"
		}
		if layout != "" {
			draw := shader_data_registry.Create(layout)
			if err := stages.ApplyShaderData(draw, e.ShaderData); err != nil {
				return nil, err
			}
			return draw, nil
		}
		if err := lookup(m.Shader, "Shader", &sh); err != nil {
			return nil, err
		}
	}
	if len(sh.Properties) == 0 {
		return nil, fmt.Errorf("shader %q has no reflected properties", sh.Name)
	}
	draw, err := rendering.NewPropertyDrawInstance(sh.Compile())
	if err != nil {
		return nil, err
	}
	if err := stages.ApplyShaderData(draw, e.ShaderData); err != nil {
		return nil, err
	}
	return draw, nil
}

// Match the inspector's visible fields, excluding flags and renderer state.
func stockProperties(draw rendering.DrawInstance) []rendering.ShaderProperty {
	var props []rendering.ShaderProperty
	for _, f := range stages.DescribeShaderData(draw) {
		p := rendering.ShaderProperty{ID: f.Name, Label: f.Name, Active: true, Visible: true, Type: "vec4"}
		switch f.Value.(type) {
		case matrix.Color:
			p.Color = true
		case matrix.Vec4:
		default:
			continue
		}
		props = append(props, p)
	}
	return props
}

func (d *Document) editProperties(e *entity, raw any) error {
	values, ok := raw.(args)
	if !ok || len(values) == 0 {
		return errors.New("shader requires a table of property IDs and values")
	}
	instance, err := d.propertyInstance(e)
	if err != nil {
		return err
	}
	draw, custom := instance.(*rendering.PropertyDrawInstance)
	if !custom {
		props := stockProperties(instance)
		var changes []stages.EntityDescriptionShaderDataField
		for _, p := range props {
			raw, ok := values[p.ID]
			// Scripts written for Basic primitives set Color. Store only the
			// native PBR field so the editor and runtime can load the snapshot.
			if !ok && e.Material == assets.MaterialDefinitionPBROpaque && p.ID == "VertColors" {
				raw, ok = values["Color"]
			}
			if ok {
				v, err := p.Value(raw)
				if err != nil {
					return err
				}
				changes = append(changes, stages.EntityDescriptionShaderDataField{Name: p.ID, Value: v})
			}
		}
		if len(changes) != len(values) {
			return errors.New("unknown or hidden shader field, use the IDs in shaderProperties")
		}
		if err := stages.ApplyShaderData(instance, changes); err != nil {
			return err
		}
		e.ShaderData = stages.DescribeShaderData(instance)
		return nil
	}
	remaining := len(values)
	for _, p := range draw.Properties() {
		value, present := values[p.ID]
		if !present || !p.Active || !p.Visible {
			continue
		}
		if err := draw.SetProperty(p.ID, value); err != nil {
			return fmt.Errorf("shader property %s: %w", p.ID, err)
		}
		remaining--
	}
	if remaining != 0 {
		return errors.New("unknown, hidden or inactive shader property, use the IDs in shaderProperties")
	}
	e.ShaderData = stages.DescribeShaderData(draw)
	return nil
}

// Only an explicit lookup reads project files. Stage listing and transform
// edits must remain cheap even for large scenes or missing materials.
func (d *Document) describeAppearance(e *entity, info args) {
	if e.Material == "" || e.Material == assets.MaterialDefinitionBasic {
		return
	}
	instance, err := d.propertyInstance(e)
	if err != nil {
		return
	}
	values := args{}
	draw, custom := instance.(*rendering.PropertyDrawInstance)
	if !custom {
		for _, f := range stages.DescribeShaderData(instance) {
			values[f.Name] = f.Value
		}
		info["shaderProperties"], info["shader"] = stockProperties(instance), values
		return
	}
	var fields []rendering.ShaderProperty
	for _, p := range draw.Properties() {
		if p.Active && p.Visible {
			fields = append(fields, p)
			values[p.ID], _ = draw.Property(p.ID)
		}
	}
	info["shaderProperties"], info["shader"] = fields, values
}
