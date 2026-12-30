/******************************************************************************/
/* go_binding.go                                                             */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

// Package go_binding adapts Go field layouts to the common component schema.
package go_binding

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/component_schema"
	"kaijuengine.com/engine_entity_data/content_id"
	"kaijuengine.com/matrix"
)

// Describe builds a schema from either reflected or source-discovered fields.
// The optional enums callback uses the original slot, including private fields.
// Invalid tags return diagnostics alongside the remaining usable metadata.
func Describe(id, name string, fields []reflect.StructField, enums func(int) map[string]any) (component_schema.Component, error) {
	if name == "" {
		name = id
	}
	c := component_schema.Component{
		ID: id, Name: name, Version: 1, Language: "go",
		Fields: make([]component_schema.Field, 0, len(fields)),
	}
	var errs []error
	for i, f := range fields {
		// Stage bindings only contain direct fields. VisibleFields also
		// includes promoted fields that belong to nested structs.
		if !f.IsExported() || len(f.Index) > 1 {
			continue
		}
		var values map[string]any
		if enums != nil {
			values = enums(i)
		}
		field, err := DescribeField(f, values)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s.%s: %w", id, f.Name, err))
		}
		c.Fields = append(c.Fields, field)
	}
	return c, errors.Join(errs...)
}

// FieldKey is the stable authored name shared by the editor and debug loader.
func FieldKey(f reflect.StructField) string {
	if name, ok := f.Tag.Lookup("field"); ok {
		return name
	}
	return f.Name
}

// LookupField resolves an authored field key to its direct exported Go slot.
// POD still packs the current Go layout after resolving authoring keys.
func LookupField(t reflect.Type, key string) (reflect.StructField, bool) {
	if f, ok := t.FieldByName(key); ok && f.IsExported() && len(f.Index) == 1 && FieldKey(f) == key {
		return f, true
	}
	for i := range t.NumField() {
		f := t.Field(i)
		if f.IsExported() && FieldKey(f) == key {
			return f, true
		}
	}
	return reflect.StructField{}, false
}

func FieldValue(v reflect.Value, key string) reflect.Value {
	if f, ok := LookupField(v.Type(), key); ok {
		return v.Field(f.Index[0])
	}
	return reflect.Value{}
}

// Defaults returns the initial value for a compiled struct without touching
// the POD registry. Missing or malformed defaults leave their fields zero.
func Defaults(id string, t reflect.Type) (reflect.Value, error) {
	c, err := RegisteredSchema(id, t)
	v, defaultsErr := DefaultsFor(c, t)
	return v, errors.Join(err, defaultsErr)
}

// DefaultsFor initializes the layout using an already inspected schema.
func DefaultsFor(c component_schema.Component, t reflect.Type) (reflect.Value, error) {
	v := reflect.New(t).Elem()
	var err error
	for _, f := range c.Fields {
		if f.Default != nil || f.Composite() {
			err = errors.Join(err, ApplyDefault(FieldValue(v, f.Name), f))
		}
	}
	return v, err
}

// DescribeField translates Go inspector tags into portable JSON metadata.
func DescribeField(f reflect.StructField, enumValues map[string]any) (component_schema.Field, error) {
	return describeField(f, enumValues, map[reflect.Type]bool{})
}

