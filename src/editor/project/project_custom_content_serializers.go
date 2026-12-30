/******************************************************************************/
/* project_custom_content_serializers.go                                      */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package project

import (
	"bytes"
	"encoding/json"
	"fmt"

	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/engine/assets/content_archive"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/engine/systems/animation"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
)

// The inspector and a target build may use different build constraints.
// Keep each archive tied to its own discovery snapshot.
type stageBindings map[string]*codegen.GeneratedType

func bindingsByID(bindings []codegen.GeneratedType) stageBindings {
	index := make(stageBindings, len(bindings))
	for i := range bindings {
		index[bindings[i].RegisterKey] = &bindings[i]
	}
	return index
}

func (bindings stageBindings) stageArchiveSerializer(reader content_archive.FileReader, rawData []byte) ([]byte, error) {
	return bindings.serializeHierarchy(reader, rawData, func(id string) (*animation.Plan, error) {
		if reader == nil {
			return nil, fmt.Errorf("missing animation reader for %q", id)
		}
		raw, err := reader.Read(id)
		if err != nil {
			return nil, err
		}
		return animation.Decode(raw)
	}, false)
}

func (bindings stageBindings) hasNestedFields(desc *stages.EntityDescription) bool {
	for _, binding := range desc.DataBinding {
		if g := bindings[binding.RegistraionKey]; g != nil {
			schema, _ := g.ComponentSchema()
			for _, f := range schema.Fields {
				if f.Composite() {
					return true
				}
			}
		}
	}
	for i := range desc.Children {
		if bindings.hasNestedFields(&desc.Children[i]) {
			return true
		}
	}
	return false
}

func (bindings stageBindings) serializeHierarchy(reader content_archive.FileReader, rawData []byte, load AnimationLoader, template bool) ([]byte, error) {
	var ss stages.StageJson
	var s stages.Stage
	if template {
		// SpawnTemplate remaps typed EntityIds on each instance, including
		// links inside records. Preserve unrelated template formats.
		pack := hasAnimationBindings(rawData) || bytes.Contains(rawData, []byte("engine_entity_data_navigation"))
		if !pack && !bytes.Contains(rawData, []byte("RegistraionKey")) {
			return rawData, nil
		}
		var root stages.EntityDescription
		if err := json.Unmarshal(rawData, &root); err != nil {
			return rawData, err
		}
		if !pack && !bindings.hasNestedFields(&root) {
			return rawData, nil
		}
		s = stages.Stage{Id: root.Id, Entities: []stages.EntityDescription{root}}
		ss = s.ToMinimized()
	} else {
		if err := json.Unmarshal(rawData, &ss); err != nil {
			return rawData, err
		}
	}
	if err := CheckStageReferences(ss).Err(); err != nil {
		return rawData, fmt.Errorf("stage %q: %w", ss.Id, err)
	}
	var catalog ComponentBindings
	for _, g := range bindings {
		catalog = append(catalog, *g)
	}
	if err := CheckStageAnimations(ss, catalog, load); err != nil {
		return rawData, fmt.Errorf("stage %q: %w", ss.Id, err)
	}
	if !template {
		s.FromMinimized(ss)
	}
	var removeUnpackedDataBindings func(desc *stages.EntityDescription) error
	removeUnpackedDataBindings = func(desc *stages.EntityDescription) error {
		for _, binding := range desc.DataBinding {
			g, ok := bindings[binding.RegistraionKey]
			if !ok {
				return fmt.Errorf("stage %q entity %q (%s): unresolved binding %q",
					s.Id, desc.Name, desc.Id, binding.RegistraionKey)
			}
			var de entity_data_binding.EntityDataEntry
			if err := de.LoadSaved(*g, binding.Version, binding.Fields, false); err != nil {
				return fmt.Errorf("stage %q entity %q (%s) binding %q: %w",
					s.Id, desc.Name, desc.Id, binding.RegistraionKey, err)
			}
			desc.RawDataBinding = append(desc.RawDataBinding, de.BoundData)
		}
		desc.DataBinding = make([]stages.EntityDataBinding, 0)
		if len(desc.ShaderData) > 0 && desc.Material != "" {
			if err := packShaderFields(reader, desc); err != nil {
				return fmt.Errorf("stage %q entity %q (%s) shader data: %w", s.Id, desc.Name, desc.Id, err)
			}
		}
		for i := range desc.Children {
			if err := removeUnpackedDataBindings(&desc.Children[i]); err != nil {
				return err
			}
		}
		return nil
	}
	for i := range s.Entities {
		if err := removeUnpackedDataBindings(&s.Entities[i]); err != nil {
			return rawData, err
		}
	}
	stream := bytes.NewBuffer(rawData)
	stream.Reset()
	var product any = s
	if template {
		product = s.Entities[0]
	}
	err := pod.NewEncoder(stream).Encode(product)
	return stream.Bytes(), err
}

// JSON numbers and arrays need their concrete types before POD serialization.
// Use the same schema, defaults and conversions as the game and stage editor.
func packShaderFields(reader content_archive.FileReader, desc *stages.EntityDescription) error {
	if reader == nil {
		return fmt.Errorf("missing asset reader for material %q", desc.Material)
	}
	read := func(key string, dst any) error {
		raw, err := reader.Read(key)
		if err != nil {
			return fmt.Errorf("read %q: %w", key, err)
		}
		return json.Unmarshal(raw, dst)
	}
	var mat rendering.MaterialData
	if err := read(desc.Material, &mat); err != nil {
		return err
	}
	var shader rendering.ShaderData
	if mat.Program != nil {
		if err := mat.ValidateProgram(); err != nil {
			return err
		}
		shader = mat.Program.Surface.Shader
	} else if err := read(mat.Shader, &shader); err != nil {
		return err
	}
	draw := shader_data_registry.CreateForData(shader.Compile())
	if err := stages.ApplyShaderData(draw, desc.ShaderData); err != nil {
		return err
	}
	desc.ShaderData = stages.DescribeShaderData(draw)
	return nil
}
