package materials

import (
	"strings"
	"testing"
)

func TestObjectNormalExtrusionAndPolarAngle(t *testing.T) {
	d := meshFixture()
	d.Nodes = append(d.Nodes,
		Apply("polar", "polar_uv", "uv"), Apply("radius", "y", "polar"),
		Apply("normal", "object_normal"), Apply("height", "x", "v"),
		Apply("distance", "mul", "radius", "height"), Apply("offset", "mul", "normal", "distance"), Apply("extruded", "add", "pos", "offset"),
		Apply("x", "x", "normal"), Apply("y", "y", "normal"), Apply("angle", "atan2", "y", "x"),
	)
	d.Outputs["position"], d.Outputs["opacity"] = "extruded", "angle"
	p := compileOK(t, d)
	for _, target := range []Backend{GLSL{}, WGSL{}} {
		src, err := p.Emit(target)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(src[0].Code, "normalize(meshNormal)") || !strings.Contains(src[0].Code, "objNormal = meshNormal;") {
			t.Fatalf("missing object normal in %s", src[0].Code)
		}
		if !strings.Contains(src[0].Code, "/ 6.283185307179586 + 0.5, length(") {
			t.Fatalf("expected polar angle followed by UV radius in %s", src[0].Code)
		}
		angle := "atan("
		if target.Name() == "wgsl" {
			angle = "atan2("
		}
		if !strings.Contains(src[1].Code, angle) || !strings.Contains(src[1].Code, "sign(") {
			t.Fatalf("missing axis-safe atan2 in %s", src[1].Code)
		}
		for _, s := range src {
			validateModule(t, target.Name(), s.Stage, s.Code)
		}
	}
	for _, target := range []RendererGLSL{
		{}, {Skinned: true}, {Motion: true, Skinned: true}, {DepthOnly: true},
		{Blend: "masked", Shadow: true}, {Blend: "masked", Picking: true},
		{DiagnosticOutput: &DiagnosticOutput{Origin: "nodes/normal"}},
	} {
		src, err := p.Emit(target)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(src[0].Code, "normalize(Normal)") || !strings.Contains(src[0].Code, "textureLod(") {
			t.Fatalf("extrusion missing in %s", src[0].Code)
		}
		active := !target.coverageOnly() || target.Blend == "masked"
		if strings.Contains(src[0].Code, "objNormal = Normal;") != active || strings.Contains(src[1].Code, "normalize(objNormal)") != active {
			t.Fatalf("incorrect object normal transport for %+v", target)
		}
		for _, s := range src {
			validateRendererModule(t, s)
		}
	}
}
