/******************************************************************************/
/* history_stage_workspace_details_transform.go                               */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package stage_workspace

import (
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/matrix"
)

type transformHistoryType = int

const (
	transformHistoryTypePosition = transformHistoryType(iota)
	transformHistoryTypeRotation
	transformHistoryTypeScale
)

type detailTransformHistory struct {
	manager       *editor_stage_manager.StageManager
	entities      []*editor_stage_manager.StageEntity
	transformType transformHistoryType
	prevValues    []matrix.Vec3
	nextValues    []matrix.Vec3
}

func (h *detailTransformHistory) Redo() {
	h.apply(h.nextValues)
}

func (h *detailTransformHistory) Undo() {
	h.apply(h.prevValues)
}

func (h *detailTransformHistory) apply(values []matrix.Vec3) {
	for i, e := range h.entities {
		switch h.transformType {
		case transformHistoryTypePosition:
			e.Transform.SetPosition(values[i])
		case transformHistoryTypeRotation:
			e.Transform.SetRotation(values[i])
		case transformHistoryTypeScale:
			e.Transform.SetScale(values[i])
		}
	}
	h.manager.OnTransformsChanged.Execute()
}

func (h *detailTransformHistory) Delete() {}
func (h *detailTransformHistory) Exit()   {}
