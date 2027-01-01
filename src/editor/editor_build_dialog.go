package editor

import (
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"

	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_overlay/build_dialog"
	"kaijuengine.com/localization"
)

func (ed *Editor) dialogMessages() *localization.Messages {
	if ed.host == nil {
		return nil
	}
	return ed.host.Messages
}

func (ed *Editor) openBuildDialog(editor_action.Context, editor_action.Request) editor_action.Result {
	if ed.buildDialog != nil {
		return editor_action.Success("build dialog already open")
	}
	dialog, err := build_dialog.Show(ed.host, build_dialog.Config{
		PreferredMode: ed.settings.LastBuildMode,
		ProjectDir:    ed.ProjectFileSystem().Name(),
		Remember: func(mode string) {
			ed.settings.LastBuildMode = mode
			if err := ed.settings.Save(); err != nil {
				slog.Error("could not remember build configuration", "error", err)
			}
		},
		Start: ed.submitBuild,
		OnClose: func() {
			ed.buildDialog = nil
			ed.FocusInterface()
		},
	})
	if err != nil {
		return editor_action.Failure(err.Error())
	}
	ed.buildDialog = dialog
	ed.BlurInterface()
	return editor_action.Success("opened build dialog")
}

func (ed *Editor) submitBuild(r build_dialog.Request) (string, error) {
	if err := r.Validate(); err != nil {
		return "", err
	}
	if r.Action == build_dialog.BuildTo && r.OutputDir == "" {
		return "", errors.New("choose a build output folder")
	}
	id := ActionEditorBuild
	if r.Platform == "web" {
		id = ActionEditorBuildWeb
	} else if r.Action == build_dialog.Run {
		id = ActionEditorBuildAndRun
	}
	job, err := ed.planBuild(editor_action.Request{ID: id, Source: editor_action.SourceMenu, Params: buildActionArgs{Mode: r.Mode}})
	if err != nil {
		return "", err
	}
	if r.RetryID != "" {
		return ed.retryBuildOutput(r)
	}
	job.dialog = r
	job.tools = ed.settings.BuildTools
	return ed.startBuild(job, true).ID, nil
}

// Another build may have replaced the files while the error was displayed.
func (ed *Editor) retryBuildOutput(r build_dialog.Request) (string, error) {
	jobs := &ed.buildJobs
	jobs.mu.Lock()
	var job buildJob
	if n := len(jobs.recent); n > 0 {
		job = jobs.recent[n-1]
	}
	jobs.mu.Unlock()
	id := r.RetryID
	r.RetryID = ""
	if job.ID != id || job.dialog != r || job.State != "failed" || job.outputFolder == "" {
		return "", errors.New(ed.dialogMessages().Label("editor.dialog.staleBuild", "The build output may have changed. Reopen Build to create a fresh build."))
	}
	job.ID, job.Error = rand.Text(), ""
	job.State = "launching"
	if r.Action == build_dialog.Open {
		job.State = "opening"
	}
	jobs.publish(job)
	go func() {
		err := ed.runBuildOutput(&job, job.outputFolder)
		jobs.finish(job, err)
	}()
	return job.ID, nil
}

func (ed *Editor) updateBuildDialog() {
	d := ed.buildDialog
	if d.JobID() == "" {
		d.Update()
		return
	}
	job, ok := ed.buildJobs.lookup(d.JobID())
	if !ok {
		d.Finish(ed.dialogMessages().Label("editor.dialog.buildStatus", "Build status is no longer available."), false, false)
		return
	}
	switch job.State {
	case "saving":
		if job.WillSave {
			d.Progress(ed.dialogMessages().Label("editor.dialog.saving", "Saving..."))
		} else {
			d.Progress(ed.dialogMessages().Label("editor.dialog.prepareBuild", "Preparing build..."))
		}
	case "building":
		d.Progress(ed.dialogMessages().Label("editor.dialog.building", "Building..."))
	case "opening":
		d.Progress(ed.dialogMessages().Label("editor.dialog.opening", "Opening folder..."))
	case "launching":
		d.Progress(ed.dialogMessages().Label("editor.dialog.launching", "Launching..."))
	case "succeeded":
		d.Finish("", false, false)
	case "failed":
		message := job.Error
		if job.outputFolder != "" {
			step := "launch the game"
			if job.dialog.Action == build_dialog.Open {
				step = "open the folder"
			}
			if m := ed.dialogMessages(); m != nil {
				args := localization.Args{"folder": job.outputFolder, "error": job.Error}
				if job.dialog.Action == build_dialog.Open {
					message = m.Format("editor.dialog.openFailed", args)
				} else {
					message = m.Format("editor.dialog.launchFailed", args)
				}
			} else {
				message = fmt.Sprintf("Built successfully in %s. Could not %s. %s", job.outputFolder, step, job.Error)
			}
		}
		d.Finish(message, job.cancelled, job.outputFolder != "")
	}
}
