package editor

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_overlay/build_dialog"
	"kaijuengine.com/editor/editor_settings"
	"kaijuengine.com/editor/project"
	"kaijuengine.com/localization"
	"kaijuengine.com/platform/filesystem"
)

// Jobs are published by value. The editor thread owns dispatch and saving,
// then the compiler goroutine publishes progress without touching the UI.
type buildJob struct {
	ID          string `json:"id"`
	State       string `json:"state"`
	Mode        string `json:"mode"`
	Stage       string `json:"stage,omitempty"`
	WillSave    bool   `json:"willSave"`
	Play        bool   `json:"play"`
	AIDriver    bool   `json:"aiDriver"`
	StartPaused bool   `json:"startPaused"`
	Revision    string `json:"revision,omitempty"`
	Executable  string `json:"executable,omitempty"`
	Archive     string `json:"archive,omitempty"`
	PID         int    `json:"pid,omitempty"`
	Port        int    `json:"port,omitempty"`
	Error       string `json:"error,omitempty"`
	Profile     string `json:"profile,omitempty"`
	Report      string `json:"report,omitempty"`
	DurationMS  int64  `json:"durationMS,omitempty"`
	Workspace   string `json:"workspace,omitempty"`
	Recovery    string `json:"recovery,omitempty"`
	playtest    *playtestPlan
	artifacts   *playtestArtifacts

	action       editor_action.ActionID
	currentStage bool
	dialog       build_dialog.Request
	tools        editor_settings.BuildToolSettings
	ios          project.IOSBuildResult
	outputFolder string
	cancelled    bool
}

type buildJobs struct {
	mu     sync.Mutex
	recent []buildJob
}

func (jobs *buildJobs) lookup(id string) (buildJob, bool) {
	jobs.mu.Lock()
	defer jobs.mu.Unlock()
	for _, job := range jobs.recent {
		if job.ID == id {
			return job, true
		}
	}
	return buildJob{}, false
}

func (jobs *buildJobs) active() bool {
	jobs.mu.Lock()
	defer jobs.mu.Unlock()
	if len(jobs.recent) == 0 {
		return false
	}
	state := jobs.recent[len(jobs.recent)-1].State
	return state != "succeeded" && state != "failed"
}

func (jobs *buildJobs) playtestRunning() bool {
	jobs.mu.Lock()
	defer jobs.mu.Unlock()
	if len(jobs.recent) == 0 {
		return false
	}
	job := &jobs.recent[len(jobs.recent)-1]
	return job.action == ActionEditorRunPlaytest && (job.State == "launching" || job.State == "testing")
}

func (jobs *buildJobs) runStageProgress() string { return jobs.localizedProgress(nil) }
func (jobs *buildJobs) localizedProgress(m *localization.Messages) string {
	jobs.mu.Lock()
	defer jobs.mu.Unlock()
	if len(jobs.recent) == 0 {
		return ""
	}
	job := &jobs.recent[len(jobs.recent)-1]
	if !job.currentStage || job.action == ActionEditorRunPlaytest {
		return ""
	}
	switch job.State {
	case "saving":
		if job.WillSave {
			return m.Label("editor.dialog.saving", "Saving...")
		}
		fallthrough
	case "building":
		return m.Label("editor.dialog.building", "Building...")
	case "launching":
		return m.Label("editor.dialog.launching", "Launching...")
	default:
		return ""
	}
}

// Only one build can run at a time. Otherwise an earlier job could silently
// compile a later action's stage or launch a different binary.
func (jobs *buildJobs) publish(job buildJob) {
	job.playtest = nil // Retain status, not a copy of every script.
	jobs.mu.Lock()
	defer jobs.mu.Unlock()
	n := len(jobs.recent)
	if n > 0 && jobs.recent[n-1].ID == job.ID {
		jobs.recent[n-1] = job
		return
	}
	if n == 32 {
		jobs.recent = jobs.recent[1:]
	}
	jobs.recent = append(jobs.recent, job)
}

func (jobs *buildJobs) finish(job buildJob, err error) {
	job.State = "succeeded"
	if err != nil {
		job.State = "failed"
		job.Error = err.Error()
		job.cancelled = errors.Is(err, errSaveCancelled)
		if job.cancelled {
			jobs.publish(job)
			return
		}
		if job.action == ActionEditorRebuildPlugins {
			slog.Error("plugin rebuild failed", "job", job.ID, "error", err)
		} else if job.Profile != "" {
			slog.Error("playtest failed", "profile", job.Profile, "report", job.Report, "error", err)
		} else {
			slog.Error("project build failed", "job", job.ID, "error", err)
		}
	}
	jobs.publish(job)
}

