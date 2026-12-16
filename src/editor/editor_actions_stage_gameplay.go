package editor

import (
	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_workspace/stage_workspace"
)

const (
	ActionStageSpawnPatrol editor_action.ActionID = "stage.spawnPatrol"
	ActionStageSpawnCover  editor_action.ActionID = "stage.spawnCover"
	ActionStageSpawnPickup editor_action.ActionID = "stage.spawnPickup"
)

func init() {
	registerEditorActionProvider(registerStageGameplayActions)
}

func registerStageGameplayActions(ed *Editor, mustRegister editorActionRegistrar) {
	for _, item := range []struct {
		id                editor_action.ActionID
		name, description string
	}{
		{ActionStageSpawnPatrol, "Patrol", "Create a guard with two editable waypoint children."},
		{ActionStageSpawnCover, "Cover", "Create a cover footprint that blocks movement and sight."},
		{ActionStageSpawnPickup, "Pickup", "Create a pickup with an editable item kind and trigger radius."},
	} {
		mustRegister(editor_action.Definition{
			ID: item.id, Label: "Spawn " + item.name, Description: item.description,
			Category: "Stage", Tags: []string{"gameplay", "waypoint", "guard", "item"}, Visible: true,
			RequiredWorkspace: stage_workspace.ID, UndoPolicy: editor_action.UndoPolicyManaged,
		}, func(_ editor_action.Context, _ editor_action.Request) editor_action.Result {
			e, ok := ed.StageWorkspace().CreateNewGameplay(item.name)
			if !ok {
				return editor_action.Failure("cannot create " + item.name)
			}
			return stageResult("created "+item.name, e, ed.stageView.Manager().Selection())
		}, ed.stageCanRun)
	}
}
