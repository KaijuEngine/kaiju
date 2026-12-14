package rendering

import (
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"

	"kaijuengine.com/matrix"
)

// ShaderPropertyVersion distinguishes custom records, including model-only ones,
// from the registered Go draw types and pre-property shader assets.
const ShaderPropertyVersion = 1

// ShaderProperty identifies a single input in a custom draw record. Labels
// and debug names can change freely. Location and type are part of its ABI.
// Inactive fields retain their host bytes and saved values across recompiles.
type ShaderProperty struct {
	ID       string
	Location uint32
	Type     string
	Label    string
	Visible  bool
	Color    bool
	Default  []float64
	Active   bool
}

func cloneProperties(src []ShaderProperty) []ShaderProperty {
	out := slices.Clone(src)
	for i := range out {
		out[i].Default = slices.Clone(out[i].Default)
	}
	return out
}

func propertyWidth(t string) int {
	switch t {
	case "float", "int", "uint":
		return 1
	case "vec2":
		return 2
	case "vec3":
		return 3
	case "vec4":
		return 4
	}
	return 0
}

// Keep a single logical input for each property. A column of a matrix or an
// element of an array must never become an editable vector by accident.
func (sd *ShaderDataCompiled) propertyInput(location uint32) (*ShaderLayout, error) {
	if v := sd.SelectLayout("Vertex"); v != nil {
		for i := range v.Layouts {
			l := &v.Layouts[i]
			if l.Source != "in" || l.Location < 0 || l.Location > int(location) {
				continue
			}
			if l.Location+max(1, l.Count)*defTypes[l.Type].repeat <= int(location) {
				continue
			}
			if l.Count > 1 || len(l.Dimensions) != 0 || propertyWidth(l.Type) == 0 {
				return nil, fmt.Errorf("location %d belongs to a matrix, array or unsupported input %s", location, l.Type)
			}
			return l, nil
		}
	}
	return nil, nil
}

func (d *ShaderData) resolveProperties() error {
	if d.PropertyVersion != 0 && d.PropertyVersion != ShaderPropertyVersion {
		return fmt.Errorf("unsupported shader property version %d", d.PropertyVersion)
	}
	if strings.TrimSpace(d.DrawInstanceData) != "" || stockInstanceLayout(d.Name) != nil ||
		d.InstanceLayout == nil || d.InstanceLayout.Stride == 0 {
		d.Properties, d.PropertyVersion = nil, 0
		return nil
	}
	d.PropertyVersion = ShaderPropertyVersion
	data := d.Compile()
	if len(data.DrawBuffers()) != 0 {
		return fmt.Errorf("custom storage buffers require an explicit draw instance type")
	}
	fields := data.Properties
	for i := range fields {
		fields[i].Active = false
	}
	for _, attr := range d.InstanceLayout.Attributes {
		if attr.Location < 12 {
			continue
		}
		l, err := data.propertyInput(attr.Location)
		if err != nil || l == nil {
			continue
		}
		if i := slices.IndexFunc(fields, func(p ShaderProperty) bool { return p.Location == attr.Location }); i >= 0 {
			fields[i].Active = true
			continue
		}
		name := strings.TrimSpace(l.Name)
		if name == "" {
			name = fmt.Sprintf("Location %d", attr.Location)
		}
		key := strings.ToLower(name)
		color := l.Type == "vec4" && (strings.Contains(key, "color") || strings.Contains(key, "tint"))
		p := ShaderProperty{
			ID: fmt.Sprintf("loc%d", attr.Location), Location: attr.Location, Type: l.Type,
			Label: name, Active: true, Visible: key != "flags" && key != "lightids", Color: color,
			Default: make([]float64, propertyWidth(l.Type)),
		}
		if color {
			p.Default = []float64{1, 1, 1, 1}
		}
		fields = append(fields, p)
	}
	data.Properties = fields
	if err := data.validateProperties(); err != nil {
		return err
	}
	d.Properties = fields
	return nil
}

