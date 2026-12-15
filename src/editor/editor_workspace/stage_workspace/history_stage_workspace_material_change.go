/******************************************************************************/
/* history_stage_workspace_material_change.go                                 */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package stage_workspace

import (
	"errors"
	"log/slog"

	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/engine/stages"
)

// ApplyStudioMaterial uses the stage selection, independent of a pinned inspector.
// This changes the open stage through its normal undo history, without saving it.
func (w *StageWorkspace) ApplyStudioMaterial(id string) error {
	selection := w.stageView.Manager().Selection()
	if len(selection) != 1 || selection[0].StageData.Mesh == nil {
		return errors.New("Select one mesh in Stage first")
	}
	e := selection[0]
	if e.StageData.PendingMaterialChange {
		return errors.New("A material change is already in progress")
	}
	if e.StageData.Description.Material == id {
		return nil
	}
	h := &detailsMaterialChangeHistory{
		workspace: w, entity: e, fromMaterialId: e.StageData.Description.Material, toMaterialId: id,
		fromTextureIds: cloneTextureIDs(e.StageData.Description.Textures),
		fromShader:     stages.DescribeShaderData(e.StageData.ShaderData),
	}
	if !h.apply(id, nil) {
		return errors.New("Could not apply material to the selected mesh")
	}
	h.toTextureIds = cloneTextureIDs(e.StageData.Description.Textures)
	w.ed.History().Add(h)
	return nil
}

type detailsMaterialChangeHistory struct {
	workspace      *StageWorkspace
	detailsUI      *WorkspaceDetailsUI
	entity         *editor_stage_manager.StageEntity
	fromMaterialId string
	toMaterialId   string
	fromTextureIds []string
	fromShader     []stages.EntityDescriptionShaderDataField
	toTextureIds   []string
}

func (h *detailsMaterialChangeHistory) apply(materialId string, textureIds []string) bool {
	if h.workspace == nil || h.entity == nil {
		return false
	}
	if !h.workspace.setEntityMaterial(h.entity, materialId, textureIds) {
		return false
	}
	if materialId == h.fromMaterialId {
		restoreShaderValues(h.entity, h.fromShader)
	}
	if h.detailsUI != nil {
		h.detailsUI.setMaterialInputValue(materialId)
		h.detailsUI.reload()
	}
	return true
}

func restoreShaderValues(entity *editor_stage_manager.StageEntity, fields []stages.EntityDescriptionShaderDataField) {
	if len(fields) == 0 || entity.StageData.ShaderData == nil {
		return
	}
	if err := stages.ApplyShaderData(entity.StageData.ShaderData, fields); err != nil {
		slog.Warn("failed to restore shader values", "error", err)
	}
}

func (h *detailsMaterialChangeHistory) Redo() {
	h.apply(h.toMaterialId, h.toTextureIds)
}

func (h *detailsMaterialChangeHistory) Undo() {
	h.apply(h.fromMaterialId, h.fromTextureIds)
}

func (h *detailsMaterialChangeHistory) Delete() {}
func (h *detailsMaterialChangeHistory) Exit()   {}
