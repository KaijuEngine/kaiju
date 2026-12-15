package material_workspace

import (
	"bytes"
	"kaijuengine.com/materials"
	"testing"
)

func TestNodePreviewNestedFunctionUsesActualInputAndIgnoresBrokenBranches(t *testing.T) {
	d := materials.StockUnlit()
	d.Functions = []materials.Function{
		{ID: "outer", Inputs: []materials.Port{{ID: "source", Type: materials.Float}}, Output: materials.Float, Result: "call", Nodes: []materials.Node{
			{ID: "in", Op: "input", Ref: "source"},
			{ID: "call", Op: "call", Ref: "inner", Args: []string{"in"}},
		}},
		{ID: "inner", Inputs: []materials.Port{{ID: "source", Type: materials.Float}}, Output: materials.Float, Result: "curve", Nodes: []materials.Node{
			{ID: "in", Op: "input", Ref: "source"},
			materials.Apply("curve", "one_minus", "in"),
		}},
	}
	d.Nodes = append(d.Nodes, materials.Node{ID: "actual", Op: "call", Ref: "outer", Args: []string{"opacity"}}, materials.Apply("unrelated", "sin", "missing"))
	before, _ := materials.Encode(d)
	if _, err := materials.Compile(d); err == nil {
		t.Fatal("source should still be incomplete")
	}
	for scope, id := range map[string]string{"": "actual", "inner": "curve", "outer": "call"} {
		out, err := previewNode(d, scope, id)
		if err != nil {
			t.Fatal(err)
		}
		p, err := materials.Compile(out)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := p.Emit(materials.RendererGLSL{}); err != nil {
			t.Fatal(err)
		}
		if len(p.Reflection.Fields) != 1 || p.Reflection.Fields[0].Name != "opacity" {
			t.Fatalf("wrong argument for %q %v", scope, p.Reflection)
		}
	}
	after, _ := materials.Encode(d)
	if !bytes.Equal(before, after) {
		t.Fatal("preview changed authoring document")
	}
	if _, err := previewNode(d, "", "unrelated"); err == nil {
		t.Fatal("missing dependency should fail")
	}
}

func TestNodePreviewTypedOutputs(t *testing.T) {
	d := materials.StockUnlit()
	d.Nodes = append(d.Nodes,
		materials.Apply("incident", "light"), materials.Apply("n", "normal"), materials.Apply("view", "view"), materials.Apply("object", "position"),
		materials.Apply("surface", "surface", "baseColor", "opacity"), materials.Apply("cmp", "less", "opacity", "meshA"), materials.Constant("i", materials.Int, 3))
	for _, node := range d.Nodes {
		if node.Op == "param" && node.Ref == "linear" {
			continue
		}
		t.Run(node.ID, func(t *testing.T) {
			out, err := previewNode(d, "", node.ID)
			if err != nil {
				t.Fatal(err)
			}
			p, err := materials.Compile(out)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := p.Emit(materials.RendererGLSL{Blend: "transparent"}); err != nil {
				t.Fatal(err)
			}
		})
	}
}
