package materials

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"kaijuengine.com/matrix"
)

func TestSharedLibrary(t *testing.T) {
	d := glass(t)
	want := compileOK(t, d)
	library := map[string]Function{"ink": d.Functions[0], "glint": d.Functions[1], "unused": {ID: "unused"}}
	d.Functions = nil
	linked, err := Link(d, library)
	if err != nil {
		t.Fatal(err)
	}
	if len(linked.Functions) != 2 || !reflect.DeepEqual(compileOK(t, linked), want) {
		t.Fatal("transitive linking changed the program")
	}
	linked.Functions[1].Nodes[1].Value[0] = 0
	if library["ink"].Nodes[1].Value[0] == 0 {
		t.Fatal("library modified by local edit")
	}
	delete(library, "ink")
	if _, err := Link(d, library); err == nil || !strings.Contains(err.Error(), "functions/glint/stroke") {
		t.Fatalf("missing dependency: %v", err)
	}
}

func TestRejectInvalidGraph(t *testing.T) {
	for _, tc := range []struct {
		name, path string
		edit       func(*Document)
	}{
		{"version", "material", func(d *Document) { d.Version++ }},
		{"domain", "material", func(d *Document) { d.Domain = "x" }},
		{"missing edge", "nodes/rim", func(d *Document) { d.Nodes[3].Args[0] = "gone" }},
		{"duplicate ID", "nodes/n", func(d *Document) { d.Nodes = append(d.Nodes, d.Nodes[0]) }},
		{"invalid ID", "nodes/bad/id", func(d *Document) { d.Nodes[0].ID = "bad/id" }},
		{"disconnected cycle", "nodes/a", func(d *Document) { d.Nodes = append(d.Nodes, Apply("a", "sin", "b"), Apply("b", "sin", "a")) }},
		{"function cycle", "functions/glint/stroke", func(d *Document) { d.Functions[0].Nodes[2] = Node{ID: "band", Op: "call", Ref: "glint"} }},
		{"unknown function", "nodes/spec", func(d *Document) { d.Functions = nil }},
		{"duplicate function", "functions/ink", func(d *Document) { d.Functions = append(d.Functions, d.Functions[0]) }},
		{"port", "functions/ink/mask", func(d *Document) { d.Functions[0].Inputs = nil }},
		{"duplicate port", "functions/ink/mask", func(d *Document) { f := &d.Functions[0]; f.Inputs = append(f.Inputs, f.Inputs[0]) }},
		{"function output", "functions/glint", func(d *Document) { d.Functions[1].Output = Color }},
		{"call arity", "nodes/spec", func(d *Document) { d.Nodes[4].Args = nil }},
		{"call type", "nodes/spec", func(d *Document) { d.Nodes[4].Args[0] = "n" }},
		{"unknown op", "nodes/rim", func(d *Document) { d.Nodes[3].Op = "shader_code" }},
		{"wrong space", "nodes/rim", func(d *Document) { d.Nodes[0] = Constant("n", TangentNormal, 0, 1, 0) }},
		{"bad literal", "nodes/n", func(d *Document) { d.Nodes[0] = Constant("n", WorldNormal, 1) }},
		{"NaN", "nodes/n", func(d *Document) { d.Nodes[0] = Constant("n", WorldNormal, 0, 0, matrix.NaN()) }},
		{"bool", "nodes/b", func(d *Document) { d.Nodes = append(d.Nodes, Constant("b", Bool, 2)) }},
		{"fractional int", "nodes/i", func(d *Document) { d.Nodes = append(d.Nodes, Constant("i", Int, 0.5)) }},
		{"resource default", "parameters/tint", func(d *Document) { d.Parameters[0].Type = Texture2D }},
		{"bad default", "parameters/tint", func(d *Document) { d.Parameters[0].Default = []matrix.Float{0} }},
		{"ill typed range", "parameters/tint", func(d *Document) { d.Parameters[0].Range = &[2]matrix.Float{0, 1} }},
		{"bad range", "parameters/alpha", func(d *Document) { d.Parameters[1].Range = &[2]matrix.Float{0, matrix.Inf(1)} }},
		{"bad uniform", "parameters/tint", func(d *Document) { d.Parameters[0].Type = Light }},
		{"duplicate parameter", "parameters/tint", func(d *Document) { d.Parameters = append(d.Parameters, d.Parameters[0]) }},
		{"unknown parameter", "nodes/power", func(d *Document) { d.Parameters = nil }},
		{"extra arguments", "nodes/power", func(d *Document) { d.Nodes[2].Args = []string{"n"} }},
		{"extra reference", "nodes/n", func(d *Document) { d.Nodes[0].Ref = "x" }},
		{"extra type", "nodes/n", func(d *Document) { d.Nodes[0].Type = Float }},
		{"surface and color", "outputs/color", func(d *Document) { d.Outputs["color"] = "body" }},
		{"missing output", "outputs", func(d *Document) { d.Outputs = nil }},
		{"compute output", "outputs", func(d *Document) { d.Domain = DomainCompute }},
		{"wrong output", "outputs/surface", func(d *Document) { d.Outputs["surface"] = "power" }},
		{"unsupported varying", "nodes/b", func(d *Document) { d.Nodes = append(d.Nodes, Apply("b", "interpolate", "glass")) }},
		{"wrong stage", "nodes/height", func(d *Document) {
			d.Nodes = append(d.Nodes, Apply("uv", "uv"), Apply("height", "scene_depth", "uv"), Apply("offset", "vec3", "height", "height", "height"), Apply("base", "position"), Apply("vertex", "add", "base", "offset"))
			d.Outputs["position"] = "vertex"
		}},
		{"nested interpolation", "nodes/first", func(d *Document) {
			d.Nodes = append(d.Nodes, Apply("first", "interpolate", "power"), Apply("second", "interpolate", "first"))
			d.Nodes[3].Args[2] = "second"
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := glass(t)
			tc.edit(&d)
			_, err := Compile(d)
			var diag *Diagnostic
			if !errors.As(err, &diag) || diag.Path != tc.path {
				t.Fatalf("wanted diagnostic at %s, got %v", tc.path, err)
			}
		})
	}
}

