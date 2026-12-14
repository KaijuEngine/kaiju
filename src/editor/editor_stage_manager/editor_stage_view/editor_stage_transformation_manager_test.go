/******************************************************************************/
/* editor_stage_transformation_manager_test.go                                */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package editor_stage_view

import (
	"reflect"
	"testing"
	"unsafe"

	"kaijuengine.com/editor/editor_controls"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/editor/memento"
	"kaijuengine.com/editor/project"
	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
)

func newTransformTestView() *StageView {
	view := &StageView{}
	tm := &view.transformMan
	seedTransformationManagerDrawInstances(tm)
	tm.trackSelection(&view.manager)
	tm.cameraModeChanged(editor_controls.EditorCameraMode3d)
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
		if translationArrowDraw(tm, 0).IsInView() != (visible == ToolStateMove) ||
			rotationCircleDraw(tm, 0).IsInView() != (visible == ToolStateRotate) ||
			scalingBoxDraw(tm, 0).IsInView() != (visible == ToolStateScale) {
			t.Fatalf("expected only gizmo %d to be visible with tool %d", visible, mode)
		}
	}
	first, second := &editor_stage_manager.StageEntity{}, &editor_stage_manager.StageEntity{}
	for _, mode := range []ToolState{ToolStateMove, ToolStateRotate, ToolStateScale} {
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
	if view.TransformToolState() != ToolStateScale || !scalingBoxDraw(&view.transformMan, 0).IsInView() {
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
		circle := rotationToolArrayField(tm, "circles").Index(0).FieldByName("hitCircle")
		point := circle.FieldByName("Point")
		if !point.Equal(reflect.ValueOf(want)) || !rotationCircleDraw(tm, 0).IsInView() || translationArrowDraw(tm, 0).IsInView() {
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

func TestTransformationManagerRefreshToolVisibilityKeepsOnlyCurrentToolVisible(t *testing.T) {
	tm := TransformationManager{currentTool: ToolStateMove, manager: &editor_stage_manager.StageManager{}}
	tm.manager.SelectEntity(&editor_stage_manager.StageEntity{})
	seedTransformationManagerDrawInstances(&tm)
	setToolVisible(&tm.translateTool, true)
	setToolVisible(&tm.rotationTool, true)
	setToolVisible(&tm.scalingTool, true)
	activateTransformationManagerDrawInstances(&tm)

	tm.RefreshToolVisibility()

	if !translationArrowDraw(&tm, 0).IsInView() {
		t.Fatal("expected translation gizmo to stay visible")
	}
	if rotationCircleDraw(&tm, 0).IsInView() {
		t.Fatal("expected stale rotation gizmo to be hidden")
	}
	if scalingShaftDraw(&tm, 0).IsInView() {
		t.Fatal("expected stale scale gizmo to be hidden")
	}
}

func seedTransformationManagerDrawInstances(tm *TransformationManager) {
	for i := range 3 {
		setTranslationArrowDraw(tm, i, newTransformVisibilityTestDraw())
		setTranslationPlaneDraw(tm, i, newTransformVisibilityTestDraw())
		setRotationCircleDraw(tm, i, newTransformVisibilityTestDraw())
		setScalingShaftDraw(tm, i, newTransformVisibilityTestDraw())
		setScalingBoxDraw(tm, i, newTransformVisibilityTestDraw())
	}
}

func activateTransformationManagerDrawInstances(tm *TransformationManager) {
	for i := range 3 {
		translationArrowDraw(tm, i).Activate()
		translationPlaneDraw(tm, i).Activate()
		rotationCircleDraw(tm, i).Activate()
		scalingShaftDraw(tm, i).Activate()
		scalingBoxDraw(tm, i).Activate()
	}
}

func newTransformVisibilityTestDraw() rendering.DrawInstance {
	return shader_data_registry.Create("unlit")
}

func setToolVisible(tool any, visible bool) {
	setUnexportedField(reflect.ValueOf(tool).Elem().
		FieldByName("TransformGizmo").FieldByName("visible"), visible)
}

func setTranslationArrowDraw(tm *TransformationManager, index int, draw rendering.DrawInstance) {
	setUnexportedField(translationToolArrayField(tm, "arrows").Index(index).FieldByName("shaderData"), draw)
}

func setTranslationPlaneDraw(tm *TransformationManager, index int, draw rendering.DrawInstance) {
	setUnexportedField(translationToolArrayField(tm, "planes").Index(index).FieldByName("shaderData"), draw)
}

func setRotationCircleDraw(tm *TransformationManager, index int, draw rendering.DrawInstance) {
	setUnexportedField(rotationToolArrayField(tm, "circles").Index(index).FieldByName("shaderData"), draw)
}

func setScalingShaftDraw(tm *TransformationManager, index int, draw rendering.DrawInstance) {
	setUnexportedField(scalingToolArrayField(tm, "boxes").Index(index).FieldByName("shaftShaderData"), draw)
}

func setScalingBoxDraw(tm *TransformationManager, index int, draw rendering.DrawInstance) {
	setUnexportedField(scalingToolArrayField(tm, "boxes").Index(index).FieldByName("boxShaderData"), draw)
}

func translationArrowDraw(tm *TransformationManager, index int) rendering.DrawInstance {
	return drawInstanceFromField(translationToolArrayField(tm, "arrows").Index(index).FieldByName("shaderData"))
}

func translationPlaneDraw(tm *TransformationManager, index int) rendering.DrawInstance {
	return drawInstanceFromField(translationToolArrayField(tm, "planes").Index(index).FieldByName("shaderData"))
}

func rotationCircleDraw(tm *TransformationManager, index int) rendering.DrawInstance {
	return drawInstanceFromField(rotationToolArrayField(tm, "circles").Index(index).FieldByName("shaderData"))
}

func scalingShaftDraw(tm *TransformationManager, index int) rendering.DrawInstance {
	return drawInstanceFromField(scalingToolArrayField(tm, "boxes").Index(index).FieldByName("shaftShaderData"))
}

func scalingBoxDraw(tm *TransformationManager, index int) rendering.DrawInstance {
	return drawInstanceFromField(scalingToolArrayField(tm, "boxes").Index(index).FieldByName("boxShaderData"))
}

func translationToolArrayField(tm *TransformationManager, name string) reflect.Value {
	return reflect.ValueOf(&tm.translateTool).Elem().FieldByName(name)
}

func rotationToolArrayField(tm *TransformationManager, name string) reflect.Value {
	return reflect.ValueOf(&tm.rotationTool).Elem().FieldByName(name)
}

func scalingToolArrayField(tm *TransformationManager, name string) reflect.Value {
	return reflect.ValueOf(&tm.scalingTool).Elem().FieldByName(name)
}

func setUnexportedField(field reflect.Value, value any) {
	reflect.NewAt(field.Type(), unsafe.Pointer(field.UnsafeAddr())).
		Elem().Set(reflect.ValueOf(value))
}

func drawInstanceFromField(field reflect.Value) rendering.DrawInstance {
	return reflect.NewAt(field.Type(), unsafe.Pointer(field.UnsafeAddr())).
		Elem().Interface().(rendering.DrawInstance)
}
