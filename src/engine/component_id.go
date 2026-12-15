// Copyright (c) 2015-present Brent Farris. MIT License.
package engine

import (
	"reflect"
	"weak"

	"kaijuengine.com/engine/encoding/pod"
)

// ComponentIDRef resolves a field binding selected by schema ID. The lifetime
// check guards against both removal and recycling of the pooled component.
type ComponentIDRef struct {
	slot           weak.Pointer[componentSlot]
	generation     uint64
	head           weak.Pointer[componentSlot]
	headGeneration uint64
}

func (r ComponentIDRef) Get() (any, bool) {
	s := r.slot.Value()
	// The pool clears removed and entity on release and increments the
	// generation on the next allocation. Never read a free slot's owner.
	if s == nil || s.entity == nil || s.generation != r.generation || s.removed {
		return nil, false
	}
	// All new attachments prepend to the entity. A changed head invalidates
	// the cached uniqueness check even when the chosen slot is still alive.
	if h := r.head.Value(); h == nil || h != s.entity.components || h.generation != r.headGeneration {
		return nil, false
	}
	return s.value, true
}

// RefComponentID requires a unique attachment. Resolve once when binding,
// then use the typed field and check Get before dereferencing it each frame.
func RefComponentID(e *Entity, id string) ComponentIDRef {
	var ref ComponentIDRef
	if e == nil || id == "" {
		return ref
	}
	for s := e.components; s != nil; s = s.next {
		if s.removed {
			continue
		}
		t := reflect.TypeOf(s.value).Elem()
		key := componentRegistry[t].id
		if key == "" {
			key = pod.QualifiedNameForLayout(reflect.Zero(t).Interface())
		}
		if key != id {
			continue
		}
		if ref.generation != 0 {
			return ComponentIDRef{}
		}
		ref = ComponentIDRef{weak.Make(s), s.generation, weak.Make(e.components), e.components.generation}
	}
	return ref
}
