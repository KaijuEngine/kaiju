package ui_workspace

import (
	"html"
	"path"
	"slices"
	"strconv"
	"strings"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/kui"
	"kaijuengine.com/localization"
	"kaijuengine.com/platform/hid"
)

type studioShell struct {
	customSize            bool
	sharedSize            [2]int
	code, stale, audition bool
	collapsed             [2]bool
	widths                [2]int
	split                 int
	quick                 string
	backdrop              string
	parents               []studioParent
}

func (w *UIWorkspace) initStudio() {
	w.viewport = [2]int{1280, 720}
	w.shell.widths = [2]int{224, 282}
	w.tree, _ = kui.Parse(starter)
	w.selected = []string{"panel"}
	w.shell.stale = true
	for id, fn := range map[string]func(){
		"leftToggle":  func() { w.toggleDock(0) },
		"rightToggle": func() { w.toggleDock(1) },
		"back":        w.leaveComponent,
		"blank":       func() { w.newDocument(kui.Blank) },
		"preset":      w.cycleViewport,
		"sharedSize": func() {
			p := w.ed.Project()
			if !w.shell.customSize && p.Preview.UI == "" {
				p.Preview.Shared = p.NextPreview(p.Preview.Shared)
			}
			p.Preview.UI = ""
			w.shell.customSize = false
			w.applyProjectPreview(true)
		},
		"swap":         func() { w.size(w.input("height"), w.input("width")) },
		"playMode":     w.togglePlay,
		"codeMode":     func() { w.codeView(!w.shell.code) },
		"designMode":   func() { w.codeView(false) },
		"applyCode":    func() { w.codeView(false) },
		"dismissError": w.clearPreviewError,
		"acceptText":   w.commitText, "cancelText": w.closeText,
		"zen": w.zen,
	} {
		w.element(id).UI.AddEvent(ui.EventTypeClick, fn)
	}
	for i, id := range []string{"leftSplit", "rightSplit"} {
		w.element(id).UI.AddEvent(ui.EventTypeDown, func() { w.shell.split = i + 1 })
	}
	for _, id := range []string{"width", "height", "seconds", "dpr"} {
		w.element(id).UI.AddEvent(ui.EventTypeSubmit, func() { w.render() })
	}
	w.element("quickText").UI.AddEvent(ui.EventTypeSubmit, w.commitText)
	w.display("quickEdit", "none")
	w.clearPreviewError()
	w.display("back", "none")
	w.docks()
	w.initCanvas()
	w.initLayers()
	w.initDesign()
	w.initScenarios()
}

func (w *UIWorkspace) label(id, value string) {
	e := w.element(id)
	if l := e.InnerLabel(); l != nil && l.Text() != value {
		l.SetText(value)
	}
}
func (w *UIWorkspace) setInput(id, value string) {
	input := w.element(id).UI.ToInput()
	if input.Text() != value {
		input.SetTextWithoutEvent(value)
	}
}
func (w *UIWorkspace) display(id, kind string) {
	w.Doc.SetElementStyleProperty(w.element(id), "display", kind)
}
func (w *UIWorkspace) activeTab(id string, active bool) {
	if active {
		w.Doc.SetElementClasses(w.element(id), "active")
	} else {
		w.Doc.SetElementClasses(w.element(id))
	}
}
func (w *UIWorkspace) modes() {
	w.refreshHistory()
	w.Doc.PauseKeyboardNavigation(w.playing)
	w.activeTab("designMode", !w.shell.code && !w.playing)
	w.activeTab("codeMode", w.shell.code)
	w.activeTab("playMode", w.playing)
	if w.playing {
		w.label("playMode", w.Host.Messages.Label("editor.studio.pause", "Pause"))
	} else {
		w.label("playMode", w.Host.Messages.Label("editor.studio.play", "Play"))
	}
}
func (w *UIWorkspace) docks() {
	show := func(id, kind string, on bool) {
		if !on {
			kind = "none"
		}
		w.display(id, kind)
	}
	show("codeDock", "flex", w.shell.code)
	show("centerDock", "block", !w.shell.code)
	for i, id := range []string{"left", "right"} {
		on := !w.shell.code && !w.shell.collapsed[i]
		show(id+"Dock", "block", on)
		show(id+"Split", "block", on)
	}
	w.modes()
}
func (w *UIWorkspace) codeView(code bool) {
	if w.playing && !code {
		w.play.pausing = true
		return
	}
	w.closeText()
	if code {
		w.stopScenarios()
		w.stopPlayback()
	}
	w.UiMan.Group.ClearFocus()
	preview := !code && w.shell.code
	w.shell.code = code
	w.docks()
	if preview {
		w.render()
	}
}
func (w *UIWorkspace) toggleDock(i int) {
	if w.shell.code {
		w.codeView(false)
		return
	}
	if i == 1 && w.sc.open {
		w.showScenarios(false, false)
		return
	}
	w.shell.collapsed[i] = !w.shell.collapsed[i]
	w.docks()
}
func (w *UIWorkspace) zen() {
	both := !w.shell.collapsed[0] || !w.shell.collapsed[1]
	w.shell.collapsed = [2]bool{both, both}
	w.docks()
}
func (w *UIWorkspace) resizeDock() {
	if w.shell.split == 0 {
		return
	}
	win := w.Host.Window
	if win.Mouse.Released(hid.MouseButtonLeft) || !win.Mouse.Pressed(hid.MouseButtonLeft) && !win.Mouse.Held(hid.MouseButtonLeft) {
		w.shell.split = 0
		return
	}
	scale := w.Host.UIScale()
	total, x := int(float32(win.Width())/scale), int(float32(win.Mouse.ScreenPosition().X())/scale)
	i := w.shell.split - 1
	if i == 1 {
		x = total - x
	}
	maxWidth := total - 320
	if !w.shell.collapsed[1-i] {
		maxWidth -= w.shell.widths[1-i]
	}
	x = max([]int{224, 260}[i], min(x, maxWidth, 540))
	if x != w.shell.widths[i] {
		w.shell.widths[i] = x
		w.Doc.SetElementStyleProperty(w.element([]string{"leftDock", "rightDock"}[i]), "width", strconv.Itoa(x)+"px")
	}
}

