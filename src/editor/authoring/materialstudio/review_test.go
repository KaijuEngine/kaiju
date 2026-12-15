// Copyright (c) 2015-present Brent Farris. MIT License.

package materialstudio

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	m "kaijuengine.com/materials"
	"kaijuengine.com/matrix"
)

func TestArtistLocks(t *testing.T) {
	base := studioPatch(t, studioPreset(t, "toon-glass"), Edit{Op: "group.add", Label: "Glass", Nodes: []string{"tint", "coverage"}})
	first := Layers(base.Doc)[0]
	fn := (&Graph{doc: &base.Doc}).function(first.Function)
	changeColor := Edit{Op: "set", ID: "tint", Value: []matrix.Float{.7, .1, .5}}
	impl := Edit{Op: "node.move", Scope: fn.ID, ID: fn.Nodes[0].ID, Position: &[2]matrix.Float{11, 22}}
	for _, test := range []struct {
		lock Lock
		edit Edit
	}{
		{Lock{Kind: "parameter", ID: "tint"}, changeColor},
		{Lock{Kind: "node", ID: "tint"}, changeColor},
		{Lock{Kind: "node", ID: "coverage"}, Edit{Op: "connect", Source: "solid", Target: "coverage", Pin: "weight"}},
		{Lock{Kind: "node", ID: GraphOutput}, Edit{Op: "layer.add", Effect: "frost"}},
		{Lock{Kind: "node", Scope: fn.ID, ID: fn.Nodes[0].ID}, impl},
		{Lock{Kind: "group", ID: "Glass"}, changeColor},
		{Lock{Kind: "group", ID: "Glass"}, Edit{Op: "group.remove", Label: "Glass"}},
		{Lock{Kind: "function", ID: fn.ID}, impl},
		{Lock{Kind: "layer", ID: first.ID}, impl},
		{Lock{Kind: "layer", ID: first.ID}, Edit{Op: "layer.remove", ID: first.ID}},
		{Lock{Kind: "layer", ID: first.ID}, Edit{Op: "layer.set", ID: first.ID, Layer: &LayerEdit{Amount: new(matrix.Float(.3))}}},
	} {
		t.Run(test.lock.Kind+"/"+test.lock.ID, func(t *testing.T) {
			locks, err := NormalizeLocks(base, []Lock{test.lock, test.lock})
			if err != nil || len(locks) != 1 {
				t.Fatal(locks, err)
			}
			proposal := studioPatch(t, base, test.edit)
			if _, err := Patch(base, []Edit{test.edit}, locks, nil); err == nil || !strings.Contains(err.Error(), "locked") {
				t.Fatal(err)
			}
			if _, err := Accept(base, proposal, nil, locks); err == nil || !strings.Contains(err.Error(), "locked") {
				t.Fatal(err)
			}
			if _, err := Patch(base, []Edit{{Op: "set", ID: "falloff", Value: []matrix.Float{1.7}}}, locks, nil); err != nil {
				t.Fatal(err)
			}
			guarded := base.Clone()
			guarded.Protections = locks
			if _, err := Patch(guarded, []Edit{test.edit}, nil, nil); err == nil || !strings.Contains(err.Error(), "artist protection") {
				t.Fatal("patch bypassed protection", err)
			}
			if _, err := Accept(guarded, proposal, nil, nil); err == nil {
				t.Fatal("accepted proposal predating protection")
			}
			if _, err := Review(base, guarded, proposal).Merge(guarded, proposal, nil, nil); err == nil {
				t.Fatal("merged proposal predating protection")
			}
			other := studioPatch(t, base, Edit{Op: "set", ID: "falloff", Value: []matrix.Float{1.7}})
			if got, err := Accept(guarded, other, nil, nil); err != nil || !slices.Equal(got.Protections, locks) {
				t.Fatal("unrelated acceptance lost the protection", err)
			}
		})
	}
	for _, lock := range []Lock{{Kind: "bogus", ID: "tint"}, {Kind: "parameter", ID: "unknown"}, {Kind: "layer", ID: "unknown"}, {Kind: "group", ID: "unknown"}, {Kind: "node", ID: "tint", Scope: "missing"}, {Kind: "function", ID: "missing"}} {
		if _, err := NormalizeLocks(base, []Lock{lock}); err == nil {
			t.Fatal(lock)
		}
	}
}

