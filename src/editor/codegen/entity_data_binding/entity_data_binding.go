/******************************************************************************/
/* entity_data_binding.go                                                     */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package entity_data_binding

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"reflect"
	"strconv"

	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/editor/codegen/reflect_helpers"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/component_schema"
	"kaijuengine.com/engine/component_schema/go_binding"
	"kaijuengine.com/klib"
)

type EntityDataEntry struct {
	Gen       codegen.GeneratedType
	BoundData any
	Name      string
	Version   int // Original version on unresolved bindings. Zero denotes v1.
	Fields    []EntityDataField
	// Saved values the current script cannot represent. Keep them for a
	// subsequent save even if the developer edits other fields.
	UnresolvedFields map[string]any
	// UnresolvedKey preserves the serialized identity when BoundData is nil
	// and Gen is empty to suppress renderer dispatch.
	UnresolvedKey string
}

type EntityDataField struct {
	Schema component_schema.Field
	Idx    int // Original Go struct slot, including any preceding private fields.
	Name   string
	Type   string
	Pkg    string
	Value  any
	Min    any
	Max    any
}

func (f *EntityDataField) IsNumber() bool { return f.Schema.Kind.IsNumber() }
func (f *EntityDataField) IsInput() bool {
	return f.Schema.Kind == component_schema.String || f.IsNumber()
}
func (f *EntityDataField) IsVec2() bool      { return f.Schema.Kind == component_schema.Vec2 }
func (f *EntityDataField) IsVec3() bool      { return f.Schema.Kind == component_schema.Vec3 }
func (f *EntityDataField) IsVec4() bool      { return f.Schema.Kind == component_schema.Vec4 }
func (f *EntityDataField) IsColor() bool     { return f.Schema.Kind == component_schema.Color }
func (f *EntityDataField) IsCheckbox() bool  { return f.Schema.Kind == component_schema.Bool }
func (f *EntityDataField) IsContentId() bool { return f.Schema.Kind == component_schema.Content }
func (f *EntityDataField) IsEntityId() bool  { return f.Schema.Kind == component_schema.Entity }

var ErrUnknownField = errors.New("unknown entity data field")

// SavedFields returns the same live values for Stage saves and schema refresh.
// A copy of the last disk description would discard unsaved inspector edits.
func (de *EntityDataEntry) SavedFields() map[string]any {
	if de.BoundData == nil {
		return maps.Clone(de.UnresolvedFields)
	}
	fields := make(map[string]any, len(de.Fields)+len(de.UnresolvedFields))
	maps.Copy(fields, de.UnresolvedFields)
	for _, f := range de.Fields {
		fields[f.Name] = go_binding.SavedValue(reflect.ValueOf(de.BoundData).Elem().Field(f.Idx), f.Schema)
	}
	return fields
}

// Refresh preserves the entry held by inspectors and undo records. LoadSaved
// only replaces its contents once migrations and all assignments succeed.
func (de *EntityDataEntry) Refresh(lookup func(string) (codegen.GeneratedType, bool)) bool {
	key := de.Gen.RegisterKey
	if de.BoundData == nil {
		key = de.UnresolvedKey
	}
	g, ok := lookup(key)
	if !ok || (de.BoundData != nil && de.Gen.Type == g.Type && de.Gen.Name == g.Name &&
		de.Gen.Metadata == g.Metadata && reflect.DeepEqual(de.Gen.NestedEnums, g.NestedEnums) && reflect.DeepEqual(de.Gen.FieldGens, g.FieldGens)) {
		return false
	}
	if err := de.LoadSaved(g, de.Version, de.SavedFields(), true); err != nil {
		slog.Warn("preserving previous component after schema refresh failed", "key", key, "error", err)
		return false
	}
	return true
}

// TrySetFieldByName is the checked path for fields from a saved stage.
// A removed field can coexist with editable fields. An incompatible value
// for a known field requires preserving the whole binding instead.
func (de *EntityDataEntry) TrySetFieldByName(name string, value any) error {
	for _, field := range de.Fields {
		if field.Name == name {
			f := reflect.ValueOf(de.BoundData).Elem().Field(field.Idx)
			if err := go_binding.Assign(f, field.Schema, value, nil); err != nil {
				return fmt.Errorf("field %q: %w", name, err)
			}
			return nil
		}
	}
	return fmt.Errorf("%w %q", ErrUnknownField, name)
}

