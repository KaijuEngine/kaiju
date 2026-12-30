package rendering

import (
	"fmt"
	"math"
	"reflect"
	"regexp"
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
	// Parameter IDs come from the material document. Legacy shader properties
	// use their vertex locations as IDs. Booleans travel as uint attributes.
	Parameter bool `json:",omitempty"`
	Boolean   bool `json:",omitempty"`
}

// Matrix columns use an unambiguous suffix outside the document ID alphabet.
var parameterID = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]*(\[[0-3]\])?$`)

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
	fields := data.Properties
	for i := range fields {
		fields[i].Active = false
	}
	for i, attr := range d.InstanceLayout.Attributes {
		if attr.Location < 12 || d.InstanceLayout.ReceiverFlags && i == len(d.InstanceLayout.Attributes)-1 {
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
	if len(sd.Responses) > 0 {
		if err := sd.validateResponses(); err != nil {
			return err
		}
	}
	if !sd.UsesProperties() {
		return nil
	}
	// Pipeline variants can have their own cache names while retaining the
	// draw record of the original material.
	if sd.PropertyVersion != ShaderPropertyVersion || sd.LayoutVersion != ShaderLayoutVersion ||
		stockInstanceLayout(sd.DrawInstanceDataName()) != nil ||
		sd.IsCompute() || sd.SelectLayout("Vertex") == nil {
		return fmt.Errorf("unsupported property schema version %d or draw type %q", sd.PropertyVersion, sd.DrawInstanceDataName())
	}
	if b := sd.DrawBuffers(); len(b) != 0 && (len(b) != 1 || b[0].Binding != jointBinding ||
		!b[0].NonWritable || b[0].Count != 1 || !isJointBlock(b[0].Block)) {
		return fmt.Errorf("custom storage buffers require an explicit draw instance type")
	}
	r := sd.InstanceLayout
	// Bound the allocation even for an asset with forged offsets or stride.
	if r == nil || len(r.Attributes) < 4 || r.Stride < uint32(ShaderBaseDataSize) || r.Stride > maxAttributeSlots*16 || len(sd.Properties) > maxAttributeSlots {
		return fmt.Errorf("invalid custom instance record")
	}
	if err := sd.ValidateInstanceLayout(); err != nil {
		return err
	}
	if r.ReceiverFlags {
		last := r.Attributes[len(r.Attributes)-1]
		if len(r.Attributes) != len(sd.Properties)+5 || last.Type != "uint" || last.Offset+4 != r.Stride || last.Location != uint32(len(sd.Properties)+12) {
			return fmt.Errorf("invalid material receiver flag slot")
		}
	}
	var seen [maxAttributeSlots]bool
	ids := make(map[string]bool, len(sd.Properties))
	for _, p := range sd.Properties {
		validID := p.Parameter && parameterID.MatchString(p.ID) || !p.Parameter && p.ID == fmt.Sprintf("loc%d", p.Location)
		if p.Location < 12 || p.Location >= maxAttributeSlots || seen[p.Location] || !validID || ids[p.ID] || r.ReceiverFlags && p.Location >= uint32(len(sd.Properties)+12) {
			return fmt.Errorf("invalid or duplicate shader property %q at location %d", p.ID, p.Location)
		}
		ids[p.ID] = true
		seen[p.Location] = true
		if strings.TrimSpace(p.Label) == "" || p.Color && p.Type != "vec4" && p.Type != "vec3" || p.Boolean && p.Type != "uint" {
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
		if len(p.Default) != propertyWidth(p.Type) {
			return fmt.Errorf("default for %s does not match %s", p.ID, p.Type)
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
	// A material Color stores linear RGB. Editor colors and their serialized
	// form include alpha, which belongs to the separate opacity input.
	rgba := p.Color && width == 3 && array && v.Len() == 4
	if width == 0 || (array && v.Len() != width && !rgba) || (!array && width != 1) {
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
		case reflect.Bool:
			if !p.Boolean {
				return words, fmt.Errorf("%s component %d must be numeric", p.ID, i)
			}
			if item.Bool() {
				n = 1
			}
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
			if p.Boolean && n != 0 && n != 1 {
				return words, fmt.Errorf("%s expects a boolean", p.ID)
			}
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
		if p.Color {
			return matrix.Color{float32(v[0]), float32(v[1]), float32(v[2]), 1}
		}
		return matrix.Vec3{v[0], v[1], v[2]}
	}
	if p.Color {
		return matrix.Color{float32(v[0]), float32(v[1]), float32(v[2]), float32(v[3])}
	}
	return v
}
