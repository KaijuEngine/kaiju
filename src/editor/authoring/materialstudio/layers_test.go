// Copyright (c) 2015-present Brent Farris. MIT License.

package materialstudio

import (
	"bytes"
	"slices"
	"testing"

	"kaijuengine.com/materials"
	"kaijuengine.com/matrix"
)

func mustLayers(t *testing.T, d materials.Document, n int) []Layer {
	t.Helper()
	l := Layers(d)
	if len(l) != n {
		t.Fatalf("got %d layers, expected %d", len(l), n)
	}
	if _, err := materials.Compile(d); err != nil {
		t.Fatal(err)
	}
	data, err := materials.Encode(d)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := materials.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(Layers(saved), l) {
		t.Fatal("lost layer data during serialization")
	}
	return l
}

func TestLayerStackAndGraphStayInSync(t *testing.T) {
	d, err := NewPreset("toon-glass")
	if err != nil {
		t.Fatal(err)
	}
	l := mustLayers(t, d, 3)
	if l[0].Function != "effect.toon" || l[1].Function != "effect.highlight" || l[2].Function != "effect.rim" {
		t.Fatal(l)
	}
	stroke := l[1]
	find := func(id string) *materials.Node { return FindNode(&d, "", id) }
	find(stroke.ID + ".amount").Value[0] = .37
	if Layers(d)[1].Amount != .37 {
		t.Fatal("layer did not reflect graph edit")
	}
	stroke.Name, stroke.Amount, stroke.Mask, stroke.Blend = "Sun", .25, "edge", "multiply"
	if err := SetLayer(&d, stroke); err != nil {
		t.Fatal(err)
	}
	if got := mustLayers(t, d, 3)[1]; got != stroke {
		t.Fatalf("got %+v expected %+v", got, stroke)
	}
	if Parameter(&d, stroke.ID+".width").Group != "Sun" {
		t.Fatal("appearance group did not follow label")
	}
	if find(stroke.ID+".blend").Op != "mul" || find(stroke.ID + ".weight").Args[1] != stroke.ID+".mask" {
		t.Fatal("blend or mask was not connected")
	}
	if err := MoveLayer(&d, stroke.ID, 0); err != nil {
		t.Fatal(err)
	}
	if got := mustLayers(t, d, 3)[0]; got != stroke {
		t.Fatalf("expected bottom layer %+v, got %+v", stroke, got)
	}
	if find(stroke.ID + ".effect").Args[0] != "tint" || find(stroke.ID + ".blend").Args[0] != "tint" || find(l[0].ID + ".effect").Args[0] != stroke.ID {
		t.Fatal("moved layer broke dataflow")
	}
	stroke.Blend, stroke.Mask = "add", "opacity"
	if err := SetLayer(&d, stroke); err != nil {
		t.Fatal(err)
	}
	if find(stroke.ID+".blend").Op != "add" || find(stroke.ID + ".mask").Args[0] != "opacity" {
		t.Fatal("blend mode or mask change lost")
	}
	stroke.Blend, stroke.Mask = "mix", ""
	if err := SetLayer(&d, stroke); err != nil {
		t.Fatal(err)
	}
	if find(stroke.ID+".blend") != nil || find(stroke.ID+".mask") != nil || find(stroke.ID+".weight") != nil {
		t.Fatal("stale helpers left behind")
	}
	if err := RemoveLayer(&d, stroke.ID); err != nil {
		t.Fatal(err)
	}
	if find(stroke.ID) != nil || Parameter(&d, stroke.ID+".width") != nil {
		t.Fatal("stale layer data")
	}
	for _, l := range mustLayers(t, d, 2) {
		if err := RemoveLayer(&d, l.ID); err != nil {
			t.Fatal(err)
		}
	}
	if d.Outputs["color"] != "tint" || d.Outputs["opacity"] != "coverage" {
		t.Fatal("lost original output")
	}
}

