// Copyright (c) 2015-present Brent Farris. MIT License.
package materials

import (
	"strings"
	"testing"
)

func TestRVTStages(t *testing.T) {
	d := New("VT", DomainSurface)
	d.Parameters = []Parameter{{ID: "vt0Table", Type: Texture2D, Asset: "table"}, {ID: "vt1Atlas", Type: Texture2D, Asset: "pages"}, {ID: "nearest", Type: Sampler, Asset: "nearest"}, {ID: "linear", Type: Sampler, Asset: "linear"}}
	for _, p := range d.Parameters {
		d.Nodes = append(d.Nodes, Node{ID: p.ID, Op: "param", Ref: p.ID})
	}
	d.Nodes = append(d.Nodes, Apply("pos", "world_position"))
	for _, key := range []string{"rvt_sample", "rvt_attributes", "rvt_extra"} {
		d.Nodes = append(d.Nodes, Apply(key, key, "vt0Table", "nearest", "vt1Atlas", "linear", "pos"))
	}
	d.Nodes = append(d.Nodes, Apply("base", "rgb", "rvt_sample"), Apply("n", "rvt_normal", "rvt_attributes"), Apply("weight", "y", "n"), Apply("color", "mul", "base", "weight"), Apply("opacity", "x", "rvt_extra"))
	d.Outputs = map[string]string{"color": "color", "opacity": "opacity"}
	p := compileOK(t, d)
	for _, backend := range []Backend{GLSL{}, WGSL{}, RendererGLSL{PBR: true, VirtualFeedback: true}, RendererGLSL{Blend: "masked", Picking: true}, RendererGLSL{Blend: "masked", DepthOnly: true}} {
		sources, err := p.Emit(backend)
		if err != nil {
			t.Fatal(err)
		}
		renderer, ok := backend.(RendererGLSL)
		if strings.Contains(sources[1].Code, "kaijuRequestRVT(textures[") != renderer.VirtualFeedback {
			t.Fatal("unexpected feedback variant", backend.Name())
		}
		for _, s := range sources {
			if ok {
				validateRendererModule(t, s)
			} else {
				validateModule(t, backend.Name(), s.Stage, s.Code)
			}
		}
	}
	d.Outputs["rvt_color"] = "color"
	p = compileOK(t, d)
	l, err := p.RendererLayout()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.RVTWriter(l); err == nil {
		t.Fatal("accepted recursive writer sample")
	}
}
