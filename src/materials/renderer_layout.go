// Copyright (c) 2015-present Brent Farris. MIT License.

package materials

import (
	"cmp"
	"fmt"
	"slices"

	"kaijuengine.com/matrix"
)

// RendererLayout is the mesh ABI, distinct from the portable uniform block.
// Attributes follow the instance model at locations 8–11. Samplers index the
// combined texture/sampler array at set 0, binding 1, shared by both stages.
type RendererLayout struct {
	Attributes []RendererAttribute
	Samplers   []RendererSampler
}

type RendererAttribute struct {
	Name, Type     string
	Location       uint32
	Default        []matrix.Float
	Color, Boolean bool
}

type RendererSampler struct {
	Texture, Sampler Resource
	// Keep vertex displacement stable while fragment feedback streams nearby
	// textures. RVT's own table and atlas also remain ordinary bindings.
	Resident bool
}

func rendererAttributeShape(t Type) (typ string, width, columns int) {
	switch t {
	case Mat3:
		return "vec3", 3, 3
	case Mat4:
		return "vec4", 4, 4
	}
	var glsl emitter
	return glsl.storageType(t), numericWidth(t), 1
}

// RendererLayout returns the complete host record, even for variants where
// optimization eliminates some inputs. IDs cannot contain square brackets,
// so matrix column IDs remain distinct from ordinary parameter IDs.
func (p Program) RendererLayout() (RendererLayout, error) {
	switch p.Domain {
	case DomainSurface, DomainUnlit, DomainLighting:
	default:
		return RendererLayout{}, problem("material", "mesh renderer does not support domain %q", p.Domain)
	}
	var layout RendererLayout
	for _, f := range p.Reflection.Fields {
		typ, width, columns := rendererAttributeShape(f.Type)
		if width == 0 || typ == "" || len(f.Default) != 0 && len(f.Default) != columns*width {
			return RendererLayout{}, problem("parameters/"+f.Name, "invalid instance input %s or default", f.Type)
		}
		for i := range columns {
			a := RendererAttribute{
				Name: f.Name, Type: typ, Location: 12 + uint32(len(layout.Attributes)),
				Default: make([]matrix.Float, width), Color: f.Type == Color, Boolean: f.Type == Bool,
			}
			if columns > 1 {
				a.Name = fmt.Sprintf("%s[%d]", f.Name, i)
			}
			if len(f.Default) > 0 {
				copy(a.Default, f.Default[i*width:])
			}
			layout.Attributes = append(layout.Attributes, a)
		}
	}
	resources := make(map[string]Resource, len(p.Reflection.Resources))
	for _, r := range p.Reflection.Resources {
		resources[r.Name] = r
	}
	seen := make(map[[2]string]int)
	rvt := false
	for _, m := range p.Modules {
		// Depth specialization traverses these references before emission.
		for output, id := range m.Outputs {
			if id < 0 || id >= len(m.Instructions) {
				return RendererLayout{}, problem("outputs/"+output, "invalid output reference %d", id)
			}
			if output == "surface" && (m.Instructions[id].Op != "surface" || len(m.Instructions[id].Args) != 2) {
				return RendererLayout{}, problem("outputs/surface", "expected color and opacity")
			}
		}
		for i, ins := range m.Instructions {
			for _, id := range ins.Args {
				if id < 0 || id >= i {
					return RendererLayout{}, fmt.Errorf("%v: invalid reference %d", ins.Origins, id)
				}
			}
			pairs := 1
			if isRVTSample(ins.Op) {
				pairs = 2
				rvt = true
			} else if ins.Op != "sample" && ins.Op != "sample_level" {
				continue
			}
			if len(ins.Args) < 2*pairs {
				return RendererLayout{}, fmt.Errorf("%v: invalid sampler references", ins.Origins)
			}
			for index := range pairs {
				pair := [2]string{m.Instructions[ins.Args[2*index]].Name, m.Instructions[ins.Args[2*index+1]].Name}
				if pairs == 2 && (pair[0] != [2]string{"vt0Table", "vt1Atlas"}[index] || resources[pair[1]].Asset != [2]string{"nearest", "linear"}[index]) {
					return RendererLayout{}, fmt.Errorf("RVT Sample needs vt0Table with nearest and vt1Atlas with linear filtering")
				}
				resident := m.Stage == Vertex || pairs == 2
				if index, ok := seen[pair]; ok {
					if resident {
						layout.Samplers[index].Resident = true
					}
					continue
				}
				tex, sampler := resources[pair[0]], resources[pair[1]]
				if (tex.Type != Texture2D && tex.Type != ColorTexture) || sampler.Type != Sampler {
					return RendererLayout{}, fmt.Errorf("%v: invalid texture/sampler pair %q", ins.Origins, pair)
				}
				seen[pair] = len(layout.Samplers)
				layout.Samplers = append(layout.Samplers, RendererSampler{Texture: tex, Sampler: sampler, Resident: resident})
			}
		}
	}
	// Reordering expressions never changes which asset a slot samples.
	slices.SortFunc(layout.Samplers, func(a, b RendererSampler) int {
		if rvt {
			rank := func(name string) int {
				switch name {
				case "vt0Table":
					return 0
				case "vt1Atlas":
					return 1
				}
				return 2
			}
			if d := rank(a.Texture.Name) - rank(b.Texture.Name); d != 0 {
				return d
			}
		}
		return cmp.Or(cmp.Compare(a.Texture.Name, b.Texture.Name), cmp.Compare(a.Sampler.Name, b.Sampler.Name))
	})
	if rvt && (len(layout.Samplers) < 2 || layout.Samplers[1].Texture.Name != "vt1Atlas" || len(layout.Samplers) > 2 && layout.Samplers[2].Texture.Name == "vt1Atlas") {
		return RendererLayout{}, fmt.Errorf("RVT Sample requires an exclusive table and atlas sampler pair")
	}
	return layout, nil
}
