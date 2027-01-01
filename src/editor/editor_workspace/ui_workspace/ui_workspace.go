/******************************************************************************/
/* ui_workspace.go                                                            */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package ui_workspace

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"reflect"
	"strconv"
	"strings"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/automation"
	"kaijuengine.com/editor/editor_overlay/confirm_prompt"
	"kaijuengine.com/editor/editor_overlay/content_selector"
	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/editor/editor_workspace/common_workspace"
	"kaijuengine.com/editor/editor_workspace_registry"
	"kaijuengine.com/editor/project"
	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/systems/events"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/kui"
	"kaijuengine.com/engine/ui/markup/css"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

const ID = "ui"
const DisplayName = "UI Studio"

func init() { editor_workspace_registry.Register(&UIWorkspace{}) }

type UIWorkspace struct {
	common_workspace.CommonWorkspace
	ed             editor_workspace.WorkspaceEditorInterface
	source, sample *ui.TextArea
	textHistory    *ui.TextArea
	draft          *authoring.StudioDocument
	subscription   events.Id
	cancel         context.CancelFunc
	ready          chan frame
	texture        string
	canvas         canvasState
	design         designState
	layers         layersState
	tooltips       common_workspace.RowTooltips
	tree           *kui.Document
	nodes          []kui.Node
	selected       []string
	metrics        map[string]any
	viewport       [2]int
	playing        bool
	shell          studioShell
	play           playback
	sc             scenarioState
}

