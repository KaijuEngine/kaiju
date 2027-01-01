package motion_workspace

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/authoring/motiondoc"
	"kaijuengine.com/editor/editor_overlay/confirm_prompt"
	"kaijuengine.com/editor/editor_overlay/content_selector"
	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/editor/project"
	runtime "kaijuengine.com/engine/motion/motiondoc"
	"kaijuengine.com/localization"
)

func (w *Workspace) document() *authoring.Document {
	return &authoring.Document{Files: w.ed.ProjectFileSystem(), Cache: w.ed.Cache()}
}
func (w *Workspace) Dirty() bool {
	return w.inspector.editSource || w.draft != nil && w.draft.Revision() != w.baseline
}
func (w *Workspace) UnsavedChanges() []editor_workspace.PendingChange {
	if !w.Dirty() {
		return nil
	}
	return []editor_workspace.PendingChange{{Name: "Motion FX " + w.asset.Path, Save: func(done func(error)) { done(w.Save(false)) }}}
}
func (w *Workspace) confirmReplace(fn func()) {
	if w.proposal != nil || w.inspector.editSource {
		w.message(w.messages().Label("editor.motion.finishReviewingTheProposalOrSourceFirst", "Finish reviewing the proposal or source first"))
		return
	}
	if !w.Dirty() {
		fn()
		return
	}
	w.ed.BlurInterface()
	_, err := confirm_prompt.Show(w.Host, confirm_prompt.Config{Title: w.messages().Label("editor.motion.discardUnsavedMotionEdits", "Discard unsaved Motion edits?"), Description: w.messages().Label("editor.motion.openingAnotherCompositionWillDiscardThisDraft", "Opening another composition will discard this draft."), ConfirmText: w.messages().Label("editor.anim.discard", "Discard"), CancelText: w.messages().Label("editor.motion.cancel", "Cancel"), OnConfirm: func() { w.ed.FocusInterface(); fn() }, OnCancel: w.ed.FocusInterface})
	if err != nil {
		w.ed.FocusInterface()
		w.message(w.errorText(err))
	}
}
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
		w.message(w.errorText(err))
	}
}
func (w *Workspace) OpenAsset(id string) {
	w.confirmReplace(func() {
		src, doc, err := w.document().OpenMotionAsset("", id)
		if err == nil {
			data, _ := json.Marshal(doc)
			err = w.load(src, data)
		}
		if err != nil {
			w.message(w.errorText(err))
			return
		}
		w.message(w.messages().Label("editor.anim.opened", "Opened") + " " + src.Path)
	})
}
func (w *Workspace) newAsset() {
	if err := w.load(authoring.MotionSource{}, []byte(`{"version":1,"width":1280,"height":720,"duration":4,"fps":60,"shapes":[]}`)); err != nil {
		w.message(w.errorText(err))
		return
	}
	w.message(w.messages().Label("editor.motion.addTextOrAShapeChooseEnter", "Add text or a shape, choose Enter and pull from its finished position"))
}
func (w *Workspace) load(src authoring.MotionSource, data []byte) error {
	d, err := motiondoc.New(data)
	if err != nil {
		return err
	}
	c, err := w.compile(d)
	if err != nil {
		return err
	}
	w.reset(src, d.Revision())
	w.install(d, c)
	if w.Doc != nil {
		w.fitCanvas()
	}
	return nil
}
func (w *Workspace) reset(src authoring.MotionSource, base string) {
	w.asset, w.baseline = src, base
	w.selection = nil
	w.canvas.autoKey, w.timing.collapsed, w.lesson = false, nil, lessonState{cue: w.lesson.cue}
	w.timing.previous, w.timing.key, w.timing.start = "", 0, 0
	w.timing.kind, w.timing.mark, w.timing.span, w.timing.scroll = "", "", 0, 0
	w.time = 0
	w.track, w.scope, w.mode, w.solo = "", "", "design", ""
	w.hidden, w.locked = map[string]bool{}, map[string]bool{}
	w.inspector = inspectorState{page: "properties"}
	if w.Doc != nil {
		w.setInput("motionPath", src.Path)
		w.setInput("objectSearch", "")
	}
}
func (w *Workspace) Save(copyAs bool) error {
	err := w.save(copyAs)
	if err != nil {
		w.message(w.errorText(err))
	}
	return err
}
func (w *Workspace) save(copyAs bool) error {
	if w.draft == nil || w.proposal != nil || w.original != nil || w.inspector.editSource {
		return errors.New("finish editing or reviewing before saving")
	}
	if err := w.checkLinks(); err != nil {
		return err
	}
	src := w.asset
	if copyAs || src.ID == "" {
		path := strings.TrimSpace(w.el("motionPath").UI.ToInput().Text())
		if path == "" {
			path = "Motion"
		}
		if !strings.HasPrefix(path, "Content/") {
			path = "Content/" + path
		}
		if !strings.HasSuffix(path, ".kmotion") {
			path += ".kmotion"
		}
		src = authoring.MotionSource{Path: path}
	}
	out, err := w.document().SaveMotionAsset(context.Background(), src, w.draft.Data())
	if err != nil {
		return err
	}
	w.asset = authoring.MotionSource{ID: out["id"].(string), Path: src.Path, Revision: out["revision"].(string)}
	w.baseline = w.draft.Revision()
	w.setInput("motionPath", src.Path)
	if src.ID == "" {
		w.ed.Events().OnContentAdded.Execute([]string{w.asset.ID})
	}
	w.ed.Events().OnContentChangesSaved.Execute(w.asset.ID)
	w.message(w.messages().Label("editor.anim.saved", "Saved") + " " + src.Path)
	w.refresh()
	return nil
}
func (w *Workspace) ContentGuidChanged(c project.ContentGuidChange) {
	if w.asset.ID == c.From {
		w.asset.ID = c.To
		w.refresh()
	}
}

