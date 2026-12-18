package graph

import (
	"reflect"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func fixture() Graph {
	return Graph{Nodes: []Node{
		{ID: "source", Position: matrix.Vec2{10, 15}, Comment: "Frequency input", Ports: []Port{{ID: "value", Type: "float", Output: true}}},
		{ID: "gain", Label: "Multiply", Ports: []Port{{ID: "factor", Type: "float"}, {ID: "scaled", Type: "float", Output: true}}},
		{ID: "monitor", Ports: []Port{{ID: "level", Type: "float"}, {ID: "flag", Type: "bool"}}},
	}, Groups: []Group{{ID: "group", Label: "Amplifier", Nodes: []string{"source", "gain"}, Comment: "Audio"}}}
}

func TestTypedGraph(t *testing.T) {
	g := fixture()
	for _, c := range []Connection{{"source", "value", "gain", "factor"}, {"gain", "scaled", "monitor", "level"}} {
		if err := g.Connect(c); err != nil {
			t.Fatal(err)
		}
	}
	want := g.Clone()
	for _, c := range []Connection{
		{"source", "value", "monitor", "flag"},
		{"source", "value", "gain", "factor"},
		{"gain", "factor", "monitor", "level"},
		{"source", "value", "monitor", "level"},
		{"gain", "scaled", "missing", "level"},
	} {
		if err := g.Connect(c); err == nil || !reflect.DeepEqual(g, want) {
			t.Fatal("invalid connection", c, err)
		}
	}
	if !slices.Equal(g.Neighbors("gain"), []string{"source", "monitor"}) || len(g.Reachable("monitor")) != 1 || len(g.Reachable("source")) != 3 {
		t.Fatal("incorrect adjacency")
	}
	if !slices.Equal(g.Search("AUDio"), []string{"source", "gain"}) || !slices.Equal(g.Search("frequency"), []string{"source"}) {
		t.Fatal("group or comment missing")
	}
	raw, err := g.Encode()
	if err != nil {
		t.Fatal(err)
	}
	restored, err := Decode(raw)
	if err != nil || !reflect.DeepEqual(g, restored) {
		t.Fatal(err, restored)
	}
	if !restored.Disconnect(g.Connections[0]) || restored.Disconnect(g.Connections[0]) || len(restored.Connections) != 1 {
		t.Fatal("disconnect failed")
	}
	for _, raw := range []string{`null`, `{}{}`, `{"nodes":[{"id":"a"},{"id":"a"}]}`, `{"unknown":1}`, `{"groups":[{"id":"broken","label":"x","nodes":["gone"]}]}`} {
		if _, err := Decode([]byte(raw)); err == nil {
			t.Fatal("accepted", raw)
		}
	}
}

func TestGraphCopyPasteAndHistory(t *testing.T) {
	g := fixture()
	g.Connections = []Connection{{"source", "value", "gain", "factor"}, {"gain", "scaled", "monitor", "level"}}
	if len(g.Copy([]string{"gain"}).Groups) != 0 {
		t.Fatal("copied partial group")
	}
	clip := g.Copy([]string{"gain", "source"})
	var history History[Graph]
	history.Push(g.Clone())
	mapping, err := g.Paste(clip, matrix.Vec2{8, -3})
	if err != nil {
		t.Fatal(err)
	}
	if mapping["source"] == "source" || len(g.Groups) != 2 || g.Groups[1].ID == "group" || len(g.Connections) != 3 || g.Nodes[3].Position != (matrix.Vec2{18, 12}) {
		t.Fatal(mapping, g)
	}
	if g.Connections[2].From != mapping["source"] || g.Connections[2].To != mapping["gain"] || !slices.Equal(g.Groups[1].Nodes, []string{mapping["source"], mapping["gain"]}) {
		t.Fatal(g)
	}
	clip.Nodes[0].Ports[0].ID = "broken"
	clip.Groups[0].Nodes[0] = "missing"
	if err := g.Validate(); err != nil {
		t.Fatal("clipboard aliases pasted nodes", err)
	}
	before := g.Clone()
	if _, err = g.Paste(clip, matrix.Vec2{}); err == nil || !reflect.DeepEqual(before, g) {
		t.Fatal(err, g)
	}
	undone, ok := history.Undo(g.Clone())
	if !ok || len(undone.Nodes) != 3 || !history.CanRedo() {
		t.Fatal("undo failed")
	}
	redone, ok := history.Redo(undone.Clone())
	if !ok || !reflect.DeepEqual(redone, g) {
		t.Fatal("redo failed")
	}
	_, _ = history.Undo(g)
	history.Push(undone)
	if history.CanRedo() {
		t.Fatal("undone branch retained")
	}
	history.Clear()
	if history.CanUndo() {
		t.Fatal("history not cleared")
	}
}
