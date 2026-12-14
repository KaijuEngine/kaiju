package rendering

import (
	"crypto/sha256"
	"fmt"
	"math"

	"kaijuengine.com/rendering/spirv"
)

// Version zero is the original GLSL-derived JSON format. Only asset builds
// read SPIR-V declarations. Runtime loaders consume the saved interface.
const ShaderLayoutVersion = 1
const jointBinding = 4

var shaderStages = [...]struct {
	name  string
	model spirv.ExecutionModel
}{
	{"Vertex", spirv.Vertex},
	{"TessellationControl", spirv.TessellationControl},
	{"TessellationEvaluation", spirv.TessellationEvaluation},
	{"Geometry", spirv.Geometry},
	{"Fragment", spirv.Fragment},
	{"Compute", spirv.Compute},
}

// ReflectShader replaces generated metadata only after every stage and the
// complete host layout have passed validation. Keys are ShaderData stage names.
func ReflectShader(d *ShaderData, binaries map[string][]byte) error {
	next := *d
	next.LayoutVersion = ShaderLayoutVersion
	next.LayoutGroups = nil
	for _, stage := range shaderStages {
		code, ok := binaries[stage.name]
		if !ok {
			continue
		}
		group, err := reflectStage(stage.name, stage.model, code)
		if err != nil {
			return fmt.Errorf("%s %s: %w", d.Name, stage.name, err)
		}
		next.LayoutGroups = append(next.LayoutGroups, group)
	}
	if len(next.LayoutGroups) != len(binaries) || len(binaries) == 0 {
		return fmt.Errorf("%s: missing or unknown shader stage", d.Name)
	}
	if _, ok := binaries["Compute"]; ok {
		if len(binaries) != 1 {
			return fmt.Errorf("%s: compute and graphics stages cannot be combined", d.Name)
		}
	} else {
		if binaries["Vertex"] == nil || binaries["Fragment"] == nil {
			return fmt.Errorf("%s: graphics shaders require vertex and fragment stages", d.Name)
		}
		if (binaries["TessellationControl"] == nil) != (binaries["TessellationEvaluation"] == nil) {
			return fmt.Errorf("%s: tessellation requires both control and evaluation stages", d.Name)
		}
	}
	if err := validateStages(next.LayoutGroups, next.DrawInstanceDataName()); err != nil {
		return fmt.Errorf("%s: %w", d.Name, err)
	}
	if err := next.ResolveInstanceLayout(); err != nil {
		return fmt.Errorf("%s: %w", d.Name, err)
	}
	if err := next.resolveProperties(); err != nil {
		return fmt.Errorf("%s: %w", d.Name, err)
	}
	*d = next
	return nil
}

func reflectStage(name string, model spirv.ExecutionModel, data []byte) (ShaderLayoutGroup, error) {
	g := ShaderLayoutGroup{Type: name, SHA256: fmt.Sprintf("%x", sha256.Sum256(data))}
	m, err := spirv.Parse(data)
	if err != nil {
		return g, err
	}
	s, err := m.Reflect("main", model)
	if err != nil {
		return g, err
	}
	if model == spirv.Compute {
		for i, n := range s.LocalSize {
			if n.Unresolved || n.Value == 0 {
				return g, fmt.Errorf("unresolved workgroup dimension %d", i)
			}
			g.WorkGroups[i] = n.Value
		}
	}
	for _, p := range s.PushConstants {
		if g.PushConstant != nil || p.Block.Unresolved || p.Block.End > math.MaxUint32 {
			return g, fmt.Errorf("unsupported push constant block %q", p.Name)
		}
		g.PushConstant = p.Block
	}
	for _, io := range []struct {
		source string
		vars   []spirv.Variable
	}{{"in", s.Inputs}, {"out", s.Outputs}} {
		for _, v := range io.vars {
			if v.Location == nil {
				continue
			}
			t := v.Type
			perVertex := !v.Patch && (model == spirv.TessellationControl || io.source == "in" && (model == spirv.Geometry || model == spirv.TessellationEvaluation))
			if perVertex && t.Kind == spirv.Array {
				t = t.Element
			}
			l := ShaderLayout{Source: io.source, Name: v.Name, Location: int(*v.Location), Locations: v.Locations,
				Component: v.Component, Index: v.Index, Patch: v.Patch, Flat: v.Flat, Binding: -1, Set: -1, InputAttachment: -1, Count: 1}
			for t.Kind == spirv.Array {
				if t.Length.Unresolved || t.Length.Value == 0 || uint64(l.Count)*uint64(t.Length.Value) > math.MaxInt32 {
					return g, fmt.Errorf("invalid array at location %d", l.Location)
				}
				l.Dimensions = append(l.Dimensions, t.Length.Value)
				l.Count *= int(t.Length.Value)
				t = t.Element
			}
			l.Type = interfaceType(t)
			if l.Type == "" || *v.Location > math.MaxInt32 || (model == spirv.Vertex && io.source == "in" && v.Component != 0) {
				return g, fmt.Errorf("unsupported %s type or component at location %d", io.source, *v.Location)
			}
			g.Layouts = append(g.Layouts, l)
		}
	}
	for _, d := range s.Descriptors {
		l := ShaderLayout{Source: "uniform", Location: -1, Name: d.Name, Binding: int(d.Binding), Set: int(d.Set), Count: int(d.Count), InputAttachment: -1,
			Kind: d.Kind, Block: d.Block, Image: d.Image, NonReadable: d.NonReadable, NonWritable: d.NonWritable}
		if d.Count == 0 || d.Count > math.MaxInt32 || d.Binding > math.MaxInt32 || d.Set > math.MaxInt32 || d.Block != nil && d.Block.Unresolved {
			return g, fmt.Errorf("unresolved or oversized resource at set %d binding %d", d.Set, d.Binding)
		}
		for _, dim := range d.Dimensions {
			l.Dimensions = append(l.Dimensions, dim.Value)
		}
		switch d.Kind {
		case spirv.UniformBuffer:
			l.Type = "UniformBufferObject"
		case spirv.StorageBuffer:
			l.Type, l.Source = "StorageBuffer", "buffer"
		case spirv.CombinedImageSampler:
			l.Type = "sampler" + d.Image.Dim
		case spirv.InputAttachment:
			l.Type = "subpassInput"
			l.InputAttachment = int(*d.InputAttachmentIndex)
		default:
			return g, fmt.Errorf("unsupported %s at set %d binding %d", d.Kind, d.Set, d.Binding)
		}
		g.Layouts = append(g.Layouts, l)
	}
	return g, nil
}

// These are Kaiju's existing format keys. A shape we cannot represent must
// not silently fall back to a different vertex format.
func interfaceType(t *spirv.Type) string {
	if t.Kind == spirv.Matrix {
		if t.Element.Element.Kind != spirv.Float || t.Element.Element.Width != 32 {
			return ""
		}
		cols, rows := t.Length.Value, t.Element.Length.Value
		if cols == rows {
			return fmt.Sprintf("mat%d", cols)
		}
		return fmt.Sprintf("mat%dx%d", cols, rows)
	}
	n := uint32(1)
	if t.Kind == spirv.Vector {
		n, t = t.Length.Value, t.Element
	}
	if t.Width != 32 {
		return ""
	}
	prefix := ""
	switch t.Kind {
	case spirv.Float:
	case spirv.Int:
		prefix = "i"
	case spirv.Uint:
		prefix = "u"
	default:
		return ""
	}
	if n == 1 {
		return string(t.Kind)
	}
	return fmt.Sprintf("%svec%d", prefix, n)
}
