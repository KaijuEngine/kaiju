/******************************************************************************/
/* history_stage_manager_attach_material.go                                   */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package editor_stage_manager

import (
	"log/slog"

	"kaijuengine.com/engine/stages"
)

type attachMaterialHistory struct {
	m          *StageManager
	e          *StageEntity
	fromMatId  string
	fromShader []stages.EntityDescriptionShaderDataField
	toMatId    string
}

func (h *attachMaterialHistory) Redo() {
	if mat, err := h.m.host.MaterialCache().Material(h.toMatId); err == nil {
		h.e.SetMaterial(mat, h.m)
	} else {
		slog.Error("the material wasn't found in the cache to redo, which is unexpected",
			"id", h.toMatId, "error", err)
	}
}

func (h *attachMaterialHistory) Undo() {
	if mat, err := h.m.host.MaterialCache().Material(h.fromMatId); err == nil {
		h.e.SetMaterial(mat, h.m)
		if err := stages.ApplyShaderData(h.e.StageData.ShaderData, h.fromShader); err != nil {
			slog.Warn("failed to restore material parameters", "error", err)
		}
	} else {
		slog.Error("failed to load previous material for undo",
			"id", h.fromMatId, "error", err)
	}
}

func (h *attachMaterialHistory) Delete() {}
func (h *attachMaterialHistory) Exit()   {}
