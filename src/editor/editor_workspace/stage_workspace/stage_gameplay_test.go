package stage_workspace

import (
	"testing"

	"kaijuengine.com/editor/editor_stage_manager/editor_stage_view"
	"kaijuengine.com/editor/project"
	"kaijuengine.com/engine"
	physics "kaijuengine.com/engine_entity_data/engine_entity_data_physics"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

type referenceEditor struct {
	propertyEditor
	project project.Project
}

func (e *referenceEditor) Project() *project.Project { return &e.project }

func TestFitSelectionUndoRedo(t *testing.T) {
	ed := &referenceEditor{}
	ed.history.Initialize(20)
	ed.project.LoadBuiltInBindings()
	w := &StageWorkspace{ed: ed, stageView: &editor_stage_view.StageView{}}
	w.Host = engine.NewHost("fit history", nil, nil)
	m := w.stageView.Manager()
	m.Initialize(w.Host, ed.History(), nil)
	if err := w.FitSelection(); err == nil {
		t.Fatal("expected selection error")
	}
	target := m.AddEntity("Counter", matrix.Vec3Zero())
	target.StageData.Description.Mesh = string(rendering.PrimitiveMeshTexturableCube)
	m.SelectEntity(target)
	if err := w.FitSelection(); err != nil {
		t.Fatal(err)
	}
	key := physics.BindingKey()
	if err := w.FitSelection(); err == nil {
		t.Fatal("overwrote an existing box collider")
	}
	ed.history.Undo()
	if len(target.DataBindingsByKey(key)) != 0 {
		t.Fatal("undo retained box collider")
	}
	ed.history.Redo()
	if len(target.DataBindingsByKey(key)) != 1 || target.DataBindingsByKey(key)[0].FieldValueByName("Extent") != (matrix.Vec3{.5, .5, .5}) {
		t.Fatal("redo did not restore box collider")
	}
}

func TestStageReferenceSelectionUndoRedo(t *testing.T) {
	ed := &referenceEditor{}
	ed.history.Initialize(20)
	ed.project.LoadBuiltInBindings()
	w := &StageWorkspace{ed: ed, stageView: &editor_stage_view.StageView{}}
	w.Host = engine.NewHost("reference history", nil, nil)
	m := w.stageView.Manager()
	m.Initialize(w.Host, ed.History(), nil)
	target := m.AddEntity("Player", matrix.Vec3Zero())
	m.SelectEntity(target)
	link, ok := w.CreateStageReference()
	if !ok || len(m.Selection()) != 1 || m.Selection()[0] != link {
		t.Fatal("reference creation failed")
	}
	target.SetName("Renamed")
	check := func() {
		s := m.Snapshot()
		report := project.CheckStageReferences(s.ToMinimized())
		ids := report.Roles["Player"]
		if !report.Valid || len(ids) != 1 || string(ids[0]) != target.StageData.Description.Id {
			t.Fatal(report)
		}
	}
	check()
	ed.history.Undo()
	if len(m.List()) != 1 || m.List()[0] != target {
		t.Fatal("undo failed")
	}
	ed.history.Redo()
	check()
}