// SetFieldByName assigns an already validated editor value.
func (de *EntityDataEntry) SetFieldByName(name string, value any) {
	if err := de.TrySetFieldByName(name, value); err != nil {
		slog.Warn("cannot set field", "error", err)
	}
}

func (de *EntityDataEntry) SetField(idx int, value any) {
	f := reflect.ValueOf(de.BoundData).Elem().Field(idx)
	for _, field := range de.Fields {
		if field.Idx == idx && field.Schema.Composite() {
			if err := go_binding.Assign(f, field.Schema, value, nil); err != nil {
				slog.Warn("cannot paste field", "error", err)
			}
			return
		}
	}
	engine.ReflectValueFromJson(value, f)
}

func bindingField(schema component_schema.Field, slot int, v reflect.Value) EntityDataField {
	t := v.Type()
	f := EntityDataField{
		Schema: schema, Idx: slot, Name: schema.Name,
		Type: reflect_helpers.CanonicalTypeName(t.Name()), Pkg: t.PkgPath(),
	}
	if v.CanInterface() {
		f.Value = v.Interface()
	}
	// Keep concrete bounds available to existing Go editor extensions.
	bound := func(raw json.RawMessage) any {
		if raw == nil {
			return nil
		}
		dst := reflect.New(t)
		if err := json.Unmarshal(raw, dst.Interface()); err != nil {
			slog.Warn("invalid component bound", "field", schema.Name, "error", err)
			return nil
		}
		return dst.Elem().Interface()
	}
	f.Min, f.Max = bound(schema.Min), bound(schema.Max)
	return f
}

// ReadEntityDataBindingType binds schema fields to the actual Go layout.
// A malformed tag must not hide the remaining fields or drop saved data.
func (de *EntityDataEntry) ReadEntityDataBindingType(g codegen.GeneratedType) *EntityDataEntry {
	schema, err := g.ComponentSchema()
	if err != nil {
		slog.Warn("invalid component metadata", "error", err)
	}
	return de.readSchema(g, schema)
}

// LoadSaved applies the same migrations and checked Go assignments for
// editable stages, templates and packaged games. On failure the destination
// is untouched so the editor can preserve the original binding verbatim.
func (de *EntityDataEntry) LoadSaved(g codegen.GeneratedType, version int, saved map[string]any, preserveUnknown bool) error {
	schema, err := g.ComponentSchema()
	if err != nil {
		return err
	}
	if err := schema.Validate(); err != nil {
		return err
	}
	fields, err := schema.Migrate(version, saved)
	if err != nil {
		return err
	}
	var entry EntityDataEntry
	entry.readSchema(g, schema)
	for k, v := range fields {
		if err := entry.TrySetFieldByName(k, v); err != nil {
			if !preserveUnknown || !errors.Is(err, ErrUnknownField) {
				return err
			}
			if entry.UnresolvedFields == nil {
				entry.UnresolvedFields = make(map[string]any)
			}
			entry.UnresolvedFields[k] = v
		}
	}
	*de = entry
	return nil
}

func (de *EntityDataEntry) readSchema(g codegen.GeneratedType, schema component_schema.Component) *EntityDataEntry {
	v := g.New().Value
	*de = EntityDataEntry{Name: schema.Name, Gen: g, BoundData: v.Interface(),
		Fields: make([]EntityDataField, 0, len(schema.Fields))}
	if schema.Version > 1 {
		de.Version = schema.Version
	}
	for _, field := range schema.Fields {
		sf, ok := go_binding.LookupField(g.Type, field.Name)
		if !ok || len(sf.Index) != 1 {
			continue
		}
		slot := sf.Index[0]
		dst := v.Elem().Field(slot)
		if err := go_binding.ApplyDefault(dst, field); err != nil {
			slog.Warn("invalid component default", "component", schema.ID, "error", err)
		}
		de.Fields = append(de.Fields, bindingField(field, slot, dst))
	}
	return de
}

// RunTagParserOnField applies a shader field's declared default on demand.
// ToDataBinding also wraps live data for inspection, so it must not reset it.
func (de *EntityDataEntry) RunTagParserOnField(fieldIndex int) bool {
	if fieldIndex < 0 || fieldIndex >= len(de.Fields) {
		return false
	}
	f := &de.Fields[fieldIndex]
	v := reflect.ValueOf(f.Value)
	if f.Schema.Default == nil || !v.IsValid() || !v.IsZero() {
		return false
	}
	dst := reflect.New(v.Type()).Elem()
	if err := go_binding.ApplyDefault(dst, f.Schema); err != nil {
		slog.Warn("invalid shader field default", "error", err)
		return false
	}
	f.Value = dst.Interface()
	return true
}