func (ed *Editor) planBuild(req editor_action.Request) (buildJob, error) {
	var m *localization.Messages
	switch req.Source {
	case editor_action.SourceMenu, editor_action.SourcePalette, editor_action.SourceKeybind:
		m = ed.dialogMessages()
	}
	args, _ := editor_action.Param[buildActionArgs](req)
	job := buildJob{
		action: req.ID, Mode: strings.ToLower(strings.TrimSpace(args.Mode)),
		AIDriver: args.AIDriver, StartPaused: args.StartPaused, WillSave: ed.history.HasPendingChanges(),
	}
	if job.Mode == "" {
		job.Mode = "debug"
	}
	switch req.ID {
	case ActionEditorRunPlaytest:
		if args.Mode != "" && job.Mode != "debug" {
			return job, errors.New(m.Label("editor.build.playtestMode", "playtests require debug mode"))
		}
		job.Play, job.AIDriver, job.StartPaused = true, true, true
	case ActionEditorBuildAndRun, ActionEditorBuildAndRunDebug, ActionEditorBuildAndRunRelease, ActionEditorRunCurrentStage:
		job.Play = true
		job.currentStage = args.CurrentStage || req.ID == ActionEditorRunCurrentStage
	case ActionEditorBuild, ActionEditorBuildAndOpen, ActionEditorBuildDebug, ActionEditorBuildRelease, ActionEditorBuildWeb:
		if args.CurrentStage {
			return job, errors.New(m.Label("editor.build.launchOnly", "currentStage requires a launch action"))
		}
	default:
		return job, errors.New(m.Label("editor.build.unknownAction", "unknown build action"))
	}
	if req.ID == ActionEditorBuildRelease || req.ID == ActionEditorBuildAndRunRelease || req.ID == ActionEditorBuildWeb {
		job.Mode = "release"
	}
	if job.Mode != "debug" && job.Mode != "release" {
		return job, errors.New(m.Label("editor.build.mode", "mode must be debug or release"))
	}
	if args.Platform != "" || req.ID == ActionEditorBuildAndOpen {
		r := build_dialog.Request{Platform: args.Platform, Mode: job.Mode, Action: build_dialog.Build}
		if r.Platform == "" {
			r.Platform = runtime.GOOS
		}
		switch req.ID {
		case ActionEditorBuild:
		case ActionEditorBuildAndOpen:
			r.Action = build_dialog.Open
		case ActionEditorBuildAndRun:
			r.Action = build_dialog.Run
		default:
			return job, errors.New(m.Label("editor.build.platform", "platform requires build, buildAndOpen or buildAndRun"))
		}
		if r.Platform == "web" {
			return job, errors.New(m.Label("editor.build.web", "use editor.buildWeb for web builds"))
		}
		if err := r.ValidateForDisplay(m); err != nil {
			return job, err
		}
		if job.currentStage || job.AIDriver || job.StartPaused {
			return job, errors.New(m.Label("editor.build.omitPlatform", "omit platform for current stage or instrumented desktop builds"))
		}
		job.dialog, job.tools = r, ed.settings.BuildTools
	}
	if job.StartPaused && (!job.AIDriver || !job.Play) {
		return job, errors.New(m.Label("editor.build.paused", "startPaused requires an instrumented launch with aiDriver"))
	}
	if job.Mode == "release" && (job.currentStage || job.AIDriver || req.ID == ActionEditorBuildDebug || req.ID == ActionEditorBuildAndRunDebug) {
		return job, errors.New(m.Label("editor.build.debugRequired", "current stage, debug actions and aiDriver require debug mode"))
	}
	if ed.history.IsInTransaction() {
		return job, errors.New(m.Label("editor.build.busy", "finish the current editor operation first"))
	}
	if ed.buildJobs.active() {
		return job, errors.New(m.Label("editor.build.inProgress", "a build is already in progress"))
	}
	if ed.mcpServer == nil || ed.mcpServer.unlock == nil {
		return job, errors.New(m.Label("editor.build.writeLock", "open a project with the editor write lock first"))
	}
	sm := ed.stageView.Manager()
	if sm.IsNew() && job.WillSave && req.Source == editor_action.SourceMCP {
		return job, errors.New(m.Label("editor.build.newStage", "save the new stage with a name before building"))
	}
	if req.ID == ActionEditorRunPlaytest {
		plan, err := loadPlaytest(ed.ProjectFileSystem().Root, args.Profile)
		if err != nil {
			return job, err
		}
		if args.TimeoutSeconds != nil {
			if err := validatePlaytestTimeout(*args.TimeoutSeconds); err != nil {
				return job, err
			}
			plan.TimeoutSeconds = *args.TimeoutSeconds
		}
		job.playtest, job.Profile = plan, plan.name
		job.currentStage = plan.Stage == "current"
	} else if job.AIDriver && job.Play {
		interactive := req.Source == editor_action.SourceMenu || req.Source == editor_action.SourcePalette
		if (!interactive && req.Source != editor_action.SourceMCP) || ed.settings.MCP.APIKey == "" {
			return job, errors.New(m.Label("editor.build.key", "an instrumented launch requires the editor UI or MCP and its configured key"))
		}
	}
	job.Stage = ed.project.Settings.EntryPointStage
	if job.playtest != nil && !job.currentStage && job.playtest.Stage != "entry" {
		stage, err := ed.Cache().Read(job.playtest.Stage)
		if err != nil || stage.Missing || stage.Config.Type != "Stage" {
			return job, errors.New(m.FormatLabel("editor.build.unknownStage", "unknown playtest stage ID {stage}", localization.Args{"stage": fmt.Sprintf("%q", job.playtest.Stage)}))
		}
		job.Stage = stage.Id()
	} else if job.currentStage || job.Stage == "" {
		job.Stage = sm.StageId()
	}
	if job.Stage == "" && !job.WillSave {
		return job, errors.New(m.Label("editor.build.save", "save a stage before building"))
	}
	return job, nil
}

