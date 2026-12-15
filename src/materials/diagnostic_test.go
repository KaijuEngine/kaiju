package materials

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestDiagnosticExactInvocation(t *testing.T) {
	d := New("Test", DomainUnlit)
	d.Functions = []Function{
		{ID: "paint", Inputs: []Port{{ID: "a", Type: Float}}, Output: Float, Result: "curve", Nodes: []Node{
			{ID: "in", Op: "input", Ref: "a"}, Apply("curve", "one_minus", "in"),
		}},
	}
	d.Nodes = []Node{
		Apply("uv", "uv"), Apply("left", "x", "uv"), Apply("right", "y", "uv"),
		{ID: "first", Op: "call", Ref: "paint", Args: []string{"left"}},
		{ID: "second", Op: "call", Ref: "paint", Args: []string{"right"}},
		Apply("painted", "color", "first", "second", "first"),
	}
	d.Outputs["color"] = "painted"
	p, err := Compile(d)
	if err != nil {
		t.Fatal(err)
	}
	before, err := p.Emit(RendererGLSL{})
	if err != nil {
		t.Fatal(err)
	}
	const path = "nodes/second/paint/curve"
	frag := p.Modules[1]
	_, deps, err := frag.Trace(path)
	if err != nil || !slices.Contains(deps, "nodes/right") || slices.Contains(deps, "nodes/left") {
		t.Fatalf("wrong invocation: %v, %v", deps, err)
	}
	if _, err := p.Emit(RendererGLSL{DiagnosticOutput: &DiagnosticOutput{Origin: "nodes/paint/curve"}}); err == nil {
		t.Fatal("inexact path accepted")
	}
	diagnostic, err := p.Emit(RendererGLSL{DiagnosticOutput: &DiagnosticOutput{Origin: path}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(diagnostic[1].Code, "probeValue") || !strings.Contains(diagnostic[0].Code, "probeUV = meshUV") || strings.Contains(before[1].Code, "probeValue") {
		t.Fatal("diagnostic output leaked into normal shader")
	}
	after, err := p.Emit(RendererGLSL{})
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatal("diagnostic mutated the source program")
	}
}

func FuzzDiagnosticInvocation(f *testing.F) {
	p, err := Compile(StockPBR())
	if err != nil {
		f.Fatal(err)
	}
	frag := p.Modules[1]
	want := map[string]int{}
	for i, v := range frag.Instructions {
		for _, path := range v.Origins {
			f.Add(path)
			want[path] = i
		}
	}
	f.Add("nodes/../../")
	f.Add("nodes/")
	f.Add("")
	f.Fuzz(func(t *testing.T, path string) {
		id, paths, err := frag.Trace(path)
		n, found := want[path]
		if (err == nil) != found || found && (id != n || !slices.Contains(paths, path)) {
			t.Fatalf("wrong trace for %q: %v %v %v", path, id, paths, err)
		}
	})
}
