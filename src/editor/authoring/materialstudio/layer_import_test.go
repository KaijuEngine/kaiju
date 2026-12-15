// Copyright (c) 2015-present Brent Farris. MIT License.

package materialstudio

import (
	"bytes"
	"slices"
	"testing"

	"kaijuengine.com/materials"
)

func TestLayerImportCustomStack(t *testing.T) {
	src, err := NewPreset("toon-glass")
	if err != nil {
		t.Fatal(err)
	}
	if err := AddLayer(&src, "rim"); err != nil {
		t.Fatal(err)
	}
	first := Layers(src)[0]
	if err := MakeLocal(&src, first.ID); err != nil {
		t.Fatal(err)
	}
	curve, err := AddRamp(&src, false)
	if err != nil {
		t.Fatal(err)
	}
	local := Layers(src)[0].Function
	for i := range src.Functions {
		f := &src.Functions[i]
		if f.ID == local {
			f.Nodes = append(f.Nodes, materials.Node{ID: "custom", Op: "call", Ref: curve, Args: []string{"brightness"}})
			FindNode(&src, local, "result").Args[1] = "custom"
		}
	}
	first.Enabled, first.Mask, first.Blend = false, "edge", "multiply"
	if err := SetLayer(&src, first); err != nil {
		t.Fatal(err)
	}
	Arrange(&src)
	before, _ := materials.Encode(src)
	dst, err := NewPreset("toon-glass")
	if err != nil {
		t.Fatal(err)
	}
	Arrange(&dst)
	original := Layers(dst)
	dst.Nodes[0].Position[0] = 9700
	// Two imports with identical IDs and names must be independent copies.
	for i := range 2 {
		if err := AppendStack(&dst, src); err != nil {
			t.Fatal(err)
		}
		ls := mustLayers(t, dst, len(original)+4*(i+1))
		if !slices.Equal(ls[:len(original)], original) {
			t.Fatal("destination layers changed")
		}
		latest := ls[len(ls)-4:]
		if latest[0].Enabled || !latest[0].Local || latest[0].Blend != "multiply" || latest[0].Mask == "" {
			t.Fatalf("lost local masked layer %+v", latest[0])
		}
		if latest[2].Function != latest[3].Function || latest[2].Function == original[2].Function {
			t.Fatal("lost links or linked to existing function")
		}
		if dst.Nodes[0].Position[0] != 9700 || FindNode(&dst, "", latest[0].ID).Position[0] <= 9700 {
			t.Fatal("stack import overlapped hand placed nodes")
		}
		if Parameter(&dst, "Stack.opacity") != nil || Parameter(&dst, "Stack.tint") != nil {
			t.Fatal("imported source body")
		}
		if Parameter(&dst, "Stack.falloff") == nil || Parameter(&dst, "Stack.Curve.pivot") == nil {
			t.Fatal("lost mask or nested function dependencies")
		}
		latest[0].Enabled = true
		if err := SetLayer(&dst, latest[0]); err != nil {
			t.Fatal(err)
		}
	}
	if err := RemoveLayer(&dst, Layers(dst)[3].ID); err != nil {
		t.Fatal(err)
	}
	if Parameter(&dst, "Stack.layer.toon.shadow") != nil {
		t.Fatal("orphaned copied control")
	}
	if got, _ := materials.Encode(src); !bytes.Equal(before, got) {
		t.Fatal("import mutated source")
	}
}

func TestLayerRejectSceneStack(t *testing.T) {
	dst := materials.StockUnlit()
	src, err := NewPreset("heat")
	if err != nil {
		t.Fatal(err)
	}
	if err := AppendStack(&dst, src); err == nil {
		t.Fatal("accepted empty layer stack")
	}
	if err := AddLayer(&src, "rim"); err != nil {
		t.Fatal(err)
	}
	src.Nodes = append(src.Nodes, materials.Apply("mask", "luminance", "scene"))
	l := Layers(src)[0]
	l.Mask = "mask"
	if err := SetLayer(&src, l); err != nil {
		t.Fatal(err)
	}
	before, _ := materials.Encode(dst)
	if err := AppendStack(&dst, src); err == nil {
		t.Fatal("accepted scene-read mask")
	}
	if got, _ := materials.Encode(dst); !bytes.Equal(before, got) {
		t.Fatal("import mutated destination on failure")
	}
	l.Mask = ""
	if err := SetLayer(&src, l); err != nil {
		t.Fatal(err)
	}
	if err := AppendStack(&dst, src); err != nil {
		t.Fatal(err)
	}
	mustLayers(t, dst, 1)
}