func TestDraftAndDomains(t *testing.T) {
	for _, domain := range []Domain{DomainSurface, DomainLighting, DomainUnlit, DomainUI, DomainDecal, DomainParticle, DomainPost} {
		d := New("draft", domain)
		data, err := Encode(d)
		if err != nil {
			t.Fatal(err)
		}
		d, err = Decode(data)
		if err != nil {
			t.Fatal(err)
		}
		d.Nodes = []Node{Constant("tint", Color, 1, 1, 1), Apply("v", "interpolate", "tint")}
		d.Outputs["color"] = "v"
		p := compileOK(t, d)
		if p.Domain != domain || len(p.Reflection.Varyings) != 0 || len(p.Modules[0].Instructions) != 0 {
			t.Fatal("redundant varying or lost domain")
		}
	}
	if _, err := Encode(Document{}); err == nil {
		t.Fatal("missing version")
	}
	for _, data := range []string{`{"version":4}`, `{"version":1}{}`, `{"version":1,"typo":1}`, `{`} {
		if _, err := Decode([]byte(data)); err == nil {
			t.Fatal("invalid document accepted")
		}
	}
}

func FuzzDocument(f *testing.F) {
	seed, err := Encode(glass(f))
	if err != nil {
		f.Fatal(err)
	}
	f.Add(seed)
	f.Add([]byte(`{"version":1,"domain":"ui","nodes":[{"id":"c","op":"const","type":"color","value":[1,0,1]}],"outputs":{"color":"c"}}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		d, err := Decode(data)
		if err != nil {
			return
		}
		p, err := Compile(d)
		if err != nil {
			return
		}
		for _, backend := range []Backend{GLSL{}, WGSL{}} {
			sources, err := p.Emit(backend)
			if err != nil {
				t.Fatal(err)
			}
			if len(sources) != len(p.Modules) {
				t.Fatal("missing stage")
			}
		}
		slices.Reverse(d.Nodes)
		if q := compileOK(t, d); !reflect.DeepEqual(p, q) {
			t.Fatal("nondeterministic program")
		}
	})
}