func TestSelectiveAcceptance(t *testing.T) {
	base := studioPreset(t, "toon-glass")
	next := studioPatch(t, base,
		Edit{Op: "set", ID: "tint", Value: []matrix.Float{.5, .8, .4}},
		Edit{Op: "set", ID: "falloff", Value: []matrix.Float{2}},
		Edit{Op: "layer.add", Effect: "frost"},
		Edit{Op: "parameter.move", ID: "falloff", Index: 1},
		Edit{Op: "settings", Settings: &SettingsEdit{Name: new("Frosted")}},
	)
	baseRev, nextRev := Revision(base), Revision(next)
	if nextRev == baseRev || len(Compare(base, base.Clone())) != 0 {
		t.Fatal("bad revision or clone")
	}
	changes := Compare(base, next)
	if !reflect.DeepEqual(changes, Compare(base, next)) {
		t.Fatal("unstable review order")
	}
	var paths []string
	for _, c := range changes {
		paths = append(paths, c.Path)
	}
	for _, expected := range []string{"parameter/tint", "parameter/falloff", "name", "parameter-order", "node/layer.frost", "output/color"} {
		if !slices.Contains(paths, expected) {
			t.Fatalf("missing %s in %v", expected, paths)
		}
	}
	all, err := Accept(base, next, paths, nil)
	if err != nil || Revision(all) != nextRev {
		t.Fatal("review failed to round trip", err, Compare(all, next))
	}
	selected, err := Accept(base, next, []string{"parameter/tint", "name"}, []Lock{{Kind: "parameter", ID: "falloff"}})
	if err != nil {
		t.Fatal(err)
	}
	if changes := Compare(base, selected); len(changes) != 2 || selected.Doc.Name != "Frosted" || Parameter(&selected.Doc, "tint").Default[0] != .5 {
		t.Fatal(changes)
	}
	for _, path := range [][]string{{}, {"node/missing"}, {"parameter/opacity"}, {"output/color"}, {"node/layer.frost"}} {
		if _, err := Accept(base, next, path, nil); err == nil {
			t.Fatal("accepted incomplete selection", path)
		}
	}
	if _, err := Accept(base, next, []string{"parameter/tint"}, []Lock{{Kind: "node", ID: "tint"}}); err == nil {
		t.Fatal("bypassed lock")
	}
	Parameter(&selected.Doc, "tint").Default[0] = 0
	Parameter(&all.Doc, "tint").Default[0] = 1
	all.Doc.Functions[0].Nodes[0].Label = "changed"
	if Revision(base) != baseRev || Revision(next) != nextRev {
		t.Fatal("mutated original or proposal")
	}
}

func TestLayoutDependencyAndRevision(t *testing.T) {
	s := studioPreset(t, "glass")
	manual := studioPatch(t, s, Edit{Op: "node.move", ID: "edge", Position: &[2]matrix.Float{24, -60}},
		Edit{Op: "group.add", Label: "Shape", Nodes: []string{"edge"}},
		Edit{Op: "route", Target: "edge", Pin: "normal", Position: &[2]matrix.Float{12, 16}})
	if Revision(manual) == Revision(s) {
		t.Fatal("layout did not invalidate revision")
	}
	newLayer := studioPatch(t, manual, Edit{Op: "layer.add", Effect: "frost"})
	if !reflect.DeepEqual(newLayer.Frames, manual.Frames) || !reflect.DeepEqual(newLayer.Routes, manual.Routes) || FindNode(&newLayer.Doc, "", "edge").Position != FindNode(&manual.Doc, "", "edge").Position {
		t.Fatal("layer moved artist layout")
	}
	partial := studioPatch(t, manual,
		Edit{Op: "node.add", Node: &m.Node{ID: "newUv", Op: "uv"}},
		Edit{Op: "node.add", Node: &m.Node{ID: "sampleX", Op: "x", Args: []string{"newUv"}}},
		Edit{Op: "arrange", Nodes: []string{"newUv", "sampleX"}},
	)
	if !reflect.DeepEqual(partial.Doc.Nodes[:len(manual.Doc.Nodes)], manual.Doc.Nodes) || !reflect.DeepEqual(partial.Routes, manual.Routes) || FindNode(&partial.Doc, "", "newUv").Position[0] >= FindNode(&partial.Doc, "", "sampleX").Position[0] {
		t.Fatal("partial arrangement disrupted layout")
	}
	next := studioPatch(t, manual, Edit{Op: "node.replace", Node: &m.Node{ID: "edge", Op: "param", Ref: "opacity"}})
	if _, err := Accept(manual, next, []string{"node/edge"}, nil); err == nil {
		t.Fatal("accepted dangling route")
	}
	if _, err := Accept(manual, next, []string{"node/edge", "routes"}, nil); err != nil {
		t.Fatal(err)
	}
	arranged := studioPatch(t, manual, Edit{Op: "arrange"})
	if len(arranged.Routes) != 0 || !reflect.DeepEqual(arranged.Doc.Nodes, s.Doc.Nodes) {
		t.Fatal("explicit arrangement failed")
	}
}

func TestAcceptOrderDoesNotMoveArtistAdditions(t *testing.T) {
	base := studioPreset(t, "glass")
	proposal := studioPatch(t, base, Edit{Op: "parameter.move", ID: "falloff", Index: 1})
	local := studioPatch(t, base, Edit{Op: "parameter.add", Parameter: &m.Parameter{ID: "manual", Type: m.Float}})
	next, err := Accept(local, proposal, []string{"parameter-order"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	params := next.Doc.Parameters
	if params[0].ID != "falloff" || params[len(params)-1].ID != "manual" {
		t.Fatal(params)
	}
}

func TestInspectLibraryAndReviewRoundTrip(t *testing.T) {
	base := studioPreset(t, "glass")
	for _, p := range Library() {
		t.Run(p.ID, func(t *testing.T) {
			s := studioPreset(t, p.ID)
			check := func(scope string, n int) {
				nodes, err := InspectGraph(s, scope)
				if err != nil || len(nodes) != n+1 || nodes[n].ID != GraphOutput {
					t.Fatal(scope, err)
				}
				for _, node := range nodes {
					for _, input := range node.Inputs {
						if input.Source != "" && len(input.Types) == 0 {
							t.Fatalf("%s.%s has no compatible types", node.ID, input.Name)
						}
					}
				}
			}
			check("", len(s.Doc.Nodes))
			for _, fn := range s.Doc.Functions {
				check(fn.ID, len(fn.Nodes))
			}
			var paths []string
			for _, c := range Compare(base, s) {
				paths = append(paths, c.Path)
			}
			merged, err := Accept(base, s, paths, nil)
			if err != nil || Revision(merged) != Revision(s) {
				t.Fatal(err, Compare(merged, s))
			}
		})
	}
}
