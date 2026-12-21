/******************************************************************************/
/* history_stage_workspace_detach_entity_data.go                              */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package stage_workspace

import (
	"slices"
	"weak"

	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/editor/editor_stage_manager/data_binding_renderer"
	"kaijuengine.com/platform/profiler/tracing"
)

type EntityDataDetachHistory struct {
	DetailsWorkspace *WorkspaceDetailsUI
	Entity           *editor_stage_manager.StageEntity
	Data             *entity_data_binding.EntityDataEntry
	index            int
}

func (h *EntityDataDetachHistory) Redo() {
	defer tracing.NewRegion("EntityDataDetachHistory.Redo").End()
	h.index = slices.Index(h.Entity.DataBindings(), h.Data)
	h.Entity.DetachDataBinding(h.Data)
	w := h.DetailsWorkspace.workspace.Value()
	data_binding_renderer.Detatched(h.Data, weak.Make(w.Host), w.stageView.Manager(), h.Entity)
	h.DetailsWorkspace.entitySelected(h.Entity)
}

func (h *EntityDataDetachHistory) Undo() {
	defer tracing.NewRegion("EntityDataDetachHistory.Undo").End()
	w := h.DetailsWorkspace.workspace.Value()
	h.Data.Refresh(w.ed.Project().EntityDataBinding)
	h.Entity.InsertDataBinding(h.index, h.Data)
	data_binding_renderer.Attached(h.Data, weak.Make(w.Host), w.stageView.Manager(), h.Entity)
	h.DetailsWorkspace.entitySelected(h.Entity)
}

func (h *EntityDataDetachHistory) Delete() {}
func (h *EntityDataDetachHistory) Exit()   {}
