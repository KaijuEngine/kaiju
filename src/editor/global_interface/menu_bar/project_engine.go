package menu_bar

import (
	"log/slog"
	"path/filepath"

	"kaijuengine.com/editor/editor_overlay/confirm_prompt"
	"kaijuengine.com/editor/editor_overlay/context_menu"
	"kaijuengine.com/editor/editor_overlay/file_browser"
	"kaijuengine.com/editor/project"
	"kaijuengine.com/engine/ui/markup/document"
)

func (b *MenuBar) clickProjectEngine(*document.Element) {
	b.hidePopups()
	b.handler.BlurInterface()
	options := []context_menu.ContextMenuOption{
		{Label: "Use managed SDK...", Call: func() {
			b.handler.BlurInterface()
			b.confirmEngine(project.EngineConfig{Mode: "managed"}, "Use the shared SDK supplied by this editor?")
		}},
		{Label: "Use embedded engine...", Call: func() {
			b.handler.BlurInterface()
			b.confirmEngine(project.EngineConfig{Mode: "embedded"}, "Use this project's kaiju folder? Existing files stay unchanged. If the folder is missing, Kaiju copies the pinned SDK when available. Choose Use managed SDK to get this editor's runtime.")
		}},
		{Label: "Use custom checkout...", Call: b.chooseEngineCheckout},
	}
	if _, err := context_menu.Show(b.host, options, b.host.Window.Cursor.ScreenPosition(), b.handler.FocusInterface); err != nil {
		slog.Error("failed to show engine options", "error", err)
	}
}

func (b *MenuBar) chooseEngineCheckout() {
	b.handler.BlurInterface()
	_, err := file_browser.Show(b.host, file_browser.Config{
		Title:        "Choose a Kaiju checkout or its src folder",
		StartingPath: filepath.Dir(b.handler.ProjectFileSystem().Name()),
		OnlyFolders:  true,
		OnCancel:     b.handler.FocusInterface,
		OnConfirm: func(paths []string) {
			if len(paths) == 0 {
				b.handler.FocusInterface()
				return
			}
			b.confirmEngine(project.EngineConfig{Mode: "custom", Path: paths[0]}, "Build this project with the checkout at "+paths[0]+"?")
		},
	})
	if err != nil {
		b.engineError(err)
	}
}

func (b *MenuBar) confirmEngine(cfg project.EngineConfig, description string) {
	p := b.handler.Project()
	if current, err := p.EngineConfig(); err == nil {
		description += "\n\nCurrent engine: " + current.Mode
		if current.Version != "" {
			description += " " + current.Version
		}
		if current.Path != "" {
			description += "\n" + current.Path
		}
	}
	_, err := confirm_prompt.Show(b.host, confirm_prompt.Config{
		Title:       "Change project engine",
		Description: description,
		ConfirmText: "Apply",
		CancelText:  "Cancel",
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
		Title:       "Engine setup failed",
		Description: err.Error(),
		CancelText:  "Close",
		OnCancel:    b.handler.FocusInterface,
	}); promptErr != nil {
		slog.Error("failed to show engine error", "error", promptErr)
		b.handler.FocusInterface()
	}
}