func TestLayerSoloAndMutePruneShader(t *testing.T) {
	d := materials.StockUnlit()
	for _, effect := range []string{"magic", "rim", "toon"} {
		if err := AddLayer(&d, effect); err != nil {
			t.Fatal(err)
		}
	}
	assertOps := func(noise, rim, light bool) {
		t.Helper()
		p, err := materials.Compile(d)
		if err != nil {
			t.Fatal(err)
		}
		for op, want := range map[string]bool{"noise": noise, "fresnel": rim, "light": light} {
			if got := slices.ContainsFunc(p.Modules[1].Instructions, func(ins materials.Instruction) bool { return ins.Op == op }); got != want {
				t.Fatalf("op %s present %v, want %v", op, got, want)
			}
		}
	}
	change := func(i int, enabled, solo bool) {
		t.Helper()
		l := mustLayers(t, d, 3)[i]
		l.Enabled, l.Solo = enabled, solo
		if err := SetLayer(&d, l); err != nil {
			t.Fatal(err)
		}
	}
	assertOps(true, true, true)
	change(0, false, false)
	assertOps(false, true, true)
	change(2, true, true)
	assertOps(false, false, true)
	change(1, true, true)
	assertOps(false, true, true)
	change(2, false, true) // muting a soloed effect
	assertOps(false, true, false)
	change(1, true, false)
	assertOps(false, true, false)
	change(0, false, true) // soloing a muted effect
	assertOps(true, false, false)
}

func TestLayerSharedAndLocal(t *testing.T) {
	d := materials.StockUnlit()
	for range 2 {
		if err := AddLayer(&d, "rim"); err != nil {
			t.Fatal(err)
		}
	}
	ls := mustLayers(t, d, 2)
	if ls[0].Function != ls[1].Function || len(d.Functions) != 1 || ls[0].Name == ls[1].Name {
		t.Fatal("layers must share code but have distinct names")
	}
	Parameter(&d, ls[0].ID+".power").Default[0] = 10
	if Parameter(&d, ls[1].ID+".power").Default[0] == 10 {
		t.Fatal("shared controls")
	}
	if err := MakeLocal(&d, ls[1].ID); err != nil {
		t.Fatal(err)
	}
	ls = mustLayers(t, d, 2)
	if ls[0].Local || !ls[1].Local || ls[0].Function == ls[1].Function {
		t.Fatal("failed to fork local function")
	}
	local := FindNode(&d, ls[1].Function, "result")
	local.Args[1] = "base"
	if FindNode(&d, ls[0].Function, "result").Args[1] == "base" {
		t.Fatal("local edits mutated shared node")
	}
	if err := RemoveLayer(&d, ls[1].ID); err != nil {
		t.Fatal(err)
	}
	if err := AddLayer(&d, "rim"); err != nil {
		t.Fatal(err)
	}
	if err := MakeLocal(&d, Layers(d)[1].ID); err != nil {
		t.Fatal(err)
	}
	if FindNode(&d, ls[1].Function, "result").Args[1] != "base" {
		t.Fatal("destroyed edited local function")
	}
}

func TestLayerEditsAreTransactional(t *testing.T) {
	d, err := NewPreset("toon-glass")
	if err != nil {
		t.Fatal(err)
	}
	l := Layers(d)[0]
	reject := func(edit func() error) {
		t.Helper()
		before, _ := materials.Encode(d)
		if err := edit(); err == nil {
			t.Fatal("expected error")
		}
		after, _ := materials.Encode(d)
		if !bytes.Equal(before, after) {
			t.Fatal("failed edit mutated document")
		}
	}
	reject(func() error { return AddLayer(&d, "unknown") })
	reject(func() error { return MoveLayer(&d, "unknown", 0) })
	reject(func() error { return MoveLayer(&d, l.ID, -1) })
	reject(func() error { return RemoveLayer(&d, "unknown") })
	reject(func() error { return MakeLocal(&d, "unknown") })
	reject(func() error { x := l; x.Mask = "tint"; return SetLayer(&d, x) })
	reject(func() error { x := l; x.Mask = "missing"; return SetLayer(&d, x) })
	reject(func() error { x := l; x.Amount = 2; return SetLayer(&d, x) })
	reject(func() error { x := l; x.Blend = "bogus"; return SetLayer(&d, x) })
	// A consumer outside the stack creates a dependency that would become a cycle.
	d.Nodes = append(d.Nodes, materials.Apply("manual", "luminance", l.ID))
	top := Layers(d)[2]
	top.Mask = "manual"
	if err := SetLayer(&d, top); err != nil {
		t.Fatal(err)
	}
	reject(func() error { return MoveLayer(&d, top.ID, 0) })
	reject(func() error { return RemoveLayer(&d, l.ID) })
	// Detach the blend input in the graph and ensure the layer editor never
	// silently overwrites the artist's work, even when adding another layer.
	FindNode(&d, "", top.ID).Args[1] = "tint"
	if len(Layers(d)) != 0 {
		t.Fatal("detached chain should be treated as a custom base")
	}
	if err := AddLayer(&d, "scan"); err != nil {
		t.Fatal(err)
	}
	if FindNode(&d, "", top.ID).Args[1] != "tint" {
		t.Fatal("overwrote custom connection")
	}
}

