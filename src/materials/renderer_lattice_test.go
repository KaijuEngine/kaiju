// Copyright (c) 2015-present Brent Farris. MIT License.
package materials

import (
	"slices"
	"strings"
	"testing"
)

func TestSurfaceGIStudioReceiver(t *testing.T) {
	p := compileOK(t, StockPBR())
	for _, b := range []RendererGLSL{{PBR: true}, {PBR: true, ReceiverPlane: true}, {PBR: true, Skinned: true},
		{PBR: true, Blend: "masked"}, {PBR: true, Blend: "transparent"}, {PBR: true, Shadow: true},
		{PBR: true, Picking: true}, {PBR: true, DepthOnly: true}} {
		src, err := p.Emit(b)
		if err != nil {
			t.Fatal(err)
		}
		want := !b.Skinned && b.Blend == "" && !b.coverageOnly()
		if strings.Contains(src[0].Code, "giVertexLookup()") != want || strings.Contains(src[1].Code, "#define KAIJU_SURFACE_LATTICE") != want ||
			strings.Contains(src[0].Code, "FRAG_INOUT vec3 giVertexIncident;") != want || strings.Contains(src[1].Code, "FRAG_INOUT vec3 giVertexIncident;") != want {
			t.Fatalf("incorrect lattice support for %+v\n%s\n%s", b, src[0].Code, src[1].Code)
		}
	}
	d := StockPBR()
	d.Nodes = append(d.Nodes, Apply("origin", "position"), Apply("offset", "vec3", "roughness", "roughness", "roughness"), Apply("displaced", "add", "origin", "offset"))
	d.Outputs["position"] = "displaced"
	src, err := compileOK(t, d).Emit(RendererGLSL{PBR: true})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(src[0].Code, "giVertexLookup") || strings.Contains(src[1].Code, "KAIJU_SURFACE_LATTICE") {
		t.Fatal("displaced surface accepted the rigid lattice")
	}
}

func TestSurfaceGIStockExpressions(t *testing.T) {
	check := func(t *testing.T, d Document, want bool) {
		t.Helper()
		p := compileOK(t, d)
		if p.MatchesStockPBR() != want {
			t.Fatalf("unexpected stock classification for %s", d.Name)
		}
		src, err := p.Emit(RendererGLSL{PBR: true, Blend: "opaque"})
		if err != nil {
			t.Fatal(err)
		}
		frag := src[1].Code
		if strings.Contains(src[0].Code, "giVertexLookup()") != want ||
			strings.Contains(frag, "#define KAIJU_SURFACE_LATTICE") != want ||
			strings.Contains(frag, "#define KAIJU_NO_SURFACE_GI") == want ||
			!strings.Contains(frag, "#include \"pbr_shade.glsl\"") {
			t.Fatalf("unexpected lighting support\n%s", frag)
		}
	}
	d := StockPBR()
	d.Name = "Edited stone"
	for i := range d.Parameters {
		p := &d.Parameters[i]
		switch p.ID {
		case "baseMap", "ormMap", "emissiveMap":
			p.Asset = "stone-" + p.ID + ".png"
		case "tint", "metallic", "roughness", "emissive":
			p.Default[0] = .4
		}
	}
	d.Nodes[0].Position[1] = 42
	slices.Reverse(d.Nodes)
	check(t, d, true)

	for _, edit := range []string{"uv", "emission", "color", "metallic", "sampler"} {
		t.Run(edit, func(t *testing.T) {
			d := StockPBR()
			switch edit {
			case "uv":
				d.Nodes = append(d.Nodes, Apply("rotated", "rotate_uv", "uv", "roughness"))
				for i := range d.Nodes {
					if d.Nodes[i].ID == "base" {
						d.Nodes[i].Args[2] = "rotated"
					}
				}
			case "emission", "color":
				d.Nodes = append(d.Nodes, Apply("changed", "mul", d.Outputs[edit], "roughness"))
				d.Outputs[edit] = "changed"
			case "metallic":
				for i := range d.Nodes {
					if d.Nodes[i].ID == "metal" {
						d.Nodes[i].Op = "y"
					}
				}
			case "sampler":
				for i := range d.Parameters {
					if d.Parameters[i].Type == Sampler {
						d.Parameters[i].Asset = "Nearest"
					}
				}
			}
			check(t, d, false)
		})
	}
}
