package stages

import (
	"fmt"
	"reflect"

	"kaijuengine.com/engine"
	gameplay "kaijuengine.com/engine_entity_data/engine_entity_data_gameplay"
)

// Component binds an entity and a lifetime-checked reference to one specific
// component. Call Get before use if gameplay can remove the component.
type Component[T any] struct {
	Entity *engine.Entity
	engine.ComponentRef[T]
}

func (c *Component[T]) bindTarget(e *engine.Entity) error {
	values := engine.GetComponents[T](e)
	if len(values) != 1 {
		return fmt.Errorf("expected one %s on entity %q (%s), found %d", reflect.TypeFor[T](), e.Name(), e.Id(), len(values))
	}
	c.Entity = e
	c.ComponentRef = engine.RefComponent(e, values[0])
	return nil
}

// Bind resolves a struct of required roles once after Stage.Load. Fields must
// be exported *engine.Entity, stages.Component[C], or slices of either for
// Many roles. Use a stage tag to override a field's role or "-" to skip it.
// On any failure the returned value is zero. No name-based fallback is used.
func Bind[T any](loaded LoadResult) (T, error) {
	var zero, result T
	dst := reflect.ValueOf(&result).Elem()
	if dst.Kind() != reflect.Struct {
		return zero, fmt.Errorf("stages.Bind requires a struct, got %s", dst.Type())
	}
	index := make(gameplay.ReferenceIndex)
	for _, e := range loaded.Entities {
		if r, ok := engine.GetComponent[gameplay.StageReference](e); ok {
			if err := index.Add(*r); err != nil {
				return zero, fmt.Errorf("reference %q (%s) role %q: %w", e.Name(), e.Id(), r.Role, err)
			}
			if loaded.EntitiesById[r.Target] == nil {
				return zero, fmt.Errorf("role %q: missing entity %q", r.Role, r.Target)
			}
		}
	}
	for i := range dst.NumField() {
		field := dst.Type().Field(i)
		role := field.Tag.Get("stage")
		if role == "-" {
			continue
		}
		if role == "" {
			role = field.Name
		}
		out := dst.Field(i)
		if !out.CanSet() {
			return zero, fmt.Errorf("stage field %q must be exported", field.Name)
		}
		group, ok := index[role]
		if !ok {
			return zero, fmt.Errorf("missing required stage role %q", role)
		}
		if group.Many != (out.Kind() == reflect.Slice) {
			return zero, fmt.Errorf("stage role %q: Many must match a slice field", role)
		}
		if group.Many {
			out.Set(reflect.MakeSlice(out.Type(), len(group.Targets), len(group.Targets)))
		}
		for j, id := range group.Targets {
			slot := out
			if group.Many {
				slot = out.Index(j)
			}
			e := loaded.EntitiesById[id]
			switch target := slot.Addr().Interface().(type) {
			case **engine.Entity:
				*target = e
			case interface{ bindTarget(*engine.Entity) error }:
				if err := target.bindTarget(e); err != nil {
					return zero, fmt.Errorf("role %q: %w", role, err)
				}
			default:
				return zero, fmt.Errorf("stage field %q: expected *engine.Entity or stages.Component[T], got %s", field.Name, slot.Type())
			}
		}
	}
	return result, nil
}
