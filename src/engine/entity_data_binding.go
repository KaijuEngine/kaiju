/******************************************************************************/
/* entity_data_binding.go                                                     */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package engine

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"reflect"

	"kaijuengine.com/build"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/matrix"
)

// DebugEntityDataRegistry includes persistent components without an Init method.
var DebugEntityDataRegistry = map[string]any{}
var registrationErrors error

// All components can hold typed links, including in games without Box3D joints.
func init() { pod.Register(EntityId("")) }

type EntityData interface {
	Init(entity *Entity, host *Host)
}

type EntityDataPhase int

const (
	EntityDataPhaseDefault EntityDataPhase = iota * 100
	EntityDataPhasePhysicsConstraint
)

const EntityDataPhasePhysicsBody = EntityDataPhaseDefault

// Stage obstacles must be committed before agents or gameplay request paths.
const EntityDataPhaseNavigationAgent EntityDataPhase = -100

type EntityDataInitPhaser interface {
	EntityDataInitPhase() EntityDataPhase
}

func EntityDataInitPhase(data EntityData) EntityDataPhase {
	if phased, ok := data.(EntityDataInitPhaser); ok {
		return phased.EntityDataInitPhase()
	}
	return EntityDataPhaseDefault
}

// EntityDataRegistrationErrors reports failed registrations even when a
// package's init function ignored the return value of RegisterEntityData.
func EntityDataRegistrationErrors() error { return registrationErrors }

func RegisterEntityData(value EntityData) (err error) {
	return registerLayout(value, "")
}

// An explicit init may run before or after generated hooks in package main.
func rekeyDebugLayout(t reflect.Type, id string) error {
	if !build.Debug {
		return nil
	}
	old := pod.QualifiedNameForLayout(reflect.Zero(t).Interface())
	if v, ok := DebugEntityDataRegistry[old]; ok && old != id {
		registered := reflect.TypeOf(v)
		if registered != t && registered != reflect.PointerTo(t) {
			return nil
		}
		if _, used := DebugEntityDataRegistry[id]; used {
			return fmt.Errorf("duplicate component ID %q", id)
		}
		delete(DebugEntityDataRegistry, old)
		DebugEntityDataRegistry[id] = v
	}
	return nil
}

func registerLayout(value any, id string) (err error) {
	defer func() {
		if err != nil {
			registrationErrors = errors.Join(registrationErrors, err)
		}
	}()
	// POD stores the struct even when Init requires a pointer receiver.
	// The prototype in the debug registry retains the receiver type.
	t := reflect.TypeOf(value)
	if t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t == nil || t.Kind() != reflect.Struct || t.Name() == "" {
		return fmt.Errorf("entity data must be a named struct or pointer to one, got %T", value)
	}
	layout := reflect.Zero(t).Interface()
	if err := pod.Register(layout); err != nil {
		return fmt.Errorf("register entity data %s.%s: %w", t.PkgPath(), t.Name(), err)
	}
	if build.Debug {
		if id == "" {
			id = componentRegistry[t].id
		}
		if id == "" {
			id = pod.QualifiedNameForLayout(layout)
		}
		if _, used := DebugEntityDataRegistry[id]; used {
			pod.Unregister(layout)
			return fmt.Errorf("duplicate component ID %q", id)
		}
		DebugEntityDataRegistry[id] = value
	}
	return nil
}

// TrySetEntityDataValue checks a saved field against the current script type.
// Decode into a temporary so a malformed vector cannot partially update it.
func TrySetEntityDataValue(field reflect.Value, value any) error {
	if !field.CanSet() {
		return errors.New("missing or unexported field")
	}
	src := reflect.ValueOf(value)
	if src.IsValid() && src.Type().AssignableTo(field.Type()) {
		field.Set(src)
		return nil
	}
	if number, ok := value.(float64); ok && (field.Kind() == reflect.Float32 || field.Kind() == reflect.Float64) {
		if field.OverflowFloat(number) {
			return fmt.Errorf("%v overflows %s", number, field.Type())
		}
		field.SetFloat(number)
		return nil
	}
	// encoding/json accepts null for scalars and silently pads or truncates
	// fixed arrays. Both would destroy authored data after a type change.
	if value == nil {
		switch field.Kind() {
		case reflect.Pointer, reflect.Map, reflect.Slice, reflect.Interface:
			field.SetZero()
			return nil
		default:
			return fmt.Errorf("cannot assign null to %s", field.Type())
		}
	}
	if field.Kind() == reflect.Array {
		if (src.Kind() != reflect.Array && src.Kind() != reflect.Slice) || src.Len() != field.Len() {
			return fmt.Errorf("expected %d elements for %s", field.Len(), field.Type())
		}
		tmp := reflect.New(field.Type()).Elem()
		for i := range src.Len() {
			if err := TrySetEntityDataValue(tmp.Index(i), src.Index(i).Interface()); err != nil {
				return fmt.Errorf("element %d: %w", i, err)
			}
		}
		field.Set(tmp)
		return nil
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	tmp := reflect.New(field.Type())
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(tmp.Interface()); err != nil {
		return err
	}
	field.Set(tmp.Elem())
	return nil
}

func ReflectValueFromJson(v any, f reflect.Value) {
	switch f.Kind() {
	case reflect.Array:
		fallthrough
	case reflect.Slice:
		elemType := f.Type().Elem()
		if elemType.Kind() == reflect.Float32 || elemType.Kind() == reflect.Float64 {
			if ivs, ok := v.([]interface{}); ok && len(ivs) == f.Len() {
				for i := 0; i < f.Len(); i++ {
					if num, ok := ivs[i].(float64); ok {
						f.Index(i).SetFloat(num)
					} else {
						slog.Error("invalid float in array of floats", "index", i)
					}
				}
			} else if ivs, ok := v.([]float32); ok && len(ivs) == f.Len() {
				for i := 0; i < f.Len(); i++ {
					f.Index(i).SetFloat(float64(ivs[i]))
				}
			} else if ivs, ok := v.([]float64); ok && len(ivs) == f.Len() {
				for i := 0; i < f.Len(); i++ {
					f.Index(i).SetFloat(ivs[i])
				}
			} else if vec, ok := v.(matrix.Vec2); ok {
				for i := 0; i < len(vec); i++ {
					f.Index(i).SetFloat(float64(vec[i]))
				}
			} else if vec, ok := v.(matrix.Vec3); ok {
				for i := 0; i < len(vec); i++ {
					f.Index(i).SetFloat(float64(vec[i]))
				}
			} else if vec, ok := v.(matrix.Vec4); ok {
				for i := 0; i < len(vec); i++ {
					f.Index(i).SetFloat(float64(vec[i]))
				}
			} else if vec, ok := v.(matrix.Color); ok {
				for i := 0; i < len(vec); i++ {
					f.Index(i).SetFloat(float64(vec[i]))
				}
			}
		}
	default:
		if f.IsValid() {
			f.Set(reflect.ValueOf(v).Convert(f.Type()))
		}
	}
}