type compiledDraft struct {
	*runtime.Composition
	links project.MotionRevisions
}

func (w *Workspace) checkLinks() error {
	if len(w.links) == 0 {
		return nil
	}
	return w.links.Check(w.ed.ProjectFileSystem(), w.ed.Cache())
}

func (w *Workspace) compile(d *motiondoc.Draft) (*compiledDraft, error) {
	sources := project.MotionSources{Files: w.ed.ProjectFileSystem(), Index: w.ed.Cache()}
	c, err := sources.Compile(d.Data(), nil)
	if err != nil {
		return nil, err
	}
	c.Canvas.SetAssets(w.Host.AssetDatabase())
	return &compiledDraft{c, sources.Linked}, nil
}
func list(v any) []any { a, _ := v.([]any); return a }
func str(v any) string { s, _ := v.(string); return s }
func walkShapes(items any, parent string, visit func(fields, string)) {
	for _, raw := range list(items) {
		s := raw.(fields)
		visit(s, parent)
		walkShapes(s["children"], str(s["id"]), visit)
	}
}
func (w *Workspace) shape(id string) fields { return w.shapes[id] }
func (w *Workspace) unique(prefix string) string {
	used := map[string]bool{}
	for _, key := range []string{"tracks", "moments", "events"} {
		for _, x := range list(w.source[key]) {
			used[str(x.(fields)["id"])] = true
		}
	}
	for i := 1; ; i++ {
		id := fmt.Sprintf("%s%d", prefix, i)
		if !used[id] && w.shape(id) == nil {
			return id
		}
	}
}

// Index the displayed revision. During comparison the accepted draft and its
// history remain intact while the inspector and strip follow Before/After.
func (w *Workspace) indexSource(d *motiondoc.Draft) {
	w.source, _ = d.Source()
	w.shapes = map[string]fields{}
	w.parents = map[string]string{}
	walkShapes(w.source["shapes"], "", func(s fields, p string) {
		id := str(s["id"])
		w.shapes[id], w.parents[id] = s, p
	})
	w.canvas.owners = nil
}

func (w *Workspace) install(d *motiondoc.Draft, c *compiledDraft) {
	w.endPreview()
	if w.comp != nil {
		w.comp.Canvas.Close()
	}
	w.draft, w.comp, w.links = d, c.Composition, c.links
	w.indexSource(d)
	w.selection = slices.DeleteFunc(w.selection, func(id string) bool { return w.shape(id) == nil })
	if w.shape(w.scope) == nil {
		w.scope = ""
	}
	if w.shape(w.solo) == nil {
		w.solo = ""
	}
	if !slices.ContainsFunc(list(w.source["tracks"]), func(v any) bool { return v.(fields)["id"] == w.track }) {
		w.track = ""
	}
	w.player = c.Canvas.Player()
	w.loop = w.player.Loop
	w.seek(w.time)
	w.visibility()
	w.refresh()
}
func (w *Workspace) visibility() {
	w.canvas.sampled = nil
	w.timing.thumbs = nil
	hidden := w.hidden
	if w.solo != "" && w.shape(w.solo) != nil {
		// Hide the siblings along the path from the root to the isolated object.
		path := map[string]bool{}
		for id := w.solo; id != ""; id = w.parents[id] {
			path[id] = true
		}
		path[""] = true
		hidden = maps.Clone(w.hidden)
		for id, parent := range w.parents {
			if path[parent] && !path[id] && parent != w.solo {
				hidden[id] = true
			}
		}
	}
	w.comp.Canvas.SetHiddenIDs(hidden)
	w.redraw = true
	w.refresh()
}

