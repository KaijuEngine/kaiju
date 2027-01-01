package vfx

import (
	"encoding/json"
	"reflect"

	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
)

// ParameterValues is a sparse, name-keyed snapshot for editor previews,
// stage instances and automation. Values are numbers, XYZ or RGBA arrays.
// For per-frame gameplay use the typed setters directly.
type ParameterValues map[string]any

// ParameterSetter is implemented by Player and *effects.Playback.
type ParameterSetter interface {
	SetFloat(string, matrix.Float) bool
	SetVector(string, matrix.Vec3) bool
	SetColor(string, matrix.Color) bool
	ResetParameters()
}

// Clone copies numeric arrays received from JSON and Lua. A nil snapshot
// becomes an editable empty map.
func (v ParameterValues) Clone() ParameterValues {
	out := make(ParameterValues, len(v))
	for name, raw := range v {
		if r := reflect.ValueOf(raw); r.Kind() == reflect.Slice {
			a := reflect.MakeSlice(r.Type(), r.Len(), r.Len())
			reflect.Copy(a, r)
			raw = a.Interface()
		}
		out[name] = raw
	}
	return out
}

func parameterNumber(v any) (matrix.Float, bool) {
	if n, ok := v.(json.Number); ok {
		f, err := n.Float64()
		return matrix.Float(f), err == nil
	}
	x := reflect.ValueOf(v)
	switch x.Kind() {
	case reflect.Float32, reflect.Float64:
		return matrix.Float(x.Float()), true
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return matrix.Float(x.Int()), true
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return matrix.Float(x.Uint()), true
	}
	return 0, false
}

func parameterArray[T ~float32 | ~float64](raw any, dst []T) bool {
	a := reflect.ValueOf(raw)
	if (a.Kind() != reflect.Array && a.Kind() != reflect.Slice) || a.Len() != len(dst) {
		return false
	}
	for i := range dst {
		n, ok := parameterNumber(a.Index(i).Interface())
		if !ok {
			return false
		}
		dst[i] = T(n)
	}
	return true
}

func decodeParameter(p Parameter, raw any) (Parameter, bool) {
	switch p.Type {
	case "float":
		n, ok := parameterNumber(raw)
		p.Default = n
		return p, ok && p.ValidFloat(n)
	case "vector":
		ok := parameterArray(raw, p.Vector[:])
		return p, ok && p.ValidVector(p.Vector)
	case "color":
		ok := parameterArray(raw, p.Color[:])
		return p, ok && p.ValidColor(p.Color)
	}
	return p, false
}

// Value returns the parameter with its default replaced by a valid override.
func (v ParameterValues) Value(p Parameter) Parameter {
	if raw, exists := v[p.Name]; exists {
		if next, ok := decodeParameter(p, raw); ok {
			return next
		}
	}
	return p
}

// Compatible retains only overrides still valid after changing an asset.
func (v ParameterValues) Compatible(plan *Plan) ParameterValues {
	out := make(ParameterValues)
	for _, p := range plan.parameters {
		if raw, exists := v[p.Name]; exists {
			if next, ok := decodeParameter(p, raw); ok && plan.velocityFits(p.Name, next.Vector) {
				out[p.Name] = raw
			}
		}
	}
	return out.Clone()
}

// Validate checks the complete snapshot before any playback is changed.
func (v ParameterValues) Validate(plan *Plan) error {
	if plan == nil {
		return localization.Errorf("vfx: missing plan")
	}
	if len(v) == 0 {
		return nil
	}
	for name, raw := range v {
		i, ok := plan.parameterIndex[name]
		if !ok {
			return localization.Errorf("vfx: unknown parameter %q", name)
		}
		p := plan.parameters[i]
		if next, ok := decodeParameter(p, raw); !ok {
			switch p.Type {
			case "float":
				return localization.Errorf("vfx: parameter %q expects a number in [%g,%g]", name, p.Min, p.Max)
			case "color":
				return localization.Errorf("vfx: parameter %q expects four RGBA values in [0,1]", name)
			default:
				return localization.Errorf("vfx: parameter %q expects a finite XYZ vector", name)
			}
		} else if !plan.velocityFits(name, next.Vector) {
			return localization.Errorf("vfx: parameter %q overflows at maximum speed", name)
		}
	}
	return nil
}

// Apply replaces all overrides on a playback of plan. Omitted names reset
// to the author's defaults. Invalid input leaves the previous values intact.
func (v ParameterValues) Apply(plan *Plan, dst ParameterSetter) error {
	if err := v.Validate(plan); err != nil {
		return err
	}
	dst.ResetParameters()
	for _, p := range plan.parameters {
		if _, ok := v[p.Name]; !ok {
			continue
		}
		next := v.Value(p)
		var ok bool
		switch p.Type {
		case "float":
			ok = dst.SetFloat(p.Name, next.Default)
		case "color":
			ok = dst.SetColor(p.Name, next.Color)
		case "vector":
			ok = dst.SetVector(p.Name, next.Vector)
		}
		if !ok {
			return localization.Errorf("vfx: playback rejected parameter %q", p.Name)
		}
	}
	return nil
}
