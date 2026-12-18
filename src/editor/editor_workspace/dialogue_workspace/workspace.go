// Package dialogue_workspace presents the project's optional dialogue graph.
// Registration belongs to the plugin. Importing this package adds no tabs.
package dialogue_workspace

import (
	"errors"
	"fmt"
	"reflect"
	"strings"

	"kaijuengine.com/editor/authoring"
	ds "kaijuengine.com/editor/authoring/dialoguestudio"
	"kaijuengine.com/editor/editor_overlay/confirm_prompt"
	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/editor/editor_workspace/common_workspace"
	"kaijuengine.com/engine/systems/dialogue"
	"kaijuengine.com/engine/systems/graph"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/platform/audio"
)

const ID = "dialogue"

type Workspace struct {
	common_workspace.CommonWorkspace
	ed                                      editor_workspace.WorkspaceEditorInterface
	file                                    ds.File
	saved, clipboard                        dialogue.Document
	history                                 graph.History[dialogue.Document]
	modified, draft, exchange               bool
	selected, actor, tab, view, locale, key string
	choice                                  int
	trail                                   []string
	visited                                 []row
	line                                    dialogue.Line
	voice                                   audio.VoiceHandle
}

func (*Workspace) ID() string                         { return ID }
func (*Workspace) DisplayName() string                { return "Dialogue" }
func (*Workspace) IsRequired() bool                   { return false }
func (*Workspace) Hotkeys() []common_workspace.HotKey { return nil }
func (w *Workspace) Open()                            { w.CommonOpen() }
func (w *Workspace) Close()                           { w.stopVoice(); w.CommonClose() }
func (w *Workspace) Shutdown()                        { w.stopVoice(); w.CommonShutdown(); *w = Workspace{} }
func (w *Workspace) Dirty() bool                      { return w.modified || w.draft }
func (w *Workspace) Path() string                     { return w.file.Path }
func (w *Workspace) HasUnsavedChanges() bool          { return w.Dirty() }

func (w *Workspace) Initialize(ed editor_workspace.WorkspaceEditorInterface) error {
	w.ed = ed
	err := w.InitializeWithUI(ed.Host(), "editor/ui/workspace/dialogue_workspace.go.html", nil, map[string]func(*document.Element){
		"action": func(e *document.Element) { w.report(w.action(e.Attribute("id"))) },
		"follow": w.follow, "search": func(*document.Element) { w.outline() },
		"changed": func(*document.Element) { w.draft = true; w.indicator() },
	})
	if err != nil {
		w.UiMan.Shutdown()
		return err
	}
	for _, id := range []string{"nodeList", "incoming", "outgoing", "castList", "languages", "localKeys", "replies", "issues", "played"} {
		w.element(id + "Row").UI.Hide()
	}
	w.element("spoken").UI.ToTextArea().SetReadOnly(true)
	for _, id := range []string{"spoken", "lineText", "translation"} {
		w.element(id).UI.ToTextArea().SetWrap(true)
	}
	w.field("path", ds.DefaultPath)
	w.field("scriptPath", "Dialogue/Main.txt")
	w.refresh()
	return nil
}

func (w *Workspace) element(id string) *document.Element {
	e, ok := w.Doc.GetElementById(id)
	if !ok {
		panic("Dialogue missing " + id)
	}
	return e
}
func (w *Workspace) text(id, value string)  { w.element(id).InnerLabel().SetText(value) }
func (w *Workspace) field(id, value string) { w.element(id).UI.ToInput().SetTextWithoutEvent(value) }
func (w *Workspace) input(id string) string {
	return strings.TrimSpace(w.element(id).UI.ToInput().Text())
}
func (w *Workspace) visible(id string, on bool) { w.element(id).UI.SetVisibility(on) }
func (w *Workspace) active(id string, on bool) {
	if on {
		w.Doc.SetElementClasses(w.element(id), "active")
	} else {
		w.Doc.SetElementClasses(w.element(id))
	}
}
func (w *Workspace) status(msg string) { w.text("status", msg) }
func (w *Workspace) report(err error) {
	if err != nil {
		w.status(err.Error())
	}
}
func (w *Workspace) indicator() {
	state := "Saved"
	if w.file.Path == "" {
		state = "No file"
	} else if w.Dirty() {
		state = "Unsaved"
	}
	w.text("dirty", state)
	w.element("undo").UI.SetDisabled(!w.draft && !w.history.CanUndo())
	w.element("redo").UI.SetDisabled(w.draft || !w.history.CanRedo())
}

