package go_binding

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"

	"kaijuengine.com/engine"
	cs "kaijuengine.com/engine/component_schema"
)

// SavedValue makes independent trees with stable field keys. Do not expose
// the backing storage of a slice to history, duplication or Lua.
func SavedValue(v reflect.Value, f cs.Field) any {
	switch f.Kind {
	case cs.Struct:
		m := make(map[string]any, len(f.Fields))
		for _, c := range f.Fields {
			m[c.Name] = SavedValue(FieldValue(v, c.Name), c)
		}
		return m
	case cs.List, cs.Array:
		a := make([]any, v.Len())
		for i := range a {
			a[i] = SavedValue(v.Index(i), *f.Element)
		}
		return a
	default:
		return v.Interface()
	}
}

func initialize(dst reflect.Value, f cs.Field) error {
	if f.Default != nil {
		dec := json.NewDecoder(bytes.NewReader(f.Default))
		dec.UseNumber()
		var value any
		if !json.Valid(f.Default) || dec.Decode(&value) != nil || value == nil {
			return fmt.Errorf("invalid default for %s", f.Name)
		}
		return Assign(dst, f, value, nil)
	}
	switch f.Kind {
	case cs.Struct:
		for _, c := range f.Fields {
			if err := ApplyDefault(FieldValue(dst, c.Name), c); err != nil {
				return fmt.Errorf("%s: %w", c.Name, err)
			}
		}
	case cs.Array:
		for i := range dst.Len() {
			if err := ApplyDefault(dst.Index(i), *f.Element); err != nil {
				return err
			}
		}
	}
	return nil
}

// Assign constructs the complete replacement before committing. A resolver
// handles project-specific leaf inputs (asset names, entity selectors, vec3).
// Disk loads never resolve IDs by display name.
func Assign(dst reflect.Value, f cs.Field, value any, resolve func(reflect.Type, any) (any, error)) error {
	if !dst.CanSet() {
		return errors.New("missing or unexported field")
	}
	if !f.Composite() {
		if resolve != nil {
			var err error
			value, err = resolve(dst.Type(), value)
			if err != nil {
				return err
			}
		}
		return engine.TrySetEntityDataValue(dst, value)
	}
	tmp := reflect.New(dst.Type()).Elem()
	src := reflect.ValueOf(value)
	if src.IsValid() && src.Type() == dst.Type() {
		value = SavedValue(src, f)
		src = reflect.ValueOf(value)
	}
	switch f.Kind {
	case cs.Struct:
		obj, ok := value.(map[string]any)
		if !ok {
			return errors.New("expected a record")
		}
		seen := map[string]bool{}
		for k, val := range obj {
			c, known := f.Child(k)
			// Before records had a schema, encoding/json used exported Go names
			// or json tags. Continue accepting those keys in existing stages.
			if !known && resolve == nil {
				for sf := range dst.Type().Fields() {
					if !sf.IsExported() {
						continue
					}
					if sf.Name == k || (k != "" && strings.Split(sf.Tag.Get("json"), ",")[0] == k) {
						c, known = f.Child(FieldKey(sf))
						break
					}
				}
			}
			if !known || seen[c.Name] {
				return fmt.Errorf("unknown or duplicate field %q", k)
			}
			seen[c.Name] = true
			if err := Assign(FieldValue(tmp, c.Name), c, val, resolve); err != nil {
				return fmt.Errorf("%s: %w", k, err)
			}
		}
		for _, c := range f.Fields {
			if !seen[c.Name] {
				if err := ApplyDefault(FieldValue(tmp, c.Name), c); err != nil {
					return fmt.Errorf("%s: %w", c.Name, err)
				}
			}
		}
	case cs.Array, cs.List:
		// Lua's empty table has no array keys. JSON null is a legacy nil slice.
		if m, ok := value.(map[string]any); ok && len(m) == 0 && resolve != nil {
			src = reflect.ValueOf([]any{})
		}
		if f.Kind == cs.List && resolve == nil && (value == nil || src.Kind() == reflect.String && dst.Type().Elem().Kind() == reflect.Uint8) {
			return engine.TrySetEntityDataValue(dst, value)
		}
		if src.Kind() != reflect.Slice && src.Kind() != reflect.Array {
			return errors.New("expected a dense list")
		}
		if f.Kind == cs.Array && src.Len() != dst.Len() {
			return fmt.Errorf("expected %d elements", dst.Len())
		}
		if f.Kind == cs.List {
			tmp = reflect.MakeSlice(dst.Type(), src.Len(), src.Len())
		}
		for i := range src.Len() {
			if err := Assign(tmp.Index(i), *f.Element, src.Index(i).Interface(), resolve); err != nil {
				return fmt.Errorf("[%d]: %w", i+1, err)
			}
		}
	}
	dst.Set(tmp)
	return nil
}

func AssignField(instance reflect.Value, schema cs.Component, key string, value any) error {
	f, ok := schema.Field(key)
	if !ok {
		return fmt.Errorf("unknown field %q", key)
	}
	return Assign(FieldValue(instance, key), f, value, nil)
}

// CheckBounds compares the concrete numeric type, including large unsigned
// integers, without converting through float64.
func CheckBounds(v reflect.Value, f cs.Field) error {
	for i, raw := range []json.RawMessage{f.Min, f.Max} {
		if raw == nil {
			continue
		}
		b := reflect.New(v.Type())
		if err := json.Unmarshal(raw, b.Interface()); err != nil {
			return err
		}
		x, y := v, b.Elem()
		if i == 1 {
			x, y = y, x
		}
		var invalid bool
		switch f.Kind {
		case cs.Int:
			invalid = x.Int() < y.Int()
		case cs.Uint:
			invalid = x.Uint() < y.Uint()
		case cs.Float:
			invalid = x.Float() < y.Float()
		}
		if invalid {
			return fmt.Errorf("%v violates %s %s", v.Interface(), []string{"minimum", "maximum"}[i], raw)
		}
	}
	return nil
}

func ValidateBounds(v reflect.Value, f cs.Field, path string) error {
	switch f.Kind {
	case cs.Struct:
		for _, c := range f.Fields {
			if err := ValidateBounds(FieldValue(v, c.Name), c, path+"."+c.Name); err != nil {
				return err
			}
		}
	case cs.List, cs.Array:
		for i := range v.Len() {
			if err := ValidateBounds(v.Index(i), *f.Element, fmt.Sprintf("%s[%d]", path, i+1)); err != nil {
				return err
			}
		}
	default:
		if err := CheckBounds(v, f); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
	}
	return nil
}
