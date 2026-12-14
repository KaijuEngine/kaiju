package materials

import (
	"errors"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"kaijuengine.com/matrix"
)

func glass(t testing.TB) Document {
	t.Helper()
	data, err := os.ReadFile("../../docs/examples/materials/toon_glass.json")
	if err != nil {
		t.Fatal(err)
	}
	d, err := Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func compileOK(t testing.TB, d Document) Program {
	t.Helper()
	p, err := Compile(d)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestToonGlass(t *testing.T) {
	d := glass(t)
	data, err := Encode(d)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := Decode(data)
	if err != nil || !reflect.DeepEqual(d, restored) {
		t.Fatalf("round trip: %v, %#v", err, restored)
	}
	p := compileOK(t, d)
	if len(p.Modules) != 2 || p.Modules[0].Stage != Vertex || p.Modules[1].Stage != Fragment || p.Reflection.UniformSize != 64 {
		t.Fatalf("unexpected program: %+v", p)
	}
	for i, name := range []string{"alpha", "highlight", "rim.power", "tint"} {
		if f := p.Reflection.Fields[i]; f.Name != name || f.Offset != 16*i {
			t.Fatalf("wrong field %+v", f)
		}
	}
	// Graph layout, labels and declaration order are not part of the program.
	slices.Reverse(restored.Parameters)
	slices.Reverse(restored.Nodes)
	slices.Reverse(restored.Functions)
	restored.Nodes[0].Label = "edited"
	restored.Nodes[0].Position[0] = 200
	if q := compileOK(t, restored); !reflect.DeepEqual(p, q) {
		t.Fatal("compiler depends on document order")
	}
	for _, target := range []Backend{GLSL{}, WGSL{}} {
		sources, err := p.Emit(target)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for line, origins := range sources[1].Lines {
			if slices.Contains(origins, "nodes/spec/glint/stroke/ink/band") {
				found = true
				if !strings.Contains(strings.Split(sources[1].Code, "\n")[line-1], "step(") {
					t.Fatal("bad line mapping")
				}
			}
		}
		if !found {
			t.Fatal("missing nested source map")
		}
		for _, src := range sources {
			validateModule(t, target.Name(), src.Stage, src.Code)
		}
		// Changing an ordinary parameter must preserve target code.
		restored.Parameters[0].Default[0] = 0.5
		after, err := compileOK(t, restored).Emit(target)
		if err != nil || !reflect.DeepEqual(sources, after) {
			t.Fatalf("parameter update changed shader: %v", err)
		}
	}
	d.Parameters[0].Default[0] = 1
	if p.Reflection.Fields[3].Default[0] == 1 {
		t.Fatal("reflection aliases document storage")
	}
}

func TestOptimization(t *testing.T) {
	d := New("fold", DomainUnlit)
	d.Nodes = []Node{
		Constant("a", Float, 0.3), Constant("b", Float, 0.2),
		Apply("sum", "add", "a", "b"), Apply("c", "color", "sum", "sum", "sum"),
		Apply("uv", "uv"), Apply("unavailable", "scene_color", "uv"),
		Apply("cond", "greater", "a", "b"), Apply("choice", "select", "cond", "c", "unavailable"),
		Apply("dead", "light"),
	}
	d.Outputs["color"] = "choice"
	p := compileOK(t, d)
	nodes := p.Modules[1].Instructions
	if len(nodes) != 1 || nodes[0].Type != Color || nodes[0].Op != "const" || !slices.Equal(nodes[0].Value, []matrix.Float{0.5, 0.5, 0.5}) || len(p.Reflection.Requirements) != 0 {
		t.Fatalf("failed to fold and prune: %+v", p)
	}
	d.Nodes = []Node{Apply("a", "time"), Apply("b", "time"), Apply("x", "sin", "a"), Apply("y", "sin", "b"), Apply("color", "color", "x", "y", "a")}
	d.Outputs["color"] = "color"
	nodes = compileOK(t, d).Modules[1].Instructions
	if len(nodes) != 3 || !slices.Equal(nodes[2].Args, []int{1, 1, 0}) || !slices.Equal(nodes[1].Origins, []string{"nodes/x", "nodes/y"}) {
		t.Fatalf("CSE lost sharing or origins: %+v", nodes)
	}
}

func TestStagePlanning(t *testing.T) {
	d := New("Moving paint", DomainSurface)
	d.Parameters = []Parameter{
		{ID: "unused", Type: Float},
		{ID: "tex", Type: ColorTexture, Asset: "blue"},
		{ID: "filter", Type: Sampler},
		{ID: "movement", Type: Vec3},
	}
	d.Nodes = []Node{
		Apply("pos", "position"), {ID: "move", Op: "param", Ref: "movement"}, Apply("translated", "add", "pos", "move"),
		{ID: "image", Op: "param", Ref: "tex"}, {ID: "s", Op: "param", Ref: "filter"},
		Apply("uv", "uv"), Apply("t", "time"), Apply("rotated", "rotate_uv", "uv", "t"),
		Apply("passed", "interpolate", "rotated"), Apply("passed2", "interpolate", "rotated"),
		Apply("paint", "sample", "image", "s", "passed"), Apply("mask", "x", "passed2"),
	}
	d.Outputs = map[string]string{"color": "paint", "opacity": "mask", "position": "translated"}
	p := compileOK(t, d)
	r := p.Reflection
	if len(r.Fields) != 1 || r.Fields[0].Name != "movement" || r.UniformSize != 16 || !slices.Equal(r.Requirements, []Capability{Derivatives}) {
		t.Fatalf("unexpected reflection: %+v", r)
	}
	if !slices.Equal(r.Resources, []Resource{{Name: "filter", Type: Sampler, Binding: 1}, {Name: "tex", Type: ColorTexture, Binding: 2, Asset: "blue"}}) {
		t.Fatal(r.Resources)
	}
	if len(r.Varyings) != 1 || r.Varyings[0].Location != 3 || r.Varyings[0].Type != UV {
		t.Fatal(r.Varyings)
	}
	v := p.Modules[0]
	if v.Instructions[v.Outputs[r.Varyings[0].Name]].Op != "rotate_uv" {
		t.Fatal("missing vertex rotation")
	}
	for _, target := range []Backend{GLSL{}, WGSL{}} {
		sources, err := p.Emit(target)
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range sources {
			validateModule(t, target.Name(), s.Stage, s.Code)
		}
	}
}

func TestUniformUVRotation(t *testing.T) {
	d := New("Scroll", DomainSurface)
	d.Nodes = []Node{Apply("uv", "uv"), Apply("angle", "time"), Apply("rot", "rotate_uv", "uv", "angle"), Apply("paint", "scene_color", "rot")}
	d.Outputs["color"] = "paint"
	p := compileOK(t, d)
	v, f := p.Modules[0], p.Modules[1]
	if v.RendererInputs() != (RendererInputs{Frame: true}) || f.RendererInputs() != (RendererInputs{SceneColor: true}) {
		t.Fatal("wrong renderer inputs after stage planning")
	}
	if id, ok := v.Outputs["uv"]; !ok || v.Instructions[id].Op != "rotate_uv" || len(p.Reflection.Varyings) != 0 ||
		len(f.Instructions) != 2 || f.Instructions[0].Op != "uv" {
		t.Fatal("missed uniform rotation", p)
	}
	for _, target := range []Backend{GLSL{}, WGSL{}} {
		sources, err := p.Emit(target)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(sources[0].Code, "uv0 = n") {
			t.Fatal("vertex UV was not exported")
		}
		for _, s := range sources {
			validateModule(t, target.Name(), s.Stage, s.Code)
		}
	}
	d.Nodes = append(d.Nodes, Apply("mask", "x", "uv"))
	d.Outputs["opacity"] = "mask"
	if _, ok := compileOK(t, d).Modules[0].Outputs["uv"]; ok {
		t.Fatal("overwrote another consumer of the raw UV")
	}
	d.Nodes = d.Nodes[:4]
	delete(d.Outputs, "opacity")
	d.Nodes[1] = Apply("angle", "x", "uv")
	if _, ok := compileOK(t, d).Modules[0].Outputs["uv"]; ok {
		t.Fatal("hoisted a nonuniform rotation")
	}
}

func TestFoldComponents(t *testing.T) {
	for _, tc := range []struct {
		op         string
		a, b, want matrix.Float
	}{
		{"sub", 1, 2, -1}, {"mul", 2, 4, 8}, {"div", 6, 2, 3}, {"min", 3, 4, 3}, {"max", 3, 4, 4},
		{"greater", 2, 1, 1}, {"less", 1, 2, 1}, {"equal", 1, 1, 1}, {"or", 0, 1, 1}, {"and", 1, 0, 0},
		{"not", 1, 0, 0}, {"saturate", 2, 0, 1}, {"one_minus", 0.25, 0, 0.75},
	} {
		op := operationTable[tc.op]
		sig := op.Signatures[0]
		args := []Instruction{{Op: "const", Type: sig.Inputs[0], Value: []matrix.Float{tc.a}}, {Op: "const", Value: []matrix.Float{tc.b}}}
		ins := Instruction{Op: tc.op, Type: sig.Output, Args: []int{0, 1}[:len(sig.Inputs)]}
		if got := fold(ins, args); len(got) != 1 || got[0] != tc.want {
			t.Fatalf("%s = %v, want %v", tc.op, got, tc.want)
		}
	}
}

type restricted struct{}

func (restricted) Name() string             { return "test platform" }
func (restricted) Supports(Capability) bool { return false }
func (restricted) Emit(p Program) ([]Source, error) {
	return []Source{{Stage: p.Modules[0].Stage, Code: string(p.Domain)}}, nil
}

func TestCustomBackend(t *testing.T) {
	d := New("scene", DomainPost)
	d.Nodes = []Node{Apply("uv", "uv"), Apply("screen", "scene_color", "uv")}
	d.Outputs["color"] = "screen"
	_, err := compileOK(t, d).Emit(restricted{})
	var diag *Diagnostic
	if !errors.As(err, &diag) || diag.Stage != Fragment || diag.Path != "nodes/screen" || !strings.Contains(diag.Message, "scene_color") {
		t.Fatalf("capability diagnostic: %v", err)
	}
	s, err := compileOK(t, glass(t)).Emit(restricted{})
	if err != nil || s[0].Code != "surface" {
		t.Fatalf("custom backend: %v, %v", s, err)
	}
}

func TestComputeContract(t *testing.T) {
	d := New("Particles", DomainCompute)
	d.Parameters = []Parameter{{ID: "width", Type: Float}, {ID: "tex", Type: Texture2D}, {ID: "s", Type: Sampler}}
	d.Nodes = []Node{
		{ID: "width", Op: "param", Ref: "width"}, {ID: "tex", Op: "param", Ref: "tex"}, {ID: "s", Op: "param", Ref: "s"},
		Apply("index", "index"), Apply("u", "div", "index", "width"), Constant("zero", Float, 0),
		Apply("uv", "make_uv", "u", "zero"), Apply("result", "sample_level", "tex", "s", "uv", "zero"),
	}
	d.Outputs["value"] = "result"
	p := compileOK(t, d)
	r := p.Reflection
	if len(p.Modules) != 1 || p.Modules[0].Stage != Compute || r.Resources[0].Binding != 2 || r.UniformBinding != 1 || !slices.Equal(r.Requirements, []Capability{Storage}) {
		t.Fatal(p)
	}
	for _, target := range []Backend{GLSL{}, WGSL{}} {
		sources, err := p.Emit(target)
		if err != nil {
			t.Fatal(err)
		}
		validateModule(t, target.Name(), Compute, sources[0].Code)
	}
}