func (w *Workspace) project() *authoring.Document {
	d := &authoring.Document{Files: w.ed.ProjectFileSystem(), Cache: w.ed.Cache()}
	if view := w.ed.StageView(); view != nil && view.Manager() != nil {
		d.Stage = view.Manager().Snapshot()
	}
	return d
}

func (w *Workspace) load(path string, create bool) error {
	var f ds.File
	if create {
		if w.ed.ProjectFileSystem().FileExists(path) {
			return errors.New("File exists. Use Open or choose another path.")
		}
		f = ds.File{Path: path, Document: dialogue.Document{Version: dialogue.Version, Start: "start", Nodes: []dialogue.Node{{ID: "start", Text: "Opening line"}}}}
	} else {
		var err error
		f, err = w.project().OpenDialogue(path)
		if err != nil {
			return err
		}
	}
	w.file = f
	w.saved = f.Document
	w.modified = create
	w.draft = false
	w.history.Clear()
	w.selected = f.Document.Start
	w.tab = "node"
	w.view = "flow"
	w.actor = ""
	w.locale = ""
	w.key = ""
	w.trail = nil
	w.choice = 0
	w.stopVoice()
	w.field("path", path)
	w.field("search", "")
	w.field("previewLocale", "")
	w.refresh()
	w.status(path)
	return nil
}
func (w *Workspace) openFile(create bool) error {
	path := w.input("path")
	if err := ds.CheckPath(path); err != nil {
		return err
	}
	if !w.Dirty() {
		return w.load(path, create)
	}
	w.ed.BlurInterface()
	_, err := confirm_prompt.Show(w.Host, confirm_prompt.Config{
		Title: "Discard unsaved dialogue?", Description: "Opening another document will replace this working copy.", ConfirmText: "Discard", CancelText: "Cancel", OnCancel: w.ed.FocusInterface,
		OnConfirm: func() { w.ed.FocusInterface(); w.report(w.load(path, create)) },
	})
	if err != nil {
		w.ed.FocusInterface()
	}
	return err
}
func (w *Workspace) revert() error {
	if !w.Dirty() {
		return w.load(w.Path(), false)
	}
	w.ed.BlurInterface()
	_, err := confirm_prompt.Show(w.Host, confirm_prompt.Config{Title: "Revert dialogue?", Description: "Discard all unsaved edits to this dialogue.", ConfirmText: "Revert", CancelText: "Cancel", OnCancel: w.ed.FocusInterface,
		OnConfirm: func() {
			w.ed.FocusInterface()
			if w.file.Revision != "" {
				w.report(w.load(w.Path(), false))
				return
			}
			w.file = ds.File{}
			w.modified = false
			w.draft = false
			w.history.Clear()
			w.trail = nil
			w.stopVoice()
			w.refresh()
			w.status("Draft discarded.")
		}})
	if err != nil {
		w.ed.FocusInterface()
	}
	return err
}
func (w *Workspace) Save() error {
	if w.file.Path == "" {
		return errors.New("Open or create a dialogue first.")
	}
	if err := w.apply(); err != nil {
		return err
	}
	f, err := w.project().SaveDialogue(w.file)
	if err != nil {
		w.audit()
		return err
	}
	w.file = f
	w.saved = f.Document
	w.modified = false
	w.field("path", f.Path)
	w.refresh()
	w.status("Saved " + f.Path)
	return nil
}

