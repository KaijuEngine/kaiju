package animation_workspace

import (
	"fmt"
	"log/slog"
	"maps"
	"math"
	"strconv"
	"strings"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/authoring/animationdoc"
	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/editor/editor_workspace/common_workspace"
	"kaijuengine.com/editor/editor_workspace_registry"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/localization"
)

const ID = "animation"

func init() { editor_workspace_registry.Register(&Workspace{}) }

type Workspace struct {
	review  reviewUI
	checkUI checkUI
	common_workspace.CommonWorkspace
	ed                                         editor_workspace.WorkspaceEditorInterface
	tooltips                                   common_workspace.RowTooltips
	model                                      *animationdoc.Document
	asset                                      authoring.AnimationAsset
	time                                       float64
	playing, autoKey, isolated, loop, absolute bool
	preview                                    previewScene
	owner                                      string
	targets, entities                          []Target
	links                                      map[string]string
	target                                     int
	gizmo                                      string
	timeline                                   timelineState
	clipboard                                  animationdoc.Clipboard
	selected                                   int
	inspector                                  inspectorState
	opened, refreshPending, readoutPending     bool
	readout                                    float64
}

func (*Workspace) ID() string                         { return ID }
func (*Workspace) DisplayName() string                { return "Animation" }
func (*Workspace) IsRequired() bool                   { return false }
func (*Workspace) Hotkeys() []common_workspace.HotKey { return nil }

func (w *Workspace) Initialize(ed editor_workspace.WorkspaceEditorInterface) error {
	w.ed = ed
	w.autoKey, w.loop, w.gizmo = true, true, "position"
	actions := map[string]func(*document.Element){
		"newClip":     func(_ *document.Element) { w.confirmReplace(w.newClip) },
		"openClip":    func(_ *document.Element) { w.openPicker() },
		"saveClip":    func(_ *document.Element) { w.Save(false) },
		"copyClip":    func(_ *document.Element) { w.Save(true) },
		"undoClip":    func(_ *document.Element) { w.Undo() },
		"redoClip":    func(_ *document.Element) { w.Redo() },
		"playClip":    func(_ *document.Element) { w.togglePlay() },
		"restartClip": func(_ *document.Element) { w.seek(0) },
		"endClip":     func(_ *document.Element) { w.seek(w.model.Clip().Duration) },
		"stepBack":    func(_ *document.Element) { w.step(-1) },
		"stepAhead":   func(_ *document.Element) { w.step(1) },
		"jumpTo":      w.jumpTo,
		"toggleLoop":  func(_ *document.Element) { w.loop = !w.loop; w.refreshTransport() },
		"toggleAuto":  func(_ *document.Element) { w.autoKey = !w.autoKey; w.refreshTransport() },
		"toggleStage": func(_ *document.Element) { w.isolated = !w.isolated; w.refreshTransport() },
		"setGizmo":    func(e *document.Element) { w.gizmo = e.Attribute("data-property"); w.refreshTransport() },
	}
	maps.Copy(actions, w.motionFuncs())
	maps.Copy(actions, w.reviewFuncs())
	maps.Copy(actions, w.checkFuncs())
	maps.Copy(actions, w.timelineFuncs())
	maps.Copy(actions, w.inspectorFuncs())
	if err := w.InitializeWithUI(ed.Host(), "editor/ui/workspace/animation.go.html", nil, actions); err != nil {
		return err
	}
	w.tooltips.Init(&w.UiMan)
	w.tooltips.Bind(w.Doc, "hint")
	for _, id := range []string{"tlBar", "tlBottom"} {
		for _, e := range w.el(id).Children {
			if e.Attribute("title") != "" {
				w.tooltips.BindRow(e)
			}
		}
	}
	return nil
}

func (w *Workspace) el(id string) *document.Element {
	e, ok := w.Doc.GetElementById(id)
	if !ok {
		panic("Animation template missing " + id)
	}
	return e
}

// Headless tools and standalone previews may have no message catalog.
func (w *Workspace) messages() *localization.Messages {
	if w.Host == nil {
		return nil
	}
	return w.Host.Messages
}

func (w *Workspace) message(s string) {
	e := w.el("animationStatus")
	e.InnerLabel().SetText(s)
	e.SetAttribute("title", s)
}
func (w *Workspace) fail(err error) {
	slog.Warn("Animation workspace", "error", err)
	w.message(w.errorText(err))
}

func (w *Workspace) Open() {
	w.CommonOpen()
	w.opened = true
	if w.model == nil {
		w.newClip()
	} else {
		w.refreshTargets()
		w.changed()
	}
	w.startPreview()
}
func (w *Workspace) Blur() {
	w.tooltips.Hide()
	w.CommonWorkspace.Blur()
}
func (w *Workspace) Close() {
	w.opened, w.playing = false, false
	w.tooltips.Hide()
	w.closeReview()
	w.closeTimeline()
	w.closePreview()
	w.CommonClose()
}
func (w *Workspace) Shutdown() {
	if w.opened {
		w.Close()
	}
	w.CommonShutdown()
	*w = Workspace{}
}

