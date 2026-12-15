/******************************************************************************/
/* ui_workspace.go                                                            */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package ui_workspace

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/automation"
	"kaijuengine.com/editor/editor_overlay/confirm_prompt"
	"kaijuengine.com/editor/editor_overlay/file_browser"
	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/editor/editor_workspace/common_workspace"
	"kaijuengine.com/editor/editor_workspace_registry"
	"kaijuengine.com/editor/project"
	"kaijuengine.com/engine/systems/events"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/css"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/rendering/textures"
)

const ID = "ui"
const DisplayName = "UI Studio"

func init() { editor_workspace_registry.Register(&UIWorkspace{}) }

type UIWorkspace struct {
	common_workspace.CommonWorkspace
	ed             editor_workspace.WorkspaceEditorInterface
	source, sample *ui.TextArea
	draft          *authoring.StudioDocument
	subscription   events.Id
	cancel         context.CancelFunc
	ready          chan frame
	texture        string
	aspect         float32
}

type frame struct {
	image         []byte
	diagnostic    string
	width, height int
	err           error
}

func (*UIWorkspace) ID() string          { return ID }
func (*UIWorkspace) DisplayName() string { return DisplayName }
func (*UIWorkspace) IsRequired() bool    { return false }

func (w *UIWorkspace) Initialize(ed editor_workspace.WorkspaceEditorInterface) error {
	w.ed = ed
	err := w.InitializeWithUI(ed.Host(), "editor/ui/workspace/ui_workspace.go.html", nil, map[string]func(*document.Element){
		"create": func(*document.Element) { w.create() },
		"open":   func(*document.Element) { w.browse() },
		"save":   func(*document.Element) { w.save() },
		"render": func(*document.Element) { w.render() },
		"undo":   func(*document.Element) { w.travel(false) },
		"redo":   func(*document.Element) { w.travel(true) },
		"styles": func(*document.Element) { w.styles() },
	})
	if err != nil {
		return err
	}
	w.source = w.element("source").UI.ToTextArea()
	w.source.SetWrap(true)
	w.sample = w.element("sample").UI.ToTextArea()
	w.sample.SetTextWithoutEvent("{}")
	w.element("catalog").UI.ToTextArea().SetReadOnly(true)
	w.element("frame").UIPanel.DontFitContent()
	w.element("frame").UI.Hide()
	w.source.SetTextWithoutEvent(starter)
	for _, id := range []string{"source", "sample", "width", "height", "dpr", "seconds"} {
		w.element(id).UI.AddEvent(ui.EventTypeChange, func() { w.stop(); w.status("Preview out of date. Render to refresh.") })
	}
	w.subscription = ed.Events().OnRequestOpenUI.Add(func(id string) {
		if e := ed.SelectWorkspace(ID); e == nil {
			w.load(id)
		}
	})
	return nil
}
func (w *UIWorkspace) project() *authoring.Document {
	return &authoring.Document{Files: w.ed.ProjectFileSystem(), Cache: w.ed.Cache()}
}
func (w *UIWorkspace) element(id string) *document.Element {
	e, _ := w.Doc.GetElementById(id)
	return e
}
func (w *UIWorkspace) input(id string) string {
	return strings.TrimSpace(w.element(id).UI.ToInput().Text())
}
func (w *UIWorkspace) status(msg string) { w.element("status").InnerLabel().SetText(msg) }
func (w *UIWorkspace) Open()             { w.CommonOpen() }
func (w *UIWorkspace) Close()            { w.CommonClose() }
func (w *UIWorkspace) Shutdown() {
	w.stop()
	w.ed.Events().OnRequestOpenUI.Remove(w.subscription)
	w.CommonShutdown()
	w.release()
	*w = UIWorkspace{}
}
func (w *UIWorkspace) Hotkeys() []common_workspace.HotKey {
	return []common_workspace.HotKey{{Ctrl: true, Keys: []hid.KeyboardKey{hid.KeyboardKeyS}, Call: w.save}}
}
func (w *UIWorkspace) ContentGuidChanged(c project.ContentGuidChange) {
	if s := w.draft; s != nil && (s.ID() == c.From || len(c.Affected) > 0) {
		if err := s.Clone().Check(w.project()); err != nil {
			w.stop()
			w.status(err.Error())
		}
	}
}
func (w *UIWorkspace) styles() {
	var b strings.Builder
	for _, c := range css.Catalog(w.input("search")) {
		fmt.Fprintf(&b, "%s   %s   %s %s\n", c.Property, c.Status, strings.Join(c.Examples, ", "), c.Limit)
	}
	if b.Len() == 0 {
		b.WriteString("No matching properties")
	}
	w.element("catalog").UI.ToTextArea().SetTextWithoutEvent(b.String())
}

