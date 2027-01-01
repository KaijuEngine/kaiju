package menu_bar

import (
	"errors"
	"log/slog"
	"path/filepath"
	"strings"

	"kaijuengine.com/editor/editor_overlay/confirm_prompt"
	"kaijuengine.com/editor/editor_overlay/context_menu"
	"kaijuengine.com/editor/editor_overlay/file_browser"
	"kaijuengine.com/editor/project"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/localization"
)

func (b *MenuBar) clickProjectEngine(*document.Element) {
	b.hidePopups()
	b.handler.BlurInterface()
	options := []context_menu.ContextMenuOption{
		{Label: b.host.Messages.Label("editor.enginePrompt.managed", "Use managed SDK..."), Call: func() {
			b.handler.BlurInterface()
			b.confirmEngine(project.EngineConfig{Mode: "managed"}, b.host.Messages.Label("editor.enginePrompt.managedHelp", "Use the shared SDK supplied by this editor?"))
		}},
		{Label: b.host.Messages.Label("editor.enginePrompt.embedded", "Use embedded engine..."), Call: func() {
			b.handler.BlurInterface()
			b.confirmEngine(project.EngineConfig{Mode: "embedded"}, b.host.Messages.Label("editor.enginePrompt.embeddedHelp", "Use this project's kaiju folder? Existing files stay unchanged. If the folder is missing, Kaiju copies the pinned SDK when available. Choose Use managed SDK to get this editor's runtime."))
		}},
		{Label: b.host.Messages.Label("editor.enginePrompt.custom", "Use custom checkout..."), Call: b.chooseEngineCheckout},
	}
	if _, err := context_menu.Show(b.host, options, b.host.Window.Cursor.ScreenPosition(), b.handler.FocusInterface); err != nil {
		slog.Error("failed to show engine options", "error", err)
	}
}

func (b *MenuBar) chooseEngineCheckout() {
	b.handler.BlurInterface()
	_, err := file_browser.Show(b.host, file_browser.Config{
		Title:        b.host.Messages.Label("editor.enginePrompt.choose", "Choose a Kaiju checkout or its src folder"),
		StartingPath: filepath.Dir(b.handler.ProjectFileSystem().Name()),
		OnlyFolders:  true,
		OnCancel:     b.handler.FocusInterface,
		OnConfirm: func(paths []string) {
			if len(paths) == 0 {
				b.handler.FocusInterface()
				return
			}
			b.confirmEngine(project.EngineConfig{Mode: "custom", Path: paths[0]}, b.host.Messages.FormatLabel("editor.enginePrompt.build", "Build this project with the checkout at {path}?", localization.Args{"path": paths[0]}))
		},
	})
	if err != nil {
		b.engineError(err)
	}
}

func (b *MenuBar) confirmEngine(cfg project.EngineConfig, description string) {
	p := b.handler.Project()
	if current, err := p.EngineConfig(); err == nil {
		description += "\n\n" + b.host.Messages.FormatLabel("editor.enginePrompt.current", "Current engine: {mode}", localization.Args{"mode": engineModeLabel(b.host.Messages, current.Mode)})
		if current.Version != "" {
			description += " " + current.Version
		}
		if current.Path != "" {
			description += "\n" + current.Path
		}
	}
	_, err := confirm_prompt.Show(b.host, confirm_prompt.Config{
		Title:       b.host.Messages.Label("editor.enginePrompt.change", "Change project engine"),
		Description: description,
		ConfirmText: b.host.Messages.Label("editor.enginePrompt.apply", "Apply"),
		CancelText:  b.host.Messages.Label("editor.cancel", "Cancel"),
		OnCancel:    b.handler.FocusInterface,
		OnConfirm: func() {
			go func() {
				err := p.SetEngine(cfg)
				b.host.RunOnMainThread(func() {
					if err != nil {
						b.engineError(err)
						return
					}
					slog.Info("project engine configured", "mode", cfg.Mode)
					b.handler.FocusInterface()
				})
			}()
		},
	})
	if err != nil {
		b.engineError(err)
	}
}