func (w *Workspace) Update(dt float64) {
	if !w.opened || w.IsBlurred || w.UiMan.IsUpdateDisabled() || w.model == nil {
		return
	}
	w.tooltips.Update(dt)
	w.pollReview()
	if w.refreshPending {
		w.refreshPending = false
		w.refreshSource()
		w.refreshInspector()
		w.refreshReview()
		w.refreshMotion()
		w.refreshChecks()
		w.refreshTransport()
		w.refreshTimeline()
		w.Doc.ApplyStyles()
		w.Doc.SetupInputTabIndexs()
	}
	if w.playing && w.IsFocusedOnInput() {
		w.togglePlay()
	}
	if !w.timeline.drag.active && !w.preview.motion.drag.active && !(w.preview.initialized && w.preview.gizmo.Busy()) &&
		!w.IsFocusedOnInput() && len(w.Host.Window.Keyboard.KeyPresses()) > 0 && !ui.AnyInputFocused() {
		w.timelineShortcuts(&w.Host.Window.Keyboard)
	}
	if w.playing {
		w.time += dt
		if duration := w.model.Clip().Duration; w.time >= duration {
			if w.loop {
				w.time = math.Mod(w.time, duration)
			} else {
				w.seek(duration)
			}
		}
		w.readout -= dt
		if w.readout <= 0 {
			w.readoutPending = true
			w.readout = .05
		}
	}
	w.updateTimeline(dt)
	if w.readoutPending && !w.IsFocusedOnInput() {
		w.readoutPending = false
		w.setInput("seconds", animNumber(w.time))
		w.setInput("frame", animNumber(math.Round(w.time*w.model.Clip().FPS)))
		w.refreshValues()
	}
	w.updatePreview()
}

// Defer DOM changes until after the current input delivery finishes.
func (w *Workspace) changed() {
	c := w.model.Clip()
	w.time = min(max(0, w.time), c.Duration)
	w.selected = min(w.selected, len(c.Tracks)-1)
	w.target = max(0, min(w.target, len(w.targets)-1))
	w.refreshPending, w.readoutPending = true, true
}

func (w *Workspace) edit(ops ...animationdoc.Op) bool {
	before := len(w.model.Clip().Cues)
	if err := w.model.Apply(ops...); err != nil {
		w.fail(err)
		w.changed()
		return false
	}
	if len(w.model.Clip().Cues) != before {
		// The same index may now identify an entirely different event.
		w.inspector.cue = -1
	}
	w.playing = false
	w.changed()
	return true
}

func (w *Workspace) Undo() {
	if w.model != nil && w.model.Undo() {
		w.timeline.sel = timelineSelection{}
		w.playing = false
		w.inspector.cue = -1
		w.changed()
		w.message(w.messages().Label("editor.anim.undone", "Undone"))
	}
}
func (w *Workspace) Redo() {
	if w.model != nil && w.model.Redo() {
		w.timeline.sel = timelineSelection{}
		w.playing = false
		w.inspector.cue = -1
		w.changed()
		w.message(w.messages().Label("editor.anim.redone", "Redone"))
	}
}

func (w *Workspace) togglePlay() {
	if !w.playing && w.time >= w.model.Clip().Duration {
		w.time = 0
	}
	w.playing = !w.playing
	w.readoutPending = true
	w.refreshTransport()
}

func (w *Workspace) seek(t float64) {
	w.time = min(max(0, t), w.model.Clip().Duration)
	w.readoutPending = true
	if w.playing {
		w.playing = false
		w.refreshTransport()
	}
}

func (w *Workspace) step(direction int) {
	fps := w.model.Clip().FPS
	f := w.time * fps
	if direction < 0 {
		f = math.Ceil(f-1e-9) - 1
	} else {
		f = math.Floor(f+1e-9) + 1
	}
	w.seek(f / fps)
}
func (w *Workspace) jumpTo(e *document.Element) {
	v, err := animParse(e.UI.ToInput().Text())
	if err != nil {
		w.fail(err)
		w.readoutPending = true
		return
	}
	if e == w.el("frame") {
		v /= w.model.Clip().FPS
	}
	w.seek(v)
}

func (w *Workspace) refreshTransport() {
	label := w.messages().Label("editor.anim.play", "Play")
	if w.playing {
		label = w.messages().Label("editor.anim.pause", "Pause")
	}
	w.el("playClip").InnerLabel().SetText(label)
	for id, on := range map[string]bool{
		"autoKey": w.autoKey, "loopClip": w.loop, "isolate": w.isolated,
		"position": w.gizmo == "position", "rotation": w.gizmo == "rotation", "scale": w.gizmo == "scale",
	} {
		e := w.el(id)
		if e.HasClass("active") != on {
			classes := []string{"hint"}
			if e.HasClass("icon") {
				classes = append(classes, "icon")
			}
			if on {
				classes = append(classes, "active")
			}
			w.Doc.SetElementClasses(e, classes...)
		}
	}
}

func (w *Workspace) setInput(id, text string) {
	in := w.el(id).UI.ToInput()
	if in.Text() != text {
		in.SetTextWithoutEvent(text)
	}
}

func animNumber(n float64) string { return strconv.FormatFloat(n, 'g', -1, 64) }
func animParse(s string) (float64, error) {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, &displayError{fmt.Errorf("expected a finite number, got %q", s), func(w *Workspace) string {
			return w.messages().FormatLabel("editor.animUI.error.ExpectedAFiniteNumberGotValue", "expected a finite number, got {value}", localization.Args{"value": fmt.Sprintf("%q", s)})
		}}
	}
	return v, nil
}
