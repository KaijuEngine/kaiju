package stage_workspace

import (
	"testing"
	"weak"

	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/editor/editor_stage_manager/data_binding_renderer"
	"kaijuengine.com/editor/editor_stage_manager/editor_stage_view"
	"kaijuengine.com/editor/project"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/encoding/pod"
	gameplay "kaijuengine.com/engine_entity_data/engine_entity_data_gameplay"
	"kaijuengine.com/matrix"
)

type referenceEditor struct {
	propertyEditor
	project project.Project
}

func (e *referenceEditor) Project() *project.Project { return &e.project }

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
	link, ok := w.CreateNewGameplay("Stage Reference")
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

func TestPatrolRouteUndoRedo(t *testing.T) {
	editor := &propertyEditor{}
	editor.history.Initialize(20)
	w := &StageWorkspace{ed: editor, stageView: &editor_stage_view.StageView{}}
	w.Host = engine.NewHost("patrol history", nil, nil)
	m := w.stageView.Manager()
	m.Initialize(w.Host, editor.History(), nil)
	editor.history.BeginTransaction()
	guard := m.AddEntity("Patrol", matrix.Vec3{5, 0, 4})
	key := pod.QualifiedNameForLayout(gameplay.Waypoint{})
	w.addPatrolRoute(guard, codegen.GeneratedTypeFromValue(key, gameplay.Waypoint{}))
	editor.history.CommitTransaction()
	editor.history.Undo()
	if len(m.List()) != 0 {
		t.Fatal("undo left part of the route behind")
	}
	editor.history.Redo()
	if len(m.List()) != 3 || len(guard.Children) != 2 {
		t.Fatal("redo failed to restore the hierarchy")
	}
	for i, e := range m.List()[1:] {
		d := e.DataBindingsByKey(key)[0]
		defer data_binding_renderer.Detatched(d, weak.Make(w.Host), m, e)
		if d.FieldValueByName("Order") != i+1 || e.Transform.WorldPosition() != (matrix.Vec3{matrix.Float(7 - 4*i), 0, 4}) {
			t.Fatalf("waypoint %d: order %v at %v", i, d.FieldValueByName("Order"), e.Transform.WorldPosition())
		}
	}
}
