// Copyright (c) 2015-present Brent Farris. MIT License.

package materialstudio

import (
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	m "kaijuengine.com/materials"
	"kaijuengine.com/matrix"
)

func studioPreset(t *testing.T, id string) State {
	t.Helper()
	s, err := FromPreset(id)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func studioPatch(t *testing.T, s State, edits ...Edit) State {
	t.Helper()
	old := s.Clone()
	next, err := Patch(s, edits, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(s, old) {
		t.Fatal("patch mutated its input")
	}
	return next
}

func TestPatchFromWireAndInspect(t *testing.T) {
	s := studioPreset(t, "glass")
	pos := FindNode(&s.Doc, "", "tint").Position
	var edits []Edit
	dec := json.NewDecoder(strings.NewReader(`[
		{"op":"settings","settings":{"name":"Pearl","pbr":false,"cutoff":0,"blend":"opaque","shadows":true,"skinned":true}},
		{"op":"set","id":"tint","value":[0.2,0.3,0.8]},
		{"op":"node.add","node":{"id":"strength","op":"const","type":"float","value":[0.5],"position":[-12,34]}},
		{"op":"node.replace","node":{"id":"strength","op":"const","type":"float","value":[0.9]}},
		{"op":"expose","id":"strength"},
		{"op":"parameter.replace","parameter":{"id":"strength","label":"Gain","type":"float","default":[0.9],"range":[0,2],"group":"Tuning"}},
		{"op":"parameter.move","id":"strength","index":1},
		{"op":"node.add","node":{"id":"shift","op":"mul","role":"highlight"}},
		{"op":"connect","target":"shift","pin":"a","source":"tint"},
		{"op":"connect","target":"shift","pin":"b","source":"strength"},
		{"op":"connect","target":"@output","pin":"color","source":"shift"},
		{"op":"group.add","nodes":["strength","shift"],"label":"Glaze"},
		{"op":"route","target":"shift","pin":"b","position":[13,54]},
		{"op":"node.move","id":"shift","position":[-300,20]}
	]`))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&edits); err != nil {
		t.Fatal(err)
	}
	next := studioPatch(t, s, edits...)
	if next.Doc.Name != "Pearl" || next.PBR || next.Cutoff != 0 || !next.Skinned || !next.Shadows || next.Blend != "opaque" {
		t.Fatal(next)
	}
	if next.Doc.Parameters[0].ID != "strength" || next.Doc.Parameters[0].Group != "Tuning" {
		t.Fatal(next.Doc.Parameters)
	}
	if FindNode(&next.Doc, "", "strength").Position != (matrix.Vec2{-12, 34}) || FindNode(&next.Doc, "", "tint").Position != pos {
		t.Fatal("lost manual positions")
	}
	if len(next.Frames) != 1 || len(next.Routes) != 1 || next.Routes[0].Pin != 1 {
		t.Fatal(next.Frames, next.Routes)
	}
	nodes, err := InspectGraph(next, "")
	if err != nil {
		t.Fatal(err)
	}
	n := nodes[len(nodes)-2]
	if n.ID != "shift" || n.Type != m.Color || n.Role != "highlight" || n.Inputs[1].Source != "strength" || !slices.Contains(n.Inputs[1].Types, m.Float) || !slices.Equal(n.Consumers, []string{"@output/color"}) {
		t.Fatal(n)
	}
	revision := Revision(next)
	edits[1].Value[0] = 1
	edits[5].Parameter.Range[1] = 5
	edits[11].Nodes[0] = "bogus"
	if Revision(next) != revision {
		t.Fatal("edit request aliases state")
	}
	removed := studioPatch(t, next, Edit{Op: "disconnect", Target: GraphOutput, Pin: "color"}, Edit{Op: "connect", Target: GraphOutput, Pin: "color", Source: "tint"}, Edit{Op: "node.remove", ID: "shift"})
	if len(removed.Routes) != 0 || !slices.Equal(removed.Frames[0].Nodes, []string{"strength"}) {
		t.Fatal(removed)
	}
	removed = studioPatch(t, removed, Edit{Op: "group.remove", Label: "Glaze"}, Edit{Op: "node.remove", ID: "strength"}, Edit{Op: "parameter.remove", ID: "strength"})
	if len(removed.Frames) != 0 || len(removed.Doc.Parameters) != len(s.Doc.Parameters) {
		t.Fatal(removed)
	}
}

func TestPatchRejectsInvalidBatches(t *testing.T) {
	s := studioPreset(t, "glass")
	before := Revision(s)
	for _, e := range []Edit{
		{Op: "bogus"}, {Op: "settings", Settings: &SettingsEdit{Blend: new("multiply")}},
		{Op: "set", ID: "tint", Value: []matrix.Float{1}}, {Op: "set", ID: "missing", Value: []matrix.Float{1}},
		{Op: "parameter.remove", ID: "tint"}, {Op: "parameter.move", ID: "tint", Index: 0},
		{Op: "node.add", Node: &m.Node{ID: "tint", Op: "uv"}}, {Op: "node.add", Node: &m.Node{ID: "sum", Op: "add"}},
		{Op: "node.move", ID: "tint"}, {Op: "node.remove", ID: GraphOutput}, {Op: "expose", ID: "tint"},
		{Op: "connect", Target: "coverage", Pin: "weight", Source: "coverage"}, {Op: "connect", Target: GraphOutput, Pin: "opacity", Source: "tint"},
		{Op: "connect", Target: GraphOutput, Pin: "bogus", Source: "tint"}, {Op: "route", Target: "coverage", Pin: "weight"},
		{Op: "group.add", Label: "Cards", Nodes: []string{"tint", "bogus"}}, {Op: "arrange", Scope: "missing"},
		{Op: "layer.add", Effect: "unknown"}, {Op: "layer.set", ID: "unknown", Layer: &LayerEdit{}}, {Op: "ramp.add", Effect: "bad"},
		{Op: "function.remove", ID: "missing"}, {Op: "function.import", ID: "missing", Asset: "unresolved"},
	} {
		t.Run(e.Op, func(t *testing.T) {
			_, err := Patch(s, []Edit{{Op: "set", ID: "opacity", Value: []matrix.Float{.81}}, e}, nil, nil)
			if err == nil || Revision(s) != before {
				t.Fatalf("invalid edit published %+v", e)
			}
		})
	}
}

func TestPatchFunctionsAssetsAndLayout(t *testing.T) {
	s := studioPreset(t, "glass")
	f := m.Function{ID: "half", Output: m.Float, Result: "k", Nodes: []m.Node{m.Constant("k", m.Float, .5)}}
	s = studioPatch(t, s, Edit{Op: "function.add", Function: &f}, Edit{Op: "node.add", Node: &m.Node{ID: "dim", Op: "call", Ref: f.ID}},
		Edit{Op: "function.collapse", Nodes: []string{"coverage", "edge"}}, Edit{Op: "expose", Scope: "half", ID: "k"},
		Edit{Op: "ramp.add", Effect: "gradient"}, Edit{Op: "ramp.add", Effect: "curve"})
	if len(s.Doc.Functions) != 4 || Parameter(&s.Doc, "k") == nil || FindNode(&s.Doc, "", "coverage").Op != "call" {
		t.Fatal(s)
	}
	fnNodes, err := InspectGraph(s, "half")
	if err != nil || fnNodes[0].Op != "param" || fnNodes[1].Inputs[0].Name != "result" {
		t.Fatal(fnNodes, err)
	}
	f.Nodes[0].Value[0] = .4
	s = studioPatch(t, s, Edit{Op: "function.replace", Function: &f}, Edit{Op: "node.remove", ID: "dim"}, Edit{Op: "function.remove", ID: "half"})
	s = studioPatch(t, s, Edit{Op: "parameter.add", Parameter: &m.Parameter{ID: "pattern", Type: m.ColorTexture}}, Edit{Op: "set", ID: "pattern", Asset: "texture-id"})
	if Parameter(&s.Doc, "pattern").Asset != "texture-id" {
		t.Fatal(s)
	}
	src := studioPreset(t, "rain")
	sourceHash := Revision(src)
	missing := errors.New("unknown asset")
	resolve := func(id string) (State, error) {
		if id == "project" {
			return src, nil
		}
		return State{}, missing
	}
	if _, err := Patch(s, []Edit{{Op: "stack.import", Asset: "bad"}}, nil, resolve); !errors.Is(err, missing) {
		t.Fatal(err)
	}
	s, err = Patch(s, []Edit{{Op: "stack.import", Asset: "project"}, {Op: "function.import", ID: src.Doc.Functions[0].ID, Asset: "project"}}, nil, resolve)
	if err != nil || len(Layers(s.Doc)) != 2 || Revision(src) != sourceHash {
		t.Fatal(err)
	}
	s = studioPatch(t, s, Edit{Op: "layer.add", Effect: "frost"}, Edit{Op: "layer.set", ID: "layer.frost", Layer: &LayerEdit{Name: new("Glaze"), Enabled: new(false), Blend: new("add"), Amount: new(matrix.Float(0)), Mask: new("opacity")}}, Edit{Op: "layer.move", ID: "layer.frost", Index: 1}, Edit{Op: "layer.local", ID: "layer.frost"})
	l := Layers(s.Doc)[0]
	if !l.Local || l.Name != "Glaze" || l.Amount != 0 || l.Enabled || l.Mask != "opacity" || l.Blend != "add" {
		t.Fatal(l)
	}
	s = studioPatch(t, s, Edit{Op: "layer.remove", ID: l.ID}, Edit{Op: "arrange"})
	if len(Layers(s.Doc)) != 2 {
		t.Fatal(s)
	}
}
