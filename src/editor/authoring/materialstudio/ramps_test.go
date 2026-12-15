// Copyright (c) 2015-present Brent Farris. MIT License.

package materialstudio

import (
	"bytes"
	"math"
	"os"
	"os/exec"
	"strings"
	"testing"

	"kaijuengine.com/materials"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/materialbuild"
	"kaijuengine.com/rendering/offscreen"
)

func TestRampControls(t *testing.T) {
	d := materials.New("Ramps", materials.DomainSurface)
	for i, color := range []bool{true, false, true, false} {
		id, err := AddRamp(&d, color)
		if err != nil {
			t.Fatal(err)
		}
		if id != []string{"Gradient", "Curve", "Gradient2", "Curve2"}[i] {
			t.Fatal(id)
		}
		for _, key := range []string{"start", "middle", "end", "pivot", "easing"} {
			p := Parameter(&d, id+"."+key)
			if p == nil || p.Group != id || p.Label == "" || len(p.Default) == 0 || (p.Type == materials.Float && p.Range == nil) {
				t.Errorf("bad exposed control %+v", p)
			}
		}
	}
	d.Nodes = []materials.Node{
		materials.Apply("uv", "uv"),
		materials.Apply("t", "gradient", "uv"),
		{ID: "value", Op: "call", Ref: "Curve", Args: []string{"t"}},
		{ID: "tint", Op: "call", Ref: "Gradient", Args: []string{"value"}},
	}
	d.Outputs["color"] = "tint"
	program, err := materials.Compile(d)
	if err != nil {
		t.Fatal(err)
	}
	if len(program.Reflection.Fields) != 10 {
		t.Fatal("expected only the two active ramps")
	}
	if _, err := program.Emit(materials.WGSL{}); err != nil {
		t.Fatal(err)
	}
	if _, err := exec.LookPath("glslc"); err == nil {
		if _, err := materialbuild.Build(t.Context(), d, materialbuild.Options{ID: "ramps", IncludeDir: "../../editor_embedded_content/editor_content/renderer/src", Picking: true}); err != nil {
			t.Fatal(err)
		}
	}
}

// Exercise both authored functions on the GPU. The standalone compute runner
// has one storage binding, so specialize the default controls to constants.
func TestRampVulkanReadback(t *testing.T) {
	d := materials.New("Ramp samples", materials.DomainCompute)
	for _, color := range []bool{true, false} {
		if _, err := AddRamp(&d, color); err != nil {
			t.Fatal(err)
		}
	}
	Parameter(&d, "Gradient.pivot").Default[0] = .25
	Parameter(&d, "Gradient.easing").Default[0] = 0
	Parameter(&d, "Curve.easing").Default[0] = 1
	for _, fn := range d.Functions {
		for i, n := range fn.Nodes {
			if n.Op != "param" {
				continue
			}
			p := Parameter(&d, n.Ref)
			fn.Nodes[i] = materials.Constant(n.ID, p.Type, p.Default...)
		}
	}
	d.Nodes = []materials.Node{
		materials.Apply("index", "index"),
		materials.Constant("step", materials.Float, .125),
		materials.Apply("scaled", "mul", "index", "step"),
		materials.Constant("offset", materials.Float, .25),
		materials.Apply("t", "sub", "scaled", "offset"),
		{ID: "curve", Op: "call", Ref: "Curve", Args: []string{"t"}},
		{ID: "color", Op: "call", Ref: "Gradient", Args: []string{"t"}},
		materials.Apply("r", "x", "color"), materials.Apply("g", "y", "color"), materials.Apply("b", "z", "color"),
		materials.Apply("out", "vec4", "r", "g", "b", "curve"),
	}
	d.Outputs["value"] = "out"
	checkStudioSamples(t, d, map[int]matrix.Vec4{
		0:  {.025, .01, .12, 0}, // before start
		2:  {.025, .01, .12, 0},
		3:  {.4775, .08, .1, .10625},
		4:  {.93, .15, .08, .34},             // first quarter
		6:  {.953333, .383333, .143333, .68}, // midpoint
		8:  {.976666, .616666, .206666, .84},
		10: {1, .85, .27, 1},
		12: {1, .85, .27, 1}, // after end
	})
}

func checkStudioSamples(t *testing.T, d materials.Document, samples map[int]matrix.Vec4) {
	t.Helper()
	if os.Getenv("KAIJU_TEST_VULKAN") == "" {
		t.Skip("set KAIJU_TEST_VULKAN=1 to run compute shaders")
	}
	if _, err := exec.LookPath("glslc"); err != nil {
		t.Skip("requires glslc")
	}
	p, err := materials.Compile(d)
	if err != nil {
		t.Fatal(err)
	}
	src, err := p.Emit(materials.GLSL{})
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("glslc", "-fshader-stage=compute", "-", "-o", "-")
	cmd.Stdin = strings.NewReader(src[0].Code)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	spv, err := cmd.Output()
	if err != nil {
		t.Fatalf("%v: %s", err, stderr.String())
	}
	count := 0
	for i := range samples {
		count = max(count, i+1)
	}
	words := make([]uint32, count*4)
	if err := offscreen.Run(spv, words, 1, 1); err != nil {
		t.Fatal(err)
	}
	for index, want := range samples {
		for j, v := range want {
			got := matrix.Float(math.Float32frombits(words[index*4+j]))
			if !(matrix.Abs(got-v) < .00001) {
				t.Fatalf("sample %d channel %d = %g expected %g", index, j, got, v)
			}
		}
	}
}
