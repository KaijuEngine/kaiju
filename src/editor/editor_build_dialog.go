package editor

import (
	"crypto/rand"
	"errors"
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
	m := ed.dialogMessages()
	if err := r.ValidateForDisplay(m); err != nil {
		return "", err
	}
	if r.Action == build_dialog.BuildTo && r.OutputDir == "" {
		return "", errors.New(m.Label("editor.build.folder", "choose a build output folder"))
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
		m := ed.dialogMessages()
		message := buildFailureMessage(m, job.Error)
		if job.outputFolder != "" {
			args := localization.Args{"folder": job.outputFolder, "error": message}
			if job.dialog.Action == build_dialog.Open {
				message = m.FormatLabel("editor.dialog.openFailed", "Built successfully in {folder}. Could not open the folder. {error}", args)
			} else {
				message = m.FormatLabel("editor.dialog.launchFailed", "Built successfully in {folder}. Could not launch the game. {error}", args)
			}
		} else if message == job.Error && message != "" && m.Locale() != "" && m.Locale() != "en" {
			message = m.FormatLabel("editor.build.failed", "Build failed. {error}", localization.Args{"error": message})
		}
		d.Finish(message, job.cancelled, job.outputFolder != "")
	}
}

// Translate known project diagnostics for the dialog. Keep job.Error intact
// for the job API and preserve output from external compilers verbatim.
func buildFailureMessage(m *localization.Messages, detail string) string {
	switch detail {
	case "stage changed before building":
		return m.Label("editor.build.stageChanged", "stage changed before building")
	case "project changed during build, retry with the latest content":
		return m.Label("editor.build.changed", "project changed during build, retry with the latest content")
	case "project changed during web export, retry with the latest content":
		return m.Label("editor.build.webChanged", "project changed during web export, retry with the latest content")
	case "save an entry point stage before exporting":
		return m.Label("editor.build.webEntry", "save an entry point stage before exporting")
	case "save an entry point stage before building for iOS":
		return m.Label("editor.build.iosEntry", "save an entry point stage before building for iOS")
	case "iOS builds require macOS and Xcode":
		return m.Label("editor.build.iosPlatform", "iOS builds require macOS and Xcode")
	case "enter your 10-character Apple team ID in Settings → Editor → Build tools to sign for an iPhone or iPad":
		return m.Label("editor.build.iosTeam", "enter your 10-character Apple team ID in Settings > Editor > Build tools to sign for an iPhone or iPad")
	case "set a unique bundle identifier such as com.studio.game in Settings → Project → iOS":
		return m.Label("editor.build.iosBundle", "set a unique bundle identifier such as com.studio.game in Settings > Project > iOS")
	case "the Android NDK folder path hasn't yet been setup in the editor settings":
		return m.Label("editor.build.ndk", "the Android NDK folder path hasn't yet been setup in the editor settings")
	case "the JAVA_HOME folder path hasn't yet been setup in the editor settings":
		return m.Label("editor.build.java", "the JAVA_HOME folder path hasn't yet been setup in the editor settings")
	case "the ANDROID_HOME folder path hasn't yet been setup in the editor settings":
		return m.Label("editor.build.android", "the ANDROID_HOME folder path hasn't yet been setup in the editor settings")
	case "the NDK folder specified in the editor settings is not valid":
		return m.Label("editor.build.ndkInvalid", "the NDK folder specified in the editor settings is not valid")
	case "debug build requires console.html in database/stock":
		return m.Label("editor.build.noConsole", "debug build requires console.html in database/stock")
	}
	return detail
}
