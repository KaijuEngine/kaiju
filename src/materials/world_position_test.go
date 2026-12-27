package materials

import (
	"strings"
	"testing"
)

func TestWorldPosition(t *testing.T) {
	if _, err := Infer("world_position", Compute, nil); err == nil || AllowedInDomain(DomainCamera, "world_position") {
		t.Fatal("no world position is available without a mesh")
	}
	d := New("World projection", DomainSurface)
	d.Nodes = []Node{
		Apply("p", "position"), Apply("world", "world_position"),
		Apply("height", "y", "world"), Apply("wave", "sin", "height"),
		Constant("up", Vec3, 0, 1, 0), Apply("offset", "mul", "up", "wave"),
		Apply("displaced", "add", "p", "offset"),
		Apply("east", "x", "world"), Apply("north", "z", "world"),
		Apply("color", "color", "east", "height", "north"),
	}
	d.Outputs = map[string]string{"position": "displaced", "color": "color", "opacity": "height"}
	p := compileOK(t, d)
	if !p.Modules[1].RendererInputs().Frame {
		t.Fatal("missing fragment frame binding")
	}
	for _, target := range []Backend{GLSL{}, WGSL{}} {
		src, err := p.Emit(target)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(src[0].Code, "frame.model *") || !strings.Contains(src[1].Code, "frame.model *") || !strings.Contains(src[1].Code, "objPos") {
			t.Fatal("portable world transform missing", src)
		}
		for _, s := range src {
			validateModule(t, target.Name(), s.Stage, s.Code)
		}
	}
	for _, target := range []RendererGLSL{
		{Blend: "masked", PBR: true}, {Blend: "transparent"},
		{Blend: "masked", Picking: true}, {Blend: "masked", DepthOnly: true},
		{Blend: "masked", Shadow: true, Skinned: true}, {Motion: true, Skinned: true},
	} {
		src, err := p.Emit(target)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(src[0].Code, "world * vec4(Position, 1.0)") {
			t.Fatal("missing transformed vertex input")
		}
		if !target.Motion && (!strings.Contains(src[0].Code, "fragPos = point.xyz") || !strings.Contains(src[1].Code, "fragPos")) {
			t.Fatal("missing interpolated world position", target)
		}
		for _, s := range src {
			validateRendererModule(t, s)
		}
	}
	for _, shadow := range []bool{false, true} {
		out, err := p.WebMesh(MeshWGSL{Blend: "masked"}, shadow, nil)
		if err != nil || !strings.Contains(out.Vertex, "world * vec4f(meshPosition, 1.0)") || !strings.Contains(out.Fragment, "fin.worldPos") {
			t.Fatal("WebGPU mesh projection", out, err)
		}
	}
}
