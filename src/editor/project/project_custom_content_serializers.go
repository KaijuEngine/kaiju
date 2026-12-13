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
	"reflect"

	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/engine/assets/content_archive"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/engine/stages"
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
	var ss stages.StageJson
	if err := json.Unmarshal(rawData, &ss); err != nil {
		return rawData, err
	}
	s := stages.Stage{}
	s.FromMinimized(ss)
	var removeUnpackedDataBindings func(desc *stages.EntityDescription) error
	removeUnpackedDataBindings = func(desc *stages.EntityDescription) error {
		for _, binding := range desc.DataBinding {
			g, ok := bindings[binding.RegistraionKey]
			if !ok {
				return fmt.Errorf("stage %q entity %q (%s): unresolved binding %q",
					s.Id, desc.Name, desc.Id, binding.RegistraionKey)
			}
			de := new(entity_data_binding.EntityDataEntry).ReadEntityDataBindingType(*g)
			for k, v := range binding.Fields {
				if err := de.TrySetFieldByName(k, v); err != nil {
					return fmt.Errorf("stage %q entity %q (%s) binding %q: %w",
						s.Id, desc.Name, desc.Id, binding.RegistraionKey, err)
				}
			}
			desc.RawDataBinding = append(desc.RawDataBinding, de.BoundData)
		}
		desc.DataBinding = make([]stages.EntityDataBinding, 0)
		// Simpler than most ideas I had, essentially pull the shader data
		// the same way you would in a running game. Then cast all of the JSON
		// fields to the instance through the entity_data_binding.ToDataBinding
		// helpers. Then pull the actual value out for serialization.
		//
		// This is needed because the JSON serialization doesn't use the correct
		// types internally, int would be int64 and float32 would be float64. So
		// this will basically fix the values before serializing with POD.
		extractShaderData := func() {
			if desc.Material == "" {
				return
			}
			m, err := reader.Read(desc.Material)
			if err != nil {
				return
			}
			var mat rendering.MaterialData
			err = json.Unmarshal(m, &mat)
			if err != nil {
				return
			}
			s, err := reader.Read(mat.Shader)
			if err != nil {
				return
			}
			var sh rendering.ShaderData
			err = json.Unmarshal(s, &sh)
			if err != nil {
				return
			}
			sd := shader_data_registry.Create(sh.DrawInstanceDataName())
			v := reflect.ValueOf(sd)
			for v.Kind() == reflect.Pointer || v.Kind() == reflect.Interface {
				v = v.Elem()
			}
			db := entity_data_binding.ToDataBinding("", sd)
			for i := range desc.ShaderData {
				db.SetFieldByName(desc.ShaderData[i].Name, desc.ShaderData[i].Value)
				desc.ShaderData[i].Value = db.FieldValueByName(desc.ShaderData[i].Name)
			}
		}
		extractShaderData()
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
	err := pod.NewEncoder(stream).Encode(s)
	return stream.Bytes(), err
}