func (w *UIWorkspace) applyProjectPreview(force bool) {
	if w.shell.customSize {
		return
	}
	p := w.ed.Project()
	x, y := p.PreviewSize(&p.Preview.UI)
	if x == 0 && w.shell.sharedSize == [2]int{} && !force {
		return
	}
	if x == 0 {
		x, y = 1280, 720
	}
	if force || w.shell.sharedSize != [2]int{x, y} {
		w.shell.sharedSize = [2]int{x, y}
		w.setInput("width", strconv.Itoa(x))
		w.setInput("height", strconv.Itoa(y))
		w.shell.stale = true
		w.fitCanvas()
		if force {
			w.render()
		}
	}
}
func (w *UIWorkspace) size(x, y string) {
	w.shell.customSize = true
	w.setInput("width", x)
	w.setInput("height", y)
	w.fitCanvas()
	w.render()
}
func (w *UIWorkspace) cycleViewport() {
	if p := w.ed.Project(); p.Settings.PreviewPresets != "" {
		w.shell.customSize = false
		p.Preview.UI = p.NextPreview(p.Preview.UI)
		w.applyProjectPreview(true)
		return
	}
	presets := [][2]int{{1280, 720}, {1920, 1080}, {1280, 800}, {390, 844}, {3440, 1440}}
	p := presets[(slices.Index(presets, w.viewport)+1)%len(presets)]
	w.size(strconv.Itoa(p[0]), strconv.Itoa(p[1]))
}
func (w *UIWorkspace) updateTitle() {
	if w.draft == nil {
		return
	}
	var names []string
	for _, p := range w.shell.parents {
		names = append(names, path.Base(p.doc.Path()))
	}
	names = append(names, path.Base(w.draft.Path()))
	title := strings.Join(names, "  /  ")
	if w.unsaved() {
		title += "  *"
	}
	w.label("title", title)
}
func (w *UIWorkspace) node(key string) *kui.Element {
	if w.tree != nil {
		for _, n := range w.tree.Nodes {
			if n.Key == key {
				return n
			}
		}
	}
	return nil
}
func (w *UIWorkspace) primary() string {
	if len(w.selected) > 0 {
		return w.selected[len(w.selected)-1]
	}
	return ""
}
func (w *UIWorkspace) selectKeys(keys ...string) {
	var valid []string
	for _, key := range keys {
		if w.node(key) != nil && !slices.Contains(valid, key) {
			valid = append(valid, key)
		}
	}
	w.selected = valid
	if w.draft != nil {
		w.draft.SetSelection(valid)
	}
	msg := w.Host.Messages.Label("editor.studio.screen", "Screen")
	if n := w.node(w.primary()); n != nil {
		msg = n.Tag + "   /   " + n.Key
		if len(valid) > 1 {
			msg = w.Host.Messages.Format("editor.studio.infoTotalSelectedName", localization.Args{"total": len(valid), "name": n.Key})
		}
	}
	w.label("selection", msg)
	w.scenarioTarget()
	w.refreshCanvas()
	w.refreshLayers()
	w.refreshDesign()
}
func (w *UIWorkspace) pick(key string, multi bool) {
	if key != "" && w.brush(key) {
		return
	}
	if multi {
		next := slices.Clone(w.selected)
		if i := slices.Index(next, key); i != -1 {
			next = slices.Delete(next, i, i+1)
		} else {
			next = append(next, key)
		}
		w.selectKeys(next...)
	} else {
		w.selectKeys(key)
	}
}
func (w *UIWorkspace) refreshStudio() {
	w.textHistory = nil
	w.refreshHistory()
	w.tree, _ = kui.Parse(w.draft.Source()) // StudioDocument validates every accepted snapshot.
	w.updateTitle()
	w.selectKeys(w.selected...)
}
func (w *UIWorkspace) busy() bool { return w.shell.stale || w.ready != nil || w.sc.run != nil }
func (w *UIWorkspace) typing() bool {
	return w.shell.quick != "" || w.CommonWorkspace.IsFocusedOnInput()
}

