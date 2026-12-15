package stages

import (
	"fmt"
	"reflect"

	"kaijuengine.com/engine"
	"kaijuengine.com/rendering"
)

// DescribeShaderData snapshots the values used for stage saves, duplication
// and history. Hidden and optimized-out properties still occupy their slots.
// Their stable IDs survive changes to display names and inspector order.
func DescribeShaderData(sd rendering.DrawInstance) []EntityDescriptionShaderDataField {
	if sd == nil {
		return nil
	}
	if draw, ok := sd.(*rendering.PropertyDrawInstance); ok {
		properties := draw.Properties()
		fields := make([]EntityDescriptionShaderDataField, 0, len(properties))
		for _, p := range properties {
			// Material documents own their defaults. Saving a snapshot of
			// every value would freeze inheritance on the next stage load.
			if p.Parameter && !draw.PropertyOverridden(p.ID) {
				continue
			}
			if value, ok := draw.Property(p.ID); ok {
				fields = append(fields, EntityDescriptionShaderDataField{Name: p.ID, Index: -1, Value: value})
			}
		}
		return fields
	}
	v := reflect.Indirect(reflect.ValueOf(sd))
	fields := make([]EntityDescriptionShaderDataField, 0, v.NumField())
	for i := range v.NumField() {
		f := v.Type().Field(i)
		if f.IsExported() && f.Tag.Get("visible") != "false" {
			fields = append(fields, EntityDescriptionShaderDataField{
				Name: f.Name, Index: int32(i), Value: v.Field(i).Interface(),
			})
		}
	}
	return fields
}

// ApplyShaderData accepts both JSON stage values and typed archive values.
// A property snapshot replaces all prior overrides, including during undo.
func ApplyShaderData(sd rendering.DrawInstance, fields []EntityDescriptionShaderDataField) error {
	if sd == nil {
		return fmt.Errorf("missing shader instance")
	}
	if draw, ok := sd.(*rendering.PropertyDrawInstance); ok {
		properties := draw.Properties()
		values := make(map[string]any, len(properties))
		for _, f := range fields {
			if _, ok := draw.Property(f.Name); !ok {
				return fmt.Errorf("unknown shader property %q", f.Name)
			}
			if _, duplicate := values[f.Name]; duplicate {
				return fmt.Errorf("duplicate shader property %q", f.Name)
			}
			values[f.Name] = f.Value
		}
		// Validate the entire snapshot before mutating a live draw.
		for _, p := range properties {
			raw, present := values[p.ID]
			if !present {
				continue
			}
			value, err := p.Value(raw)
			if err != nil {
				return fmt.Errorf("shader property %q: %w", p.ID, err)
			}
			values[p.ID] = value
		}
		for _, p := range properties {
			var err error
			if value, present := values[p.ID]; present {
				err = draw.SetProperty(p.ID, value)
			} else {
				err = draw.ResetProperty(p.ID)
			}
			if err != nil {
				return err
			}
		}
		return nil
	}
	v := reflect.Indirect(reflect.ValueOf(sd))
	// Stage only the edited fields. Copying the entire instance would also
	// copy renderer-owned state and potentially large joint buffers.
	type assignment struct{ dst, value reflect.Value }
	pending := make([]assignment, 0, len(fields))
	for _, field := range fields {
		// Legacy archives store Go field indices. Prefer the saved name
		// when available, as the struct may have grown a new header.
		i := int(field.Index)
		if field.Name != "" {
			f, ok := v.Type().FieldByName(field.Name)
			if !ok || len(f.Index) != 1 {
				return fmt.Errorf("unknown shader field %q", field.Name)
			}
			i = f.Index[0]
		}
		if i < 0 || i >= v.NumField() || !v.Field(i).CanSet() || v.Type().Field(i).Tag.Get("visible") == "false" {
			return fmt.Errorf("invalid shader field %q at index %d", field.Name, i)
		}
		dst := v.Field(i)
		value := reflect.New(dst.Type()).Elem()
		if err := engine.TrySetEntityDataValue(value, field.Value); err != nil {
			return fmt.Errorf("shader field %q: %w", field.Name, err)
		}
		pending = append(pending, assignment{dst, value})
	}
	for _, a := range pending {
		a.dst.Set(a.value)
	}
	return nil
}
