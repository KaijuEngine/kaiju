package content_workspace

import (
	"log/slog"
	"maps"
	"strings"

	"kaijuengine.com/editor/editor_workspace"
	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/klib"
	"kaijuengine.com/localization"
	"kaijuengine.com/platform/hid"
)

type folderSettingsDialog struct {
	workspace       *ContentWorkspace
	dir             string
	draft           db.FolderDefaults
	saved           db.FolderDefaults
	geometryChanged bool
	manager         ui.Manager
	doc             *document.Document
	key             hid.KeyCallbackId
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
	d := &folderSettingsDialog{workspace: w, dir: dir, draft: m.Defaults, saved: m.Defaults}
	d.draft.Tags = maps.Clone(d.saved.Tags)
	d.manager.Init(w.Host)
	d.doc, err = markup.DocumentFromHTMLAsset(&d.manager, "editor/ui/overlay/folder_settings.go.html",
		struct{ Path string }{dir}, map[string]func(*document.Element){
			"togglePackage":  func(e *document.Element) { d.draft.AlwaysPackage = e.UI.ToCheckbox().IsChecked() },
			"selectFilter":   d.selectFilter,
			"selectGeometry": d.selectGeometry,
			"addTag":         d.addTag,
			"removeTag":      d.removeTag,
			"save":           func(*document.Element) { d.save() },
			"cancel":         d.close,
		})
	if err != nil {
		d.manager.Shutdown()
		slog.Error("opening folder settings", "error", err)
		return
	}
	w.settings = d
	w.editor.BlurInterface()
	d.el("saveError").UI.Hide()
	d.el("alwaysPackage").UI.ToCheckbox().SetCheckedWithoutEvent(d.draft.AlwaysPackage)
	d.updateOptions("filter", d.draft.Filter)
	d.updateOptions("geometry", d.draft.VirtualizedGeometry)
	d.showTags()
	d.key = w.Host.Window.Keyboard.AddKeyCallback(func(key int, state hid.KeyState) {
		if d.doc.IsActive() && key == hid.KeyboardKeyEscape && (state == hid.KeyStateDown || state == hid.KeyStatePressedAndReleased) {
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
	d.updateOptions("filter", d.draft.Filter)
}

func (d *folderSettingsDialog) selectGeometry(e *document.Element) {
	d.draft.VirtualizedGeometry = e.Attribute("data-geometry")
	d.updateOptions("geometry", d.draft.VirtualizedGeometry)
}

func (d *folderSettingsDialog) updateOptions(field, value string) {
	options := d.el(field + "Options")
	for _, button := range options.Children {
		if button.Attribute("data-"+field) == value {
			d.doc.SetElementClassesWithoutApply(button, "selected")
			d.el(field + "Help").InnerLabel().SetText(button.Attribute("data-help"))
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

func (w *ContentWorkspace) PrepareForClose() func() {
	if d := w.rvt; d != nil {
		d.doc.Deactivate()
		return func() {
			if w.rvt == d {
				d.doc.Activate()
			}
		}
	}
	if d := w.compression; d != nil && d.active {
		d.paused = true
		d.doc.Deactivate()
		return func() {
			if w.compression == d && d.active {
				d.paused = false
				d.draw()
			}
		}
	}
	if d := w.settings; d != nil {
		// The folder dialog owns a separate keyboard listener and manager.
		// Escape in the exit warning must not discard this draft.
		d.doc.Deactivate()
		return func() {
			if w.settings == d {
				d.doc.Activate()
			}
		}
	}
	return w.CommonWorkspace.PrepareForClose()
}

func (w *ContentWorkspace) UnsavedChanges() []editor_workspace.PendingChange {
	if d := w.rvt; d != nil && d.dirty() {
		return []editor_workspace.PendingChange{{Name: w.Host.Messages.FormatLabel("editor.content.rvtUnsaved", "Runtime virtual texture {path}", localization.Args{"path": d.src.Path}), Save: func(done func(error)) { done(d.save()) }}}
	}
	if d := w.compression; d != nil && len(d.changes) > 0 {
		return []editor_workspace.PendingChange{{Name: w.Host.Messages.Label("editor.content.textureCompression", "Texture Compression"), Save: func(done func(error)) { done(d.apply()) }}}
	}

	d := w.settings
	if d == nil || d.draft.AlwaysPackage == d.saved.AlwaysPackage && d.draft.Filter == d.saved.Filter && d.draft.VirtualizedGeometry == d.saved.VirtualizedGeometry &&
		maps.Equal(d.draft.Tags, d.saved.Tags) && strings.TrimSpace(d.el("tagInput").UI.ToInput().Text()) == "" {
		return nil
	}
	return []editor_workspace.PendingChange{{Name: w.Host.Messages.FormatLabel("editor.content.folderUnsaved", "Folder settings: {path}", localization.Args{"path": d.dir}), Save: func(done func(error)) {
		done(d.save())
	}}}
}

func (d *folderSettingsDialog) save() error {
	d.takeTag()
	if err := d.writeDefaults(); err != nil {
		slog.Error("saving folder settings", "path", d.dir, "error", err)
		d.showTags()
		d.el("saveError").InnerLabel().SetText(d.manager.Host.Messages.Label("editor.content.couldnTSaveSettingsCheckTheFolderAnd", "Couldn’t save settings. Check the folder and try again."))
		d.el("saveError").UI.Show()
		return err
	}
	// Discovery also writes manifests. Release the manifest lock first.
	if d.saved.AlwaysPackage != d.draft.AlwaysPackage {
		d.workspace.refreshPackaging()
	}
	if d.geometryChanged {
		w := d.workspace
		if err := editor_workspace.RebuildFolderGeometry(w.editor, d.dir); err != nil {
			slog.Error("rebuilding folder geometry", "path", d.dir, "error", err)
			d.el("saveError").InnerLabel().SetText(d.manager.Host.Messages.Label("editor.content.settingsSavedMeshRebuildFailedSeeTheEditor", "Settings saved. Mesh rebuild failed. See the editor log."))
			d.el("saveError").UI.Show()
			return err
		}
		if len(w.selectedContent) == 1 {
			if cc, err := w.cache.Read(w.contentEntryId(w.selectedContent[0])); err == nil {
				w.showVirtualizedGeometry(cc)
				w.refreshTextureFilter(cc.Id())
			}
		}
	}
	d.close(nil)
	return nil
}

func (d *folderSettingsDialog) writeDefaults() error {
	if len(d.draft.Tags) == 0 {
		d.draft.Tags = nil
	}
	return db.EditFolderDefaults(d.workspace.pfs, d.dir, func(current *db.FolderDefaults) {
		d.geometryChanged = d.geometryChanged || current.VirtualizedGeometry != d.draft.VirtualizedGeometry
		if d.saved.AlwaysPackage == d.draft.AlwaysPackage {
			d.draft.AlwaysPackage = current.AlwaysPackage
		}
		*current = d.draft
	})
}
