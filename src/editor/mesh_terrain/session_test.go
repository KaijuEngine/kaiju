package mesh_terrain

import (
	"os"
	"reflect"
	"testing"

	"kaijuengine.com/matrix"
)

func editSession(t *testing.T) *Session {
	t.Helper()
	grid, err := Grid(4, 4, 4, 4)
	if err != nil {
		t.Fatal(err)
	}
	s, err := New("Foothills", grid)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func requireEdit(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestTerrainApplyBase(t *testing.T) {
	s, err := New("Ridge", Mesh{})
	requireEdit(t, err)
	s.MarkClean()
	if s.ApplyBase(Operation{Tool: "pivot"}) == nil || s.Dirty || s.Undo() {
		t.Fatal("an empty creation should leave the document untouched")
	}
	op := Operation{Tool: "rectangle", Size: matrix.Vec3{8, 1, 8}, Segments: 2}
	requireEdit(t, s.ApplyBase(op))
	if s.Active != 1 || s.Layer(s.Active).Name != "Sculpt" || len(s.Mesh.Indices) != 24 {
		t.Fatal("expected a grid with a separate sculpt layer")
	}
	if s.ApplyBase(op) == nil || !s.Undo() || s.Dirty || s.Active != 0 || len(s.Mesh.Indices) != 0 || s.Undo() {
		t.Fatal("undo should restore the initial blank document in one step")
	}
	if !s.Redo() || !s.Dirty || s.Active != 1 || len(s.Mesh.Indices) != 24 {
		t.Fatal("redo should restore the new surface and active layer")
	}
}

func TestTerrainLayerTree(t *testing.T) {
	s := editSession(t)
	requireEdit(t, s.Apply(Operation{Tool: "attribute", Channel: "bank", Value: .5}))
	requireEdit(t, s.AddLayer("Hill"))
	requireEdit(t, s.AddLayer("Details"))
	requireEdit(t, s.Apply(Operation{Tool: "heightSculpt", Radius: 1, Strength: 2}))
	requireEdit(t, s.LayerAction("nest"))
	requireEdit(t, s.Edit(func(d *Document) error { d.Layers[1].Mask = "bank"; d.Layers[1].Opacity = .5; return nil }))
	if y := s.Mesh.Positions[12].Y(); y != .5 {
		t.Fatalf("wrong masked elevation %g", y)
	}
	s.Active = 1
	requireEdit(t, s.LayerAction("lock"))
	s.Active = 2
	if !s.LayerLocked(2) || s.LayerAction("lock") == nil || s.Apply(Operation{Tool: "smooth", Radius: 1}) == nil {
		t.Fatal("parent lock bypassed")
	}
	s.Active = 1
	requireEdit(t, s.LayerAction("lock"))
	requireEdit(t, s.LayerAction("hide"))
	if s.Mesh.Positions[12].Y() != 0 {
		t.Fatal("hidden parent still affects surface")
	}
	s.Active = 2
	if s.Apply(Operation{Tool: "offset", Radius: 1}) == nil {
		t.Fatal("accepted stroke in hidden subtree")
	}
	if !s.Undo() || s.Mesh.Positions[12].Y() != .5 {
		t.Fatal("failed to restore parent")
	}
	s.Active = 2
	requireEdit(t, s.LayerAction("unnest"))
	if s.Active != 2 || s.Mesh.Positions[12].Y() != 2 {
		t.Fatal("wrong unnested contribution")
	}
	requireEdit(t, s.LayerAction("duplicate"))
	if s.Active != 3 || s.Layer(3).Name != "Details copy" {
		t.Fatal("lost selection")
	}
	requireEdit(t, s.LayerAction("up"))
	requireEdit(t, s.LayerAction("delete"))
	if len(s.Layers()) != 3 || s.Layer(2).Name != "Details" {
		t.Fatal("deleted wrong layer")
	}
}

func TestTerrainHiddenMaskWriter(t *testing.T) {
	s := editSession(t)
	requireEdit(t, s.Apply(Operation{Tool: "attribute", Channel: "wet", Value: 1}))
	requireEdit(t, s.LayerAction("hide"))
	requireEdit(t, s.AddLayer("Carve"))
	requireEdit(t, s.Apply(Operation{Tool: "heightSculpt", Radius: 1, Strength: -2, Mask: "wet"}))
	s.Active = 0
	if s.Mesh.Positions[12].Y() != 0 {
		t.Fatal("missing mask allowed a full-strength stamp")
	}
	requireEdit(t, s.LayerAction("hide"))
	if s.Mesh.Positions[12].Y() != -2 {
		t.Fatal("failed to restore masked stamp")
	}
	requireEdit(t, s.OperationAction(0, "hide", Operation{}))
	if s.Mesh.Positions[12].Y() != 0 {
		t.Fatal("hidden operation supplied weights")
	}
}

func TestTerrainGroupBlend(t *testing.T) {
	s := editSession(t)
	requireEdit(t, s.Apply(Operation{Tool: "attribute", Channel: "wet", Value: .25}))
	requireEdit(t, s.AddLayer("Bank"))
	requireEdit(t, s.Apply(Operation{Tool: "heightSculpt", Radius: 2, Strength: -2}))
	requireEdit(t, s.AddLayer("Stream"))
	requireEdit(t, s.Apply(Operation{Tool: "heightSculpt", Radius: 2, Strength: 1}))
	requireEdit(t, s.LayerAction("merge"))
	if s.Active != 1 || len(s.Layer(1).Children) != 2 || s.Mesh.Positions[12].Y() != -1 {
		t.Fatal("group changed result")
	}
	requireEdit(t, s.Edit(func(d *Document) error {
		d.Layers[1].Blend = "raise"
		return nil
	}))
	if s.Mesh.Positions[12].Y() != 0 {
		t.Fatal("raise allowed a negative delta")
	}
	requireEdit(t, s.Edit(func(d *Document) error {
		d.Layers[1].Blend = "lower"
		d.Layers[1].Mask = "wet"
		d.Layers[1].InvertMask = true
		return nil
	}))
	if s.Mesh.Positions[12].Y() != -.75 || s.LayerAction("ungroup") == nil {
		t.Fatal("lost masked contribution")
	}
	if !s.Undo() || !s.Undo() {
		t.Fatal("missing history")
	}
	requireEdit(t, s.LayerAction("ungroup"))
	if len(s.Doc.Layers) != 3 || s.Mesh.Positions[12].Y() != -1 {
		t.Fatal("ungroup changed result")
	}
}

func TestTerrainHistoryAndReplay(t *testing.T) {
	s := editSession(t)
	s.MarkClean()
	op := Operation{Tool: "heightSculpt", Radius: 1, Strength: .25}
	s.BeginStroke()
	for range 5 {
		requireEdit(t, s.Apply(op))
	}
	s.EndStroke()
	if !s.Dirty || !s.Undo() || s.Dirty || s.Mesh.Positions[12].Y() != 0 {
		t.Fatal("stroke did not undo as one edit")
	}
	s.BeginStroke()
	requireEdit(t, s.Apply(op))
	s.CancelStroke()
	if !s.Redo() || s.Mesh.Positions[12].Y() != 1.25 {
		t.Fatal("cancel lost redo")
	}
	before := s.Clone()
	if s.OperationAction(0, "update", Operation{Tool: "unknown"}) == nil || s.Edit(func(d *Document) error {
		d.Base.Positions[0][0] = 100
		d.Base.Indices[1] = 200
		return nil
	}) == nil {
		t.Fatal("accepted invalid edit")
	}
	if s.Revision != before.Revision || !reflect.DeepEqual(s.Doc, before.Doc) {
		t.Fatal("failed edit changed document")
	}
	requireEdit(t, s.OperationAction(0, "hide", Operation{}))
	if s.Mesh.Positions[12].Y() != 1 {
		t.Fatal("hide did not replay")
	}
	requireEdit(t, s.OperationAction(1, "delete", Operation{}))
	if s.Mesh.Positions[12].Y() != .75 {
		t.Fatal("delete did not replay")
	}
}

func TestTerrainRestorePaintAndTint(t *testing.T) {
	s := editSession(t)
	for _, tool := range []string{"paint", "vertexPaint"} {
		op := Operation{Tool: tool, Channel: "grass", Radius: 1, Strength: 1, Value: .75, Color: matrix.ColorRed()}
		requireEdit(t, s.Apply(op))
		requireEdit(t, s.AddLayer("Restore"))
		op.Color, op.Value = matrix.ColorBlue(), .25
		requireEdit(t, s.Apply(op))
		op.Strength = -1
		requireEdit(t, s.Apply(op))
		full, err := Evaluate(&s.Doc)
		requireEdit(t, err)
		if !reflect.DeepEqual(full, s.Mesh) {
			t.Fatalf("%s stroke differs from replay", tool)
		}
	}
	if s.Mesh.Weights["grass"][12] != .75 || s.Mesh.Colors[12] != matrix.ColorRed() {
		t.Fatal("did not restore input paint")
	}
}

func TestTerrainSourceRoundTrip(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	requireEdit(t, err)
	defer root.Close()
	s := editSession(t)
	path := DefaultPath(s.Doc.Name)
	if s.CheckSaved(root) == nil {
		t.Fatal("publish allowed before first save")
	}
	originalID := s.Doc.ID
	for _, p := range []string{"database/project.json", "database/terrain/../other.terrain.json", "../x.terrain.json", "database/terrain/not.json"} {
		if s.Save(root, p) == nil {
			t.Fatalf("accepted path %q", p)
		}
	}
	requireEdit(t, s.Save(root, path))
	requireEdit(t, s.CheckSaved(root))
	if s.Dirty || s.Doc.ID != originalID {
		t.Fatal("save left document dirty or changed source ID")
	}
	stale, err := Open(root, path)
	requireEdit(t, err)
	op := Operation{Tool: "heightSculpt", Radius: 1, Strength: 2}
	requireEdit(t, s.Apply(op))
	if s.CheckSaved(root) == nil {
		t.Fatal("publish allowed with unsaved edits")
	}
	requireEdit(t, s.Save(root, path))
	if stale.CheckSaved(root) == nil {
		t.Fatal("publish allowed after an external source change")
	}
	if stale.Save(root, path) == nil || editSession(t).Save(root, path) == nil {
		t.Fatal("overwrote different source")
	}
	for _, value := range []matrix.Float{.25, 2} {
		s, err = Open(root, path)
		requireEdit(t, err)
		op.Strength = value
		requireEdit(t, s.OperationAction(0, "update", op))
		requireEdit(t, s.Save(root, path))
		loaded, err := Open(root, path)
		requireEdit(t, err)
		if loaded.Mesh.Positions[12].Y() != value || loaded.Layer(0).Operations[0].Strength != value || loaded.Doc.ID != s.Doc.ID {
			t.Fatal("failed to persist and replay tool change")
		}
	}
	first := s.Doc.ID
	requireEdit(t, s.Save(root, DefaultPath("Copy")))
	requireEdit(t, s.CheckSaved(root))
	if !s.Undo() || s.Doc.ID == first {
		t.Fatal("save as retained original Stage identity")
	}
}
