package editor

import (
	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_workspace/stage_workspace"
	"kaijuengine.com/editor/project"
)

const (
	ActionStageSpawnPatrol     editor_action.ActionID = "stage.spawnPatrol"
	ActionStageSpawnCover      editor_action.ActionID = "stage.spawnCover"
	ActionStageSpawnPickup     editor_action.ActionID = "stage.spawnPickup"
	ActionStageSpawnReference  editor_action.ActionID = "stage.spawnReference"
	ActionStageCheckReferences editor_action.ActionID = "stage.checkReferences"
)

func init() {
	registerEditorActionProvider(registerStageGameplayActions)
}

func registerStageGameplayActions(ed *Editor, mustRegister editorActionRegistrar) {
	mustRegister(editor_action.Definition{
		ID: ActionStageCheckReferences, Label: "Check Stage References",
		Description: "Check role assignments and select the first broken Stage Reference.",
		Category:    "Stage", Tags: []string{"references", "validate", "role"}, Visible: true,
		RequiredWorkspace: stage_workspace.ID, UndoPolicy: editor_action.UndoPolicyNone,
	}, func(_ editor_action.Context, _ editor_action.Request) editor_action.Result {
		sm := ed.stageView.Manager()
		stage := sm.Snapshot()
		check := project.CheckStageReferences(stage.ToMinimized())
		if err := check.Err(); err != nil {
			sm.SelectEntityById(check.Issues[0].ID)
			return editor_action.Failure(err.Error())
		}
		return editor_action.Success("Stage references are valid")
	}, ed.stageCanRun)
	for _, item := range []struct {
		id                editor_action.ActionID
		name, description string
	}{
		{ActionStageSpawnPatrol, "Patrol", "Create a guard with two editable waypoint children."},
		{ActionStageSpawnCover, "Cover", "Create a cover footprint that blocks movement and sight."},
		{ActionStageSpawnPickup, "Pickup", "Create a pickup with an editable item kind and trigger radius."},
		{ActionStageSpawnReference, "Stage Reference", "Assign a stable entity target to a named Go role."},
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
