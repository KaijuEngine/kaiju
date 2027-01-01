// Package motion_workspace edits the same versioned source as Motion automation.
package motion_workspace

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/authoring/motiondoc"
	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/editor/editor_workspace/common_workspace"
	"kaijuengine.com/editor/editor_workspace_registry"
	"kaijuengine.com/editor/project"
	"kaijuengine.com/engine/motion"
	runtime "kaijuengine.com/engine/motion/motiondoc"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/localization"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/rendering"
)

const ID = "motion"

func init() { editor_workspace_registry.Register(&Workspace{}) }

type fields = map[string]any
type edit = motiondoc.Edit
type element = document.Element

type Workspace struct {
	common_workspace.CommonWorkspace
	ed                       editor_workspace.WorkspaceEditorInterface
	tooltips                 common_workspace.RowTooltips
	opened, pending, redraw  bool
	canvas                   canvasState
	timing                   timingState
	inspector                inspectorState
	lesson                   lessonState
	production               productionState
	outputSerial             uint64
	asset                    authoring.MotionSource
	draft                    *motiondoc.Draft
	baseline                 string
	source                   fields
	shapes                   map[string]fields
	parents                  map[string]string
	comp, original           *runtime.Composition
	proposal                 *motiondoc.Draft
	links, proposalLinks     project.MotionRevisions
	after                    bool
	viewingChanges           bool
	output                   *motion.Output
	placeholder              *rendering.Texture
	player                   motion.Player
	time, readout            float64
	playing, loop            bool
	selection                []string
	track, mode, scope, solo string
	locked, hidden           map[string]bool
}

func (*Workspace) ID() string                         { return ID }
func (*Workspace) DisplayName() string                { return "Motion FX" }
func (*Workspace) IsRequired() bool                   { return false }
func (*Workspace) Hotkeys() []common_workspace.HotKey { return nil }

func (w *Workspace) Initialize(ed editor_workspace.WorkspaceEditorInterface) error {
	w.ed = ed
	actions := map[string]func(*element){
		"newMotion":  func(*element) { w.confirmReplace(w.newAsset) },
		"openMotion": func(*element) { w.pick("Motion", w.OpenAsset) },
		"saveMotion": func(*element) { w.Save(false) },
		"copyMotion": func(*element) { w.Save(true) },
		"undoMotion": func(*element) { w.Undo() },
		"redoMotion": func(*element) { w.Redo() },
		"motionMode": func(e *element) { w.setMode(e.Attribute("data-mode")) },
		"motionFit":  func(*element) { w.fitCanvas() },
		"motionZoom": func(e *element) {
			z := float32(1.25)
			if e.Attribute("id") == "zoomOut" {
				z = .8
			}
			w.zoomCanvas(z)
		},
		"motionSnap":   func(*element) { w.canvas.snap = !w.canvas.snap; w.refresh() },
		"motionAuto":   func(*element) { w.setAutoKey(!w.canvas.autoKey) },
		"motionLesson": w.lessonAction,
		"motionOutput": w.productionAction,
		"motionPlay":   func(*element) { w.toggle() },
		"motionStep": func(e *element) {
			switch e.Attribute("id") {
			case "previousFrame":
				w.step(-1)
			case "nextFrame":
				w.step(1)
			case "goEnd":
				w.seek(w.duration())
			default:
				w.seek(0)
			}
		},
		"motionJump": func(e *element) {
			v, err := strconv.ParseFloat(e.UI.ToInput().Text(), 64)
			if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
				w.message(w.messages().Label("editor.motion.enterAFiniteTimeOrFrame", "Enter a finite time or frame"))
				return
			}
			if e.Attribute("id") == "motionFrame" {
				v /= w.comp.FPS
			}
			w.seek(v)
		},
		"motionLoop": func(*element) { w.loop = !w.loop; w.player.Loop = w.loop; w.refresh() },
		"motionReview": func(e *element) {
			action := e.Attribute("data-review")
			if action == "changes" && w.viewingChanges {
				action = "canvas"
			}
			if err := w.review(action); err != nil {
				w.message(w.errorText(err))
			}
		},
	}
	maps.Copy(actions, w.inspectorFuncs())
	maps.Copy(actions, w.timingFuncs())

	if err := w.InitializeWithUI(ed.Host(), "editor/ui/workspace/motion.go.html", nil, actions); err != nil {
		return err
	}
	w.placeholder = w.el("motionImage").UI.ToPanel().Background()
	w.tooltips.Init(&w.UiMan)
	w.tooltips.Bind(w.Doc, "hint")
	w.initCanvas()
	w.initTiming()
	return nil
}
func (w *Workspace) el(id string) *element {
	e, ok := w.Doc.GetElementById(id)
	if !ok {
		panic("Motion FX missing element " + id)
	}
	return e
}
func (w *Workspace) label(id, s string) { w.el(id).InnerLabel().SetText(s) }

