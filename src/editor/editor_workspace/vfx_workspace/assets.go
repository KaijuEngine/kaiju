package vfx_workspace

import (
	"bytes"
	"errors"
	"slices"
	"time"

	"kaijuengine.com/editor/authoring/vfxdoc"
	"kaijuengine.com/editor/editor_overlay/confirm_prompt"
	"kaijuengine.com/editor/editor_overlay/content_selector"
	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/editor/project"
	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/localization"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
	"kaijuengine.com/vfx"
)

func (w *Workspace) confirmReplace(apply func()) {
	if w.model == nil || !w.model.Dirty() {
		apply()
		return
	}
	w.ed.BlurInterface()
	_, err := confirm_prompt.Show(w.Host, confirm_prompt.Config{
		Title:       w.Host.Messages.Label("editor.vfx.discardUnsavedEffect", "Discard unsaved effect?"),
		Description: w.Host.Messages.Label("editor.vfx.openingAnotherSourceWillDiscardYour", "Opening another source will discard your unsaved VFX edits."),
		ConfirmText: w.Host.Messages.Label("editor.vfx.discard", "Discard"), CancelText: w.Host.Messages.Label("editor.vfx.cancel", "Cancel"),
		OnConfirm: func() { w.ed.FocusInterface(); apply() },
		OnCancel:  w.ed.FocusInterface,
	})
	if err != nil {
		w.ed.FocusInterface()
		w.fail(err)
	}
}

func (w *Workspace) openPicker() {
	w.ed.BlurInterface()
	_, err := content_selector.Show(w.ed, "Effect", func(id string) {
		w.ed.FocusInterface()
		if id != "" {
			w.confirmReplace(func() { w.load(id) })
		}
	}, w.ed.FocusInterface)
	if err != nil {
		w.ed.FocusInterface()
		w.fail(err)
	}
}

func (w *Workspace) newEffect() {
	w.openSource("", []byte(`{"version":1,"name":"New effect","layers":[{"name":"Sparks","recipe":"builtin/sparks"}]}`), true)
}

func (w *Workspace) pickPreset(picker *ui.Select) {
	id := picker.Value()
	// This is an action menu, not a binding to the current document. Restore
	// the prompt so canceling a discard still lets us pick the same preset.
	picker.PickOptionWithoutEvent(0)
	for _, preset := range vfx.Library() {
		if preset.ID != id {
			continue
		}
		w.confirmReplace(func() {
			data, err := vfx.PresetSource(id)
			if err != nil {
				w.fail(err)
				return
			}
			// Keep a clean baseline for comparison. An empty ID and path
			// make the first Save create a new project asset.
			if w.openSource("", data, true) {
				preset = w.displayPreset(preset)
				w.message(preset.Category + " • " + preset.Description)
			}
		})
		return
	}
}

func (w *Workspace) load(id string) {
	if id == "" {
		return
	}
	path := w.ed.Cache().SourcePath(id)
	var data []byte
	var err error
	if path == "" {
		data, err = w.Host.AssetDatabase().Read(id)
		id = "" // packaged or virtual content must be saved as a new asset
	} else {
		data, err = w.ed.ProjectFileSystem().ReadFile(path)
	}
	if err != nil {
		w.fail(err)
		return
	}
	w.openSource(id, data, true)
}

// A failed file parse or texture binding must not replace the playing document.
func (w *Workspace) openSource(id string, data []byte, reset bool) bool {
	model, err := vfxdoc.New(data)
	if err == nil {
		err = w.player.replace(w.Host, model.Plan(), reset)
	}
	if err != nil {
		w.fail(err)
		return false
	}
	w.installSource(id, model, model.Data(), reset)
	w.message(w.Host.Messages.Label("editor.vfx.ready", "Ready"))
	return true
}

func (w *Workspace) installSource(id string, model *vfxdoc.Document, baseline []byte, reset bool) {
	model.SetCheck(func(plan *vfx.Plan) error { return w.player.replace(w.Host, plan, false) })
	w.assetID, w.pendingPath = id, ""
	w.model = model
	w.baseline = baseline
	if reset {
		w.frameEffect()
		w.production.filter = ""
		w.selected = 0
		w.revealSelection = false
		w.inspector = inspectorState{}
		w.element("trackList").UIPanel.ResetScroll()
		w.element("newMarker").UI.ToInput().SetTextWithoutEvent("")
	}
	w.modified = time.Time{}
	w.changed()
}

func (w *Workspace) checkSource() {
	if w.assetID == "" {
		return
	}
	path := w.ed.Cache().SourcePath(w.assetID)
	fs := w.ed.ProjectFileSystem()
	if path == "" {
		return
	}
	info, err := fs.Stat(path)
	if err != nil || info.ModTime().Equal(w.modified) {
		return
	}
	data, err := fs.ReadFile(path)
	if err != nil {
		return
	}
	w.modified = info.ModTime()
	if bytes.Equal(data, w.baseline) {
		return
	}
	if w.model.Dirty() {
		w.message(w.Host.Messages.Label("editor.vfx.fileChangedExternallyReloadOrSave", conflictMessage))
		return
	}
	w.openSource(w.assetID, data, false)
}

const conflictMessage = "File changed externally. Reload or save a copy."

func (w *Workspace) UnsavedChanges() []editor_workspace.PendingChange {
	if w.model == nil || !w.model.Dirty() {
		return nil
	}
	return []editor_workspace.PendingChange{{Name: w.model.Effect().Name, Save: func(done func(error)) {
		done(w.Save(false))
	}}}
}