func (sd *ShaderDataCompiled) validateProperties() error {
	if !sd.UsesProperties() {
		return nil
	}
	// Pipeline variants can have their own cache names while retaining the
	// draw record of the original material.
	if sd.PropertyVersion != ShaderPropertyVersion || sd.LayoutVersion != ShaderLayoutVersion ||
		stockInstanceLayout(sd.DrawInstanceDataName()) != nil ||
		sd.IsCompute() || sd.SelectLayout("Vertex") == nil || len(sd.DrawBuffers()) != 0 {
		return fmt.Errorf("unsupported property schema version %d or draw type %q", sd.PropertyVersion, sd.DrawInstanceDataName())
	}
	r := sd.InstanceLayout
	// Bound the allocation even for an asset with forged offsets or stride.
	if r == nil || len(r.Attributes) < 4 || r.Stride < uint32(ShaderBaseDataSize) || r.Stride > maxAttributeSlots*16 || len(sd.Properties) > maxAttributeSlots {
		return fmt.Errorf("invalid custom instance record")
	}
	if err := sd.ValidateInstanceLayout(); err != nil {
		return err
	}
	var seen [maxAttributeSlots]bool
	for _, p := range sd.Properties {
		if p.Location < 12 || p.Location >= maxAttributeSlots || seen[p.Location] || p.ID != fmt.Sprintf("loc%d", p.Location) {
			return fmt.Errorf("invalid or duplicate shader property %q at location %d", p.ID, p.Location)
		}
		seen[p.Location] = true
		if strings.TrimSpace(p.Label) == "" || p.Color && p.Type != "vec4" {
			return fmt.Errorf("invalid label or control for %s", p.ID)
		}
		if !slices.ContainsFunc(r.Attributes, func(a ShaderInstanceAttribute) bool { return a.Location == p.Location && a.Type == p.Type }) {
			return fmt.Errorf("property %s (%s) does not match its instance attribute", p.ID, p.Type)
		}
		l, err := sd.propertyInput(p.Location)
		if err != nil {
			return err
		}
		if p.Active != (l != nil) {
			return fmt.Errorf("property %s activity does not match the vertex interface", p.ID)
		}
		if _, err := p.encode(p.Default); err != nil {
			return fmt.Errorf("default for %s: %w", p.ID, err)
		}
	}
	return nil
}

// Value validates and converts a stage, UI or script value to the native type
// used by the inspector. The same conversion packs the actual vertex bytes.
func (p ShaderProperty) Value(raw any) (any, error) {
	words, err := p.encode(raw)
	if err != nil {
		return nil, err
	}
	return p.decode(words[:]), nil
}

func (p ShaderProperty) encode(raw any) ([4]uint32, error) {
	var words [4]uint32
	width := propertyWidth(p.Type)
	v := reflect.ValueOf(raw)
	array := v.Kind() == reflect.Array || v.Kind() == reflect.Slice
	if width == 0 || (array && v.Len() != width) || (!array && width != 1) {
		return words, fmt.Errorf("%s expects %s with %d components", p.ID, p.Type, width)
	}
	for i := range width {
		item := v
		if array {
			item = v.Index(i)
			if item.Kind() == reflect.Interface {
				item = item.Elem()
			}
		}
		var n float64
		switch item.Kind() {
		case reflect.Float32, reflect.Float64:
			n = item.Float()
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
			n = float64(item.Int())
		case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
			n = float64(item.Uint())
		default:
			return words, fmt.Errorf("%s component %d must be numeric", p.ID, i)
		}
		switch p.Type {
		case "int":
			if n < math.MinInt32 || n > math.MaxInt32 || n != math.Trunc(n) {
				return words, fmt.Errorf("%s expects a signed 32-bit integer", p.ID)
			}
			words[i] = uint32(int32(n))
		case "uint":
			if n < 0 || n > math.MaxUint32 || n != math.Trunc(n) {
				return words, fmt.Errorf("%s expects an unsigned 32-bit integer", p.ID)
			}
			words[i] = uint32(n)
		default:
			if math.IsNaN(n) || math.Abs(n) > math.MaxFloat32 {
				return words, fmt.Errorf("%s component %d must be a finite 32-bit float", p.ID, i)
			}
			words[i] = math.Float32bits(float32(n))
		}
	}
	return words, nil
}

func (p ShaderProperty) decode(words []uint32) any {
	switch p.Type {
	case "int":
		return int32(words[0])
	case "uint":
		return words[0]
	case "float":
		return math.Float32frombits(words[0])
	}
	var v matrix.Vec4
	for i := range propertyWidth(p.Type) {
		v[i] = matrix.Float(math.Float32frombits(words[i]))
	}
	switch p.Type {
	case "vec2":
		return matrix.Vec2{v[0], v[1]}
	case "vec3":
		return matrix.Vec3{v[0], v[1], v[2]}
	}
	if p.Color {
		return matrix.Color{float32(v[0]), float32(v[1]), float32(v[2]), float32(v[3])}
	}
	return v
}