func (ed *Editor) canBuild(_ editor_action.Context, req editor_action.Request) editor_action.Result {
	job, err := ed.planBuild(req)
	if err != nil {
		return editor_action.Failure(err.Error())
	}
	data := map[string]any{
		"willSave": job.WillSave, "stage": job.Stage, "mode": job.Mode, "play": job.Play,
		"aiDriver": job.AIDriver, "startPaused": job.StartPaused, "profile": job.Profile,
	}
	if job.playtest != nil {
		data["timeoutSeconds"] = job.playtest.TimeoutSeconds
	}
	return editor_action.Result{OK: true, Data: data}
}

func (ed *Editor) actionBuild(_ editor_action.Context, req editor_action.Request) editor_action.Result {
	job, err := ed.planBuild(req)
	if err != nil {
		return editor_action.Failure(err.Error())
	}
	interactive := req.Source == editor_action.SourceMenu || req.Source == editor_action.SourceKeybind || req.Source == editor_action.SourcePalette
	job = ed.startBuild(job, interactive)
	return editor_action.Result{OK: true, Message: "build requested", Data: map[string]any{"jobId": job.ID, "willSave": job.WillSave}}
}

func (ed *Editor) startBuild(job buildJob, interactive bool) buildJob {
	job.ID = rand.Text()
	job.State = "saving"
	ed.buildJobs.publish(job)
	if job.dialog.Action != "" || (interactive && job.currentStage && job.playtest == nil) {
		if job.currentStage {
			ed.globalInterfaces.menuBar.SetRunStageProgress(ed.buildJobs.localizedProgress(ed.dialogMessages()))
		}
		stage := job.Stage
		if !job.currentStage {
			stage = ed.stageView.Manager().StageId()
		}
		// Frame callbacks run before UI layout. Let one full UI frame paint
		// the accepted build before saving and refreshing content on this thread.
		ed.host.RunAfterFrames(2, func() {
			if ed.stageView.Manager().StageId() != stage || ed.history.IsInTransaction() {
				ed.buildJobs.finish(job, errors.New("stage changed before building"))
				return
			}
			ed.prepareBuild(job)
		})
	} else {
		ed.prepareBuild(job)
	}
	return job
}

func (ed *Editor) prepareBuild(job buildJob) {
	ed.saveForAction(func(err error) {
		if err == nil && ed.project.Settings.EntryPointStage == "" {
			err = ed.project.StageSaved(ed.stageView.Manager().StageId())
		}
		if err == nil {
			err = ed.refreshBuildContent()
		}
		if err != nil {
			ed.buildJobs.finish(job, err)
			return
		}
		if job.playtest == nil || job.playtest.Stage == "entry" {
			job.Stage = ed.project.Settings.EntryPointStage
		}
		if job.currentStage {
			job.Stage = ed.stageView.Manager().StageId()
		}
		job.State = "building"
		ed.buildJobs.publish(job)
		token := ""
		if job.playtest != nil {
			token = rand.Text()
		} else if job.Play && job.AIDriver {
			token = gameJobToken(ed.settings.MCP.APIKey, job.ID)
		}
		go ed.runBuild(job, token)
	})
}

