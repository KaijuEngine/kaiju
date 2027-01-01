package material_workspace

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"uuid"

	"kaijuengine.com/editor/authoring"
	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/editor/editor_overlay/confirm_prompt"
	"kaijuengine.com/editor/editor_overlay/content_selector"
	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/editor/project"
	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/systems/crashreport"
	"kaijuengine.com/materials"
)

func (w *Workspace) pick(kind string, fn func(string)) {
	w.ed.BlurInterface()
	_, err := content_selector.Show(w.ed, kind, func(id string) {
		w.ed.FocusInterface()
		if id != "" {
			fn(id)
		}
	}, w.ed.FocusInterface)
	if err != nil {
		w.ed.FocusInterface()
		w.report(err)
	}
}
func (w *Workspace) confirm(fn func()) {
	if w.cancelSave != nil {
		w.status(w.messages().Label("editor.panel.waitForTheMaterialBuildToFinish", "Wait for the material build to finish"))
		return
	}
	if !w.dirty {
		fn()
		return
	}
	w.ed.BlurInterface()
	_, err := confirm_prompt.Show(w.Host, confirm_prompt.Config{
		Title: w.messages().Label("editor.material.more.discard", "Discard unsaved material?"), Description: w.messages().Label("editor.material.more.discardHint", "Opening another material discards your current edits."), ConfirmText: w.messages().Label("editor.material.more.discardButton", "Discard"), CancelText: w.messages().Label("editor.cancel", "Cancel"),
		OnConfirm: func() { w.ed.FocusInterface(); fn() }, OnCancel: w.ed.FocusInterface,
	})
	if err != nil {
		w.ed.FocusInterface()
		w.report(err)
	}
}
func (w *Workspace) preset(id string) {
	s, err := ms.FromPreset(id)
	if err != nil {
		w.report(err)
		return
	}
	w.install(s, "", nil)
}
func (w *Workspace) install(s ms.State, id string, raw []byte) {
	w.endExploration()
	w.quality = qualityState{}
	w.exploration = explorationState{}
	w.state, w.baseline, w.assetID, w.original = s, s, id, raw
	w.returnToCamera = nil
	w.expanded = false
	w.history = ms.History{}
	w.selected, w.layer = "", ""
	w.folded = map[string]bool{}
	w.graph.Reset()
	w.soloID = ""
	if w.preview.pinned != nil {
		_ = w.preview.compare()
	}
	if w.preview.live != nil {
		w.preview.live.bypass = false
	}
	if s.Doc.Domain == materials.DomainCamera {
		w.options(w.el("backend"), []string{"Camera GLSL"}, "Camera GLSL")
		w.options(w.el("catalog"), cameraCatalogs, "Nodes")
		w.showTab("graph")
		w.changed()
		w.status(w.messages().Label("editor.panel.cameraEffectCompareTogglesTheEffectSave", "Camera Effect · Compare toggles the effect. Save to add it in Lighting."))
		return
	}
	w.options(w.el("backend"), []string{"Mesh GLSL", "GLSL", "WGSL"}, "Mesh GLSL")
	w.options(w.el("catalog"), catalogs, "Materials")
	w.showTab("appearance")
	w.category("Materials")
	w.changed()
	w.status(w.messages().Label("editor.panel.dragToOrbitScrollToZoomCompare", "Drag to orbit. Scroll to zoom. Compare pins the current view."))
}

// OpenAsset handles explicit Studio requests from the picker and asset menus.
// Check the selection before asking the artist to discard unsaved edits.
func (w *Workspace) OpenAsset(id string) {
	raw, err := w.read(id)
	var s ms.State
	if err == nil {
		s, err = ms.ReadSource(raw)
	}
	if err == nil {
		w.confirm(func() { w.install(s, id, raw) })
		return
	}
	message := w.diagnostic(err.Error())
	if errors.Is(err, ms.ErrNoGraph) {
		message = w.messages().Label("editor.material.more.native", "This native material has no editable Studio graph. To edit its source, select it in Content and choose Open in editor.")
	}
	w.ed.BlurInterface()
	_, err = confirm_prompt.Show(w.Host, confirm_prompt.Config{
		Title:       w.messages().Label("editor.material.more.openFailed", "Material Studio can't open this material"),
		Description: message, CancelText: w.messages().Label("editor.close", "Close"), OnCancel: w.ed.FocusInterface,
	})
	if err != nil {
		w.ed.FocusInterface()
		w.status(message)
	}
}

