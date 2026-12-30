package editor

import (
	"errors"
	"fmt"
	"log/slog"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/internal/pluginrestart"
	"kaijuengine.com/editor/project"
	"kaijuengine.com/engine"
)

// CLI handles commands before the editor starts a graphical session.
func CLI(args []string) (bool, error) {
	if len(args) == 1 && args[0] == pluginrestart.InstallArg {
		return true, pluginrestart.Install()
	}
	if len(args) == 1 && args[0] == pluginrestart.TrialArg {
		if err := readPluginTrial(); err != nil {
			return true, err
		}
	}
	if len(args) == 1 && args[0] == buildUpdateArg {
		return true, buildUpdate()
	}
	if handled, err := AutomationCLI(args); handled {
		return true, err
	}
	if handled, err := projectCLI(engine.LaunchParams); handled {
		return true, err
	}
	if err := beginEditorSession(); err != nil {
		return true, err
	}
	return prepareTaskbar(engine.LaunchParams.OpenProject), nil
}

func projectCLI(params engine.LaunchParameters) (bool, error) {
	commands := 0
	for _, path := range []string{params.NewProject, params.UpgradeProject, params.EngineProject} {
		if path != "" {
			commands++
		}
	}
	if commands > 1 {
		return true, errors.New("choose only one of -newproject, -upgradeproject or -engineproject")
	}
	if params.NewProject == "" && params.EngineProject == "" {
		if params.EngineMode != "" || params.EnginePath != "" || params.EngineVersion != "" {
			return true, errors.New("engine options require -newproject or -engineproject")
		}
		if params.UpgradeProject == "" {
			return false, nil
		}
		unlock, err := authoring.AcquireEditorLock(params.UpgradeProject)
		if err != nil {
			return true, err
		}
		defer unlock()
		var p project.Project
		if err := openEditorProject(&p, params.UpgradeProject); err != nil {
			return true, err
		}
		defer p.FileSystem().Close()
		if err := p.TryUpgrade(); err != nil {
			return true, err
		}
		p.Settings.EditorVersion = EditorVersion
		if err := p.Close(); err != nil {
			return true, err
		}
		slog.Info("project upgraded", "path", params.UpgradeProject)
		return true, nil
	}

	cfg := project.EngineConfig{Mode: params.EngineMode, Path: params.EnginePath, Version: params.EngineVersion}
	if cfg.Mode == "" {
		if params.EngineProject != "" {
			return true, errors.New("-engineproject requires -enginemode=managed, embedded or custom")
		}
		cfg.Mode = "managed"
	}
	if cfg.Mode != "managed" && cfg.Mode != "embedded" && cfg.Mode != "custom" {
		return true, fmt.Errorf("unknown -enginemode %q, choose managed, embedded or custom", cfg.Mode)
	}
	if cfg.Mode == "custom" && cfg.Path == "" {
		return true, errors.New("-enginemode=custom requires -enginepath")
	}
	if cfg.Mode != "custom" && cfg.Path != "" {
		return true, errors.New("-enginepath requires -enginemode=custom")
	}
	if cfg.Mode != "managed" && cfg.Version != "" {
		return true, errors.New("-engineversion requires -enginemode=managed")
	}
	if params.EngineProject != "" {
		unlock, err := authoring.AcquireEditorLock(params.EngineProject)
		if err != nil {
			return true, err
		}
		defer unlock()
		// A missing SDK or checkout may prevent a normal project open.
		if err := project.ConfigureEngine(params.EngineProject, cfg); err != nil {
			return true, err
		}
		slog.Info("project engine configured", "path", params.EngineProject, "mode", cfg.Mode)
		return true, nil
	}
	var p project.Project
	if err := p.InitializeWithEngine(params.NewProject, params.ProjectTemplate, EditorVersion, cfg); err != nil {
		if p.IsValid() {
			p.FileSystem().Close()
		}
		return true, err
	}
	defer p.FileSystem().Close()
	name := params.ProjectName
	if name == "" {
		name = p.Settings.Name
	}
	if name == "" {
		name = "Game"
	}
	p.SetName(name)
	if err := p.Close(); err != nil {
		return true, err
	}
	slog.Info("project created", "path", params.NewProject, "mode", cfg.Mode)
	return true, nil
}