// Headless tools and standalone previews may have no message catalog.
func (w *Workspace) messages() *localization.Messages {
	if w.Host == nil {
		return nil
	}
	return w.Host.Messages
}

func (w *Workspace) message(s string) {
	if w.Doc != nil {
		w.label("motionStatus", s)
		w.el("motionStatus").SetAttribute("title", s)
	}
}
func (w *Workspace) setInput(id, s string) {
	i := w.el(id).UI.ToInput()
	if i.Text() != s {
		i.SetTextWithoutEvent(s)
	}
}
func (w *Workspace) active(id string, on bool) {
	e := w.el(id)
	if e.HasClass("active") == on {
		return
	}
	c := slices.Clone(e.ClassList())
	if on {
		c = append(c, "active")
	} else {
		c = slices.DeleteFunc(c, func(k string) bool { return k == "active" })
	}
	w.Doc.SetElementClassesWithoutApply(e, c...)
}
func (w *Workspace) refresh() { w.pending = true }
func (w *Workspace) Open() {
	w.CommonOpen()
	w.opened = true
	if w.draft == nil {
		w.newAsset()
		w.message(w.messages().Label("editor.motion.firstAnimationClickLearnToMoveA", "First animation? Click Learn to move a rectangle in six steps."))
	}
	w.refresh()
	w.redraw = true
}
func (w *Workspace) stopGesture() { w.cancelCanvas(); w.cancelTiming(); w.cancelPath() }
func (w *Workspace) Blur()        { w.stopGesture(); w.tooltips.Hide(); w.CommonWorkspace.Blur() }
func (w *Workspace) Close() {
	w.closeChanges()
	w.closeProduction()
	w.stopGesture()
	w.pause()
	w.tooltips.Hide()
	w.opened = false
	w.output.Close()
	w.output = nil
	w.CommonClose()
}
func (w *Workspace) Shutdown() {
	if w.opened {
		w.Close()
	}
	w.endPreview()
	w.closeTiming()
	if w.comp != nil {
		w.comp.Canvas.Close()
	}
	w.CommonShutdown()
	*w = Workspace{}
}
func (w *Workspace) duration() float64 { return w.comp.Canvas.Duration() }
func (w *Workspace) seek(t float64) {
	w.pause()
	w.time = min(max(t, 0), w.duration())
	w.player.Seek(w.time)
	w.redraw = true
	w.readout = 0
}
func (w *Workspace) step(n int) {
	fps := w.comp.FPS
	f := w.time * fps
	if n < 0 {
		f = math.Ceil(f-1e-9) - 1
	} else {
		f = math.Floor(f+1e-9) + 1
	}
	w.seek(f / fps)
}
func (w *Workspace) play() {
	if w.time >= w.duration() {
		w.seek(0)
	}
	w.player.Play()
	w.playing = w.player.Playing
	w.readout = 0
}
func (w *Workspace) pause() { w.player.Pause(); w.playing = false; w.readout = 0 }
func (w *Workspace) toggle() {
	if w.playing {
		w.pause()
	} else {
		w.play()
	}
}
func (w *Workspace) setMode(mode string) {
	w.mode = mode
	w.refresh()
	switch mode {
	case "design":
		w.message(w.messages().Label("editor.motion.dragToPlaceShiftSelectsMoreDouble", "Drag to place   •   Shift selects more   •   Double-click a group to enter"))
	case "enter", "exit":
		w.message(w.messages().Label("editor.motion.pullTheSelectionAwayFromItsDesign", "Pull the selection away from its design pose to animate it"))
	case "motion":
		w.message(w.messages().Label("editor.motion.selectATrackToAdjustItsMotion", "Select a track to adjust its motion on the canvas"))
	}
}
func (w *Workspace) selectShapes(ids ...string) {
	w.selection = slices.Clone(ids)
	w.track = ""
	w.inspector.page = "properties"
	w.refresh()
}
func (w *Workspace) Update(dt float64) {
	if !w.opened || w.IsBlurred || w.UiMan.IsUpdateDisabled() || w.comp == nil {
		return
	}
	w.tooltips.Update(dt)
	w.advanceLesson()
	if w.pending {
		w.pending = false
		w.refreshTiming()
		w.refreshInspector()
		for _, mode := range []string{"design", "enter", "motion", "exit"} {
			w.active("mode"+mode, w.mode == mode)
		}
		w.active("motionSnap", w.canvas.snap)
		w.active("moAuto", w.canvas.autoKey)
		w.refreshLesson()
		w.display("moOutputPanel", w.production.open)
		w.display("moStop", w.production.cancel != nil)
		w.active("motionLoop", w.loop)
		w.el("motionProposal").UI.SetVisibility(w.proposal != nil)
		w.display("moChanges", w.viewingChanges)
		w.active("changesMotion", w.viewingChanges)
		w.active("beforeMotion", !w.after)
		w.active("afterMotion", w.after)
		w.Doc.ApplyStyles()
		w.Doc.SetupInputTabIndexs()
	}
	if w.production.open {
		w.pollProduction()
		if w.production.cancel == nil && w.Host.Window.Keyboard.KeyDown(hid.KeyboardKeyEscape) {
			w.closeProduction()
		}
		return
	}
	if w.viewingChanges {
		for _, p := range w.Host.Window.Keyboard.KeyPresses() {
			if p.Key == hid.KeyboardKeyEscape {
				w.closeChanges()
			}
		}
		return
	}
	if !w.inspector.editSource && !w.IsFocusedOnInput() && !ui.AnyInputFocused() && !w.canvasBusy() && !w.timingBusy() {
		for _, p := range w.Host.Window.Keyboard.KeyPresses() {
			switch p.Key {
			case hid.KeyboardKeySpace:
				if p.Shift {
					w.toggle()
				}
			case hid.KeyboardKeyLeft:
				w.step(-1)
			case hid.KeyboardKeyRight:
				w.step(1)
			case hid.KeyboardKeyF:
				w.fitCanvas()
			case hid.KeyboardKeyEscape:
				w.stopGesture()
				w.setMode("design")
				w.scope = ""
				w.selectShapes()
			case hid.KeyboardKeyDelete:
				w.objectAction("delete")
			case hid.KeyboardKeyD:
				if p.Ctrl || p.Meta {
					w.objectAction("duplicate")
				}
			}
		}
	}
	if w.playing {
		w.player.Advance(dt)
		w.time = w.player.Time()
		w.playing = w.player.Playing
		w.redraw = true
		w.readout -= dt
		if !w.playing {
			w.readout = 0
		}
	}
	if w.readout <= 0 && !w.IsFocusedOnInput() {
		w.readout = .05
		w.setInput("motionSeconds", fmt.Sprintf("%.3f", w.time))
		w.setInput("motionFrame", fmt.Sprintf("%.0f", math.Round(w.time*w.comp.FPS)))
		w.label("motionPlay", map[bool]string{true: w.messages().Label("editor.anim.pause", "Pause"), false: w.messages().Label("editor.anim.play", "Play")}[w.playing])
	}
	if !w.inspector.editSource {
		w.updateTiming()
		w.updateCanvas()
		w.updateInspectorPose()
	}
	if err := w.draw(); err != nil {
		w.pause()
		w.message(w.errorText(err))
	}
}
func (w *Workspace) draw() error {
	if !w.Host.HasRenderer() {
		return nil
	}
	x, y := w.comp.Canvas.Size()
	// Keep a bounded attachment even for an 8K master.
	k := min(1, 4096/float64(max(x, y)))
	width, height := max(1, int(math.Round(float64(x)*k))), max(1, int(math.Round(float64(y)*k)))
	if w.output == nil {
		o, err := motion.NewOutput(w.Host, width, height)
		if err != nil {
			return err
		}
		w.output = o
		o.OnTextureChanged(func(t *rendering.Texture) {
			if t == nil {
				t = w.placeholder
			}
			w.el("motionImage").UI.ToImage().SetTexture(t)
		})
	} else if err := w.output.Resize(width, height); err != nil {
		return err
	}
	dirty, err := w.output.Refresh()
	if err != nil {
		return err
	}
	if dirty || w.redraw {
		w.redraw = false
		if err := w.output.DrawAt(w.comp.Canvas, w.time); err != nil {
			w.output.Hide()
			return err
		}
	}
	return nil
}
