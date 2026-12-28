/******************************************************************************/
/* editor_stage_transformation_manager.go                                     */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package editor_stage_view

import (
	"slices"
	"weak"

	"kaijuengine.com/editor/editor_settings"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/editor/editor_stage_manager/data_binding_renderer"
	"kaijuengine.com/editor/editor_stage_manager/editor_stage_view/transform_tools"
	"kaijuengine.com/editor/memento"
	"kaijuengine.com/editor/project"
	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/profiler/tracing"
)

type ToolState = transform_tools.ToolState

const (
	ToolStateNone    = transform_tools.ToolStateNone
	ToolStateMove    = transform_tools.ToolStateMove
	ToolStateRotate  = transform_tools.ToolStateRotate
	ToolStateScale   = transform_tools.ToolStateScale
	ToolStateUnified = transform_tools.ToolStateUnified
)

type TransformationManager struct {
	view                     weak.Pointer[StageView]
	gizmo                    transform_tools.TransformGizmo
	manager                  *editor_stage_manager.StageManager
	history                  *memento.History
	memento                  *transformHistory
	currentTool              ToolState
	scaleBasis               matrix.Quaternion
	duplicating, duplicateTx bool
	cycleClick               bool
	press                    matrix.Vec2
}

func (t *TransformationManager) IsBusy() bool { return t.gizmo.Busy() }

// LocalAxes is a viewport preference, never part of a saved Stage.
func (v *StageView) LocalAxes() bool { return v.transformMan.gizmo.LocalAxes }

func (v *StageView) SetLocalAxes(local bool) bool {
	t := &v.transformMan
	if t.IsBusy() || v.transformTool.IsActive() || v.vertexSnap.IsBusy() || v.toolOwner != nil {
		return false
	}
	if t.gizmo.LocalAxes != local {
		t.gizmo.LocalAxes = local
		t.RefreshToolVisibility()
	}
	return true
}

func (t *TransformationManager) Initialize(view *StageView, history *memento.History, settings *editor_settings.Settings) {
	t.view = weak.Make(view)
	t.history = history
	t.gizmo.Initialize(view.host, view, settings)
	t.trackSelection(&view.manager)
}

func (t *TransformationManager) trackSelection(manager *editor_stage_manager.StageManager) {
	t.manager = manager
	refresh := func(*editor_stage_manager.StageEntity) {
		if !t.duplicating {
			t.gizmo.ResetPivot()
			t.RefreshToolVisibility()
		}
	}
	manager.OnEntitySelected.Add(refresh)
	manager.OnEntityDeselected.Add(refresh)
}

func (t *TransformationManager) target() (ToolState, matrix.Vec3) {
	if t.currentTool != ToolStateNone && t.manager != nil && t.manager.HasSelection() {
		pos := t.manager.LastSelected().Transform.WorldPosition()
		if !pos.IsNaN() && !pos.IsInf(0) {
			return t.currentTool, pos
		}
	}
	return ToolStateNone, matrix.Vec3Zero()
}

func (t *TransformationManager) RefreshToolVisibility() {
	t.suspend()
	t.drawIdle()
}

func (t *TransformationManager) suspend() {
	if t.gizmo.Busy() {
		t.cancel()
	}
	t.gizmo.Hide()
}

func (t *TransformationManager) drawIdle() {
	mode, pos := t.target()
	if v := t.view.Value(); v != nil && v.open && mode != ToolStateNone && !t.gizmo.Busy() {
		t.gizmo.Update(mode, pos, false)
	}
}

func (t *TransformationManager) Update(host *engine.Host, proj *project.Project) (consumed bool) {
	mode, pos := t.target()
	if mode == ToolStateNone {
		return
	}
	edit := t.gizmo.Update(mode, pos, true)
	// A handle can begin and finish in one update. Don't also pick through it.
	consumed = edit.ConsumedPress || t.gizmo.Busy()
	if edit.Start {
		t.press = host.Window.Mouse.ScreenPosition()
		t.cycleClick = !edit.Duplicate && !host.Window.Keyboard.HasModifier()
		if edit.Duplicate && proj != nil && !t.history.IsInTransaction() {
			t.history.BeginTransaction()
			t.duplicateTx = true
			t.duplicating = true
			t.manager.DuplicateSelectionInPlace(proj)
			t.duplicating = false
		}
		t.setupMemento()
	}
	if t.cycleClick && (host.Window.Mouse.ScreenPosition() != t.press || host.Window.Mouse.Scrolled() || host.Window.Keyboard.HasModifier()) {
		t.cycleClick = false
	}
	if edit.Cancel {
		t.cancel()
		return
	}
	if t.memento == nil || edit.Rotation.IsZero() {
		return
	}
	t.apply(edit)
	if edit.Commit {
		h := t.memento
		t.setMemento(nil)
		changed := !slices.Equal(h.from, h.to)
		if changed {
			t.history.Add(h)
		}
		if t.duplicateTx {
			t.history.CommitTransaction()
			t.duplicateTx = false
		}
		h.refit()
		t.drawIdle()
		// A handle can appear under the pointer after the first pick.
		// Only a stationary, unmodified release may continue the cycle.
		if !changed && t.cycleClick && host.Window.Cursor.Released() {
			if v := t.view.Value(); v != nil {
				v.stagePicking.repeatUnderGizmo()
			}
		}
	}
	return consumed
}