// Locks protect a subtree and its animation even when a transaction replaces
// the source. Parameter and moment edits intentionally remain shared.
func (w *Workspace) checkLocks(d *motiondoc.Draft) error {
	if len(w.locked) == 0 {
		return nil
	}
	next, _ := d.Source()
	matching := map[string]bool{}
	walkShapes(next["shapes"], "", func(s fields, p string) {
		id := str(s["id"])
		if w.locked[id] && p == w.parents[id] && reflect.DeepEqual(s, w.shape(id)) {
			matching[id] = true
		}
	})
	for id := range w.locked {
		if w.shape(id) != nil && !matching[id] {
			return &displayError{fmt.Errorf("unlock %s before editing", id), func(w *Workspace) string {
				return w.messages().FormatLabel("editor.animUI.motionError.UnlockObjectBeforeEditing", "unlock {object} before editing", localization.Args{"object": id})
			}}
		}
	}
	tracks := func(doc fields) []any {
		var result []any
		for _, item := range list(doc["tracks"]) {
			for id := str(item.(fields)["target"]); id != ""; id = w.parents[id] {
				if w.locked[id] {
					result = append(result, item)
					break
				}
			}
		}
		return result
	}
	if !reflect.DeepEqual(tracks(next), tracks(w.source)) {
		return errors.New("unlock the animation target first")
	}
	return nil
}
func (w *Workspace) endPreview() {
	if w.original != nil {
		w.comp.Canvas.Close()
		w.comp, w.original = w.original, nil
		w.redraw = true
	}
}
func (w *Workspace) prepare(edits []edit) (*motiondoc.Draft, *compiledDraft, error) {
	if w.proposal != nil {
		return nil, nil, errors.New("accept or discard the proposal first")
	}
	d, err := w.draft.Apply(w.draft.Revision(), edits)
	if err != nil {
		return nil, nil, err
	}
	if err = w.checkLocks(d); err != nil {
		return nil, nil, err
	}
	c, err := w.compile(d)
	return d, c, err
}
func (w *Workspace) previewComposition(edits []edit) (*runtime.Composition, error) {
	// A local drag needs only a sampled canvas. Linked assets, non-stock
	// media and locked subtrees still go through the project checks.
	if w.proposal == nil && len(w.links) == 0 && len(w.locked) == 0 {
		doc, err := w.draft.Preview(edits)
		if err != nil {
			return nil, err
		}
		if c, err := doc.Compile(nil, nil); err == nil {
			c.Canvas.SetAssets(w.Host.AssetDatabase())
			return c, nil
		}
	}
	_, c, err := w.prepare(edits)
	if err != nil {
		return nil, err
	}
	return c.Composition, nil
}
func (w *Workspace) previewEdits(edits ...edit) error {
	if len(edits) == 0 {
		w.endPreview()
		return nil
	}
	c, err := w.previewComposition(edits)
	if err != nil {
		return err
	}
	w.endPreview()
	w.original, w.comp = w.comp, c
	w.redraw = true
	if len(w.hidden) > 0 || w.solo != "" {
		w.visibility()
	}
	return nil
}
func (w *Workspace) apply(edits ...edit) bool {
	if w.proposal != nil || w.inspector.editSource {
		w.message(w.messages().Label("editor.motion.finishReviewingBeforeEditing", "Finish reviewing before editing"))
		return false
	}
	w.endPreview()
	d, c, err := w.prepare(edits)
	if err != nil {
		w.message(w.errorText(err))
		w.refresh()
		return false
	}
	w.install(d, c)
	return true
}
func (w *Workspace) history(redo bool) error {
	if w.proposal != nil || w.original != nil || w.draft == nil || w.inspector.editSource {
		return errors.New("finish editing before changing history")
	}
	var d *motiondoc.Draft
	var err error
	if redo {
		d, err = w.draft.Redo()
	} else {
		d, err = w.draft.Undo()
	}
	if err != nil {
		return err
	}
	if err = w.checkLocks(d); err != nil {
		return err
	}
	c, err := w.compile(d)
	if err == nil {
		w.install(d, c)
	}
	return err
}
func (w *Workspace) Undo() {
	if err := w.history(false); err != nil {
		w.message(w.errorText(err))
	}
}
func (w *Workspace) Redo() {
	if err := w.history(true); err != nil {
		w.message(w.errorText(err))
	}
}