// Save rechecks the bytes even if the polling interval hasn't elapsed. Files
// follow their content IDs through a rename, but never overwrite a changed file.
func (w *Workspace) Save(asCopy bool) error {
	err := w.save(asCopy)
	if err != nil {
		w.fail(err)
	}
	return err
}

func (w *Workspace) save(asCopy bool) error {
	if w.gallery.open {
		return localization.Errorf("close the gallery before saving")
	}
	if w.model == nil {
		return localization.Errorf("no effect loaded")
	}
	fs, cache := w.ed.ProjectFileSystem(), w.ed.Cache()
	id := w.assetID
	if asCopy {
		id = ""
	}
	if id != "" {
		path := cache.SourcePath(id)
		if path == "" {
			return localization.Errorf("source missing. Save a copy")
		}
		if err := content_database.ValidateSourcePath(fs, path); err != nil {
			return err
		}
		data, err := fs.ReadFile(path)
		if err != nil {
			return err
		}
		if !bytes.Equal(data, w.baseline) {
			return errors.New(conflictMessage)
		}
	}
	var cc content_database.CachedContent
	var err error
	if !asCopy && id == "" && w.pendingPath != "" {
		cc, err = content_database.CreateDocumentAt(fs, cache, w.pendingPath, w.model.Data())
	} else {
		cc, err = content_database.SaveDocument(w.model.Effect().Name, id, w.model.Data(), content_database.Effect{}, fs, cache)
	}
	if err != nil {
		return err
	}
	w.assetID, w.pendingPath = cc.Id(), ""
	w.endComparison()
	w.model.MarkSaved()
	w.baseline = w.model.Data()
	w.modified = time.Time{}
	if id == "" {
		w.ed.Events().OnContentAdded.Execute([]string{w.assetID})
	}
	w.ed.Events().OnContentChangesSaved.Execute(w.assetID)
	w.refreshSource()
	w.message(w.Host.Messages.FormatLabel("editor.vfx.status.saved", "Saved {path}", localization.Args{"path": cc.Path}))
	return nil
}

func (w *Workspace) refreshSource() {
	path := w.sourcePath()
	if path == "" {
		path = w.Host.Messages.Label("editor.vfx.newAsset", "New asset")
	}
	if w.model.Dirty() {
		path = "* " + path
	}
	w.element("sourceState").InnerLabel().SetText(path)
	w.element("reloadEffect").UI.SetDisabled(w.assetID == "")
	w.element("compare").UI.SetDisabled(bytes.Equal(w.model.Data(), w.baseline))
	w.element("undoEffect").UI.SetDisabled(!w.model.CanUndo())
	w.element("redoEffect").UI.SetDisabled(!w.model.CanRedo())
}

func (w *Workspace) CheckContentGuidChange(c project.ContentGuidChange) error {
	if w.model == nil {
		return nil
	}
	for _, l := range w.model.Effect().Layers {
		if l.Appearance.Texture == c.From || kaiju_mesh.ParseMeshRef(l.Appearance.Mesh).Asset == c.From {
			return localization.Errorf("replace the asset in VFX layer %q and save first", l.Name)
		}
	}
	// A draft can also reference assets through unused recipes or fields
	// overridden in every instance. The project's disk scan misses those edits.
	report, err := vfx.Validate(w.model.Data())
	if err != nil {
		return err
	}
	if slices.Contains(report.Textures, c.From) || slices.ContainsFunc(report.Meshes, func(ref string) bool {
		return kaiju_mesh.ParseMeshRef(ref).Asset == c.From
	}) {
		return localization.Errorf("replace %q in the VFX recipes and save first", c.From)
	}
	return nil
}

func (w *Workspace) ContentGuidChanged(c project.ContentGuidChange) {
	if w.assetID == c.From {
		w.assetID = c.To
	}
}

func (w *Workspace) edit(apply func(*vfx.Effect)) bool {
	return w.finish(w.model.Edit(apply), w.selected)
}

func (w *Workspace) finish(err error, index int) bool {
	if err != nil {
		w.fail(err)
		w.refreshPending = true
		return false
	}
	w.selected = index
	w.changed()
	w.message(w.Host.Messages.Label("editor.vfx.previewUpdated", "Preview updated"))
	return true
}

func (w *Workspace) changed() {
	w.capture.Close()
	w.endComparison()
	w.selected = min(max(0, w.selected), w.model.Plan().Layers()-1)
	w.player.setDuration(previewDuration(w.model.Effect()))
	w.refreshPending = true
	w.readout = 0
}

func (w *Workspace) Undo() {
	if w.gallery.open {
		return
	}
	if w.model != nil && w.model.CanUndo() {
		if w.model.Undo() {
			w.changed()
			w.message(w.Host.Messages.Label("editor.vfx.undone", "Undone"))
		} else if err := w.model.Err(); err != nil {
			w.fail(err)
		}
	}
}

func (w *Workspace) Redo() {
	if w.gallery.open {
		return
	}
	if w.model != nil && w.model.CanRedo() {
		if w.model.Redo() {
			w.changed()
			w.message(w.Host.Messages.Label("editor.vfx.redone", "Redone"))
		} else if err := w.model.Err(); err != nil {
			w.fail(err)
		}
	}
}
