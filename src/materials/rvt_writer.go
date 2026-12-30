// Copyright (c) 2015-present Brent Farris. MIT License.
package materials

import (
	"fmt"
	"slices"
)

// RVTOutputs are optional surface pins. Unconnected attributes keep the
// projected mesh value. Height is in world units, on the Y axis.
func RVTOutputs() []Port {
	return []Port{{"rvt_color", Color}, {"rvt_normal", WorldNormal}, {"rvt_roughness", Float}, {"rvt_specular", Float}, {"rvt_height", Float}, {"rvt_mask", Float}, {"rvt_displacement", Float}}
}

func hasRVTOutput(d Document) bool {
	for _, port := range RVTOutputs() {
		if d.Outputs[port.ID] != "" {
			return true
		}
	}
	return false
}

// RVTProgram is the reachable part of the inlined, typed fragment graph.
// The normal material keeps its instance parameters and sampler layout.
type RVTProgram struct {
	Module
	Samples map[int]int `json:",omitempty"` // instruction to material slot
}

func (p Program) RVTWriter(layout RendererLayout) (*RVTProgram, error) {
	if p.Domain != DomainSurface || len(p.Modules) != 2 {
		return nil, nil
	}
	f := p.Modules[1]
	roots := map[string]int{}
	for _, port := range RVTOutputs() {
		if id, ok := f.Outputs[port.ID]; ok {
			roots[port.ID] = id
		}
	}
	if len(roots) == 0 {
		return nil, nil
	}
	w := &RVTProgram{Module: f.withOutputs(roots), Samples: map[int]int{}}
	for i := range w.Instructions {
		op := &w.Instructions[i]
		if op.Op == "sample" || op.Op == "sample_level" {
			tex, sampler := w.Instructions[op.Args[0]].Name, w.Instructions[op.Args[1]].Name
			w.Samples[i] = slices.IndexFunc(layout.Samplers, func(s RendererSampler) bool { return s.Texture.Name == tex && s.Sampler.Name == sampler })
		}
		op.Origins = nil
	}
	return w, w.Validate(len(layout.Samplers))
}

// Validate also checks cooked material data before executing a page job.
func (w *RVTProgram) Validate(slots int) error {
	if w == nil {
		return nil
	}
	if w.Stage != Fragment || len(w.Instructions) > 512 || len(w.Outputs) == 0 {
		return fmt.Errorf("RVT Output requires a fragment graph with 1–512 instructions")
	}
	if err := w.validateOperations(slots, false); err != nil {
		return err
	}
	for name, id := range w.Outputs {
		if id < 0 || id >= len(w.Instructions) || !slices.Contains(RVTOutputs(), Port{name, w.Instructions[id].Type}) {
			return fmt.Errorf("RVT Output: invalid %s", name)
		}
	}
	return nil
}

// Both the page writer and the offline bake interpreter evaluate typed
// expressions at a surface sample, with different available mesh inputs.
func (w *RVTProgram) validateOperations(slots int, bake bool) error {
	for i, slot := range w.Samples {
		if i < 0 || i >= len(w.Instructions) || slot < 0 || slot >= slots || w.Instructions[i].Op != "sample" && w.Instructions[i].Op != "sample_level" {
			return fmt.Errorf("RVT Output: invalid texture reference")
		}
	}
	for id, ins := range w.Instructions {
		var types []Type
		for _, a := range ins.Args {
			if a < 0 || a >= id {
				return fmt.Errorf("RVT Output: invalid reference %d", a)
			}
			types = append(types, w.Instructions[a].Type)
		}
		if ins.Type == Int || numericWidth(ins.Type) > 4 {
			return fmt.Errorf("RVT Output: unsupported type %s", ins.Type)
		}
		switch ins.Op {
		case "position", "object_normal":
			if !bake || len(types) != 0 {
				return fmt.Errorf("RVT Output cannot evaluate %q on a projected surface", ins.Op)
			}
			continue
		case "const":
			if len(types) != 0 || checkValue("RVT Output", ins.Type, ins.Value) != nil {
				return fmt.Errorf("RVT Output: invalid constant")
			}
			continue
		case "param":
			if len(types) != 0 || ins.Name == "" || numericWidth(ins.Type) == 0 && !resourceType(ins.Type) {
				return fmt.Errorf("RVT Output: invalid parameter")
			}
			continue
		case "sample", "sample_level":
			if slot, ok := w.Samples[id]; !ok || slot < 0 || slot >= slots {
				return fmt.Errorf("RVT Output: invalid texture slot")
			}
		case "uv", "world_position", "normal", "vertex_color", "vec2", "vec3", "vec4", "make_uv", "color", "rgb", "xyz", "x", "y", "z", "w",
			"view", "fresnel", "reflect", "refract", "decode_normal", "decode_object_normal", "polar_uv", "exp", "log", "atan2",
			"add", "sub", "mul", "div", "pow", "min", "max", "clamp", "saturate", "one_minus", "abs", "floor", "fract", "sin", "cos", "sqrt", "mix", "step", "smoothstep",
			"luminance", "srgb_to_linear", "dot", "length", "normalize", "cross", "select", "greater", "less", "equal", "and", "or", "not", "rotate_uv", "gradient", "checker", "noise", "rvt_world_normal":
		default:
			return fmt.Errorf("RVT Output cannot evaluate %q on a projected surface", ins.Op)
		}
		if actual, err := Infer(ins.Op, Fragment, types); err != nil || actual != ins.Type {
			return fmt.Errorf("RVT Output: invalid %s instruction", ins.Op)
		}
	}
	return nil
}
