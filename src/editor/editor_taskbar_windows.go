package editor

import (
	"flag"
	"log/slog"
	"os"

	"kaijuengine.com/editor/editor_embedded_content"
	"kaijuengine.com/editor/editor_settings"
	"kaijuengine.com/editor/internal/jumplist"
	"kaijuengine.com/engine"
	"kaijuengine.com/platform/filesystem"
)

var fromJumpList = flag.Bool("jumplist", false, "Launch from the Windows taskbar, activating a project if already open")

// Windows needs the process identity before bootstrap creates the window.
func prepareTaskbar(path string) bool {
	if *fromJumpList && path != "" && jumplist.Activate(path) {
		return true
	}
	if !autoTestEnabled() && engine.LaunchParams.Generate == "" {
		if err := jumplist.ConfigureProcess(); err != nil {
			slog.Warn("failed to set Windows editor identity", "error", err)
		}
	}
	return false
}

// A nonempty path means this editor just acquired the project lock.
func (ed *Editor) refreshTaskbar(opened string) {
	if opened != "" {
		clear, err := jumplist.MarkWindow(uintptr(ed.host.Window.PlatformWindow()), opened)
		if err != nil {
			slog.Warn("failed to identify the project window", "error", err)
		} else {
			ed.host.OnClose.Add(clear)
		}
	}
	// Shell COM calls and network project paths can both block. Never access
	// live editor settings or the project's asset database from this worker.
	go func() {
		if err := updateJumpList(opened); err != nil {
			slog.Warn("failed to update the Windows Jump List", "error", err)
		}
	}()
}

func updateJumpList(opened string) error {
	dir, err := filesystem.GameDirectory()
	if err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	return jumplist.Update(dir, exe, cwd, opened, editor_settings.ReadRecentProjects, func() ([]byte, error) {
		return (&editor_embedded_content.EditorContent{}).Read("kaiju-icon.png")
	})
}
