package animation_workspace

import (
	"context"
	"errors"
	"strings"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/authoring/animationdoc"
	"kaijuengine.com/editor/editor_overlay/confirm_prompt"
	"kaijuengine.com/editor/editor_overlay/content_selector"
	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/editor/project"
	"kaijuengine.com/engine/systems/animation"
	"kaijuengine.com/localization"
)

func (w *Workspace) stageDocument() *authoring.Document {
	return &authoring.Document{
		Stage: w.ed.StageView().Manager().Snapshot(),
		Files: w.ed.ProjectFileSystem(), Cache: w.ed.Cache(), Bindings: w.ed.Project().EntityData(),
	}
}

func (w *Workspace) Dirty() bool { return w.model != nil && w.model.Dirty() }

func (w *Workspace) UnsavedChanges() []editor_workspace.PendingChange {
	if !w.Dirty() {
		return nil
	}
	return []editor_workspace.PendingChange{{Name: w.model.Clip().Name, Save: func(done func(error)) {
		done(w.Save(false))
	}}}
}

func (w *Workspace) confirmReplace(apply func()) {
	if !w.Dirty() {
		apply()
		return
	}
	w.ed.BlurInterface()
	_, err := confirm_prompt.Show(w.Host, confirm_prompt.Config{
		Title: w.messages().Label("editor.anim.discardUnsavedAnimation", "Discard unsaved animation?"), Description: w.messages().Label("editor.anim.openingAnotherClipWillDiscardYourUnsaved", "Opening another clip will discard your unsaved edits."),
		ConfirmText: w.messages().Label("editor.anim.discard", "Discard"), CancelText: w.messages().Label("editor.motion.cancel", "Cancel"),
		OnConfirm: func() { w.ed.FocusInterface(); apply() }, OnCancel: w.ed.FocusInterface,
	})
	if err != nil {
		w.ed.FocusInterface()
		w.fail(err)
	}
}

func (w *Workspace) openPicker() {
	w.ed.BlurInterface()
	_, err := content_selector.Show(w.ed, "Animation", func(id string) {
		w.ed.FocusInterface()
		if id != "" {
			w.OpenAsset(id)
		}
	}, w.ed.FocusInterface)
	if err != nil {
		w.ed.FocusInterface()
		w.fail(err)
	}
}

func (w *Workspace) OpenAsset(id string) {
	w.confirmReplace(func() {
		asset, err := w.stageDocument().OpenAnimation("", id)
		if err != nil {
			w.fail(err)
			return
		}
		w.installSource(asset)
		w.message(w.messages().Label("editor.anim.opened", "Opened") + " " + asset.Path)
	})
}

func (w *Workspace) newClip() {
	m, err := animationdoc.NewDraft(animation.Clip{Name: "Animation", Duration: 1, FPS: 60})
	if err != nil {
		w.fail(err)
		return
	}
	// An untouched blank page should never prompt before opening an asset.
	m.MarkSaved()
	w.installSource(authoring.AnimationAsset{Model: m})
	w.message(w.messages().Label("editor.anim.chooseAStageEntityOrKeyA", "Choose a Stage entity or key a transform on self. Shift+Space plays or pauses the preview."))
}

func (w *Workspace) installSource(a authoring.AnimationAsset) {
	w.asset, w.model = a, a.Model
	w.time, w.playing, w.selected, w.target = 0, false, -1, 0
	w.inspector = inspectorState{cue: -1}
	w.setInput("savePath", a.Path)
	w.setInput("newSlot", "")
	w.setInput("clipAlias", "")
	w.refreshTargets()
	w.changed()
}

func (w *Workspace) sourcePath() string {
	if w.asset.ID != "" {
		return w.ed.Cache().SourcePath(w.asset.ID)
	}
	return w.asset.Path
}

func (w *Workspace) refreshSource() {
	path := w.sourcePath()
	if path == "" {
		path = w.messages().Label("editor.anim.untitled", "Untitled")
	}
	if w.Dirty() {
		path = "* " + path
	}
	// Keep unresolved roles visible even after other status messages
	// replace the result of a partial preview or undo.
	if _, missing := w.model.MissingTargets(w.links); len(missing) != 0 {
		path = w.messages().FormatLabel("editor.animUI.unbound", "Unbound {slots}", localization.Args{"slots": strings.Join(missing, ", ")}) + " · " + path
	}
	source := w.el("sourceName")
	source.InnerLabel().SetText(path)
	source.SetAttribute("title", path)
	w.el("undoClip").UI.SetDisabled(!w.model.CanUndo())
	w.el("redoClip").UI.SetDisabled(!w.model.CanRedo())
}

func (w *Workspace) Save(asCopy bool) error {
	err := w.saveClip(asCopy)
	if err != nil {
		w.fail(err)
	}
	return err
}

func (w *Workspace) saveClip(asCopy bool) error {
	a := w.asset
	if a.Model == nil {
		return errors.New("no animation loaded")
	}
	if asCopy || a.ID == "" {
		a.ID, a.Baseline = "", nil
		a.Path = strings.TrimSpace(w.el("savePath").UI.ToInput().Text())
		if a.Path == "" {
			a.Path = "Content/" + a.Model.Clip().Name + ".kanim"
		}
		if !strings.HasSuffix(a.Path, ".kanim") {
			a.Path += ".kanim"
		}
		if !strings.HasPrefix(a.Path, "Content/") {
			a.Path = "Content/" + a.Path
		}
		if asCopy && a.Path == w.sourcePath() {
			return errors.New("enter a new path in the Clip panel before saving a copy")
		}
	} else {
		a.Path = w.sourcePath()
		if a.Path == "" {
			return errors.New("source no longer exists, save a copy")
		}
	}
	fresh := a.ID == ""
	if _, err := a.Save(context.Background(), w.stageDocument()); err != nil {
		return err
	}
	w.asset = a
	w.setInput("savePath", a.Path)
	if fresh {
		w.ed.Events().OnContentAdded.Execute([]string{a.ID})
	}
	w.ed.Events().OnContentChangesSaved.Execute(a.ID)
	w.changed()
	w.message(w.messages().Label("editor.anim.saved", "Saved") + " " + a.Path)
	return nil
}

func (w *Workspace) ContentGuidChanged(c project.ContentGuidChange) {
	if w.asset.ID == c.From {
		w.asset.ID = c.To
		w.changed()
	}
}
