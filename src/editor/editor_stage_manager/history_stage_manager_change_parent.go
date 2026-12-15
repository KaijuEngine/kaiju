/******************************************************************************/
/* history_stage_manager_change_parent.go                                     */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package editor_stage_manager

import (
	"kaijuengine.com/platform/profiler/tracing"
)

type changeParentHistory struct {
	m          *StageManager
	e          *StageEntity
	prevParent *StageEntity
	nextParent *StageEntity
	prevBefore *StageEntity
	nextBefore *StageEntity
}

func (h *changeParentHistory) Redo() {
	defer tracing.NewRegion("changeParentHistory.Redo").End()
	h.m.PlaceEntityBefore(h.e, h.nextParent, h.nextBefore)
}

func (h *changeParentHistory) Undo() {
	defer tracing.NewRegion("changeParentHistory.Undo").End()
	h.m.PlaceEntityBefore(h.e, h.prevParent, h.prevBefore)
}

func (h *changeParentHistory) Delete() {}
func (h *changeParentHistory) Exit()   {}
