package editor

import (
	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_workspace/stage_workspace"
)

const (
	ActionStageAudioMonitor      editor_action.ActionID = "stage.audioMonitor"
	ActionStageCloseAudioMonitor editor_action.ActionID = "stage.closeAudioMonitor"
	ActionStageSpawnSound        editor_action.ActionID = "stage.spawnSound"
	ActionStageSpawnMusic        editor_action.ActionID = "stage.spawnMusic"
	ActionStagePreviewAudio      editor_action.ActionID = "stage.previewAudio"
	ActionStageStopAudio         editor_action.ActionID = "stage.stopAudio"
)

func init() {
	registerEditorActionProvider(registerStageAudioActions)
}

func registerStageAudioActions(ed *Editor, mustRegister editorActionRegistrar) {
	for _, item := range []struct {
		id                 editor_action.ActionID
		label, description string
		undo               editor_action.UndoPolicy
	}{
		{ActionStageSpawnSound, "Spawn Sound", "Creates a sound source at the stage focus.", editor_action.UndoPolicyManaged},
		{ActionStageSpawnMusic, "Spawn Music", "Creates a music source at the stage focus.", editor_action.UndoPolicyManaged},
		{ActionStagePreviewAudio, "Audition Audio", "Plays the first sound or music on the selected entity.", editor_action.UndoPolicyNone},
		{ActionStageStopAudio, "Stop Audio Preview", "Stops the stage audition.", editor_action.UndoPolicyNone},
		{ActionStageAudioMonitor, "Game audio monitor", "Inspect the latest instrumented game's sources, voices, mix and event history.", editor_action.UndoPolicyNone},
		{ActionStageCloseAudioMonitor, "Close game audio monitor", "Dismiss the monitor without changing the game mix.", editor_action.UndoPolicyNone},
	} {
		mustRegister(editor_action.Definition{
			ID: item.id, Label: item.label, Description: item.description, UndoPolicy: item.undo,
			Category: "Stage", Tags: []string{"audio", "sound", "music"}, Visible: true, RequiredWorkspace: stage_workspace.ID,
		}, ed.actionStageAudio, ed.stageCanRun)
	}
}

func (ed *Editor) actionStageAudio(_ editor_action.Context, req editor_action.Request) editor_action.Result {
	w := ed.StageWorkspace()
	switch req.ID {
	case ActionStageCloseAudioMonitor:
		if ed.audioMonitor != nil {
			ed.audioMonitor.close(nil)
		}
		return editor_action.Success("closed game audio monitor")
	case ActionStageAudioMonitor:
		if err := ed.showAudioMonitor(); err != nil {
			return editor_action.Failure(err.Error())
		}
		return editor_action.Success("opened game audio monitor")
	case ActionStagePreviewAudio:
		if err := w.PreviewAudio(); err != nil {
			return editor_action.Failure(err.Error())
		}
		return editor_action.Success("playing audio preview")
	case ActionStageStopAudio:
		w.StopAudioPreview()
		return editor_action.Success("stopped audio preview")
	default:
		e, ok := w.CreateNewAudio(req.ID == ActionStageSpawnMusic)
		if !ok {
			return editor_action.Failure("failed to create audio source")
		}
		return stageResult("audio source created", e, ed.stageView.Manager().Selection())
	}
}
