// Copyright (c) 2015-present Brent Farris. MIT License.
package material_workspace

import (
	"strings"
	"testing"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/matrix"
)

func TestArtistProtectionBadge(t *testing.T) {
	v := canvasFixture(t)
	target := ms.Lock{Kind: "node", ID: "red"}
	for _, enable := range []bool{true, false} {
		v.w.setProtection(target, enable)
		v.draw()
		point := v.screen(v.position("red").Add(matrix.Vec2{12, 14}))
		if marked := v.img.RGBAAt(int(point[0]), int(point[1])) == graphColor(0xffd495); marked != enable {
			t.Fatalf("protection enabled %t, badge visible %t", enable, marked)
		}
	}
}

func TestWorkspaceArtistProtections(t *testing.T) {
	s, err := ms.FromPreset("toon-glass")
	if err != nil {
		t.Fatal(err)
	}
	w := &Workspace{state: s, baseline: s, tab: "graph"}
	w.graph.Bind(w)
	t.Cleanup(w.graph.Close)
	layer := ms.Layers(s.Doc)[0]
	target := ms.Lock{Kind: "layer", ID: layer.ID}
	w.setProtection(target, true)
	if !w.dirty {
		t.Fatal("protecting the working copy must be an authored edit")
	}
	if owner, ok := w.graph.nodeProtection(layer.ID); !ok || owner != target {
		t.Fatal("missing graph badge", owner)
	}
	w.graph.Enter(layer.Function)
	if owner, ok := w.graph.nodeProtection(w.graph.model.Order[0]); !ok || owner != target {
		t.Fatal("missing shared function badge", owner)
	}
	w.graph.Up()
	w.graph.selectIDs([]string{layer.ID})
	w.graph.Delete()
	if !w.graph.selected[layer.ID] || w.selected != layer.ID || ms.FindNode(&w.state.Doc, "", layer.ID) == nil {
		t.Fatal("rejected deletion lost the selection")
	}
	edit := func(g *ms.Graph, _ *ms.State) error {
		g.Nodes[layer.ID].Label = "Earlier name"
		return nil
	}
	if w.graph.edit(edit) || !strings.Contains(w.message, "locked layer") {
		t.Fatal(w.message)
	}
	w.setProtection(target, false)
	if !w.graph.edit(edit) {
		t.Fatal(w.message)
	}
	w.Undo()
	w.Undo()
	if w.graph.edit(edit) {
		t.Fatal("undo failed to restore artist protection")
	}
	w.Redo()
	if _, ok := w.graph.nodeProtection(layer.ID); ok {
		t.Fatal("redo left a stale badge")
	}
}
