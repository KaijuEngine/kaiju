// Copyright (c) 2015-present Brent Farris. MIT License.
package materials

import (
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
