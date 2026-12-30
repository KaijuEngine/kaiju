package editor

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"kaijuengine.com/editor/internal/pluginrestart"
	"kaijuengine.com/editor/internal/updater"
	"kaijuengine.com/engine/systems/crashreport"
)

// Transfer the startup pipe from CLI to the editor before MCP starts.
var pendingPluginTrial *pluginTrial

type pluginTrial struct {
	pluginrestart.Request
	ack       *os.File
	launchErr error
}

func readPluginTrial() error {
	r, err := pluginrestart.ReadTrial()
	if err != nil {
		return err
	}
	pendingPluginTrial = &pluginTrial{Request: r, ack: os.Stdout}
	os.Stdout = os.Stderr
	return nil
}

func (t *pluginTrial) job() buildJob {
	j := buildJob{ID: t.ID, Mode: "plugins", State: "restarting", PID: os.Getpid(), Workspace: t.Workspace, action: ActionEditorRebuildPlugins, Error: t.Failure}
	if t.Failure != "" {
		j.State = "recovering"
	}
	return j
}

func (t *pluginTrial) failed(module string, err error) {
	t.launchErr = errors.Join(t.launchErr, fmt.Errorf("plugin %s: %w", module, err))
}

func (ed *Editor) resumePluginWorkspace() {
	t := ed.pluginTrial
	if t.Failure == "" {
		for _, module := range t.Modules {
			if _, ok := editorPluginRegistry[module]; !ok {
				t.failed(module, errors.New("did not register"))
			}
		}
	}
	// A plugin can add a tab while the user remains on Stage. A listed
	// tab that failed to initialize is not a usable rebuild.
	for _, id := range ed.workspaceOrder {
		if _, ok := ed.initializedWorkspaces[id]; !ok && id != t.Workspace {
			t.launchErr = errors.Join(t.launchErr, fmt.Errorf("workspace %q did not initialize", id))
		}
	}
	if _, ok := ed.initializedWorkspaces[t.Workspace]; !ok {
		ed.finishPluginTrial(fmt.Errorf("workspace %q did not initialize", t.Workspace))
		return
	}
	if err := ed.SelectWorkspace(t.Workspace); err != nil {
		ed.finishPluginTrial(err)
		return
	}
	ed.host.RunAfterFrames(2, func() {
		path, err := filepath.Abs(ed.ProjectFileSystem().Name())
		switch {
		case err != nil || path != t.Project || ed.mcpServer.unlock == nil:
			err = errors.New("restarted editor did not open the requested project")
		case ed.currentWorkspace == nil || ed.currentWorkspace.ID() != t.Workspace:
			err = fmt.Errorf("workspace %q did not open", t.Workspace)
		case ed.mcpServer.server == nil:
			err = errors.New("editor MCP endpoint failed to start")
		default:
			err = ed.stageView.Manager().CheckStageReady()
		}
		ed.finishPluginTrial(err)
	})
}

func (ed *Editor) finishPluginTrial(err error) {
	t := ed.pluginTrial
	ed.pluginTrial = nil
	job := t.job()
	err = errors.Join(t.launchErr, err)
	if t.Failure != "" {
		job.Recovery = "succeeded"
		if err != nil {
			job.Recovery = "failed"
		}
		err = errors.Join(errors.New(t.Failure), err)
	}
	ed.buildJobs.finish(job, err)
	// An initialized editor can report a plugin error to the agent. Only
	// process failure before acknowledgement calls for a binary rollback.
	if _, e := fmt.Fprintln(t.ack, t.ID); e != nil {
		slog.Error("plugin restart acknowledgement failed", "error", e)
	}
	t.ack.Close()
	time.AfterFunc(time.Second, func() {
		if i, e := updater.Current(); e == nil {
			pluginrestart.CleanupRetired(i)
		}
	})
	if e := crashreport.Start(editorCrashConfig(), "Kaiju Editor"); e != nil {
		slog.Warn("Crash reporter unavailable", "error", e)
	}
}
