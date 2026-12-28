/******************************************************************************/
/* history_transform.go                                                       */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package editor_stage_view

import (
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/profiler/tracing"
)

type transformHistory struct {
	tman     *TransformationManager
	entities []*editor_stage_manager.StageEntity
	from     []transformHistoryPRS
	to       []transformHistoryPRS
	local    []transformHistoryPRS
}

type transformHistoryPRS struct {
	position matrix.Vec3
	rotation matrix.Vec3
	scale    matrix.Vec3
}

func (h *transformHistory) HistoryLabel() string {
	for i, from := range h.from {
		to := h.to[i]
		switch {
		case from.scale != to.scale:
			return "Scale Entity"
		case from.rotation != to.rotation:
			return "Rotate Entity"
		case from.position != to.position:
			return "Move Entity"
		}
	}
	return "Transform"
}

func (h *transformHistory) Redo() {
	defer tracing.NewRegion("transformHistory.Redo").End()
	h.apply(h.to)
	h.refit()
	h.tman.RefreshToolVisibility()
	h.tman.manager.OnTransformsChanged.Execute()
}

func (h *transformHistory) Undo() {
	defer tracing.NewRegion("transformHistory.Undo").End()
	h.apply(h.from)
	h.refit()
	h.tman.RefreshToolVisibility()
	h.tman.manager.OnTransformsChanged.Execute()
}

func (h *transformHistory) refit() {
	for _, e := range h.entities {
		h.tman.manager.RefitBVH(e)
	}
}

func (h *transformHistory) apply(values []transformHistoryPRS) {
	for i, e := range h.entities {
		next := values[i]
		// Round-tripping through a parent's world matrix can lose a
		// mirrored scale or a full turn. Preserve untouched components and
		// restore the exact local values on cancel or undo.
		initial, local := h.from[i], h.local[i]
		if next.position == initial.position {
			e.Transform.SetLocalPosition(local.position)
		} else {
			e.Transform.SetWorldPosition(next.position)
		}
		if next.rotation == initial.rotation {
			e.Transform.SetRotation(local.rotation)
		} else {
			e.Transform.SetWorldRotation(next.rotation)
		}
		e.Transform.SetScale(next.scale)
	}
	h.tman.updateDataBindings(h.entities)
}

func (h *transformHistory) Delete() {}
func (h *transformHistory) Exit()   {}
