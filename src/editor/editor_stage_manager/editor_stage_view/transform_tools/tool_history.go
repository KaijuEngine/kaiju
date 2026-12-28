/******************************************************************************/
/* tool_history.go                                                            */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package transform_tools

import (
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/profiler/tracing"
)

type toolHistory struct {
	stage    StageInterface
	entities []*editor_stage_manager.StageEntity
	from     []matrix.Vec3
	to       []matrix.Vec3
	state    ToolState
}

func (h *toolHistory) HistoryLabel() string {
	switch h.state {
	case ToolStateMove:
		return "Move Entity"
	case ToolStateRotate:
		return "Rotate Entity"
	case ToolStateScale:
		return "Scale Entity"
	}
	return "Transform"
}

func (h *toolHistory) Redo() {
	defer tracing.NewRegion("toolHistory.Redo").End()
	for i, e := range h.entities {
		switch h.state {
		case ToolStateMove:
			e.Transform.SetWorldPosition(h.to[i])
		case ToolStateRotate:
			e.Transform.SetWorldRotation(h.to[i])
		case ToolStateScale:
			e.Transform.SetWorldScale(h.to[i])
		}
	}
	for _, e := range h.entities {
		h.stage.Manager().RefitBVH(e)
	}
	h.stage.Manager().OnTransformsChanged.Execute()
}

func (h *toolHistory) Undo() {
	defer tracing.NewRegion("toolHistory.Undo").End()
	for i, e := range h.entities {
		switch h.state {
		case ToolStateMove:
			e.Transform.SetWorldPosition(h.from[i])
		case ToolStateRotate:
			e.Transform.SetWorldRotation(h.from[i])
		case ToolStateScale:
			e.Transform.SetWorldScale(h.from[i])
		}
	}
	for _, e := range h.entities {
		h.stage.Manager().RefitBVH(e)
	}
	h.stage.Manager().OnTransformsChanged.Execute()
}

func (h *toolHistory) Delete() {}
func (h *toolHistory) Exit()   {}