// Let the running preview receive shortcuts just like a focused text field.
func (w *UIWorkspace) IsFocusedOnInput() bool { return w.playing || w.typing() }

// A gesture never edits a painted occurrence, or leaves a partially applied
// change in history. Validate the same dependency graph as ui.apply.
func (w *UIWorkspace) edit(edits []authoring.StudioEdit, selection ...string) bool {
	return w.applyVisual(edits, selection, false)
}
func (w *UIWorkspace) audition(edits []authoring.StudioEdit) {
	if len(edits) == 0 {
		if w.shell.audition {
			w.render()
		}
		return
	}
	w.applyVisual(edits, nil, true)
}
func (w *UIWorkspace) applyVisual(edits []authoring.StudioEdit, selection []string, audition bool) bool {
	if w.playing {
		w.status(w.Host.Messages.Label("editor.studio.pausePlaybackToEditTheDesign", "Pause playback to edit the design."))
		return false
	}
	if w.shell.code || len(edits) == 0 {
		return false
	}
	snap, err := w.StudioSnapshot()
	s := snap.Document
	if err == nil {
		err = s.Patch(s.Revision(), edits)
	}
	var c *kui.Result
	if err == nil {
		c, err = s.Compile(w.project(), snap.Data)
	}
	if err != nil {
		w.previewError(studioDiagnostic(w.Host.Messages, err.Error()))
		return false
	}
	if !audition {
		w.draft = s
		w.source.SetTextWithoutEvent(s.Source())
		if len(selection) > 0 {
			w.selected = slices.Clone(selection)
		}
		w.refreshStudio()
	}
	w.launchPreview(c, audition)
	return true
}
func (w *UIWorkspace) editText(key string) {
	n := w.node(key)
	if n == nil || n.Tag == "use" || n.Tag == "img" || n.Tag == "input" || n.Tag == "br" || n.Tag == "hr" {
		return
	}
	for _, c := range w.tree.Nodes {
		if c.Parent == key {
			return
		}
	}
	w.shell.quick = key
	w.label("quickName", key)
	w.setInput("quickText", html.UnescapeString(w.source.Text()[n.Inner:n.Close]))
	w.display("quickEdit", "flex")
	t := w.element("quickText").UI.ToInput()
	t.Focus()
	t.SelectAll()
}
func (w *UIWorkspace) closeText() {
	if w.shell.quick == "" {
		return
	}
	w.shell.quick = ""
	w.element("quickText").UI.ToInput().RemoveFocus()
	w.display("quickEdit", "none")
}
func (w *UIWorkspace) commitText() {
	if key := w.shell.quick; key != "" && w.edit([]authoring.StudioEdit{{Op: "text", Key: key, Value: w.element("quickText").UI.ToInput().Text()}}, key) {
		w.closeText()
	}
}
func (w *UIWorkspace) updateStudio(dt float64) {
	k := &w.Host.Window.Keyboard
	if w.shell.quick != "" {
		if k.KeyDown(hid.KeyboardKeyEscape) {
			w.closeText()
		}
		return
	}
	if !w.typing() && k.KeyDown(hid.KeyboardKeyF5) {
		w.togglePlay()
	}
	if w.shell.code {
		return
	}
	w.resizeDock()
	if !w.playing && !w.typing() {
		for _, p := range k.KeyPresses() {
			if p.HasCtrlOrMeta() {
				if p.Key != hid.KeyboardKeyD {
					continue
				}
				w.duplicateSelection()
			} else {
				switch p.Key {
				case hid.KeyboardKeyDelete:
					w.deleteSelection()
				case hid.KeyboardKeyF4:
					w.zen()
				case hid.KeyboardKeyReturn:
					w.editText(w.primary())
				default:
					continue
				}
			}
			break
		}
	}
	w.updateCanvas(dt)
	if w.playing {
		w.updatePlayback(dt)
		return
	}
	w.updateLayers(dt)
	w.updateDesign(dt)
}
