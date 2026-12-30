/******************************************************************************/
/* component_schema.go                                                        */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package codegen

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strconv"

	"kaijuengine.com/engine/component_schema"
	"kaijuengine.com/engine/component_schema/go_binding"
)

// ComponentSchema preserves enum constants from source discovery that
// reflection alone cannot recover from a Go field's underlying type.
func (g GeneratedType) ComponentSchema() (component_schema.Component, error) {
	if g.Type != nil {
		if g.Fields == nil && g.Type.Kind() == reflect.Struct {
			g.Fields = reflect.VisibleFields(g.Type)
		}
		if g.Name == "" {
			g.Name = g.Type.Name()
		}
	}
	c, err := go_binding.Describe(g.RegisterKey, g.Name, g.Fields, func(i int) map[string]any {
		if i < len(g.FieldGens) {
			return g.FieldGens[i].EnumValues
		}
		return nil
	})
	if len(g.NestedEnums) > 0 {
		var apply func(*component_schema.Field, string)
		apply = func(f *component_schema.Field, path string) {
			if values := g.NestedEnums[path]; len(values) > 0 {
				f.Enum = make(map[string]json.RawMessage, len(values))
				for k, v := range values {
					f.Enum[k] = bytes.Clone(v)
				}
			}
			if f.Element != nil {
				apply(f.Element, path+"/e")
			}
			for i := range f.Fields {
				apply(&f.Fields[i], path+"/"+strconv.Itoa(i))
			}
		}
		for i := range c.Fields {
			apply(&c.Fields[i], strconv.Itoa(i))
		}
	}
	if err == nil {
		err = go_binding.ApplyMetadata(&c, g.Metadata)
	}
	return c, err
}