func (b *MenuBar) engineError(err error) {
	slog.Error("failed to configure project engine", "error", err)
	if _, promptErr := confirm_prompt.Show(b.host, confirm_prompt.Config{
		Title:       b.host.Messages.Label("editor.enginePrompt.failed", "Engine setup failed"),
		Description: engineDiagnostic(b.host.Messages, err),
		CancelText:  b.host.Messages.Label("editor.close", "Close"),
		OnCancel:    b.handler.FocusInterface,
	}); promptErr != nil {
		slog.Error("failed to show engine error", "error", promptErr)
		b.handler.FocusInterface()
	}
}

func engineModeLabel(messages *localization.Messages, mode string) string {
	switch mode {
	case "managed":
		return messages.Label("editor.enginePrompt.mode.managed", "managed SDK")
	case "embedded":
		return messages.Label("editor.enginePrompt.mode.embedded", "embedded engine")
	case "custom":
		return messages.Label("editor.enginePrompt.mode.custom", "custom checkout")
	}
	return mode
}

// Engine setup is shared with CLI commands. Adapt only its own messages here.
// Split wrapped errors at the cause boundary, never at ':' in a path or tool output.
func engineDiagnostic(messages *localization.Messages, err error) string {
	if err == nil {
		return ""
	}
	text := err.Error()
	if cause := errors.Unwrap(err); cause != nil {
		prefix, ok := strings.CutSuffix(text, ": "+cause.Error())
		if !ok {
			return text
		}
		reason := cause.Error()
		switch prefix {
		case "read engine.json":
			return messages.FormatLabel("editor.enginePrompt.readConfig", "Could not read engine.json: {reason}", localization.Args{"reason": reason})
		case "read editor runtime":
			return messages.FormatLabel("editor.enginePrompt.readRuntime", "Could not read the editor runtime: {reason}", localization.Args{"reason": engineDiagnostic(messages, cause)})
		case "managed engine", "custom engine", "embedded engine":
			mode := engineModeLabel(messages, strings.TrimSuffix(prefix, " engine"))
			return messages.FormatLabel("editor.enginePrompt.readEngine", "Cannot read the engine ({mode}): {reason}", localization.Args{"mode": mode, "reason": reason})
		}
		if path, ok := strings.CutPrefix(prefix, "inspect managed SDK "); ok {
			return messages.FormatLabel("editor.enginePrompt.inspectSDK", "Could not inspect the managed SDK at {path}: {reason}", localization.Args{"path": path, "reason": engineDiagnostic(messages, cause)})
		}
		if path, ok := strings.CutPrefix(prefix, "read managed SDK "); ok {
			return messages.FormatLabel("editor.enginePrompt.readSDK", "Could not read the managed SDK at {path}: {reason}", localization.Args{"path": path, "reason": engineDiagnostic(messages, cause)})
		}
		if path, ok := strings.CutPrefix(prefix, "read engine sources at "); ok {
			return messages.FormatLabel("editor.enginePrompt.readSources", "Could not read engine sources at {path}: {reason}", localization.Args{"path": path, "reason": engineDiagnostic(messages, cause)})
		}
		if path, ok := strings.CutPrefix(prefix, "update "); ok {
			return messages.FormatLabel("editor.enginePrompt.update", "Could not update {path}: {reason}", localization.Args{"path": path, "reason": reason})
		}

		return text
	}
	switch text {
	case "the editor's stock lighting shaders are unavailable":
		return messages.Label("editor.enginePrompt.lighting", "The editor's stock lighting shaders are unavailable.")
	case "engine.json must specify a mode and pin managed SDKs":
		return messages.Label("editor.enginePrompt.pin", "Specify an engine mode in engine.json and pin the version for managed SDKs.")
	case "managed engines require a version and no custom path":
		return messages.Label("editor.enginePrompt.managedConfig", "A managed SDK requires a version and no custom path.")
	case "embedded engines use the project's kaiju directory":
		return messages.Label("editor.enginePrompt.embeddedConfig", "An embedded engine uses the project's kaiju directory.")
	case "custom engines require a checkout path and no version":
		return messages.Label("editor.enginePrompt.customConfig", "A custom engine requires a checkout path and no version.")
	case "expected a kaijuengine.com module in go.mod":
		return messages.Label("editor.enginePrompt.module", "Expected a kaijuengine.com module in go.mod.")
	case "go.work has multiple Kaiju engine modules":
		return messages.Label("editor.enginePrompt.multiple", "go.work has multiple Kaiju engine modules.")
	}
	if mode, ok := strings.CutPrefix(text, "unknown engine mode "); ok {
		return messages.FormatLabel("editor.enginePrompt.modeUnknown", "Unknown engine mode {mode}.", localization.Args{"mode": mode})
	}
	if version, ok := strings.CutPrefix(text, "invalid managed SDK version "); ok {
		return messages.FormatLabel("editor.enginePrompt.version", "Invalid managed SDK version {version}.", localization.Args{"version": version})
	}
	if path, ok := strings.CutPrefix(text, "expected a managed SDK directory at "); ok {
		return messages.FormatLabel("editor.enginePrompt.directory", "Expected a managed SDK directory at {path}.", localization.Args{"path": path})
	}
	if path, ok := strings.CutPrefix(text, "unsupported SDK file "); ok {
		return messages.FormatLabel("editor.enginePrompt.unsupported", "Unsupported SDK file: {path}", localization.Args{"path": path})
	}
	if path, ok := strings.CutPrefix(text, "refusing to replace user-owned "); ok {
		return messages.FormatLabel("editor.enginePrompt.protected", "Cannot replace the user-owned file {path}.", localization.Args{"path": path})
	}

	if path, ok := strings.CutSuffix(text, " is not a kaijuengine.com module"); ok {
		return messages.FormatLabel("editor.enginePrompt.notModule", "{path} is not a kaijuengine.com module.", localization.Args{"path": path})
	}
	if detail, ok := strings.CutPrefix(text, "incomplete "); ok {
		mode, location, found := strings.Cut(detail, " engine at ")
		if i := strings.LastIndex(location, ": missing "); found && i >= 0 {
			return messages.FormatLabel("editor.enginePrompt.incomplete", "Incomplete installation ({mode}) at {path}. Missing file: {file}.", localization.Args{"mode": engineModeLabel(messages, mode), "path": location[:i], "file": location[i+len(": missing "):]})
		}
	}
	if detail, ok := strings.CutPrefix(text, "managed SDK "); ok {
		if location, ok := strings.CutPrefix(detail, "at "); ok {
			if path, ok := strings.CutSuffix(location, " was modified, restore the original or select a custom checkout"); ok {
				return messages.FormatLabel("editor.enginePrompt.modified", "The managed SDK at {path} was modified. Restore the original or select a custom checkout.", localization.Args{"path": path})
			}
		}
		if version, location, ok := strings.Cut(detail, " is unavailable in "); ok {
			if path, ok := strings.CutSuffix(location, " and no editor sources are loaded"); ok {
				return messages.FormatLabel("editor.enginePrompt.unavailable", "Managed SDK {version} is unavailable in {path}. No editor sources are loaded.", localization.Args{"version": version, "path": path})
			}
		}
		if version, location, ok := strings.Cut(detail, " is missing from "); ok {
			const marker = " (editor provides "
			const advice = "), restore it or explicitly upgrade the project"
			if rest, ok := strings.CutSuffix(location, advice); ok {
				if i := strings.LastIndex(rest, marker); i >= 0 {
					return messages.FormatLabel("editor.enginePrompt.missing", "Managed SDK {version} is missing from {path}. The editor provides {current}. Restore the pinned SDK or explicitly upgrade the project.", localization.Args{"version": version, "path": rest[:i], "current": rest[i+len(marker):]})
				}
			}
		}
	}
	return text
}
