/******************************************************************************/
/* editor_actions_stage_texture.go                                            */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package editor

import (
	"strings"

	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_workspace/stage_workspace"
)

const (
	ActionStagePreviewTexture      editor_action.ActionID = "stage.previewTexture"
	ActionStageCloseTexturePreview editor_action.ActionID = "stage.closeTexturePreview"
)

type previewTextureActionArgs struct {
	ID string `json:"id"`
}

func init() {
	registerEditorActionProvider(registerStageTextureActions)
}

func registerStageTextureActions(ed *Editor, mustRegister editorActionRegistrar) {
	mustRegister(editor_action.Definition{
		ID:                ActionStagePreviewTexture,
		Label:             "Preview Texture",
		Description:       "Opens the read-only interactive texture preview modal in Stage.",
		Category:          "Stage",
		Tags:              []string{"texture", "preview", "image", "content"},
		Parameters:        []editor_action.Parameter{{Name: "id", Label: "Texture Asset ID", Type: "string", Required: true}},
		NewParams:         func() any { return &previewTextureActionArgs{} },
		UndoPolicy:        editor_action.UndoPolicyNone,
		Visible:           false,
		Unbindable:        true,
		RequiredWorkspace: stage_workspace.ID,
	}, ed.actionPreviewTexture, ed.stageCanRun)
	mustRegister(editor_action.Definition{
		ID:                ActionStageCloseTexturePreview,
		Label:             "Close Texture Preview",
		Description:       "Closes the Stage texture preview modal if it is open.",
		Category:          "Stage",
		Tags:              []string{"texture", "preview", "close"},
		UndoPolicy:        editor_action.UndoPolicyNone,
		Visible:           false,
		Unbindable:        true,
		RequiredWorkspace: stage_workspace.ID,
	}, ed.actionCloseTexturePreview, ed.stageCanRun)
}

func (ed *Editor) actionPreviewTexture(_ editor_action.Context, req editor_action.Request) editor_action.Result {
	args, ok := editor_action.Param[previewTextureActionArgs](req)
	if !ok {
		return editor_action.Failure("id is required")
	}
	id := strings.TrimSpace(args.ID)
	if id == "" {
		return editor_action.Failure("id is required")
	}
	if err := ed.StageWorkspace().PreviewTexture(id); err != nil {
		return editor_action.Failure(err.Error())
	}
	return editor_action.Success("opened texture preview")
}

func (ed *Editor) actionCloseTexturePreview(editor_action.Context, editor_action.Request) editor_action.Result {
	ed.StageWorkspace().CloseTexturePreview()
	return editor_action.Success("closed texture preview")
}
