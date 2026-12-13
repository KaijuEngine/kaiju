/******************************************************************************/
/* component_schema.go                                                        */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package codegen

import (
	"reflect"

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
	if err == nil {
		err = go_binding.ApplyMetadata(&c, g.Metadata)
	}
	return c, err
}
