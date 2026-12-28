package mesh_terrain

import (
	"fmt"
	"testing"

	"kaijuengine.com/matrix"
)

func TestTerrainLayerSelectionHistory(t *testing.T) {
	s := editSession(t)
	requireEdit(t, s.AddLayer("Rock"))
	requireEdit(t, s.LayerAction("group"))
	requireEdit(t, s.AddLayer("Snow"))
	s.MarkClean()
	requireEdit(t, s.LayerActionAt(1, "lock"))
	stack := s.LayerStack()
	if s.Active != 1 || !stack[2].Locked || stack[2].Layer.Locked || stack[2].Parent != 1 || stack[2].Depth != 1 || stack[3].Parent != -1 {
		t.Fatal("locking the group must protect its child without changing its local lock")
	}
	serial := s.Revision
	for _, test := range []struct {
		index  int
		action string
	}{{2, "hide"}, {2, "unnest"}, {0, "down"}, {3, "up"}, {3, "merge"}, {3, "nest"}} {
		if s.LayerActionAt(test.index, test.action) == nil || s.Active != 1 || s.Revision != serial {
			t.Fatalf("locked edit %v changed the stack or selection", test)
		}
	}
	if !s.Undo() || s.Active != 3 || s.Dirty || s.LayerLocked(2) {
		t.Fatal("undo did not restore the previous active layer and clean state")
	}
	if !s.Redo() || s.Active != 1 || !s.Dirty || !s.LayerLocked(2) {
		t.Fatal("redo did not restore the row and lock")
	}
	requireEdit(t, s.LayerAction("lock"))
	requireEdit(t, s.LayerActionAt(2, "lock"))
	if s.LayerActionAt(1, "ungroup") == nil || s.LayerActionAt(1, "delete") == nil {
		t.Fatal("group edit changed a locked child")
	}
	requireEdit(t, s.Edit(func(d *Document) error { d.Layers[1].Opacity = 0; return nil }))
	stack = s.LayerStack()
	if !stack[1].Hidden || !stack[2].Hidden || stack[2].Layer.Hidden || stack[3].Hidden {
		t.Fatal("zero opacity did not hide exactly the group subtree")
	}
}

func TestTerrainLayerBlendChannelLimit(t *testing.T) {
	s := editSession(t)
	requireEdit(t, s.Edit(func(d *Document) error {
		d.Base.Weights = make(map[string][]matrix.Float)
		for i := range 128 {
			d.Base.Weights[fmt.Sprint(i)] = make([]matrix.Float, len(d.Base.Positions))
		}
		d.Layers[0].Opacity = .5
		return nil
	}))
	rename := Operation{Tool: "attribute", Channel: "0", Brush: BrushOptions{Action: "rename", Name: "changed"}}
	if s.Apply(rename) == nil || len(s.Mesh.Weights) != 128 || s.Mesh.Weights["changed"] != nil {
		t.Fatal("partially blended rename exceeded the channel limit")
	}
	requireEdit(t, s.Edit(func(d *Document) error { d.Layers[0].Opacity = 1; return nil }))
	requireEdit(t, s.Apply(rename))
	if len(s.Mesh.Weights) != 128 || s.Mesh.Weights["changed"] == nil {
		t.Fatal("ordinary rename at the channel limit failed")
	}
}