func describeField(f reflect.StructField, enumValues map[string]any, active map[reflect.Type]bool) (component_schema.Field, error) {
	field := component_schema.Field{Name: FieldKey(f), Tip: f.Tag.Get("tip"), Kind: component_schema.Opaque}
	if f.Type == nil {
		return field, errors.New("missing field type")
	}
	if active[f.Type] {
		return field, fmt.Errorf("recursive component field %s", f.Type)
	}
	var errs []error
	field.Kind = KindOf(f.Type)
	if field.Composite() {
		active[f.Type] = true
		defer delete(active, f.Type)
		switch field.Kind {
		case component_schema.Struct:
			for child := range f.Type.Fields() {
				if !child.IsExported() {
					continue
				}
				c, err := describeField(child, nil, active)
				if err != nil {
					errs = append(errs, fmt.Errorf("%s: %w", child.Name, err))
				}
				field.Fields = append(field.Fields, c)
			}
		default:
			elem, err := describeField(reflect.StructField{Name: "item", Type: f.Type.Elem()}, nil, active)
			if err != nil {
				errs = append(errs, fmt.Errorf("element: %w", err))
			}
			field.Element = &elem
			if field.Kind == component_schema.Array {
				field.Length = f.Type.Len()
			}
		}
	}
	if field.Kind == component_schema.Content {
		field.ContentType = f.Type.Name()
	}
	if animate, ok := f.Tag.Lookup("animate"); ok {
		switch animate {
		case "true":
			field.Animate = true
			field.Bits = AnimationBits(f.Type)
			if err := field.Validate(); err != nil {
				errs = append(errs, fmt.Errorf("animate: %w", err))
			}
		case "false":
		default:
			errs = append(errs, errors.New("animate: expected true or false"))
		}
	}
	if formerly, ok := f.Tag.Lookup("formerly"); ok {
		for name := range strings.SplitSeq(formerly, ",") {
			field.Formerly = append(field.Formerly, strings.TrimSpace(name))
		}
	}
	if visible, ok := f.Tag.Lookup("visible"); ok {
		show, err := strconv.ParseBool(visible)
		if err != nil {
			errs = append(errs, fmt.Errorf("visible: %w", err))
		} else {
			field.Hidden = !show
		}
	}
	if options := f.Tag.Get("options"); options == "animations" {
		field.OptionsSource = options
	} else if options != "" {
		field.Options = strings.Split(options, ",")
	}
	// A separate default always takes precedence over clamp's optional
	// leading default, independent of the order of the struct tags.
	def, hasDefault := f.Tag.Lookup("default")
	if clamp, ok := f.Tag.Lookup("clamp"); ok {
		parts := strings.Split(clamp, ",")
		if err := componentClamp(&field, f.Type, parts); err != nil {
			errs = append(errs, fmt.Errorf("clamp: %w", err))
		} else if len(parts) == 3 && !hasDefault {
			def, hasDefault = parts[0], true
		}
	}
	if hasDefault {
		var raw json.RawMessage
		var err error
		if field.Composite() {
			raw = json.RawMessage(def)
			candidate := field
			candidate.Default = raw
			err = ApplyDefault(reflect.New(f.Type).Elem(), candidate)
		} else {
			raw, err = componentValue(f.Type, field.Kind, def)
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("default: %w", err))
		} else {
			field.Default = raw
		}
	}
	if len(enumValues) != 0 {
		field.Enum = make(map[string]json.RawMessage, len(enumValues))
		for name, value := range enumValues {
			raw, err := json.Marshal(value)
			if err != nil {
				errs = append(errs, fmt.Errorf("enum %s: %w", name, err))
				continue
			}
			field.Enum[name] = raw
		}
		if err := field.Validate(); err != nil {
			errs = append(errs, err)
			field.Enum = nil
		}
	}
	return field, errors.Join(errs...)
}

// AnimationBits preserves the target storage width for portable range checks.
func AnimationBits(t reflect.Type) int {
	switch KindOf(t) {
	case component_schema.Int, component_schema.Uint, component_schema.Float:
		return t.Bits()
	case component_schema.Vec2, component_schema.Vec3, component_schema.Vec4, component_schema.Color:
		return t.Elem().Bits()
	}
	return 0
}