func (w *Workspace) exchangeScript(write bool) error {
	path := w.input("scriptPath")
	if write {
		data, err := w.file.Document.ExportScript()
		if err != nil {
			return err
		}
		if err = ds.WriteScript(w.ed.ProjectFileSystem(), path, string(data)); err != nil {
			return err
		}
		w.status("Exported " + path)
		return nil
	}
	data, err := ds.ReadScript(w.ed.ProjectFileSystem(), path)
	if err != nil {
		return err
	}
	d, err := dialogue.ImportScript([]byte(data))
	if err != nil {
		return err
	}
	w.replace(d)
	w.selected = d.Start
	w.trail = nil
	w.key = ""
	w.tab = "node"
	w.view = "flow"
	w.field("search", "")
	w.status("Imported as an edit. Review the graph and save to publish.")
	w.refresh()
	return nil
}

// File revisions are not part of undo. All snapshots are immutable. The
// workspace clones before edits so cancel, undo and failed saves stay local.
func (w *Workspace) replace(d dialogue.Document) {
	if !reflect.DeepEqual(d, w.file.Document) {
		w.history.Push(w.file.Document)
		w.file.Document = d
	}
	w.draft = false
	w.modified = w.file.Revision == "" || !reflect.DeepEqual(w.saved, d)
	w.indicator()
}
func (w *Workspace) Undo() {
	if w.draft {
		w.draft = false
		w.refresh()
		return
	}
	if d, ok := w.history.Undo(w.file.Document); ok {
		w.restore(d)
	}
}
func (w *Workspace) Redo() {
	if w.draft {
		return
	}
	if d, ok := w.history.Redo(w.file.Document); ok {
		w.restore(d)
	}
}
func (w *Workspace) restore(d dialogue.Document) {
	w.file.Document = d
	w.modified = w.file.Revision == "" || !reflect.DeepEqual(w.saved, d)
	w.view = "flow"
	w.stopVoice()
	w.refresh()
}

func (w *Workspace) action(id string) error {
	switch id {
	case "open", "new":
		return w.openFile(id == "new")
	case "revert":
		return w.revert()
	case "undo":
		w.Undo()
		return nil
	case "redo":
		w.Redo()
		return nil
	case "save":
		return w.Save()
	}
	if w.Path() == "" {
		return errors.New("Open or create a dialogue first.")
	}
	if err := w.apply(); err != nil {
		return err
	}
	switch id {
	case "play", "restart":
		return w.preview()
	case "check":
		w.audit()
		return nil
	case "audition":
		return w.audition()
	case "locate":
		w.navigate(w.line.ID)
		return nil
	case "script":
		w.exchange = !w.exchange
	case "export", "import":
		return w.exchangeScript(id == "export")
	case "start":
		w.navigate(w.file.Document.Start)
		return nil
	case "back":
		if n := len(w.trail); n > 0 {
			w.selected = w.trail[n-1]
			w.trail = w.trail[:n-1]
			w.choice = 0
			w.key = ""
		}
	case "edit", "apply":
	case "node", "cast", "locale":
		w.tab = id
	case "useCast":
		w.tab = "cast"
	case "openLanguage":
		if !dialogue.ValidID(w.input("language")) {
			return errors.New("Enter a language code first.")
		}
		w.locale = w.input("language")
		w.key = ""
	case "pickActor", "pickLine", "pickVoice", "pickLineSprite", "pickMusic", "pickActorSprite":
		return w.pick(id)
	default:
		if err := w.mutate(id); err != nil {
			return err
		}
	}
	w.view = "flow"
	w.stopVoice()
	w.refresh()
	return nil
}

func (w *Workspace) navigate(id string) {
	if _, ok := w.file.Document.Node(id); !ok {
		w.status(fmt.Sprintf("Missing node %q", id))
		return
	}
	if w.selected != id {
		w.trail = append(w.trail, w.selected)
		w.selected = id
		w.choice = 0
		w.key = ""
	}
	w.view = "flow"
	w.stopVoice()
	w.refresh()
}