func (t *TransformationManager) cancel() {
	if h := t.memento; h != nil {
		t.setMemento(nil)
		h.apply(h.from)
		h.refit()
	}
	if t.duplicateTx {
		t.duplicateTx = false
		t.duplicating = true
		t.history.RollbackTransaction()
		t.duplicating = false
	}
}

func (t *TransformationManager) EnableToolState(state ToolState) bool {
	if state > ToolStateUnified {
		return false
	}
	if t.currentTool == state {
		state = ToolStateNone
	}
	t.currentTool = state
	t.RefreshToolVisibility()
	return true
}

// Map world-axis scale factors onto the entity's local basis. The length
// of each stretched basis vector is the representable scale in a TRS
// transform (a general nonuniform world scale would also require shear).
func gizmoScale(rotation matrix.Quaternion, factors matrix.Vec3) matrix.Vec3 {
	if factors.X() == factors.Y() && factors.Y() == factors.Z() {
		return factors
	}
	var out matrix.Vec3
	for i := range 3 {
		var axis matrix.Vec3
		axis[i] = 1
		out[i] = rotation.MultiplyVec3(axis).Multiply(factors).Length()
	}
	return out
}

func (t *TransformationManager) apply(edit transform_tools.GizmoEdit) {
	h := t.memento
	inverse := t.scaleBasis
	inverse.Conjugate()
	for i, initial := range h.from {
		next := initial
		q := matrix.QuaternionFromEuler(initial.rotation)
		if edit.Rotation != matrix.QuaternionIdentity() {
			next.rotation = edit.Rotation.Multiply(q).Normal().ToEuler()
		}
		if edit.Scale != matrix.Vec3One() {
			next.scale = initial.scale.Multiply(gizmoScale(inverse.Multiply(q), edit.Scale))
		}
		if edit.Scale != matrix.Vec3One() || edit.Rotation != matrix.QuaternionIdentity() {
			offset := initial.position.Subtract(edit.Pivot)
			if edit.Scale != matrix.Vec3One() {
				offset = t.scaleBasis.MultiplyVec3(inverse.MultiplyVec3(offset).Multiply(edit.Scale))
			}
			next.position = edit.Pivot.Add(edit.Rotation.MultiplyVec3(offset))
		}
		next.position.AddAssign(edit.Delta)
		h.to[i] = next
	}
	h.apply(h.to)
}

func (t *TransformationManager) setMemento(h *transformHistory) {
	t.memento = h
	if v := t.view.Value(); v != nil {
		v.syncTransformAA()
	}
}

func (t *TransformationManager) setupMemento() {
	defer tracing.NewRegion("TransformationManager.setupMemento").End()
	t.scaleBasis = t.gizmo.Basis()
	if t.scaleBasis.IsZero() {
		t.scaleBasis = matrix.QuaternionIdentity()
	}
	sel := t.manager.HierarchyRespectiveSelection()
	t.setMemento(&transformHistory{tman: t, entities: sel})
	t.memento.from = make([]transformHistoryPRS, len(sel))
	t.memento.to = make([]transformHistoryPRS, len(sel))
	t.memento.local = make([]transformHistoryPRS, len(sel))
	for i := range sel {
		tr := &sel[i].Transform
		t.memento.local[i] = transformHistoryPRS{tr.LocalPosition(), tr.Rotation(), tr.Scale()}
		t.memento.from[i].position = sel[i].Transform.WorldPosition()
		t.memento.from[i].rotation = sel[i].Transform.WorldRotation()
		// Multipliers operate on the signed local scale even when the
		// selected root is the child of a scaled or rotated parent.
		t.memento.from[i].scale = tr.Scale()
		t.memento.to[i] = t.memento.from[i]
	}
}

func (t *TransformationManager) updateDataBindings(entities []*editor_stage_manager.StageEntity) {
	view := t.view.Value()
	if view == nil {
		return
	}
	host := weak.Make(view.host)
	for _, entity := range entities {
		for _, db := range entity.DataBindings() {
			data_binding_renderer.Updated(db, host, entity)
		}
	}
}
