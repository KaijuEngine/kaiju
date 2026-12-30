/******************************************************************************/
/* entity_id_references.go                                                    */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package stages

import (
	"fmt"
	"reflect"
	"uuid"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/component_schema"
	"kaijuengine.com/engine/component_schema/go_binding"
)

var entityIdType = reflect.TypeFor[engine.EntityId]()

// RegenerateEntityIds replaces every non-empty entity id in desc and its
// children, returning the old-to-new id map for the duplicated subtree.
func RegenerateEntityIds(desc *EntityDescription) map[engine.EntityId]engine.EntityId {
	idMap := make(map[engine.EntityId]engine.EntityId)
	var regenerate func(d *EntityDescription)
	regenerate = func(d *EntityDescription) {
		if d.Id != "" {
			oldId := engine.EntityId(d.Id)
			newId := engine.EntityId(uuid.NewV4().String())
			idMap[oldId] = newId
			d.Id = string(newId)
		}
		for i := range d.Children {
			regenerate(&d.Children[i])
		}
	}
	regenerate(desc)
	return idMap
}

// RegenerateEntityIdsAndRewriteReferences regenerates subtree ids and rewrites
// EntityId fields that point at entities inside the same duplicated subtree.
func RegenerateEntityIdsAndRewriteReferences(desc *EntityDescription) map[engine.EntityId]engine.EntityId {
	idMap := RegenerateEntityIds(desc)
	RewriteEntityIdReferences(desc, idMap)
	return idMap
}

// RewriteEntityIdReferences rewrites EntityId values in entity data bindings
// when their target appears in idMap. References outside idMap are left intact.
func RewriteEntityIdReferences(desc *EntityDescription, idMap map[engine.EntityId]engine.EntityId) {
	if len(idMap) == 0 {
		return
	}
	var rewrite func(d *EntityDescription)
	rewrite = func(d *EntityDescription) {
		for i := range d.DataBinding {
			rewriteEntityDataBindingReferences(&d.DataBinding[i], idMap)
		}
		for i := range d.RawDataBinding {
			d.RawDataBinding[i] = rewriteEntityIdsInData(d.RawDataBinding[i], idMap)
		}
		for i := range d.Children {
			rewrite(&d.Children[i])
		}
	}
	rewrite(desc)
}

func rewriteEntityDataBindingReferences(binding *EntityDataBinding, idMap map[engine.EntityId]engine.EntityId) {
	var schema component_schema.Component
	if data, ok := engine.DebugEntityDataRegistry[binding.RegistraionKey]; ok {
		schema, _ = go_binding.RegisteredSchema(binding.RegistraionKey, reflect.TypeOf(data))
	}
	RewriteBindingIDs(binding, schema, idMap)
}

func rewriteEntityIdsInData(data any, idMap map[engine.EntityId]engine.EntityId) any {
	if data == nil {
		return nil
	}
	v := reflect.ValueOf(data)
	if v.Kind() == reflect.Pointer {
		rewriteEntityIdsInValue(v, idMap)
		return data
	}
	cpy := reflect.New(v.Type()).Elem()
	cpy.Set(v)
	rewriteEntityIdsInValue(cpy, idMap)
	return cpy.Interface()
}

func rewriteEntityIdsInValue(v reflect.Value, idMap map[engine.EntityId]engine.EntityId) {
	if !v.IsValid() {
		return
	}
	if v.Kind() == reflect.Interface {
		if v.IsNil() {
			return
		}
		elem := v.Elem()
		if elem.Kind() == reflect.Pointer {
			rewriteEntityIdsInValue(elem, idMap)
			return
		}
		cpy := reflect.New(elem.Type()).Elem()
		cpy.Set(elem)
		rewriteEntityIdsInValue(cpy, idMap)
		if cpy.Type().AssignableTo(v.Type()) {
			v.Set(cpy)
		} else if cpy.Type().Implements(v.Type()) {
			v.Set(cpy)
		}
		return
	}
	if v.Type() == entityIdType {
		if !v.CanSet() {
			return
		}
		id := v.Interface().(engine.EntityId)
		if newId, exists := idMap[id]; exists {
			v.Set(reflect.ValueOf(newId))
		}
		return
	}
	switch v.Kind() {
	case reflect.Pointer:
		if !v.IsNil() {
			rewriteEntityIdsInValue(v.Elem(), idMap)
		}
	case reflect.Struct:
		for i := range v.NumField() {
			rewriteEntityIdsInValue(v.Field(i), idMap)
		}
	case reflect.Slice, reflect.Array:
		for i := 0; i < v.Len(); i++ {
			rewriteEntityIdsInValue(v.Index(i), idMap)
		}
	}
}

// RewriteBindingIDs also works in authoring hosts without a game registry.
func RewriteBindingIDs(binding *EntityDataBinding, schema component_schema.Component, ids map[engine.EntityId]engine.EntityId) {
	for k, v := range binding.Fields {
		f, ok := schema.SavedField(binding.Version, k)
		if !ok {
			if id, typed := v.(engine.EntityId); typed {
				if next, exists := ids[id]; exists {
					binding.Fields[k] = next
				}
			}
			continue
		}
		if !f.Contains(component_schema.Entity) {
			continue
		}
		binding.Fields[k] = f.MapLeaves(k, v, func(_ string, c component_schema.Field, x any) any {
			if c.Kind == component_schema.Entity {
				if id, ok := ids[engine.EntityId(fmt.Sprint(x))]; ok {
					return id
				}
			}
			return x
		})
	}
}
