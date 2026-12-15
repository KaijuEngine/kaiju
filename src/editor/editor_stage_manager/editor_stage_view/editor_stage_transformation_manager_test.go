/******************************************************************************/
/* editor_stage_transformation_manager_test.go                                */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package editor_stage_view

import (
	"testing"

	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/editor/memento"
	"kaijuengine.com/editor/project"
	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
)

func newTransformTestView() *StageView {
	view := &StageView{}
	tm := &view.transformMan
	tm.trackSelection(&view.manager)
	tm.RefreshToolVisibility()
	return view
}

func TestTransformToolsPersistAcrossSelections(t *testing.T) {
	view := newTransformTestView()
	tm := &view.transformMan
	check := func(mode, visible ToolState) {
		t.Helper()
		if got := view.TransformToolState(); got != mode {
			t.Fatalf("active tool = %d, want %d", got, mode)
		}
		if got, _ := tm.target(); got != visible {
			t.Fatalf("expected only gizmo %d to be visible with tool %d", visible, mode)
		}
	}
	first, second := &editor_stage_manager.StageEntity{}, &editor_stage_manager.StageEntity{}
	for _, mode := range []ToolState{ToolStateMove, ToolStateRotate, ToolStateScale, ToolStateUnified} {
		if !view.EnableTransformTool(mode) {
			t.Fatalf("could not choose tool %d without a selection", mode)
		}
		check(mode, ToolStateNone)
		view.manager.SelectEntity(first)
		check(mode, mode)
		view.manager.ClearSelection()
		check(mode, ToolStateNone)
		view.manager.SelectEntity(second)
		check(mode, mode)
		view.EnableTransformTool(ToolStateNone)
		check(ToolStateNone, ToolStateNone)
		view.manager.ClearSelection()
		view.EnableTransformTool(mode)
		view.EnableTransformTool(mode)
		check(ToolStateNone, ToolStateNone)
	}
}

func TestDuplicateSelectionPreservesScaleTool(t *testing.T) {
	view := newTransformTestView()
	view.host = engine.NewHost("duplicate-test", nil, nil)
	history := &memento.History{}
	history.Initialize(8)
	view.manager.Initialize(view.host, history, nil)
	original := view.manager.AddEntityWithId("original", "Original", matrix.Vec3Zero())
	view.manager.SelectEntity(original)
	view.EnableTransformTool(ToolStateScale)
	view.DuplicateSelected(&project.Project{})
	if !view.manager.HasSelection() || view.manager.LastSelected() == original {
		t.Fatal("expected the duplicate to be selected")
	}
	if mode, _ := view.transformMan.target(); view.TransformToolState() != ToolStateScale || mode != ToolStateScale {
		t.Fatal("expected Scale to remain active on the duplicate")
	}
}

func TestTransformGizmoFollowsLastSelectionAndHistory(t *testing.T) {
	view := newTransformTestView()
	tm := &view.transformMan
	view.EnableTransformTool(ToolStateRotate)
	first, second := &editor_stage_manager.StageEntity{}, &editor_stage_manager.StageEntity{}
	first.Transform.SetupRawTransform()
	second.Transform.SetupRawTransform()
	first.Transform.SetPosition(matrix.NewVec3(5, 0, 0))
	second.Transform.SetParent(&first.Transform)
	second.Transform.SetPosition(matrix.NewVec3(2, 0, 0))
	check := func(want matrix.Vec3) {
		t.Helper()
		mode, point := tm.target()
		if mode != ToolStateRotate || point != want {
			t.Fatalf("expected only the Rotate gizmo at %v, got center %v", want, point)
		}
	}
	view.manager.SelectEntity(first)
	view.manager.SelectEntity(second)
	check(second.Transform.WorldPosition())
	view.manager.DeselectEntity(second)
	check(first.Transform.WorldPosition())
	tm.setupMemento()
	tm.memento.to[0].position = matrix.NewVec3(8, 0, 0)
	tm.memento.Redo()
	check(tm.memento.to[0].position)
	tm.memento.Undo()
	check(tm.memento.from[0].position)
}
