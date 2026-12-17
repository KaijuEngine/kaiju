// Copyright (c) 2015-present Brent Farris. MIT License.
// Package engine_entity_data_material maps live component fields to per-object
// material responses. The stage stores only portable schema IDs and ranges.
package engine_entity_data_material

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"reflect"
	"slices"

	"kaijuengine.com/engine"
	cs "kaijuengine.com/engine/component_schema"
	"kaijuengine.com/engine/component_schema/go_binding"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/materials"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

type Binding struct {
	Response  string           `json:"response"`
	Component string           `json:"component"`
	Field     string           `json:"field"`
	Range     *[2]matrix.Float `json:"range,omitempty"`
}

func (b Binding) Validate(r materials.Response, component cs.Component) error {
	field, ok := component.Field(b.Field)
	if !ok || field.Hidden || component.ID != b.Component || r.ID != b.Response || b.Response == "" {
		return fmt.Errorf("missing exposed field or response %s.%s -> %s", b.Component, b.Field, b.Response)
	}
	compatible := field.Kind == cs.Bool && r.Type == "bool" || field.Kind.IsNumber() && (r.Type == "" || r.Type == "float" || r.Type == "int" && field.Kind != cs.Float)
	if !compatible {
		return fmt.Errorf("cannot drive %s from %s field %s", b.Response, field.Kind, b.Field)
	}
	if b.Range != nil && (field.Kind == cs.Bool || !(b.Range[0] >= -math.MaxFloat32 && b.Range[1] <= math.MaxFloat32 && b.Range[0] < b.Range[1])) {
		return fmt.Errorf("choose an increasing numeric input range")
	}
	return nil
}

// Update replaces one input binding, preserving unrelated gameplay channels.
func Update(raw string, b Binding, remove bool) (string, error) {
	var list []Binding
	if raw != "" {
		if err := json.Unmarshal([]byte(raw), &list); err != nil {
			return "", err
		}
	}
	i := slices.IndexFunc(list, func(x Binding) bool { return x.Response == b.Response })
	switch {
	case i < 0 && remove:
		return "", fmt.Errorf("no binding for %s", b.Response)
	case remove:
		list = slices.Delete(list, i, i+1)
	case i < 0:
		list = append(list, b)
	default:
		list[i] = b
	}
	if len(list) == 0 {
		return "", nil
	}
	data, err := json.Marshal(list)
	return string(data), err
}

type MaterialResponse struct {
	Bindings string `tip:"Map material response names to component fields in JSON so changes to those fields drive this instance."`
	active   []driver
	raw      string
}

func init()              { engine.RegisterEntityData(MaterialResponse{}) }
func BindingKey() string { return pod.QualifiedNameForLayout(MaterialResponse{}) }

// Generated project hooks schedule the typed instance directly. Legacy stage
// loaders only invoke Init, so attach a live instance in that case.
func (d MaterialResponse) Init(e *engine.Entity, h *engine.Host) {
	if !engine.HasComponent[MaterialResponse](e) {
		engine.AddComponent(e, d)
	}
}
func (d *MaterialResponse) Destroy(_ engine.Context) {
	for i := range d.active {
		d.active[i].release()
	}
	d.active = nil
	d.raw = ""
}

type driver struct {
	Binding
	ref      engine.ComponentIDRef
	source   func() matrix.Float
	input    *rendering.ResponseInput
	def      materials.Response
	draw     *rendering.PropertyDrawInstance
	revision uint64
	failed   bool
}

func (d *driver) release() {
	if d.input != nil {
		_ = d.input.Reset()
	}
	d.input = nil
	d.ref = engine.ComponentIDRef{}
	d.source = nil
	d.draw = nil
}