func (ed *Editor) runBuild(job buildJob, token string) {
	if job.action == ActionEditorBuildWeb {
		result, err := ed.project.BuildWebTo(ed.host.AssetDatabase(), job.dialog.OutputDir)
		job.Revision, job.Executable, job.Archive = result.Revision, result.Executable, result.Archive
		ed.completeBuild(job, filepath.Dir(result.Executable), err)
		return
	}
	if job.playtest != nil {
		err := ed.runPlaytest(&job, token)
		ed.buildJobs.finish(job, err)
		return
	}
	var tags []string
	if job.Mode == "debug" {
		tags = append(tags, "debug")
	}
	if job.dialog.Platform == "android" {
		err := ed.project.BuildAndroidTo(ed.host.AssetDatabase(), job.tools.AndroidNDK, job.tools.JavaHome, tags, job.dialog.OutputDir)
		ed.completeBuild(job, ed.project.AndroidAPKFolder(tags), err)
		return
	}
	if job.dialog.IsIOS() {
		result, err := ed.project.BuildIOS(ed.host.AssetDatabase(), project.IOSBuildOptions{
			Team: job.tools.IOSTeamID, Device: job.tools.IOSDevice, MoltenVK: job.tools.MoltenVK,
			Simulator: job.dialog.Platform == "ios-simulator", Run: job.Play, OutputDir: job.dialog.OutputDir,
		}, tags)
		job.ios = result
		job.Revision, job.Executable, job.Archive = result.Revision, result.Executable, result.Archive
		ed.completeBuild(job, filepath.Dir(result.Executable), err)
		return
	}
	if job.AIDriver {
		tags = append(tags, "ai_driver")
	}
	var start func(string) error
	if job.Play {
		start = func(path string) error {
			if job.dialog.Action == build_dialog.Run {
				job.Executable = path
				return ed.runBuildOutput(&job, filepath.Dir(path))
			}
			job.State = "launching"
			ed.buildJobs.publish(job)
			var args []string
			if job.currentStage {
				args = append(args, "-startStage="+job.Stage)
			}
			if !job.AIDriver {
				pid, err := ed.project.StartGame(path, args...)
				job.PID = pid
				return err
			}
			cmd := exec.Command(path, args...)
			cmd.Dir = ed.project.FileSystem().Name()
			paused := "0"
			if job.StartPaused {
				paused = "1"
			}
			cmd.Env = append(cmd.Environ(), "AI_DRIVER_PAUSED="+paused)
			game, err := startInstrumentedGame(context.Background(), cmd, token)
			if err != nil {
				return fmt.Errorf("launch instrumented game: %w", err)
			}
			job.PID = game.cmd.Process.Pid
			job.Port = game.port
			return nil
		}
	}
	result, err := ed.project.BuildStageTo(ed.host.AssetDatabase(), job.Stage, job.dialog.OutputDir, start, tags...)
	job.Revision, job.Executable, job.Archive = result.Revision, result.Executable, result.Archive
	ed.completeBuild(job, filepath.Dir(result.Executable), err)
}

func (ed *Editor) completeBuild(job buildJob, folder string, err error) {
	// Desktop launches already ran inside BuildStageTo, which verifies
	// debug bindings and publishes the executable before calling start.
	if err == nil && (job.dialog.Action == build_dialog.Open ||
		((job.dialog.Platform == "android" || job.dialog.IsIOS()) && job.Play)) {
		err = ed.runBuildOutput(&job, folder)
	}
	ed.buildJobs.finish(job, err)
}

func (ed *Editor) runBuildOutput(job *buildJob, folder string) error {
	job.outputFolder = folder
	if job.dialog.Action == build_dialog.Open {
		job.State = "opening"
		ed.buildJobs.publish(*job)
		return filesystem.OpenFileBrowserToFolder(folder)
	}
	job.State = "launching"
	ed.buildJobs.publish(*job)
	if job.dialog.Platform == "android" {
		return ed.project.DeployAndroidAPK(job.tools.AndroidNDK, []string{"debug"})
	}
	if job.dialog.IsIOS() {
		return job.ios.Deploy()
	}
	pid, err := ed.project.StartGame(job.Executable)
	job.PID = pid
	return err
}
