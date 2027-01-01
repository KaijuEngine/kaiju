package file_browser

import (
	"errors"
	"log/slog"
	"strings"

	"kaijuengine.com/editor/editor_overlay/context_menu"
	"kaijuengine.com/editor/editor_settings"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/localization"
	"kaijuengine.com/platform/filesystem"
)

func preferSystem(game any) bool {
	ed, ok := game.(interface {
		Settings() *editor_settings.Settings
	})
	if !ok {
		return false
	}
	settings := ed.Settings()
	return settings != nil && settings.UseSystemFileBrowser
}

func (c Config) dialogTitle() string { return c.localizedTitle(nil) }
func (c Config) localizedTitle(m *localization.Messages) string {
	switch {
	case c.Title != "":
		return c.Title
	case c.OnlyFolders && c.MultiSelect:
		return m.Label("editor.dialog.selectFolders", "Select folders")
	case c.OnlyFolders:
		return m.Label("editor.folderSelect", "Select a folder")
	case !c.OnlyFiles:
		return m.Label("editor.dialog.selectAny", "Select files or folders")
	case c.MultiSelect:
		return m.Label("editor.dialog.selectFiles", "Select files")
	default:
		return m.Label("editor.fileSelect", "Select a file")
	}
}

func (c Config) matchesFile(name string) bool {
	if len(c.ExtFilter) == 0 {
		return true
	}
	name = strings.ToLower(name)
	for _, ext := range c.ExtFilter {
		if strings.HasSuffix(name, "."+strings.ToLower(strings.TrimPrefix(strings.TrimSpace(ext), "."))) {
			return true
		}
	}
	return false
}

func (c Config) dialogOptions() filesystem.DialogOptions {
	o := filesystem.DialogOptions{Title: c.dialogTitle(), StartingPath: c.StartingPath, MultiSelect: c.MultiSelect}
	switch {
	case c.OnlyFolders:
		o.Mode = filesystem.DialogOpenFolder
	case c.OnlyFiles:
		o.Mode = filesystem.DialogOpenFile
	default:
		o.Mode = filesystem.DialogOpenFileOrFolder
	}
	if !c.OnlyFolders {
		for _, ext := range c.ExtFilter {
			o.Extensions = append(o.Extensions, filesystem.DialogExtension{Extension: ext})
		}
	}
	return o
}

func (c Config) hasSystemBrowser() bool {
	o := c.dialogOptions()
	if filesystem.DialogAvailable(o) {
		return true
	}
	if o.Mode != filesystem.DialogOpenFileOrFolder {
		return false
	}
	o.Mode = filesystem.DialogOpenFile
	return filesystem.DialogAvailable(o)
}

// A nested picker borrows the current overlay. Only acceptance dismisses it.
// A direct picker owns the request, including its cancellation callback.
func (c Config) pick(o filesystem.DialogOptions, open func(filesystem.DialogOptions) ([]string, error), closeOverlay func()) error {
	if c.OnConfirm == nil {
		return errors.New("missing file selection callback")
	}
	paths, err := open(o)
	if err != nil {
		return err
	}
	if len(paths) == 0 {
		if closeOverlay == nil && c.OnCancel != nil {
			c.OnCancel()
		}
		return nil
	}
	if closeOverlay != nil {
		closeOverlay()
	}
	c.OnConfirm(paths)
	return nil
}

func (fb *FileBrowser) systemBrowser(*document.Element) {
	if fb.inInputOverlay {
		return
	}
	host := fb.uiMan.Host
	o := fb.config.dialogOptions()
	o.StartingPath = fb.currentFolder()
	if o.Mode != filesystem.DialogOpenFileOrFolder || filesystem.DialogAvailable(o) {
		fb.openSystem(o)
		return
	}
	files, folders := o, o
	files.Mode = filesystem.DialogOpenFile
	folders.Mode = filesystem.DialogOpenFolder
	folders.Extensions = nil
	// KDialog can select only one directory at a time.
	if !filesystem.DialogAvailable(folders) {
		folders.MultiSelect = false
	}
	fb.inInputOverlay = true
	fb.uiMan.DisableUpdate()
	_, err := context_menu.Show(host, []context_menu.ContextMenuOption{
		{Label: host.Messages.Label("editor.dialog.systemFiles", "Select Files..."), Call: func() { fb.openSystem(files) }},
		{Label: host.Messages.Label("editor.dialog.systemFolder", "Select Folder..."), Call: func() { fb.openSystem(folders) }},
	}, host.Window.Cursor.ScreenPosition(), func() {
		fb.uiMan.EnableUpdate()
		fb.inInputOverlay = false
	})
	if err != nil {
		fb.systemError(err)
	}
}

func (fb *FileBrowser) openSystem(o filesystem.DialogOptions) {
	host := fb.uiMan.Host
	fb.inInputOverlay = true
	fb.uiMan.DisableUpdate()
	host.RunAfterFrames(2, func() {
		if len(fb.doc.Elements) == 0 {
			return
		}
		err := fb.config.pick(o, host.Window.OpenDialog, fb.Close)
		if len(fb.doc.Elements) == 0 {
			return
		}
		if err != nil {
			fb.systemError(err)
		}
		// Consume modal Escape/Enter before accepting overlay input again.
		host.RunNextFrame(func() {
			fb.uiMan.EnableUpdate()
			fb.inInputOverlay = false
		})
	})
}

func (fb *FileBrowser) systemError(err error) {
	slog.Warn("Failed to open system browser", "error", err)
	// Keep the current selection actionable, including on narrow screens.
	fb.element("summaryLabel").InnerLabel().SetText("")
	fb.element("summaryValue").InnerLabel().SetText(fb.uiMan.Host.Messages.Label("editor.dialog.systemError", "System browser failed"))
}