// KindOf classifies a Go type without parsing tags or building a schema.
func KindOf(t reflect.Type) component_schema.Kind {
	switch t {
	case nil:
		return component_schema.Opaque
	case reflect.TypeFor[engine.EntityId]():
		return component_schema.Entity
	case reflect.TypeFor[matrix.Vec2]():
		return component_schema.Vec2
	case reflect.TypeFor[matrix.Vec3]():
		return component_schema.Vec3
	case reflect.TypeFor[matrix.Vec4]():
		return component_schema.Vec4
	case reflect.TypeFor[matrix.Color]():
		return component_schema.Color
	}
	switch t.Kind() {
	case reflect.Struct:
		return component_schema.Struct
	case reflect.Slice:
		return component_schema.List
	case reflect.Array:
		return component_schema.Array
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return component_schema.Int
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return component_schema.Uint
	case reflect.Float32, reflect.Float64:
		return component_schema.Float
	case reflect.Bool:
		return component_schema.Bool
	case reflect.String:
		if t.PkgPath() == reflect.TypeFor[content_id.Texture]().PkgPath() {
			return component_schema.Content
		}
		return component_schema.String
	default:
		return component_schema.Opaque
	}
}

func componentClamp(field *component_schema.Field, t reflect.Type, parts []string) error {
	if !field.Kind.IsNumber() || (len(parts) != 2 && len(parts) != 3) {
		return errors.New("expected [default,]min,max on a numeric field")
	}
	bounds := *field
	var err error
	bounds.Min, err = componentValue(t, field.Kind, parts[len(parts)-2])
	if err != nil {
		return err
	}
	bounds.Max, err = componentValue(t, field.Kind, parts[len(parts)-1])
	if err != nil {
		return err
	}
	if err := bounds.Validate(); err != nil {
		return err
	}
	*field = bounds
	return nil
}

// Parse with the destination's precision before producing the JSON literal.
// In particular, avoid a float64 round trip for integer defaults and limits.
func componentValue(t reflect.Type, kind component_schema.Kind, raw string) (json.RawMessage, error) {
	var value any
	var err error
	text := strings.TrimSpace(raw)
	switch kind {
	case component_schema.String, component_schema.Content, component_schema.Entity:
		value = raw
	case component_schema.Bool:
		value, err = strconv.ParseBool(text)
	case component_schema.Int:
		value, err = strconv.ParseInt(text, 0, t.Bits())
	case component_schema.Uint:
		value, err = strconv.ParseUint(text, 0, t.Bits())
	case component_schema.Float:
		var n float64
		n, err = strconv.ParseFloat(text, t.Bits())
		if t.Bits() == 32 {
			value = float32(n)
		} else {
			value = n
		}
	case component_schema.Vec2, component_schema.Vec3, component_schema.Vec4, component_schema.Color:
		parts := strings.Split(text, ",")
		if len(parts) != t.Len() {
			return nil, fmt.Errorf("expected %d components for %s", t.Len(), kind)
		}
		values := reflect.New(t).Elem()
		for i, part := range parts {
			n, err := strconv.ParseFloat(strings.TrimSpace(part), t.Elem().Bits())
			if err != nil {
				return nil, fmt.Errorf("component %d: %w", i, err)
			}
			values.Index(i).SetFloat(n)
		}
		value = values.Interface()
	default:
		return nil, fmt.Errorf("unsupported field type %s", t)
	}
	if err != nil {
		return nil, err
	}
	return json.Marshal(value)
}

// ApplyDefault initializes a new Go field from portable metadata, preserving
// named types and integer precision. Saved values are applied afterwards.
func ApplyDefault(dst reflect.Value, field component_schema.Field) error {
	if field.Composite() {
		if !dst.CanSet() {
			return fmt.Errorf("cannot initialize field %q", field.Name)
		}
		return initialize(dst, field)
	}
	if field.Default == nil {
		return nil
	}
	if !dst.CanSet() {
		return fmt.Errorf("cannot initialize field %q", field.Name)
	}
	tmp := reflect.New(dst.Type())
	if err := json.Unmarshal(field.Default, tmp.Interface()); err != nil {
		return fmt.Errorf("default for %q: %w", field.Name, err)
	}
	dst.Set(tmp.Elem())
	return nil
}
