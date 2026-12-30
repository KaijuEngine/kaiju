package rendering

import (
	"fmt"
	"slices"
)

// ShaderInstanceLayout describes the bytes uploaded from DrawInstance.DataPointer
// before any device-specific stride padding. It includes locations which a
// particular variant of the shader may have optimized away.
type ShaderInstanceLayout struct {
	Stride        uint32
	Attributes    []ShaderInstanceAttribute
	ReceiverFlags bool `json:",omitempty"`
}

// AppendReceiverFlags adds the private Studio PBR receiver word after all
// public parameters, so their locations and offsets never change. Selection
// draws append their own ID after this word.
func (r *ShaderInstanceLayout) AppendReceiverFlags() {
	r.appendField("uint")
	r.ReceiverFlags = true
}

type ShaderInstanceAttribute struct {
	Location uint32
	Offset   uint32
	Type     string // scalar or vector for this single location
}

func (sd *ShaderDataCompiled) instanceStride() uint32 {
	return sd.InstanceLayout.Stride
}

// The records below are the CPU draw types, independent of which columns
// survive compilation. The shader data registry itself imports rendering.
// Its tests check these declarations against actual instances and offsets.
func stockInstanceLayout(name string) *ShaderInstanceLayout {
	switch name {
	case "composite", "vfx_upsample":
		// The fullscreen pass has no per-entity draw record.
		return &ShaderInstanceLayout{}
	case "basic", "basic_skinned", "basic_transparent":
		return modelRecord("vec4", "uint")
	case "pbr", "pbr_skinned", "pbr_transparent":
		return modelRecord("vec4", "vec4", "uint", "int", "int", "int", "int")
	case "ocean":
		return modelRecord("vec4", "vec4", "vec4", "uint", "ivec4", "vec4", "vec4", "vec4")
	case "unlit", "unlit_transparent", "unlit_wire", "world_marker":
		return modelRecord("vec4", "vec4", "uint")
	case "editor_pick", "editor_picking":
		return modelRecord("uint")
	case "grid", "combine", "combine_distortion", "viewport_combine", "viewport_combine_distortion", "ed_transform_wire":
		return modelRecord("vec4")
	case "ed_frustum_wire":
		return modelRecord("vec4", "mat4")
	case "ed_thumb_preview_mesh":
		return modelRecord("mat4", "mat4")
	case "light_depth":
		return modelRecord("int")
	case "light_depth_masked":
		return modelRecord("int", "float")
	case "light_cube_depth":
		return modelRecord("int", "vec3", "float", "mat4")
	case "sprite", "sprite_transparent":
		return modelRecord("vec4", "vec4")
	case "text", "text3d", "text_transparent", "text3d_transparent", "css_text":
		return modelRecord("vec4", "vec4", "vec4", "vec4", "vec2")
	case "ui", "ui_transparent", "css_ui", "color_picker_value", "color_picker_color":
		return modelRecord("vec4", "vec4", "vec4", "vec4", "vec4", "vec4", "vec4", "mat4", "vec2", "vec4", "vec2")
	case "vfx_transparent", "vfx_additive", "vfx_distortion",
		"vfx_cinematic_transparent", "vfx_cinematic_additive", "vfx_cinematic_distortion",
		"vfx_motion", "vfx_reduced_transparent":
		return modelRecord()
	}
	return nil
}

func modelRecord(tail ...string) *ShaderInstanceLayout {
	r := &ShaderInstanceLayout{}
	r.appendField("mat4")
	for _, typ := range tail {
		r.appendField(typ)
	}
	return r
}

func (r *ShaderInstanceLayout) appendField(typ string) {
	dt := defTypes[typ]
	for range dt.repeat {
		r.Attributes = append(r.Attributes, ShaderInstanceAttribute{
			Location: baseVertexAttributeCount + uint32(len(r.Attributes)),
			Offset:   r.Stride, Type: attributeColumn(typ),
		})
		r.Stride += dt.size
	}
}

func attributeColumn(typ string) string {
	switch typ {
	case "mat2", "mat3x2", "mat4x2":
		return "vec2"
	case "mat3", "mat2x3", "mat4x3":
		return "vec3"
	case "mat4", "mat2x4", "mat3x4":
		return "vec4"
	}
	return typ
}

