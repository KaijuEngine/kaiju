/******************************************************************************/
/* registry.go                                                                */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package go_binding

import (
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"

	"kaijuengine.com/build"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/component_schema"
)

// CompiledSchemas describes the actual registrations after package init, in
// wire ID order. Enum constants are supplied separately by source discovery.
func CompiledSchemas() ([]component_schema.Component, error) {
	if !build.Debug {
		return nil, errors.New("schema generation requires a debug build")
	}
	if err := engine.EntityDataRegistrationErrors(); err != nil {
		return nil, err
	}
	components := make([]component_schema.Component, 0, len(engine.DebugEntityDataRegistry))
	for _, id := range slices.Sorted(maps.Keys(engine.DebugEntityDataRegistry)) {
		t := reflect.TypeOf(engine.DebugEntityDataRegistry[id])
		if t != nil && t.Kind() == reflect.Pointer {
			t = t.Elem()
		}
		if t == nil || t.Kind() != reflect.Struct {
			return nil, fmt.Errorf("component %q has invalid registered type %v", id, t)
		}
		component, err := Describe(id, t.Name(), reflect.VisibleFields(t), nil)
		if err == nil {
			err = component.Validate()
		}
		if err != nil {
			return nil, fmt.Errorf("component %q: %w", id, err)
		}
		components = append(components, component)
	}
	return components, nil
}
