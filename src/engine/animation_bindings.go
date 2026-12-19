package engine

import (
	"encoding/json"
	"errors"
	"fmt"

	"kaijuengine.com/engine/component_schema"
)

// AnimationProperty binds one scalar channel to one live attachment. Read
// and Write return false after removal, including when a pool slot is reused.
// Bind and sample on the host thread.
type AnimationProperty struct {
	Field component_schema.Field
	Read  func() (float64, bool)
	Write func(float64) bool
}

type animationKey struct{ component, name string }

// Generated init functions populate these tables. Only binding uses the
// tables, playback holds typed accessors and already decoded cue arguments.
var animationProperties = map[animationKey]func(*Entity, string) (AnimationProperty, error){}
var animationCues = map[animationKey]func(Context, []json.RawMessage) (func() bool, error){}

func animationRef[T any](e *Entity, id string) (ComponentRef[T], error) {
	if e == nil || e.IsDestroyed() {
		return ComponentRef[T]{}, fmt.Errorf("missing entity for component %q", id)
	}
	values := GetComponents[T](e)
	if len(values) != 1 {
		return ComponentRef[T]{}, fmt.Errorf("expected one %q on entity %q, found %d", id, e.Name(), len(values))
	}
	return RefComponent(e, values[0]), nil
}

// SetAnimationNumber allows generated code to assign a previously checked
// scalar to named numeric types without importing their defining packages.
func SetAnimationNumber[V ~float32 | ~float64 | ~int | ~int8 | ~int16 | ~int32 | ~int64 | ~uint | ~uint8 | ~uint16 | ~uint32 | ~uint64 | ~uintptr](ptr *V, value float64) {
	*ptr = V(value)
}

// RegisterAnimationProperty is called by the generated component registry.
// The descriptor includes source-only enum constants and numeric bounds.
func RegisterAnimationProperty[T any](component, descriptor string, read func(*T, int) float64, write func(*T, int, float64)) {
	var field component_schema.Field
	err := json.Unmarshal([]byte(descriptor), &field)
	key := animationKey{component, field.Name}
	if err != nil || !field.Animate || field.Validate() != nil || animationProperties[key] != nil || read == nil || write == nil {
		registrationErrors = errors.Join(registrationErrors, fmt.Errorf("invalid or duplicate animated property %q.%q", component, field.Name))
		return
	}
	valid := field.AnimationValidator()
	animationProperties[key] = func(e *Entity, axis string) (AnimationProperty, error) {
		i, err := field.AnimationAxis(axis)
		if err != nil {
			return AnimationProperty{}, err
		}
		ref, err := animationRef[T](e, component)
		if err != nil {
			return AnimationProperty{}, err
		}
		return AnimationProperty{
			Field: field,
			Read: func() (float64, bool) {
				p, ok := ref.Get()
				if !ok || e.IsDestroyed() {
					return 0, false
				}
				return read(p, i), true
			},
			Write: func(v float64) bool {
				p, ok := ref.Get()
				if !ok || e.IsDestroyed() || !valid(v) {
					return false
				}
				write(p, i, v)
				return true
			},
		}, nil
	}
}

func BindAnimationProperty(e *Entity, component, property, axis string) (AnimationProperty, error) {
	bind := animationProperties[animationKey{component, property}]
	if bind == nil {
		return AnimationProperty{}, fmt.Errorf("unknown animatable property %q.%q", component, property)
	}
	return bind(e, axis)
}

// RegisterAnimationCue exposes only methods explicitly marked //kaiju:cue.
// Decode runs once per binding. Invocations never use reflection or JSON.
func RegisterAnimationCue[T any](component, descriptor string, decode func([]json.RawMessage) (func(*T, Context), error)) {
	var cue component_schema.Cue
	err := json.Unmarshal([]byte(descriptor), &cue)
	key := animationKey{component, cue.Name}
	if err != nil || cue.Name == "" || animationCues[key] != nil || decode == nil {
		registrationErrors = errors.Join(registrationErrors, fmt.Errorf("invalid or duplicate animation cue %q.%q", component, cue.Name))
		return
	}
	animationCues[key] = func(ctx Context, args []json.RawMessage) (func() bool, error) {
		if err := cue.ValidateArgs(args); err != nil {
			return nil, err
		}
		ref, err := animationRef[T](ctx.Entity, component)
		if err != nil {
			return nil, err
		}
		invoke, err := decode(args)
		if err != nil {
			return nil, err
		}
		return func() bool {
			p, ok := ref.Get()
			if !ok || ctx.Entity.IsDestroyed() {
				return false
			}
			invoke(p, ctx)
			return true
		}, nil
	}
}

// BindAnimationCue resolves and validates the call without invoking game code.
func BindAnimationCue(ctx Context, component, event string, args []json.RawMessage) (func() bool, error) {
	bind := animationCues[animationKey{component, event}]
	if bind == nil {
		return nil, fmt.Errorf("unknown animation cue %q.%q", component, event)
	}
	return bind(ctx, args)
}
