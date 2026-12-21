package editor

import (
	"errors"
	"fmt"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_workspace/stage_workspace"
)

// Resolve only this editor's own launches. Neither endpoint nor credentials
// are action parameters, and the preview never owns the game process.
func (ed *Editor) liveGameClient(jobID string) (mcp.Handler, string, error) {
	jobs := &ed.buildJobs
	jobs.mu.Lock()
	defer jobs.mu.Unlock()
	for i := len(jobs.recent) - 1; i >= 0; i-- {
		j := jobs.recent[i]
		if jobID != "" && j.ID != jobID {
			continue
		}
		// Saved playtests own a private driver and exit before reporting success.
		if j.Profile != "" || !j.AIDriver || !j.Play || j.State != "succeeded" || j.Port < 1 || j.Port > 65535 {
			continue
		}
		if ed.settings.MCP.APIKey == "" {
			return nil, "", errors.New("configure an editor MCP key before attaching")
		}
		return mcp.Client(fmt.Sprintf("http://127.0.0.1:%d/mcp", j.Port), gameJobToken(ed.settings.MCP.APIKey, j.ID)), j.ID, nil
	}
	return nil, "", errors.New("no matching instrumented game. Choose Run with live preview in Stage")
}

const (
	ActionStageLivePreview    editor_action.ActionID = "stage.liveGamePreview"
	ActionStageStopPreview    editor_action.ActionID = "stage.stopGamePreview"
	ActionStagePreviewStatus  editor_action.ActionID = "stage.gamePreviewStatus"
	ActionStageCopyCamera     editor_action.ActionID = "stage.copyGameCamera"
	ActionStagePreviewGuides  editor_action.ActionID = "stage.gamePreviewGuides"
	ActionStagePlayNavigation editor_action.ActionID = "stage.playNavigation"
	ActionStageRunPreview     editor_action.ActionID = "stage.runLiveGame"
)

type previewArgs struct {
	Job string `json:"jobId,omitempty"`
}

func init() { registerEditorActionProvider(registerLiveGameActions) }

func registerLiveGameActions(ed *Editor, register editorActionRegistrar) {
	for _, item := range []struct {
		id                 editor_action.ActionID
		label, description string
	}{
		{ActionStageRunPreview, "Run with live preview", "Save, build and launch the current Stage with the game driver and preview the HUD."},
		{ActionStageLivePreview, "Attach live game preview", "Show the latest instrumented game including its HUD. Optionally provide jobId."},
		{ActionStageStopPreview, "Close live game preview", "Stop sampling frames. Keep the game running."},
		{ActionStagePreviewStatus, "Live game preview status", "Return the preview job, state, frame and framebuffer dimensions."},
		{ActionStagePreviewGuides, "Toggle live safe area", "Show the inner 90% of the game frame."},
		{ActionStagePlayNavigation, "Toggle navigation in Play", "Mirror the Stage navigation overlay and probe in the attached instrumented game. Read stage.gamePreviewStatus for navigation and navigationStatus."},
		{ActionStageCopyCamera, "Copy live camera to Stage", "Create a non-main camera snapshot from the last displayed game frame."},
	} {
		def := editor_action.Definition{ID: item.id, Label: item.label, Description: item.description, Category: "Stage", RequiredWorkspace: stage_workspace.ID, Visible: item.id != ActionStagePreviewStatus, UndoPolicy: editor_action.UndoPolicyNone, Tags: []string{"live", "game", "camera", "HUD"}}
		if item.id == ActionStageCopyCamera {
			def.UndoPolicy = editor_action.UndoPolicyManaged
		}
		if item.id == ActionStageLivePreview {
			def.NewParams = func() any { return &previewArgs{} }
		}
		register(def, ed.actionLiveGame, ed.canLiveGame)
	}
}

func previewBuild(req editor_action.Request) editor_action.Request {
	return editor_action.Request{ID: ActionEditorRunCurrentStage, Source: req.Source, Params: buildActionArgs{AIDriver: true, CurrentStage: true}}
}

func (ed *Editor) canLiveGame(ctx editor_action.Context, req editor_action.Request) editor_action.Result {
	if r := ed.stageCanRun(ctx, req); !r.OK {
		return r
	}
	switch req.ID {
	case ActionStageRunPreview:
		return ed.canBuild(ctx, previewBuild(req))
	case ActionStageLivePreview:
		a, ok := editor_action.Param[previewArgs](req)
		if !ok && req.Params != nil {
			return editor_action.Failure("jobId must be a string")
		}
		if _, _, err := ed.liveGameClient(a.Job); err != nil {
			return editor_action.Failure(err.Error())
		}
	case ActionStageCopyCamera:
		if !ed.StageWorkspace().HasLiveCamera() {
			return editor_action.Failure("wait for a game frame with a camera")
		}
	case ActionStagePlayNavigation:
		if ed.StageWorkspace().LiveGameStatus()["state"] != "live" {
			return editor_action.Failure("attach a live game preview first")
		}
		if !ed.StageWorkspace().LiveNavigationEnabled() && !ed.stageView.Navigation.State().Options.Visible {
			return editor_action.Failure("enable the Stage navigation overlay first")
		}
	}
	return editor_action.Success("")
}

func (ed *Editor) actionLiveGame(ctx editor_action.Context, req editor_action.Request) editor_action.Result {
	w := ed.StageWorkspace()
	switch req.ID {
	case ActionStageRunPreview:
		result := ed.actionBuild(ctx, previewBuild(req))
		if !result.OK {
			return result
		}
		id := result.Data["jobId"].(string)
		w.WaitForLiveGame(id, func() (mcp.Handler, error) {
			j, ok := ed.buildJobs.lookup(id)
			if !ok {
				return nil, errors.New("preview job expired")
			}
			if j.State == "failed" {
				return nil, errors.New(j.Error)
			}
			if j.State != "succeeded" {
				return nil, nil
			}
			call, _, err := ed.liveGameClient(id)
			return call, err
		})
		return result
	case ActionStageLivePreview:
		a, _ := editor_action.Param[previewArgs](req)
		call, id, err := ed.liveGameClient(a.Job)
		if err != nil {
			return editor_action.Failure(err.Error())
		}
		w.StartLiveGame(id, call)
	case ActionStageStopPreview:
		w.StopLiveGame()
	case ActionStageCopyCamera:
		e, err := w.CopyLiveCamera()
		if err != nil {
			return editor_action.Failure(err.Error())
		}
		return stageResult("camera snapshot created", e, ed.stageView.Manager().Selection())
	case ActionStagePreviewGuides:
		w.ToggleLiveGuides()
	case ActionStagePlayNavigation:
		w.ToggleLiveNavigation()
	}
	return editor_action.Result{OK: true, Data: w.LiveGameStatus()}
}