// OpenMaterial returns false for native materials so Content can open their
// source in the code editor. Studio handles errors in embedded graphs itself.
func (w *Workspace) OpenMaterial(id string) bool {
	return w.openMaterial(id, nil)
}

// OpenCameraEffect remembers which use of a shared graph the artist was editing.
func (w *Workspace) OpenCameraEffect(id string, back func()) bool {
	return w.openMaterial(id, back)
}

func (w *Workspace) openMaterial(id string, back func()) bool {
	raw, err := w.read(id)
	if err != nil {
		if w.active {
			w.report(err)
		}
		return false
	}
	var envelope struct{ Studio json.RawMessage }
	if json.Unmarshal(raw, &envelope) != nil || len(envelope.Studio) == 0 {
		return false
	}
	if !w.active {
		if err = w.ed.SelectWorkspace(ID); err != nil {
			w.report(err)
			return true
		}
	}
	w.confirm(func() {
		s, err := ms.ReadSource(raw)
		if err != nil {
			w.report(err)
			return
		}
		w.install(s, id, raw)
		if back != nil && s.Doc.Domain == materials.DomainCamera {
			w.returnToCamera = back
			w.status(w.messages().Label("editor.panel.saveChangesToUpdateAllUsesBack", "Save changes to update all uses. Back to Camera returns to this pass."))
		}
	})
	return true
}
func (w *Workspace) read(id string) ([]byte, error) {
	path := w.ed.Cache().SourcePath(id)
	fs := w.ed.ProjectFileSystem()
	if path == "" {
		return nil, errors.New("source missing, save a copy")
	}
	if err := db.ValidateSourcePath(fs, path); err != nil {
		return nil, err
	}
	return fs.ReadFile(path)
}

func (w *Workspace) UnsavedChanges() []editor_workspace.PendingChange {
	if !w.dirty && w.cancelSave == nil {
		return nil
	}
	return []editor_workspace.PendingChange{{Name: w.state.Doc.Name, Save: func(done func(error)) {
		// Join an existing build instead of racing it with another publish.
		if w.cancelSave == nil {
			if err := w.Save(false); err != nil {
				done(err)
				return
			}
		}
		w.saveDone = done
	}}}
}

// Save publishes a single atomic source + runtime package. The immutable
// snapshot can be compiled without blocking the inspector or holding a lock.
func (w *Workspace) Save(asCopy bool) error {
	crashreport.Breadcrumb("Saving material")
	if w.cancelSave != nil {
		return errors.New("material build already in progress")
	}
	snapshot := w.state
	if err := ms.ValidateName(snapshot.Doc.Name); err != nil {
		return err
	}
	id := w.assetID
	create := asCopy || id == ""
	if !create && snapshot.IsAlternative() && !w.baseline.IsAlternative() {
		return errors.New("publish the alternative as a separate material to keep the master editable")
	}
	if create {
		id = uuid.NewV7().String()
	}
	ctx, cancel := context.WithCancel(context.Background())
	w.cancelSave = cancel
	w.header()
	w.status(w.messages().Label("editor.panel.building", "Building ") + snapshot.Doc.Name)
	host := w.Host
	doc := &authoring.Document{Cache: w.ed.Cache(), Files: w.ed.ProjectFileSystem()}
	go func() {
		raw, err := doc.CookStudio(ctx, snapshot, id)
		if ctx.Err() != nil {
			return
		}
		host.RunOnMainThread(func() {
			if ctx.Err() != nil {
				return
			}
			cancel()
			w.cancelSave = nil
			if err == nil {
				err = w.publish(snapshot, id, create, raw)
			}
			w.report(err)
			w.header()
			if done := w.saveDone; done != nil {
				w.saveDone = nil
				done(err)
			}
		})
	}()
	return nil
}

