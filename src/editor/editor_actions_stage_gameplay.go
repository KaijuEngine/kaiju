package editor

import (
	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_workspace/stage_workspace"
	"kaijuengine.com/editor/project"
)

const (
	ActionStageSpawnReference  editor_action.ActionID = "stage.spawnReference"
	ActionStageCheckReferences editor_action.ActionID = "stage.checkReferences"
	ActionStageFitBox          editor_action.ActionID = "stage.fitBox"
)

func init() {
	registerEditorActionProvider(registerStageGameplayActions)
}

func registerStageGameplayActions(ed *Editor, mustRegister editorActionRegistrar) {
	mustRegister(editor_action.Definition{
		ID: ActionStageFitBox, Label: "Fit Box Collider to Selection", Category: "Stage", Visible: true,
		Description:       "Fit a new box collider to the selected mesh or empty hierarchy.",
		Tags:              []string{"physics", "collision", "bounds"},
		RequiredWorkspace: stage_workspace.ID, UndoPolicy: editor_action.UndoPolicyManaged,
	}, func(_ editor_action.Context, _ editor_action.Request) editor_action.Result {
		if err := ed.StageWorkspace().FitSelection(); err != nil {
			return editor_action.Failure(err.Error())
		}
		selected := ed.stageView.Manager().Selection()
		return stageResult("fitted box", selected[0], selected)
	}, ed.stageSingleSelectionCanRun)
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
	mustRegister(editor_action.Definition{
		ID: ActionStageSpawnReference, Label: "Spawn Stage Reference", Description: "Assign a stable entity target to a named Go role.",
		Category: "Stage", Tags: []string{"references", "role", "target"}, Visible: true,
		RequiredWorkspace: stage_workspace.ID, UndoPolicy: editor_action.UndoPolicyManaged,
	}, func(_ editor_action.Context, _ editor_action.Request) editor_action.Result {
		e, ok := ed.StageWorkspace().CreateStageReference()
		if !ok {
			return editor_action.Failure("cannot create Stage Reference")
		}
		return stageResult("created Stage Reference", e, ed.stageView.Manager().Selection())
	}, ed.stageCanRun)
}