func (w *UIWorkspace) replace(s *authoring.StudioDocument) {
	apply := func() {
		w.stop()
		w.draft = s
		w.source.SetTextWithoutEvent(s.Source())
		w.sample.SetTextWithoutEvent("{}")
		w.element("path").UI.ToInput().SetTextWithoutEvent(s.Path())
		w.element("title").InnerLabel().SetText(s.Path())
		w.element("frame").UI.Hide()
		w.render()
	}
	if !w.unsaved() {
		apply()
		return
	}
	w.ed.BlurInterface()
	_, err := confirm_prompt.Show(w.Host, confirm_prompt.Config{
		Title: "Discard UI changes?", Description: "The current source has unsaved edits.",
		ConfirmText: "Discard", CancelText: "Keep editing",
		OnConfirm: func() { w.ed.FocusInterface(); apply() }, OnCancel: w.ed.FocusInterface,
	})
	if err != nil {
		w.ed.FocusInterface()
		w.status(err.Error())
	}
}
func (w *UIWorkspace) EditingUI(path string) bool {
	if w.draft == nil {
		return w.unsaved() && strings.EqualFold(w.input("path"), path)
	}
	return strings.EqualFold(w.draft.Path(), path)
}

func (w *UIWorkspace) unsaved() bool {
	if w.draft == nil {
		return w.source.Text() != starter
	}
	return w.draft.Dirty() || w.draft.Source() != w.source.Text()
}
func (w *UIWorkspace) create() {
	s, err := authoring.NewStudio(w.project(), w.input("path"), starter)
	if err != nil {
		w.status(err.Error())
		return
	}
	w.replace(s)
}
func (w *UIWorkspace) load(key string) {
	s, err := authoring.OpenStudio(w.project(), key)
	if err != nil {
		w.status(err.Error())
		return
	}
	w.replace(s)
}
func (w *UIWorkspace) browse() {
	w.ed.BlurInterface()
	fs := w.ed.ProjectFileSystem()
	file_browser.Show(w.Host, file_browser.Config{
		Title: "Open UI Studio document", StartingPath: fs.FullPath("Content"), ExtFilter: []string{".kui"}, OnlyFiles: true,
		OnCancel: w.ed.FocusInterface, OnConfirm: func(paths []string) {
			w.ed.FocusInterface()
			if len(paths) > 0 {
				w.load(fs.NormalizePath(paths[0]))
			}
		},
	})
}

// The source text may temporarily be invalid. Keep it intact and expose a
// private, parsed copy to automation without advancing the artist's history.
func (w *UIWorkspace) StudioSnapshot() (automation.UIState, error) {
	var snap automation.UIState
	if err := json.Unmarshal([]byte(w.sample.Text()), &snap.Data); err != nil || snap.Data == nil {
		return snap, errors.New("Sample data must be a JSON object")
	}
	var err error
	if w.draft == nil {
		snap.Document, err = authoring.NewStudio(w.project(), w.input("path"), w.source.Text())
	} else {
		snap.Document = w.draft.Clone()
		err = snap.Document.Patch(w.draft.Revision(), []authoring.StudioEdit{{Op: "replace", Value: w.source.Text()}})
	}
	return snap, err
}
func (w *UIWorkspace) ApplyStudio(base string, next *authoring.StudioDocument, data automation.Args) error {
	current, err := w.StudioSnapshot()
	if err != nil {
		return err
	}
	s := current.Document
	if !reflect.DeepEqual(current.Data, data) {
		return errors.New("UI sample data differs from the preview, refresh ui.current")
	}
	if next == nil || s.Revision() != base || s.Path() != next.Path() || s.ID() != next.ID() {
		return errors.New("UI Studio changed, inspect ui.current again")
	}
	if err = next.Check(w.project()); err != nil {
		return err
	}
	if err = s.Patch(base, []authoring.StudioEdit{{Op: "replace", Value: next.Source()}}); err != nil {
		return err
	}
	if s.Revision() != next.Revision() {
		return errors.New("UI dependencies changed")
	}
	compiled, err := s.Compile(w.project(), current.Data)
	if err != nil {
		return err
	}
	w.draft = s
	w.source.SetTextWithoutEvent(s.Source())
	w.element("title").InnerLabel().SetText(s.Path())
	w.launchPreview(compiled.HTML)
	return nil
}
func (w *UIWorkspace) syncSource() (string, error) {
	snap, err := w.StudioSnapshot()
	if err != nil {
		return "", err
	}
	s := snap.Document
	compiled, err := s.Compile(w.project(), snap.Data)
	if err != nil {
		return "", err
	}
	w.draft = s
	w.element("title").InnerLabel().SetText(s.Path())
	return compiled.HTML, nil
}
func (w *UIWorkspace) save() {
	_, err := w.syncSource()
	if err != nil {
		w.status(err.Error())
		return
	}
	s := w.draft
	fresh := s.ID() == ""
	id, err := s.Save(w.project(), s.Revision())
	if err != nil {
		w.status(err.Error())
		return
	}
	if fresh {
		w.ed.Events().OnContentAdded.Execute([]string{id})
	} else {
		w.ed.Events().OnContentChangesSaved.Execute(id)
	}
	w.status("Saved " + s.Path())
}
func (w *UIWorkspace) travel(redo bool) {
	if w.draft == nil {
		w.status("Render or save your first edit to start history.")
		return
	}
	s := w.draft
	if s.Source() != w.source.Text() {
		w.status("Render your source changes first, or use text undo while editing.")
		return
	}
	var err error
	if redo {
		err = s.Redo(s.Revision())
	} else {
		err = s.Undo(s.Revision())
	}
	if err != nil {
		w.status(err.Error())
		return
	}
	w.source.SetTextWithoutEvent(s.Source())
	w.render()
}