func TestLayerSurfaceOutput(t *testing.T) {
	d := materials.New("Layered", materials.DomainSurface)
	d.Outputs["surface"] = "out"
	d.Nodes = []materials.Node{
		materials.Constant("color", materials.Color, 1, 0, .1),
		materials.Constant("alpha", materials.Float, .7),
		materials.Apply("out", "surface", "color", "alpha"),
	}
	if err := AddLayer(&d, "rim"); err != nil {
		t.Fatal(err)
	}
	l := mustLayers(t, d, 1)[0]
	l.Amount = matrix.Float(.44)
	l.Mask, l.Blend = "alpha", "add"
	if err := SetLayer(&d, l); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(FindNode(&d, "", "out").Args, []string{l.ID, "alpha"}) {
		t.Fatal("coverage changed")
	}
	if err := RemoveLayer(&d, l.ID); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(FindNode(&d, "", "out").Args, []string{"color", "alpha"}) {
		t.Fatal("lost surface inputs")
	}
}

// Specialize the two local effect results so the expected RGB can be
// calculated analytically, then run the actual mix graph as a compute shader.
func TestLayerVulkanReadback(t *testing.T) {
	d := materials.New("Composition", materials.DomainSurface)
	d.Nodes = []materials.Node{materials.Constant("base", materials.Color, .2, .4, .8), materials.Constant("mask", materials.Float, .5)}
	d.Outputs["color"] = "base"
	for i, tint := range []matrix.Vec3{{.8, .4, .2}, {.5, 1, .25}} {
		if err := AddLayer(&d, "rim"); err != nil {
			t.Fatal(err)
		}
		if err := MakeLocal(&d, Layers(d)[i].ID); err != nil {
			t.Fatal(err)
		}
		l := Layers(d)[i]
		*FindNode(&d, l.Function, "result") = materials.Constant("result", materials.Color, tint[:]...)
		if i == 0 {
			l.Blend, l.Amount, l.Mask = "add", .5, "mask"
		} else {
			l.Blend = "multiply"
		}
		if err := SetLayer(&d, l); err != nil {
			t.Fatal(err)
		}
	}
	check := func(want matrix.Vec4) {
		t.Helper()
		probe := d
		probe.Domain = materials.DomainCompute
		c := d.Outputs["color"]
		probe.Nodes = append(slices.Clone(d.Nodes), materials.Apply("r", "x", c), materials.Apply("g", "y", c), materials.Apply("b", "z", c), materials.Apply("out", "vec4", "r", "g", "b", "mask"))
		probe.Outputs = map[string]string{"value": "out"}
		checkStudioSamples(t, probe, map[int]matrix.Vec4{0: want})
	}
	check(matrix.Vec4{.2, .5, .2125, .5})
	l := Layers(d)[0]
	if err := MoveLayer(&d, l.ID, 1); err != nil {
		t.Fatal(err)
	}
	check(matrix.Vec4{.3, .5, .25, .5})
	l.Solo = true
	if err := SetLayer(&d, l); err != nil {
		t.Fatal(err)
	}
	check(matrix.Vec4{.4, .5, .85, .5})
	l.Enabled = false
	if err := SetLayer(&d, l); err != nil {
		t.Fatal(err)
	}
	check(matrix.Vec4{.1, .4, .2, .5})
}
