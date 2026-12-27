// Copyright (c) 2015-present Brent Farris. MIT License.

package materials

import (
	"slices"

	"kaijuengine.com/matrix"
)

// RaySurface describes the mesh outputs the hit shader can reproduce. Slots
// are one-based indices into RendererLayout, with zero meaning absent. These
// are bindings, not current values: a response or override can change any
// parameter or texture without recompiling the material.
type RaySurface struct {
	Base, Emission                 RayValue
	Occlusion, Roughness, Metallic RayValue
	NormalMap                      int
	Mask                           *RayValue `json:",omitempty"`
}

// RayValue is a product of literal factors, a color and a scalar parameter,
// vertex RGB and one UV0 sample. Scalar outputs use Factor[0] and the
// corresponding channel of a shared ORM texture.
type RayValue struct {
	Factor               matrix.Vec3
	Tint, Scale, Texture int
	Linear, Vertex       bool
}

// RaySurface follows the compiled PBR graph's connections, including inlined
// functions. Vertex displacement and unsupported expressions disable ray
// casting. The raster shader still evaluates the complete graph.
func (p Program) RaySurface(layout RendererLayout, target RendererGLSL) *RaySurface {
	if p.Domain != DomainSurface || len(p.Modules) != 2 || !target.PBR ||
		target.DiagnosticOutput != nil || target.coverageOnly() || IsBlended(target.Blend) {
		return nil
	}
	vertex, fragment := p.Modules[0], p.Modules[1]
	if id, ok := vertex.Outputs["position"]; ok && vertex.Instructions[id].Op != "position" {
		return nil
	}
	if _, changed := vertex.Outputs["uv"]; changed {
		return nil
	}
	if id, ok := fragment.Outputs["normal"]; ok && fragment.Instructions[id].Op != "normal" {
		return nil
	}
	b := rayBindings{fragment.Instructions, layout}
	var r RaySurface
	if target.Blend == "masked" {
		// The renderer's one-bit coverage atlas is built from UV0 texture
		// alpha at 0.5. Instance and mesh opacity are checked at capture.
		id, ok := fragment.Outputs["opacity"]
		_, transmission := fragment.Outputs["transmission"]
		if !ok || transmission || target.Skinned || target.AlphaCutoff != 0 && target.AlphaCutoff != .5 {
			return nil
		}
		r.Mask = &RayValue{Factor: matrix.Vec3One()}
		if !b.product(r.Mask, id, "w") || r.Mask.Texture == 0 || r.Mask.Factor[0] != 1 {
			return nil
		}
	}
	if id, ok := fragment.Outputs["normal_map"]; ok {
		r.NormalMap = b.texture(b.ops[id])
		if r.NormalMap == 0 {
			return nil
		}
	}
	orm := 0
	for _, output := range []struct {
		name, component string
		value           *RayValue
		fallback        matrix.Float
	}{
		{"color", "rgb", &r.Base, 1},
		{"emission", "rgb", &r.Emission, 0},
		{"occlusion", "x", &r.Occlusion, 1},
		{"roughness", "y", &r.Roughness, 0.5},
		{"metallic", "z", &r.Metallic, 0},
	} {
		v := output.value
		id, ok := fragment.Outputs[output.name]
		if !ok {
			v.Factor = matrix.Vec3One().Scale(output.fallback)
			continue
		}
		v.Factor = matrix.Vec3One()
		if !b.product(v, id, output.component) {
			return nil
		}
		if output.component != "rgb" && v.Texture != 0 {
			if orm != 0 && orm != v.Texture {
				return nil
			}
			orm = v.Texture
		}
	}
	return &r
}

type rayBindings struct {
	ops    []Instruction
	layout RendererLayout
}

func (b rayBindings) texture(ins Instruction) int {
	if ins.Op != "sample" || b.ops[ins.Args[2]].Op != "uv" {
		return 0
	}
	return 1 + slices.IndexFunc(b.layout.Samplers, func(s RendererSampler) bool {
		return s.Texture.Name == b.ops[ins.Args[0]].Name && s.Sampler.Name == b.ops[ins.Args[1]].Name
	})
}

func (b rayBindings) product(v *RayValue, id int, component string) bool {
	// A shared subgraph can occur exponentially many times when expanded
	// into factors. Bound each output to one binary tree over its program.
	remaining := len(b.ops)
	return b.factor(v, id, component, &remaining)
}

func (b rayBindings) factor(v *RayValue, id int, component string, remaining *int) bool {
	ins := b.ops[id]
	switch ins.Op {
	case "mul":
		*remaining--
		return *remaining >= 0 && b.factor(v, ins.Args[0], component, remaining) && b.factor(v, ins.Args[1], component, remaining)
	case "const":
		if ins.Type == Float {
			v.Factor = v.Factor.Scale(ins.Value[0])
		} else if ins.Type == Color {
			for i := range v.Factor {
				v.Factor[i] *= ins.Value[i]
			}
		} else {
			return false
		}
		for _, c := range v.Factor {
			if !(matrix.Abs(c) <= matrix.FloatMax) {
				return false
			}
		}
		return true
	case "param":
		index := 1 + slices.IndexFunc(b.layout.Attributes, func(a RendererAttribute) bool { return a.Name == ins.Name })
		if ins.Type == Float && v.Scale == 0 {
			v.Scale = index
		} else if ins.Type == Color && v.Tint == 0 {
			v.Tint = index
		} else {
			return false
		}
		return index != 0
	}
	// A color texture already decodes sRGB. A raw texture does so only
	// when the graph explicitly decodes the RGB of that sample.
	decode := ins.Op == "srgb_to_linear"
	if decode {
		ins = b.ops[ins.Args[0]]
	}
	if ins.Op == component {
		ins = b.ops[ins.Args[0]]
		if ins.Op == "vertex_color" && (component == "rgb" || component == "w") && !decode && !v.Vertex {
			v.Vertex = true
			return true
		}
	} else if ins.Type != Color || decode {
		return false
	}
	if v.Texture != 0 {
		return false
	}
	v.Texture = b.texture(ins)
	v.Linear = !decode && ins.Type != Color
	return v.Texture != 0
}