// ResolveInstanceLayout assigns the complete host record to a newly built
// shader. Custom records use the ordinary model-first convention on first
// import. Once assigned, their offsets survive recompiles and input removal.
func (d *ShaderData) ResolveInstanceLayout() error {
	sd := ShaderDataCompiled{Name: d.Name, DrawInstanceData: d.DrawInstanceData, LayoutGroups: d.LayoutGroups}
	vertex := sd.SelectLayout("Vertex")
	if vertex == nil {
		d.InstanceLayout = nil
		return nil
	}
	record := stockInstanceLayout(d.DrawInstanceDataName())
	if record == nil {
		record = &ShaderInstanceLayout{}
		if d.InstanceLayout != nil {
			*record = *d.InstanceLayout
			record.Attributes = slices.Clone(d.InstanceLayout.Attributes)
		}
		// The first optimized build may have no surviving instance inputs.
		// Ordinary entity draws still upload the model and need a nonzero
		// stride, even when the shader only consumes mesh attributes.
		if len(record.Attributes) == 0 && record.Stride == 0 {
			record = modelRecord()
		}
		for _, l := range vertex.Layouts {
			if l.Source != "in" || l.Location < baseVertexAttributeCount {
				continue
			}
			if err := validateAttribute(l); err != nil {
				return err
			}
			for i := range defTypes[l.Type].repeat * max(1, l.Count) {
				loc := uint32(l.Location + i)
				if slices.ContainsFunc(record.Attributes, func(a ShaderInstanceAttribute) bool { return a.Location == loc }) {
					continue
				}
				// New slots can extend a contiguous layout, never fill an
				// unknown hole left behind by the optimizer.
				if loc != baseVertexAttributeCount+uint32(len(record.Attributes)) {
					return fmt.Errorf("vertex location %d follows a gap in the instance data, supply an explicit InstanceLayout", loc)
				}
				record.appendField(attributeColumn(l.Type))
			}
		}
	}
	sd.InstanceLayout = record
	if err := sd.ValidateInstanceLayout(); err != nil {
		return err
	}
	d.InstanceLayout = record
	return nil
}

// Guard the expansion of array/matrix inputs before allocating attributes.
// Vulkan device limits are checked separately at pipeline creation.
const maxAttributeSlots = 256

func validateAttribute(l ShaderLayout) error {
	dt, ok := defTypes[l.Type]
	if !ok || l.Component != 0 || l.Index != 0 {
		return fmt.Errorf("unsupported vertex input at location %d (%s, component %d, index %d)", l.Location, l.Type, l.Component, l.Index)
	}
	if l.Location < 0 || l.Location >= maxAttributeSlots || l.Count < 0 || max(1, l.Count) > (maxAttributeSlots-l.Location)/dt.repeat {
		return fmt.Errorf("vertex location %d (%s[%d]) exceeds attribute limits", l.Location, l.Type, l.Count)
	}
	if l.Locations != 0 && int(l.Locations) != dt.repeat*max(1, l.Count) {
		return fmt.Errorf("vertex location %d has invalid span %d", l.Location, l.Locations)
	}
	return nil
}

// ValidateInstanceLayout checks both serialized offsets and the surviving
// shader inputs. The host record may be a strict superset of the shader.
func (sd *ShaderDataCompiled) ValidateInstanceLayout() error {
	vertex := sd.SelectLayout("Vertex")
	if vertex == nil {
		return nil
	}
	r := sd.InstanceLayout
	if r == nil {
		return fmt.Errorf("missing vertex instance layout")
	}
	if stock := stockInstanceLayout(sd.DrawInstanceDataName()); stock != nil && (stock.Stride != r.Stride || !slices.Equal(stock.Attributes, r.Attributes)) {
		return fmt.Errorf("instance layout does not match draw type %q", sd.DrawInstanceDataName())
	}
	if len(r.Attributes) > maxAttributeSlots || r.Stride%4 != 0 || (len(r.Attributes) > 0 && len(r.Attributes) < 4) {
		return fmt.Errorf("invalid instance record of %d bytes and %d attributes", r.Stride, len(r.Attributes))
	}
	end := uint32(0)
	var slots [maxAttributeSlots]string
	copy(slots[:], meshInputTypes[:])
	for i, a := range r.Attributes {
		dt := defTypes[a.Type]
		if a.Location < baseVertexAttributeCount || a.Location >= maxAttributeSlots || slots[a.Location] != "" ||
			dt.repeat != 1 || a.Offset%4 != 0 || a.Offset < end || a.Offset > r.Stride || dt.size > r.Stride-a.Offset {
			return fmt.Errorf("invalid instance attribute at location %d, offset %d (%s)", a.Location, a.Offset, a.Type)
		}
		if i < 4 && (a.Location != baseVertexAttributeCount+uint32(i) || a.Offset != uint32(i)*16 || a.Type != "vec4") {
			return fmt.Errorf("instance data must begin with the model matrix at locations 8–11")
		}
		end = a.Offset + dt.size
		slots[a.Location] = a.Type
	}
	for _, l := range vertex.Layouts {
		if l.Source != "in" {
			continue
		}
		if err := validateAttribute(l); err != nil {
			return err
		}
		for i := range defTypes[l.Type].repeat * max(1, l.Count) {
			loc := l.Location + i
			if slots[loc] != attributeColumn(l.Type) {
				return fmt.Errorf("vertex input %s at location %d incompatible with host attribute %q for %q", l.Type, loc, slots[loc], sd.DrawInstanceDataName())
			}
			slots[loc] = "" // reject overlapping inputs
		}
	}
	return nil
}
