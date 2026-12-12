package content_workspace

import (
	"log/slog"
	"strings"

	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/klib"
	"kaijuengine.com/platform/hid"
)

type folderSettingsDialog struct {
	workspace *ContentWorkspace
	dir       string
	draft     db.FolderDefaults
	manager   ui.Manager
	doc       *document.Document
	key       hid.KeyCallbackId
}

func (w *ContentWorkspace) folderSettings(*document.Element) {
	w.el("folderHint").UI.Hide()
	if w.settings != nil {
		return
	}
	dir := w.cache.Destination()
	m, err := db.ReadManifest(w.pfs, dir)
	if err != nil {
		slog.Error("reading folder settings", "error", err)
		return
	}
	d := &folderSettingsDialog{workspace: w, dir: dir, draft: m.Defaults}
	d.manager.Init(w.Host)
	d.doc, err = markup.DocumentFromHTMLAsset(&d.manager, "editor/ui/overlay/folder_settings.go.html",
		struct{ Path string }{dir}, map[string]func(*document.Element){
			"selectFilter": d.selectFilter,
			"addTag":       d.addTag,
			"removeTag":    d.removeTag,
			"save":         d.save,
			"cancel":       d.close,
		})
	if err != nil {
		d.manager.Shutdown()
		slog.Error("opening folder settings", "error", err)
		return
	}
	w.settings = d
	w.editor.BlurInterface()
	d.el("saveError").UI.Hide()
	d.updateFilter()
	d.showTags()
	d.key = w.Host.Window.Keyboard.AddKeyCallback(func(key int, state hid.KeyState) {
		if key == hid.KeyboardKeyEscape && (state == hid.KeyStateDown || state == hid.KeyStatePressedAndReleased) {
			w.Host.RunNextFrame(func() { d.close(nil) })
		}
	})
}

func (d *folderSettingsDialog) el(id string) *document.Element {
	e, _ := d.doc.GetElementById(id)
	return e
}

func (d *folderSettingsDialog) close(*document.Element) {
	w := d.workspace
	if w.settings != d {
		return
	}
	w.settings = nil
	w.Host.Window.Keyboard.RemoveKeyCallback(d.key)
	d.doc.Destroy()
	d.manager.Shutdown()
	w.editor.FocusInterface()
}

func (d *folderSettingsDialog) selectFilter(e *document.Element) {
	d.draft.Filter = e.Attribute("data-filter")
	d.updateFilter()
}

func (d *folderSettingsDialog) updateFilter() {
	options := d.el("filterOptions")
	for _, button := range options.Children {
		if button.Attribute("data-filter") == d.draft.Filter {
			d.doc.SetElementClassesWithoutApply(button, "selected")
			d.el("filterHelp").InnerLabel().SetText(button.Attribute("data-help"))
		} else {
			d.doc.SetElementClassesWithoutApply(button)
		}
	}
	d.doc.ApplySubtreeStyles(options)
}

func (d *folderSettingsDialog) showTags() {
	showTagChips(d.doc, d.el("tagTemplate"), d.draft.Tags.ToSlice())
}

func (d *folderSettingsDialog) takeTag() {
	input := d.el("tagInput").UI.ToInput()
	if tag := strings.TrimSpace(input.Text()); tag != "" {
		if d.draft.Tags == nil {
			d.draft.Tags = klib.NewSet[string]()
		}
		d.draft.Tags.Add(tag)
	}
	input.SetTextWithoutEvent("")
}

func (d *folderSettingsDialog) addTag(e *document.Element) {
	input := d.el("tagInput").UI.ToInput()
	// The input also submits on blur. Only Enter or the Add button should
	// take the draft text and return focus to the input.
	if e.IsInput() && !input.IsFocused() {
		return
	}
	d.takeTag()
	d.showTags()
	input.Focus()
}

func (d *folderSettingsDialog) removeTag(e *document.Element) {
	d.draft.Tags.Remove(e.Attribute("data-tag"))
	d.showTags()
}

func (d *folderSettingsDialog) save(*document.Element) {
	d.takeTag()
	if err := d.writeDefaults(); err != nil {
		slog.Error("saving folder settings", "path", d.dir, "error", err)
		d.showTags()
		d.el("saveError").UI.Show()
		return
	}
	d.close(nil)
}

func (d *folderSettingsDialog) writeDefaults() error {
	// Re-read under the same lock as asset edits. Files can change while
	// the settings dialog is open.
	fs := d.workspace.pfs
	key := db.ManifestPath(d.dir)
	fs.Lock(key)
	defer fs.Unlock(key)
	m, err := db.ReadManifest(fs, d.dir)
	if err != nil {
		return err
	}
	if len(d.draft.Tags) == 0 {
		d.draft.Tags = nil
	}
	m.Defaults = d.draft
	return db.WriteManifest(fs, d.dir, m)
}