// FieldNumberAsString returns the numeric value of the field at the given
// index as a string. If the field is not a numeric type, "0" is returned.
// The function reflects into the bound data struct, extracts the value,
// and formats it according to its concrete type (int, uint, float, etc.).
// For floating‑point numbers the string is trimmed of trailing zeros.
// No side effects; the bound data is only read.
func (g *EntityDataEntry) FieldNumberAsString(fieldIdx int) string {
	f := g.Fields[fieldIdx]
	if !f.IsNumber() {
		return "0"
	}
	v := reflect.ValueOf(g.BoundData).Elem().Field(f.Idx)
	switch f.Schema.Kind {
	case component_schema.Int:
		return strconv.FormatInt(v.Int(), 10)
	case component_schema.Uint:
		return strconv.FormatUint(v.Uint(), 10)
	case component_schema.Float:
		return klib.StripFloatStringZeros(strconv.FormatFloat(v.Float(), 'f', 5, v.Type().Bits()))
	}
	return "0"
}

func (g *EntityDataEntry) FieldNumber(fieldIdx int) float64 {
	return fieldNumber[float64](g, fieldIdx)
}

func (g *EntityDataEntry) FieldInteger(fieldIdx int) int64 {
	return fieldNumber[int64](g, fieldIdx)
}

func (g *EntityDataEntry) FieldUnsignedInteger(fieldIdx int) uint64 {
	return fieldNumber[uint64](g, fieldIdx)
}

func fieldNumber[T int64 | uint64 | float64](g *EntityDataEntry, i int) T {
	f := g.Fields[i]
	v := reflect.ValueOf(g.BoundData).Elem().Field(f.Idx)
	switch f.Schema.Kind {
	case component_schema.Int:
		return T(v.Int())
	case component_schema.Uint:
		return T(v.Uint())
	case component_schema.Float:
		return T(v.Float())
	}
	return 0
}

// FieldString returns the string representation of the field at the given
// index. It reflects into the bound data struct, retrieves the field value,
// and calls its String method (or the underlying reflect.String conversion).
// Parameters:
//
//	fieldIdx - zero‑based index of the field within the EntityDataEntry.
//
// Returns:
//
//	The field's value as a string. If the field's type does not implement
//	String, the zero‑value string is returned.
//
// Side effects:
//
//	The function only reads data; it does not modify the bound struct.
func (g *EntityDataEntry) FieldString(fieldIdx int) string {
	v := reflect.ValueOf(g.BoundData).Elem().Field(fieldIdx)
	return v.String()
}

func (g *EntityDataEntry) FieldVectorComponent(fieldIdx, componentIdx int) float32 {
	v := reflect.ValueOf(g.BoundData).Elem().Field(fieldIdx)
	return float32(v.Index(componentIdx).Float())
}

func (g *EntityDataEntry) FieldVectorComponentAsString(fieldIdx, componentIdx int) string {
	v := g.FieldVectorComponent(fieldIdx, componentIdx)
	return klib.StripFloatStringZeros(strconv.FormatFloat(float64(v), 'f', 5, 32))
}

// FieldBool returns the boolean value of the field at the given index.
// It reflects into the bound data struct, retrieves the field, and
// returns its bool representation. No side‑effects; the bound data is
// only read.
func (g *EntityDataEntry) FieldBool(fieldIdx int) bool {
	v := reflect.ValueOf(g.BoundData).Elem().Field(fieldIdx)
	return v.Bool()
}

// FieldValue returns the underlying value of the field at the given index.
// It reflects into the bound data struct and returns the field as an
// interface{}. No modifications are made to the struct.
func (g *EntityDataEntry) FieldValue(fieldIdx int) any {
	v := reflect.ValueOf(g.BoundData).Elem().Field(fieldIdx)
	return v.Interface()
}

// FieldValueByName returns the value of the struct field identified by
// name. It reflects into the bound data instance, looks up the field by
// its name, and returns the field's value as an interface{}. The bound
// data is read‑only; no modifications are performed.
func (g *EntityDataEntry) FieldValueByName(name string) any {
	v := go_binding.FieldValue(reflect.ValueOf(g.BoundData).Elem(), name)
	if v.IsValid() {
		return v.Interface()
	}
	return nil
}