type frame struct {
	pixels        *image.RGBA
	image         []byte
	diagnostic    string
	width, height int
	err           error
	metrics       map[string]any
	nodes         []kui.Node
	audition      bool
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
		"undo":   func(*document.Element) { w.Undo() },
		"redo":   func(*document.Element) { w.Redo() },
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
	w.initStudio()
	w.initTooltips()
	for _, id := range []string{"source", "sample", "width", "height", "dpr", "seconds"} {
		w.element(id).UI.AddEvent(ui.EventTypeChange, func() {
			if id == "source" || id == "sample" {
				w.textHistory = w.element(id).UI.ToTextArea()
				w.refreshHistory()
				w.updateTitle()
			}
			if id == "width" || id == "height" {
				w.shell.customSize = true
			}
			w.stop()
			w.shell.stale = true
			w.status(w.Host.Messages.Label("editor.studio.previewOutOfDateRenderTo", "Preview out of date. Render to refresh."))
		})
	}
	w.subscription = ed.Events().OnRequestOpenUI.Add(func(id string) {
		if e := ed.SelectWorkspace(ID); e == nil {
			w.load(id)
		}
	})
	return nil
}
func (w *UIWorkspace) initTooltips() {
	w.tooltips.Init(&w.UiMan)
	w.tooltips.Bind(w.Doc, "dsInfo", "scNote")
	w.tooltips.BindRow(w.element("dsSeek"))
	// The layer templates share these classes. Only their populated copies
	// have titles and are bound when the layer panel builds them.
	bindTitled := func(rows []*document.Element) {
		for _, row := range rows {
			if row.Attribute("title") != "" {
				w.tooltips.BindRow(row)
			}
		}
	}
	bindTitled(w.Doc.GetElementsByClass("line"))
	bindTitled(w.Doc.GetElementsByClass("propertyRow"))
	for _, bar := range w.Doc.GetElementsByClass("bar") {
		bindTitled(bar.Children)
	}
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

func (w *UIWorkspace) previewError(msg string) {
	w.status(msg)
	w.label("previewErrorText", msg)
	w.element("previewError").UI.Show()
}

func (w *UIWorkspace) clearPreviewError() {
	w.element("previewError").UI.Hide()
}

func (w *UIWorkspace) Open() {
	w.CommonOpen()
	w.applyProjectPreview(false)
	if w.draft == nil && w.source.Text() == starter {
		// An existing Screen.kui must not block the first preview in a project.
		name := w.input("path")
		for i := 2; w.ed.ProjectFileSystem().FileExists(name); i++ {
			name = fmt.Sprintf("Content/UI/Screen%d.kui", i)
		}
		w.setInput("path", name)
	}
	if w.texture == "" || w.shell.stale && !w.shell.code {
		w.render()
	}
}
func (w *UIWorkspace) Blur() {
	w.tooltips.Hide()
	w.CommonWorkspace.Blur()
}
func (w *UIWorkspace) Close() {
	w.tooltips.Hide()
	if w.play.cancel != nil || w.sc.replay != nil || w.ready != nil {
		// Closing discards paused input history. Rebuild before allowing a
		// static pin so it can never claim to reproduce a paused frame.
		w.shell.stale = true
	}
	w.stop()
	w.CommonClose()
}
func (w *UIWorkspace) Shutdown() {
	w.stop()
	w.ed.Events().OnRequestOpenUI.Remove(w.subscription)
	w.CommonShutdown()
	*w = UIWorkspace{}
}
func (w *UIWorkspace) Hotkeys() []common_workspace.HotKey {
	return []common_workspace.HotKey{{Ctrl: true, Keys: []hid.KeyboardKey{hid.KeyboardKeyS}, Call: func() { w.save() }}}
}
func (w *UIWorkspace) ContentGuidChanged(c project.ContentGuidChange) {
	if s := w.draft; s != nil && (s.ID() == c.From || len(c.Affected) > 0) {
		if err := s.Clone().Check(w.project()); err != nil {
			w.stop()
			w.shell.stale = true
			w.previewError(studioDiagnostic(w.Host.Messages, err.Error()))
		}
	}
}
func (w *UIWorkspace) styles() {
	var b strings.Builder
	for _, c := range css.Catalog(w.input("search")) {
		fmt.Fprintf(&b, "%s   %s   %s %s\n", c.Property, studioTerm(w.Host.Messages, c.Status), strings.Join(c.Examples, ", "), studioDiagnostic(w.Host.Messages, c.Limit))
	}
	if b.Len() == 0 {
		b.WriteString(w.Host.Messages.Label("editor.studio.reportNoProperties", "No matching properties"))
	}
	w.element("catalog").UI.ToTextArea().SetTextWithoutEvent(b.String())
}

func (w *UIWorkspace) replace(s *authoring.StudioDocument) {
	if len(w.shell.parents) != 0 {
		w.status(w.Host.Messages.Label("editor.studio.returnToTheScreenBeforeOpening", "Return to the screen before opening another document."))
		return
	}
	apply := func() {
		sample, err := w.openSample(s)
		if err != nil {
			w.previewError(studioDiagnostic(w.Host.Messages, err.Error()))
			return
		}
		w.activate(s, sample, nil)
	}
	if !w.unsaved() {
		apply()
		return
	}
	w.ed.BlurInterface()
	_, err := confirm_prompt.Show(w.Host, confirm_prompt.Config{
		Title: w.Host.Messages.Label("editor.studio.discardUiChanges", "Discard UI changes?"), Description: w.Host.Messages.Label("editor.studio.theCurrentSourceHasUnsavedEdits", "The current source has unsaved edits."),
		ConfirmText: w.Host.Messages.Label("editor.studio.discard", "Discard"), CancelText: w.Host.Messages.Label("editor.studio.keepEditing", "Keep editing"),
		OnConfirm: func() { w.ed.FocusInterface(); apply() }, OnCancel: w.ed.FocusInterface,
	})
	if err != nil {
		w.ed.FocusInterface()
		w.status(studioDiagnostic(w.Host.Messages, err.Error()))
	}
}
func (w *UIWorkspace) EditingUI(path string) bool {
	for _, parent := range w.shell.parents {
		if strings.EqualFold(parent.doc.Path(), path) {
			return true
		}
	}
	if w.draft == nil {
		return w.unsaved() && strings.EqualFold(w.input("path"), path)
	}
	return strings.EqualFold(w.draft.Path(), path)
}

func (w *UIWorkspace) AutomationPreviewStatus() (ready, dirty bool) {
	return w.texture != "" && w.cancel == nil && !w.shell.stale, w.unsaved()
}

func (w *UIWorkspace) unsaved() bool {
	if w.sc.pending {
		return true
	}
	if w.draft == nil {
		return w.source.Text() != starter
	}
	if w.draft.ID() == "" && w.draft.Source() == starter && w.source.Text() == starter && w.sample.Text() == "{}" {
		return false
	}
	return w.draft.Dirty() || w.draft.Source() != w.source.Text()
}
func (w *UIWorkspace) create() {
	w.newDocument(starter)
}
func (w *UIWorkspace) newDocument(source string) {
	s, err := authoring.NewStudio(w.project(), w.input("path"), source)
	if err != nil {
		w.status(studioDiagnostic(w.Host.Messages, err.Error()))
		return
	}
	w.replace(s)
}
func (w *UIWorkspace) load(key string) {
	s, err := authoring.OpenStudio(w.project(), key)
	if err != nil {
		// A pending starter frame must not erase the open error.
		w.stop()
		w.previewError(w.Host.Messages.FormatLabel("editor.studio.reportOpenFailed", "Could not open {path}.", localization.Args{"path": key}) + " " + studioDiagnostic(w.Host.Messages, err.Error()))
		return
	}
	w.replace(s)
}
func (w *UIWorkspace) browse() {
	w.ed.BlurInterface()
	_, err := content_selector.Show(w.ed, (content_database.Kui{}).TypeName(), func(id string) {
		w.ed.FocusInterface()
		if id != "" {
			w.load(id)
		}
	}, w.ed.FocusInterface)
	if err != nil {
		w.ed.FocusInterface()
		w.status(studioDiagnostic(w.Host.Messages, err.Error()))
	}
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
	w.refreshStudio()
	w.launchPreview(compiled, false)
	return nil
}
func (w *UIWorkspace) syncSource() (*kui.Result, error) {
	snap, err := w.StudioSnapshot()
	if err != nil {
		return nil, err
	}
	s := snap.Document
	compiled, err := s.Compile(w.project(), snap.Data)
	if err != nil {
		return nil, err
	}
	w.draft = s
	w.refreshStudio()
	return compiled, nil
}
func (w *UIWorkspace) UnsavedChanges() []editor_workspace.PendingChange {
	if !w.unsaved() {
		return nil
	}
	name := w.input("path")
	if w.sc.pending {
		name = w.Host.Messages.FormatLabel("editor.studio.reportIncludes", "{name} (including scenarios)", localization.Args{"name": name})
	}
	return []editor_workspace.PendingChange{{Name: name, Save: func(done func(error)) {
		done(w.save())
	}}}
}

func (w *UIWorkspace) save() error {
	_, err := w.syncSource()
	if err != nil {
		w.previewError(studioDiagnostic(w.Host.Messages, err.Error()))
		return err
	}
	s := w.draft
	if err = w.validateComponentSave(s); err != nil {
		w.status(studioDiagnostic(w.Host.Messages, err.Error()))
		return err
	}
	fresh := s.ID() == ""
	id, err := s.Save(w.project(), s.Revision())
	if err != nil {
		w.status(studioDiagnostic(w.Host.Messages, err.Error()))
		return err
	}
	if fresh {
		w.ed.Events().OnContentAdded.Execute([]string{id})
	} else {
		w.ed.Events().OnContentChangesSaved.Execute(id)
	}
	w.updateTitle()
	if w.sc.pending {
		if err := w.persistSuite(w.sc.suite, w.sc.name); err != nil {
			err = fmt.Errorf("Screen saved. Retry Save to retain scenarios. %w", err)
			w.status(studioDiagnostic(w.Host.Messages, err.Error()))
			return err
		}
	} else if fresh && w.sc.open {
		w.reloadSuite()
	}
	w.status(w.Host.Messages.Label("editor.studio.infoSaved", "Saved") + " " + s.Path())
	return nil
}
func (w *UIWorkspace) Undo() { w.travel(false) }
func (w *UIWorkspace) Redo() { w.travel(true) }

// Keep unsubmitted edits on the text area's native history even after
// clicking a toolbar button moves keyboard focus away from the field.
func (w *UIWorkspace) refreshHistory() {
	undo, redo := false, false
	if t := w.textHistory; t != nil {
		undo, redo = t.CanUndo(), t.CanRedo()
	}
	if w.draft != nil && w.draft.Source() == w.source.Text() {
		undo = undo || w.draft.CanUndo()
		redo = redo || w.draft.CanRedo()
	}
	w.element("undo").UI.SetDisabled(w.playing || !undo)
	w.element("redo").UI.SetDisabled(w.playing || !redo)
}

func (w *UIWorkspace) travel(redo bool) {
	if w.playing {
		return
	}
	if t := w.textHistory; t != nil {
		if redo && t.CanRedo() {
			t.Redo()
			return
		}
		if !redo && t.CanUndo() {
			t.Undo()
			return
		}
	}
	if w.draft == nil {
		w.status(w.Host.Messages.Label("editor.studio.renderOrSaveYourFirstEdit", "Render or save your first edit to start history."))
		return
	}
	s := w.draft
	if s.Source() != w.source.Text() {
		w.status(w.Host.Messages.Label("editor.studio.renderYourSourceChangesFirstOr", "Render your source changes first, or use text undo while editing."))
		return
	}
	var err error
	if redo {
		err = s.Redo(s.Revision())
	} else {
		err = s.Undo(s.Revision())
	}
	if err != nil {
		w.status(studioDiagnostic(w.Host.Messages, err.Error()))
		return
	}
	w.closeText()
	w.shell.audition = false
	w.design.scrub, w.layers.drop = nil, nil
	w.selected = s.Selection()
	w.source.SetTextWithoutEvent(s.Source())
	if !w.render() {
		// A different sample may no longer render this revision. Restore
		// the hierarchy and history controls even when preview failed.
		w.refreshStudio()
	}
}

func (w *UIWorkspace) stop() {
	w.stopScenarios()
	w.stopPlayback()
	if w.cancel != nil {
		w.cancel()
		w.cancel = nil
	}
	w.ready = nil
}
func (w *UIWorkspace) render() bool {
	w.stop()
	compiled, err := w.syncSource()
	if err != nil {
		w.shell.stale = true
		w.previewError(studioDiagnostic(w.Host.Messages, err.Error()))
		return false
	}
	w.launchPreview(compiled, false)
	return true
}
func (w *UIWorkspace) launchPreview(compiled *kui.Result, audition bool) {
	w.stop()
	w.shell.audition = audition
	w.shell.stale = true
	width, e1 := strconv.Atoi(w.input("width"))
	height, e2 := strconv.Atoi(w.input("height"))
	dpr, e3 := strconv.ParseFloat(w.input("dpr"), 64)
	seconds, e4 := strconv.ParseFloat(w.input("seconds"), 64)
	if errors.Join(e1, e2, e3, e4) != nil {
		w.previewError(w.Host.Messages.Label("editor.studio.reportDimensions", "Enter numeric dimensions, scale and time."))
		return
	}
	root := w.ed.ProjectFileSystem().Root.Name()
	ctx, cancel := context.WithCancel(context.Background())
	ch := make(chan frame, 1)
	w.ready, w.cancel = ch, cancel
	w.status(w.Host.Messages.Label("editor.studio.renderingNativePreview", "Rendering native preview..."))
	view := automation.StudioView{Width: width, Height: height, Seconds: seconds, DPR: dpr, Backdrop: w.shell.backdrop}
	go func() {
		result, err := view.Render(ctx, root, compiled.HTML)
		out := frame{image: result.PNG, width: width, height: height, err: err, nodes: compiled.Nodes, audition: audition}
		if err == nil {
			var decoded image.Image
			decoded, out.err = png.Decode(bytes.NewReader(result.PNG))
			if out.err == nil {
				out.pixels = image.NewRGBA(decoded.Bounds())
				draw.Draw(out.pixels, out.pixels.Bounds(), decoded, image.Point{}, draw.Src)
			}
		}
		if meta, ok := result.Data.(automation.Args); ok {
			out.metrics, _ = meta["metrics"].(map[string]any)
			if issues, ok := meta["diagnostics"].([]any); ok && len(issues) > 0 {
				out.diagnostic = w.Host.Messages.FormatLabel("editor.studio.reportStyleIssues", "Style issues ({count})", localization.Args{"count": len(issues)}) + "    " + studioDiagnostic(w.Host.Messages, fmt.Sprint(issues[0]))
			}
		}
		ch <- out
	}()
}

// The retained painter and in-flight frames can still reference a previous
// material. Use a bounded set of host-owned backing textures, as the material
// graph does, and update only the occupied rectangle on each presentation.
func (w *UIWorkspace) present(pixels []byte, width, height int) error {
	tw, th := 512, 512
	for tw < width {
		tw *= 2
	}
	for th < height {
		th *= 2
	}
	key := fmt.Sprintf("__editor/ui/preview/%dx%d", tw, th)
	cache := w.Host.TextureCache()
	tex, ok := cache.Find(key, textures.TextureFilterLinear)
	if !ok {
		img := image.NewRGBA(image.Rect(0, 0, tw, th))
		for y := 0; y < height; y++ {
			copy(img.Pix[y*img.Stride:], pixels[y*width*4:(y+1)*width*4])
		}
		var err error
		tex, err = cache.InsertRawTexture(key, img.Pix, tw, th, textures.TextureFilterLinear)
		if err != nil {
			return err
		}
	} else {
		tex.WritePixels(w.Host.Window.GpuInstance.PrimaryDevice(), []rendering.GPUImageWriteRequest{{
			Region: matrix.Vec4i{0, 0, int32(width), int32(height)}, Pixels: pixels,
		}})
	}
	view := w.element("frame")
	view.UI.Show()
	if view.UIPanel.Background() != tex {
		view.UIPanel.SetBackground(tex)
	}
	uvH := float32(height) / float32(th)
	view.UI.ShaderData().UVs = matrix.Vec4{0, matrix.Float(1 - uvH), matrix.Float(float32(width) / float32(tw)), matrix.Float(uvH)}
	w.texture = key
	w.clearPreviewError()
	return nil
}
func (w *UIWorkspace) Update(dt float64) {
	if !w.Doc.IsActive() {
		return
	}
	if !w.IsBlurred {
		w.updateStudio(dt)
		w.updateScenarios()
		w.tooltips.Update(dt)
	}
	select {
	case f := <-w.ready:
		w.stop()
		if f.err != nil {
			w.previewError(studioDiagnostic(w.Host.Messages, f.err.Error()))
			return
		}
		if err := w.draft.Check(w.project()); err != nil {
			w.previewError(studioDiagnostic(w.Host.Messages, err.Error()))
			return
		}
		if err := w.present(f.pixels.Pix, f.pixels.Rect.Dx(), f.pixels.Rect.Dy()); err != nil {
			w.previewError(studioDiagnostic(w.Host.Messages, err.Error()))
			return
		}
		w.viewport = [2]int{f.width, f.height}
		w.nodes, w.metrics = f.nodes, f.metrics
		w.canvas.png = f.image
		w.shell.stale = false
		w.frameCanvas()
		w.scenarioTarget()
		w.refreshDesign()
		if f.diagnostic != "" {
			w.previewError(f.diagnostic)
			return
		}
		if f.audition {
			w.status(w.Host.Messages.Label("editor.studio.previewOnlyApplyToKeepOr", "Preview only. Apply to keep or move away to restore."))
			return
		}
		w.status(fmt.Sprintf("Vulkan    %d x %d    %s", f.width, f.height, w.draft.Revision()[:10]))
	default:
	}
}

const starter = `<kui version="1">
  <prop name="location" type="string" default="North station"/>
  <action name="viewRoute"/>
  <style>
    :root { --accent: #79e0cf; --ink: #11202d; }
    body { margin: 0; color: #e8f1fa; background-color: #101823; }
    .panel {
      margin: 15vh 10vw; padding: 54px;
      background-image: linear-gradient(125deg, #203c51, #1c283c);
      border: 1px solid #405568; border-radius: 22px;
      box-shadow: 0 14px 0 0 #0b111a;
    }
    .caption { font-size: 21px; color: var(--accent); }
    .title { font-size: 68px; margin-top: 12px; }
    .row { display: flex; align-items: center; justify-content: space-between; }
    .time { color: #abc6df; font-size: 24px; }
    .line { display: flex; align-items: center; margin: 54px 0; }
    .stop { width: 24px; height: 24px; border-radius: 12px; background-color: var(--accent); }
    .track { flex: 1; height: 4px; background-color: var(--accent); }
    .next { background-color: #506b81; }
    .detail { font-size: 24px; color: #c0cfdf; }
    .route { padding: 16px 32px; border: 0; border-radius: 8px; font-size: 24px;
      background-color: var(--accent); color: var(--ink); transition: transform 140ms ease; }
    .route:hover, .route:focus { transform: translateY(-4px); background-color: #c1f7eb; }
    .route:active { transform: translateY(2px); }
    @media (max-width: 760px) {
      .panel { margin: 8vh 5vw; padding: 24px; }
      .title { font-size: 38px; }
      .line { margin: 32px 0; }
      .caption, .time, .route, .detail { font-size: 16px; }
      .footer { flex-direction: column; gap: 24px; }
    }
  </style>
  <body key="root">
    <div key="panel" class="panel">
      <div key="header" class="row">
        <div key="caption" class="caption">ARRIVAL</div>
        <div key="time" class="time">18:42</div>
      </div>
      <div key="title" class="title">{location}</div>
      <div key="line" class="line">
        <div key="start" class="stop"></div>
        <div key="past" class="track"></div>
        <div key="current" class="stop"></div>
        <div key="future" class="track next"></div>
        <div key="end" class="stop next"></div>
      </div>
      <div key="footer" class="row footer">
        <div key="detail" class="detail">Platform 04   /   Coastal line</div>
        <button key="route" class="route" onclick="viewRoute">View route</button>
      </div>
    </div>
  </body>
</kui>`