func (w *Workspace) publish(snapshot ms.State, id string, create bool, raw []byte) error {
	fs, cache := w.ed.ProjectFileSystem(), w.ed.Cache()
	if !create {
		current, err := w.read(id)
		if err != nil {
			return err
		}
		if !bytes.Equal(current, w.original) {
			return errors.New("Material changed on disk. Reopen or save a copy.")
		}
	} else if _, err := cache.Read(id); err == nil {
		return errors.New("material id already in use")
	}
	cc, err := db.SaveDocument(snapshot.Doc.Name, id, raw, db.Material{}, fs, cache)
	if err != nil {
		return err
	}
	written, err := fs.ReadFile(cc.Path)
	if err != nil {
		return err
	}
	if w.assetID != id {
		w.returnToCamera = nil
	}
	w.assetID, w.original, w.baseline = id, written, snapshot
	w.changed()
	if create {
		w.ed.Events().OnContentAdded.Execute([]string{id})
	}
	w.ed.Events().OnContentChangesSaved.Execute(id)
	if err := w.ed.Project().PackageDebug(); err != nil {
		return fmt.Errorf("saved %s, debug assets are stale: %w", cc.Path, err)
	}
	if err := w.reloadMaterial(id); err != nil {
		return err
	}
	w.status(w.messages().Label("editor.panel.saved", "Saved ") + cc.Path)
	return nil
}

func (w *Workspace) reloadMaterial(id string) error {
	w.Host.Window.GpuInstance.PrimaryDevice().InvalidateCameraEffects()
	runtime := w.Host.MaterialCache()
	if _, ok := runtime.FindMaterial(id); ok {
		if err := runtime.ReplaceMaterial(id); err != nil {
			w.stale[id] = true
			return fmt.Errorf("Saved. The previous material is still active. Correct the reload error and save again. %w", err)
		}
		w.ed.StageView().Manager().SyncMaterialBindings(id)
	}
	delete(w.stale, id)
	return nil
}
func (w *Workspace) apply() {
	if w.stale[w.assetID] {
		w.status(w.messages().Label("editor.panel.thePreviousMaterialIsStillActiveResolve", "The previous material is still active. Resolve the reload error and save before applying."))
		return
	}
	if w.dirty || w.assetID == "" || w.cancelSave != nil {
		w.status(w.messages().Label("editor.panel.saveTheMaterialBeforeApplying", "Save the material before applying"))
		return
	}
	if w.state.Doc.Domain == materials.DomainCamera {
		id := w.assetID
		workspace, _ := w.ed.Workspace("lighting")
		target, ok := workspace.(interface{ AddCameraEffect(string) error })
		if !ok {
			w.status(w.messages().Label("editor.panel.lightingIsUnavailable", "Lighting is unavailable"))
			return
		}
		if err := w.ed.SelectWorkspace("lighting"); err != nil {
			w.report(err)
			return
		}
		if w.returnToCamera != nil {
			w.returnToCamera()
		} else {
			w.report(target.AddCameraEffect(id))
		}
		return
	}
	stage, _ := w.ed.Workspace("stage")
	target, ok := stage.(interface{ ApplyStudioMaterial(string) error })
	if !ok {
		w.status(w.messages().Label("editor.panel.stageIsUnavailable", "Stage is unavailable"))
		return
	}
	if err := target.ApplyStudioMaterial(w.assetID); err != nil {
		w.report(err)
		return
	}
	w.status(w.messages().Label("editor.panel.appliedToSelectionUseStageToReview", "Applied to selection. Use Stage to review, undo or save."))
}

func (w *Workspace) CheckContentGuidChange(c project.ContentGuidChange) error {
	if w.assetID == c.From {
		return errors.New("open a different Studio material before changing this ID")
	}
	for _, p := range w.state.Doc.Parameters {
		if p.Asset == c.From {
			return fmt.Errorf("replace texture %s in Material Studio first", p.ID)
		}
	}
	return nil
}
