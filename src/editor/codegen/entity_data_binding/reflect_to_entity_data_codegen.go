/******************************************************************************/
/* reflect_to_entity_data_codegen.go                                          */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package entity_data_binding

import (
	"log/slog"
	"reflect"

	"kaijuengine.com/engine/component_schema/go_binding"
)

func ToDataBinding(name string, target any) EntityDataEntry {
	var g EntityDataEntry
	g.Name = name
	v := reflect.ValueOf(target)
	for v.Kind() == reflect.Pointer || v.Kind() == reflect.Interface {
		v = v.Elem()
	}
	t := v.Type()
	g.Fields = make([]EntityDataField, t.NumField())
	g.BoundData = target
	for i := range t.NumField() {
		field, err := go_binding.DescribeField(t.Field(i), nil)
		if err != nil {
			slog.Warn("invalid reflected field metadata", "field", field.Name, "error", err)
		}
		g.Fields[i] = bindingField(field, i, v.Field(i))
	}
	return g
}
