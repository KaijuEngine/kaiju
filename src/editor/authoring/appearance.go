package authoring

import (
	"errors"
	"fmt"
	"reflect"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/matrix"
	"kaijuengine.com/registry/shader_data_registry"
)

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
		if e.Material == assets.MaterialDefinitionBasic && len(list) > 1 {
			return errors.New("basic material accepts only one texture")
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
			return errors.New("shader edits require the basic material")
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
