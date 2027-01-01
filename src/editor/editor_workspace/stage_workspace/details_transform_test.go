package stage_workspace

import (
	"testing"
	"weak"

	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_settings"
	"kaijuengine.com/matrix"
)

func TestTransformNumbers(t *testing.T) {
	for _, text := range []string{"", "-", "1e", "2px", "NaN", "Inf", "-Infinity", "1,2.3", "1,,2", "1e40"} {
		if _, ok := parseTransform(text); ok {
			t.Errorf("accepted %q", text)
		}
	}
	for text, want := range map[string]matrix.Float{"0": 0, " -2.5 ": -2.5, "1e-3": 0.001, "1,5": 1.5, "-1,2e2": -120} {
		if got, ok := parseTransform(text); !ok || got != want {
			t.Errorf("%q parsed as %v %v", text, got, ok)
		}
	}
}

func TestDetailsSelectionPasteAndReset(t *testing.T) {
	w, ed := newStagePanelWorkspace(t)
	m := w.stageView.Manager()
	d := &w.detailsUI
	d.workspace = weak.Make(w)
	a := m.AddEntity("A", matrix.Vec3One())
	child := m.AddEntity("Child", matrix.Vec3Zero())
	m.SetEntityParent(child, a)
	childLocal := child.Transform.Position()
	b := m.AddEntity("B", matrix.NewVec3(2, 3, 4))
	a.Transform.SetRotation(matrix.NewVec3(0, 30, 0))
	b.Transform.SetScale(matrix.NewVec3(2, 3, 4))
	m.SelectEntity(child)
	m.SelectEntity(a)
	m.SelectEntity(b)
	opts := d.attributeOptions("entityPosition")
	if opts[0].Label != "Copy position from B" {
		t.Fatal(opts[0].Label)
	}
	opts[0].Call()
	if d.copiedAttribute != b.Transform.Position() {
		t.Fatal("wrong copy source")
	}
	d.attributeOptions("entityPosition")[1].Call()
	if a.Transform.Position() != b.Transform.Position() || child.Transform.Position() != childLocal {
		t.Fatal("paste did not respect selected roots")
	}
	ed.history.Undo()
	if a.Transform.Position() != matrix.Vec3One() {
		t.Fatal("undo paste")
	}
	beforeRotation := a.Transform.Rotation()
	d.resetAllTransforms()
	if undo, _ := ed.history.HistoryLabels(); undo != "Reset Transform" {
		t.Fatal(undo)
	}
	if a.Transform.Position() != matrix.Vec3Zero() || b.Transform.Position() != matrix.Vec3Zero() || a.Transform.Rotation() != matrix.Vec3Zero() || b.Transform.Scale() != matrix.Vec3One() || child.Transform.Position() != childLocal {
		t.Fatal("reset did not respect selected roots")
	}
	ed.history.Undo()
	if a.Transform.Position() != matrix.Vec3One() || b.Transform.Position() != matrix.NewVec3(2, 3, 4) || a.Transform.Rotation() != beforeRotation || b.Transform.Scale() != matrix.NewVec3(2, 3, 4) {
		t.Fatal("reset should undo in a single step")
	}
	ed.history.Redo()
	if b.Transform.Scale() != matrix.Vec3One() {
		t.Fatal("redo reset")
	}
	d.pinned = b
	d.editTransform(transformHistoryTypeScale, func(matrix.Vec3) matrix.Vec3 { return matrix.NewVec3(2, 2, 2) })
	if a.Transform.Scale() != matrix.Vec3One() || b.Transform.Scale().X() != 2 {
		t.Fatal("pinned edit changed selection")
	}
}

func (e *propertyEditor) Actions() *editor_action.Service     { return editor_action.NewService() }
func (e *propertyEditor) Settings() *editor_settings.Settings { return &editor_settings.Settings{} }

func TestHierarchyChildMenu(t *testing.T) {
	w, ed := newHierarchyWorkspace(t)
	m := w.stageView.Manager()
	parent := m.AddEntity("Parent", matrix.NewVec3(1, 2, 3))
	parent.Transform.SetScale(matrix.NewVec3(2, 3, 4))
	m.SelectEntity(parent)
	opts, _ := w.hierarchyUI.contextOptions(parent)
	if !opts[len(opts)-1].Destructive || opts[len(opts)-1].Label != "Delete" {
		t.Fatal("Delete should be last")
	}
	for _, opt := range opts {
		if opt.Label == "Create child" {
			opt.Call()
		}
	}
	child := m.LastSelected()
	if child == parent || child.Parent != &parent.Entity || child.Transform.Position() != matrix.Vec3Zero() || child.Transform.Scale() != matrix.Vec3One() {
		t.Fatal("expected selected child with identity local transform")
	}
	if undo, redo := ed.history.HistoryLabels(); undo != "Create Entity" || redo != "" {
		t.Fatal(undo, redo)
	}
	ed.history.Undo()
	if undo, redo := ed.history.HistoryLabels(); undo != "Selection" || redo != "Create Entity" {
		t.Fatal(undo, redo)
	}
	if !child.IsDeleted() || m.LastSelected() != parent {
		t.Fatal("undo creation should restore parent selection")
	}
	ed.history.Redo()
	if child.IsDeleted() || child.Parent != &parent.Entity || child.Transform.Scale() != matrix.Vec3One() {
		t.Fatal("redo creation")
	}
	m.SetEntityLocked(parent, true)
	opts, _ = w.hierarchyUI.contextOptions(parent)
	if len(opts) != 2 || opts[0].Label != "Copy entity ID" || opts[1].Label != "Copy hierarchy path" {
		t.Fatal("locked row exposed editing actions")
	}
}
