// Copyright (c) 2015-present Brent Farris. MIT License.
package materials

import (
	"fmt"
	"slices"

	"kaijuengine.com/matrix"
)

// SupportsBakeOutput matches the mesh domains accepted by CompileBake.
func SupportsBakeOutput(domain Domain) bool {
	return domain == DomainSurface || domain == DomainUnlit
}

// BakeOutputs are optional links in the editable graph. The regular shader
// ignores them. Missing links inherit the corresponding surface input.
func BakeOutputs() []Port {
	return []Port{{"bake_albedo", Color}, {"bake_emission", Color}, {"bake_metallic", Float},
		{"bake_opacity", Float}, {"bake_normal", WorldNormal}, {"bake_position", ObjectPosition}, {"bake_time", Float}}
}

func IsBakeOutput(name string) bool {
	for _, p := range BakeOutputs() {
		if name == p.ID {
			return true
		}
	}
	return false
}

func BakeSurfacePin(port string) string {
	if port == "bake_albedo" {
		return "color"
	}
	if IsBakeOutput(port) && port != "bake_time" {
		return port[len("bake_"):]
	}
	return ""
}

// BakeProgram uses the page writer's typed operation stream and texture slots.
// Its channels are linear radiometric inputs, not normalized page attributes.
type BakeProgram RVTProgram

func (p *BakeProgram) Validate(slots int) error {
	if p.Stage != Fragment || len(p.Outputs) == 0 {
		return fmt.Errorf("Bake Output needs a fragment graph with at least one channel")
	}
	for name, i := range p.Outputs {
		if i < 0 || i >= len(p.Instructions) || name == "bake_time" ||
			!slices.Contains(BakeOutputs(), Port{name, p.Instructions[i].Type}) {
			return fmt.Errorf("invalid Bake Output %q", name)
		}
	}
	for _, op := range p.Instructions {
		if op.Op == "view" {
			return fmt.Errorf("Bake Output cannot depend on the camera")
		}
	}
	return (*RVTProgram)(p).validateOperations(slots, true)
}

// CompileBake resolves output links before walking upstream dependencies.
// An override can therefore replace just one camera- or time-dependent branch
// without duplicating other material outputs or changing the live program.
func CompileBake(d Document, dynamic map[string]bool) (BakeProgram, []RendererSampler, error) {
	var empty BakeProgram
	if !SupportsBakeOutput(d.Domain) {
		return empty, nil, fmt.Errorf("GI requires a surface or unlit graph")
	}
	roots := map[string]string{}
	var clock []matrix.Float
	for _, node := range d.Nodes {
		if node.ID == d.Outputs["bake_time"] {
			clock = node.Value
		}
	}
	for _, port := range BakeOutputs() {
		if port.ID == "bake_time" {
			continue
		}
		id := d.Outputs[port.ID]
		if id == "" {
			id = d.Outputs[BakeSurfacePin(port.ID)]
		}
		if id != "" {
			roots[port.ID] = id
		}
	}
	if id := d.Outputs["surface"]; id != "" && (roots["bake_albedo"] == "" || roots["bake_opacity"] == "") {
		roots["surface"] = id
	}
	program, err := compileGraph(d, roots)
	if err != nil {
		return empty, nil, err
	}
	f := program.Modules[1]
	if i, ok := f.Outputs["surface"]; ok {
		surface := f.Instructions[i]
		if surface.Op != "surface" || len(surface.Args) != 2 {
			return empty, nil, fmt.Errorf("custom surface needs explicit bake_albedo and bake_opacity")
		}
		for k, pin := range []string{"bake_albedo", "bake_opacity"} {
			if _, ok := f.Outputs[pin]; !ok {
				f.Outputs[pin] = surface.Args[k]
			}
		}
		delete(f.Outputs, "surface")
		f = f.withOutputs(f.Outputs)
	}
	for i := range f.Instructions {
		op := &f.Instructions[i]
		if op.Op == "time" && len(clock) == 1 {
			op.Op, op.Value = "const", slices.Clone(clock)
		}
	}
	// Check each selected root separately so the artist sees the pin and
	// original node to repair, including nodes in nested function calls.
	for _, port := range BakeOutputs() {
		index, ok := f.Outputs[port.ID]
		if !ok {
			continue
		}
		branch := f.withOutputs(map[string]int{port.ID: index})
		for _, op := range branch.Instructions {
			switch op.Op {
			case "param":
				if !dynamic[op.Name] {
					continue
				}
			case "time":
				return empty, nil, fmt.Errorf("%s at %v uses time; connect a constant to bake_time or override %s", port.ID, op.Origins, port.ID)
			case "view", "scene_color", "scene_depth", "light", "varying", "ddx", "ddy", "fwidth", "rvt_sample", "rvt_extra", "rvt_attributes":
			default:
				continue
			}
			return empty, nil, fmt.Errorf("%s at %v depends on live %s %s; connect a static value to %s", port.ID, op.Origins, op.Op, op.Name, port.ID)
		}
	}
	program.Modules[1] = f
	layout, err := program.RendererLayout()
	if err != nil {
		return empty, nil, err
	}
	p := newBakeProgram(f, layout.Samplers)
	if err := p.Validate(len(layout.Samplers)); err != nil {
		return empty, nil, fmt.Errorf("Bake Output requires static material channels: %w", err)
	}
	return p, layout.Samplers, nil
}

// SplitPosition prunes displacement from the per-hit writer. Both projections
// keep the original slot numbering and share the same decoded textures.
func (p BakeProgram) SplitPosition(slots []RendererSampler) (surface, vertex BakeProgram) {
	position, ok := p.Outputs["bake_position"]
	if !ok {
		return p, BakeProgram{}
	}
	roots := make(map[string]int, len(p.Outputs)-1)
	for name, id := range p.Outputs {
		if name != "bake_position" {
			roots[name] = id
		}
	}
	return newBakeProgram(p.withOutputs(roots), slots),
		newBakeProgram(p.withOutputs(map[string]int{"bake_position": position}), slots)
}

func newBakeProgram(f Module, slots []RendererSampler) BakeProgram {
	p := BakeProgram{Module: f, Samples: map[int]int{}}
	for i, op := range f.Instructions {
		if op.Op == "sample" || op.Op == "sample_level" {
			t, s := f.Instructions[op.Args[0]].Name, f.Instructions[op.Args[1]].Name
			p.Samples[i] = slices.IndexFunc(slots, func(slot RendererSampler) bool {
				return slot.Texture.Name == t && slot.Sampler.Name == s
			})
		}
	}
	return p
}