func (d *driver) bind(e *engine.Entity, draw *rendering.PropertyDrawInstance) error {
	d.release()
	if draw == nil || draw.IsDestroyed() {
		return fmt.Errorf("no live material on %s", e.Name())
	}
	ref := engine.RefComponentID(e, d.Component)
	v, ok := ref.Get()
	if !ok {
		return fmt.Errorf("missing or ambiguous component %s", d.Component)
	}
	value := reflect.ValueOf(v).Elem()
	schema, err := go_binding.RegisteredSchema(d.Component, value.Type())
	if err != nil {
		return err
	}
	input, err := draw.Response(d.Response)
	if err != nil {
		return err
	}
	def := input.Definition()
	if err := d.Validate(def, schema); err != nil {
		return err
	}
	source := fieldSampler(go_binding.FieldValue(value, d.Field))
	if source == nil {
		return fmt.Errorf("missing field %s", d.Field)
	}
	d.ref, d.source, d.input, d.draw, d.def, d.revision = ref, source, input, draw, def, draw.PropertyRevision()
	return nil
}

// Resolve the concrete field once. The driver's generation check protects
// the pointer, including a pool slot recycled for a different owner.
func readScalar[T int | int8 | int16 | int32 | int64 | uint | uint8 | uint16 | uint32 | uint64 | float32 | float64](v reflect.Value) func() matrix.Float {
	p := v.Addr().Convert(reflect.TypeFor[*T]()).Interface().(*T)
	return func() matrix.Float { return matrix.Float(*p) }
}
func fieldSampler(v reflect.Value) func() matrix.Float {
	if !v.IsValid() || !v.CanAddr() || !v.CanInterface() {
		return nil
	}
	switch v.Kind() {
	case reflect.Float32:
		return readScalar[float32](v)
	case reflect.Float64:
		return readScalar[float64](v)
	case reflect.Int:
		return readScalar[int](v)
	case reflect.Int8:
		return readScalar[int8](v)
	case reflect.Int16:
		return readScalar[int16](v)
	case reflect.Int32:
		return readScalar[int32](v)
	case reflect.Int64:
		return readScalar[int64](v)
	case reflect.Uint:
		return readScalar[uint](v)
	case reflect.Uint8:
		return readScalar[uint8](v)
	case reflect.Uint16:
		return readScalar[uint16](v)
	case reflect.Uint32:
		return readScalar[uint32](v)
	case reflect.Uint64:
		return readScalar[uint64](v)
	case reflect.Bool:
		p := v.Addr().Convert(reflect.TypeFor[*bool]()).Interface().(*bool)
		return func() matrix.Float {
			if *p {
				return 1
			}
			return 0
		}
	}
	return nil
}

func (d *driver) sample(e *engine.Entity, draw *rendering.PropertyDrawInstance) error {
	if _, ok := d.ref.Get(); !ok || d.draw != draw || d.input == nil || draw.IsDestroyed() || draw.PropertyRevision() != d.revision {
		if err := d.bind(e, draw); err != nil {
			return err
		}
	}
	x := d.source()
	if d.Range != nil {
		a, b := d.def.Bounds()
		t := min(1, max(0, (float64(x)-float64(d.Range[0]))/(float64(d.Range[1])-float64(d.Range[0]))))
		x = matrix.Float(float64(a)*(1-t) + float64(b)*t)
		if d.def.Type == "int" {
			x = matrix.Float(math.Round(float64(x)))
		}
	}
	return d.input.Set(x)
}

func (d *MaterialResponse) LateUpdate(c engine.Context, _ matrix.Float) {
	if d.Bindings != d.raw {
		d.Destroy(c)
		d.raw = d.Bindings
		if d.raw == "" {
			return
		}
		var bindings []Binding
		if err := json.Unmarshal([]byte(d.raw), &bindings); err != nil {
			slog.Warn("Invalid material bindings", "error", err)
			return
		}
		seen := map[string]bool{}
		for _, b := range bindings {
			if seen[b.Response] {
				d.active = nil
				slog.Warn("Duplicate material binding", "input", b.Response)
				return
			}
			seen[b.Response] = true
			d.active = append(d.active, driver{Binding: b})
		}
	}
	draw, _ := c.Entity.ShaderData().(*rendering.PropertyDrawInstance)
	for i := range d.active {
		v := &d.active[i]
		err := v.sample(c.Entity, draw)
		if err != nil && !v.failed {
			slog.Warn("Material response unavailable", "response", v.Response, "error", err)
		}
		v.failed = err != nil
	}
}