func (w *UIWorkspace) stop() {
	if w.cancel != nil {
		w.cancel()
		w.cancel = nil
	}
	w.ready = nil
}
func (w *UIWorkspace) render() {
	w.stop()
	html, err := w.syncSource()
	if err != nil {
		w.status("Preview out of date. " + err.Error())
		return
	}
	w.launchPreview(html)
}
func (w *UIWorkspace) launchPreview(html string) {
	w.stop()
	width, e1 := strconv.Atoi(w.input("width"))
	height, e2 := strconv.Atoi(w.input("height"))
	dpr, e3 := strconv.ParseFloat(w.input("dpr"), 64)
	seconds, e4 := strconv.ParseFloat(w.input("seconds"), 64)
	if errors.Join(e1, e2, e3, e4) != nil {
		w.status("Enter numeric dimensions, scale and time.")
		return
	}
	root := w.ed.ProjectFileSystem().Root.Name()
	ctx, cancel := context.WithCancel(context.Background())
	ch := make(chan frame, 1)
	w.ready, w.cancel = ch, cancel
	w.status("Rendering native preview...")
	go func() {
		result, err := automation.RenderStudioScaled(ctx, root, html, width, height, seconds, dpr)
		out := frame{image: result.PNG, width: width, height: height, err: err}
		if meta, ok := result.Data.(automation.Args); ok {
			if issues, ok := meta["diagnostics"].([]any); ok && len(issues) > 0 {
				out.diagnostic = fmt.Sprintf("    %d style issue(s)    %v", len(issues), issues[0])
			}
		}
		ch <- out
	}()
}
func (w *UIWorkspace) release() {
	if w.texture != "" {
		w.Host.TextureCache().ForceRemoveTexture(w.texture, textures.TextureFilterLinear)
		w.texture = ""
	}
}
func (w *UIWorkspace) Update(float64) {
	if !w.Doc.IsActive() {
		return
	}
	select {
	case f := <-w.ready:
		w.stop()
		if f.err != nil {
			w.status("Preview out of date. " + f.err.Error())
			return
		}
		if err := w.draft.Check(w.project()); err != nil {
			w.status(err.Error())
			return
		}
		tex, err := w.Host.TextureCache().InsertImageTexture(textures.GenerateUniqueTextureKey, f.image, textures.TextureFilterLinear)
		if err != nil {
			w.status(err.Error())
			return
		}
		view := w.element("frame")
		view.UI.Show()
		view.UIPanel.SetBackground(tex)
		w.release()
		w.texture = tex.Key
		w.aspect = float32(f.width) / float32(f.height)
		w.status(fmt.Sprintf("Vulkan    %d x %d    %s", f.width, f.height, w.draft.Revision()[:10]) + f.diagnostic)
	default:
	}
	if w.aspect > 0 {
		space := w.element("canvas").UI.Layout().PixelSize()
		width := min(space[0], space[1]*w.aspect)
		if width > 0 {
			w.element("frame").UI.Layout().Scale(width, width/w.aspect)
		}
	}
}

const starter = `<kui version="1">
  <prop name="location" type="string" default="North station"/>
  <style>
    body { margin: 0; background-color: #121923; }
    .panel {
      margin: 12vh 10vw; padding: 52px;
      background-image: linear-gradient(120deg, #203447, #243048);
      border: 1px solid #405568; border-radius: 16px;
    }
    .caption { font-size: 20px; color: #79e0cf; }
    .title { font-size: 52px; color: #f5f7fc; margin: 14px 0 42px; }
    .detail { border-top: 1px solid #526073; padding-top: 24px;
      font-size: 22px; color: #c0cfdf; }
  </style>
  <body key="root">
    <div key="panel" class="panel">
      <div key="caption" class="caption">ARRIVAL</div>
      <div key="title" class="title">{location}</div>
      <div key="detail" class="detail">Platform 04   /   Coastal line</div>
    </div>
  </body>
</kui>`
