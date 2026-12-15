package vfx_workspace

import (
	"fmt"
	"log/slog"
	"maps"
	"time"

	"kaijuengine.com/editor/authoring/vfxdoc"
	"kaijuengine.com/editor/editor_stage_manager/editor_stage_view"
	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/editor/editor_workspace/common_workspace"
	"kaijuengine.com/editor/editor_workspace_registry"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/systems/events"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/rendering"
	"kaijuengine.com/vfx"
)

const ID = "vfx"

func init() { editor_workspace_registry.Register(&Workspace{}) }

type Workspace struct {
	common_workspace.CommonWorkspace
	ed              editor_workspace.WorkspaceEditorInterface
	subscription    events.Id
	player          transport
	original        transport
	capture         *PreviewCapture
	model           *vfxdoc.Document
	inspector       inspectorState
	selected        int
	origin          matrix.Vec3
	floor           previewFloor
	restoreCamera   func()
	grid            bool
	previousView    editor_stage_view.StageViewportKind
	studio          int
	exposure        matrix.Float
	lastReadout     playbackReadout
	assetID         string
	pendingPath     string // Requested automation destination until first save.
	baseline        []byte
	modified        time.Time
	poll, readout   float64
	refreshPending  bool
	recipes         []string
	triggers        []string
	shift           *document.Element
	shiftX          matrix.Float
	revealSelection bool
	gallery         galleryState
	production      productionState
	scene           scenePreview
}

func (*Workspace) ID() string                         { return ID }
func (*Workspace) DisplayName() string                { return "VFX" }
func (*Workspace) IsRequired() bool                   { return false }
func (*Workspace) Hotkeys() []common_workspace.HotKey { return nil }

func (w *Workspace) Initialize(ed editor_workspace.WorkspaceEditorInterface) error {
	w.ed = ed
	w.player.cacheEnabled = true
	w.player.budget.RenderLayer = rendering.RenderLayerVFXPreview
	w.exposure = 1
	actions := map[string]func(*document.Element){
		"restart":       func(_ *document.Element) { w.player.restart() },
		"pause":         func(_ *document.Element) { w.player.paused = !w.player.paused },
		"wind":          func(_ *document.Element) { w.endComparison(); w.player.reverseWind() },
		"previewRender": w.changeRenderSettings,
		"previewTrigger": func(e *document.Element) {
			w.endComparison()
			w.player.setTrigger(e.UI.ToSelect().Value())
			w.player.restart()
		},
		"moveSource": func(_ *document.Element) {
			w.player.setMoving(!w.player.moving)
			if w.original.preview != nil {
				w.original.setMoving(w.player.moving)
			}
		},
		"compare":     func(_ *document.Element) { w.compare() },
		"loop":        func(_ *document.Element) { w.player.loop = !w.player.loop },
		"stepBack":    func(_ *document.Element) { w.player.step(-1) },
		"stepForward": func(_ *document.Element) { w.player.step(1) },
		"scrub":       func(e *document.Element) { w.player.seek(float64(e.UI.ToSlider().Value()) * w.player.duration) },
		"speed": func(_ *document.Element) {
			w.player.speed *= 2
			if w.player.speed > 2 {
				w.player.speed = .25
			}
		},
		"frameEffect": func(_ *document.Element) { w.frameEffect() },
		"studio": func(_ *document.Element) {
			w.studio = (w.studio + 1) % 3
			w.element("studio").InnerLabel().SetText([]string{"Night", "Studio", "Day"}[w.studio])
		},
		"exposure": func(e *document.Element) {
			n, err := inspectorNumber(e.UI.ToInput().Text())
			if err == nil && n >= .01 && n <= 16 {
				w.exposure = n
			} else {
				w.message("Exposure must be between 0.01 and 16")
			}
			e.UI.ToInput().SetTextWithoutEvent(fmt.Sprint(w.exposure))
		},
		"floor": func(e *document.Element) {
			labels := [...]string{floorAuto: "Floor auto", floorOff: "Floor off", floorOn: "Floor on"}
			w.floor.mode = (w.floor.mode + 1) % len(labels)
			e.InnerLabel().SetText(labels[w.floor.mode])
			w.floor.failed = false
			w.syncFloor()
		},
		"grid":         func(_ *document.Element) { v := w.ed.StageView(); v.SetGridVisible(!v.IsGridVisible()) },
		"newEffect":    func(_ *document.Element) { w.confirmReplace(func() { w.newEffect() }) },
		"openPreset":   func(e *document.Element) { w.pickPreset(e.UI.ToSelect()) },
		"openEffect":   func(_ *document.Element) { w.openPicker() },
		"reloadEffect": func(_ *document.Element) { w.confirmReplace(func() { w.load(w.assetID) }) },
		"saveEffect":   func(_ *document.Element) { w.Save(false) },
		"copyEffect":   func(_ *document.Element) { w.Save(true) },
		"undoEffect":   func(_ *document.Element) { w.Undo() },
		"redoEffect":   func(_ *document.Element) { w.Redo() },
	}
	maps.Copy(actions, w.timelineFuncs())
	maps.Copy(actions, w.inspectorFuncs())
	maps.Copy(actions, w.parameterFuncs())
	maps.Copy(actions, w.galleryFuncs())
	maps.Copy(actions, w.productionFuncs())
	maps.Copy(actions, w.sceneFuncs())
	if err := w.InitializeWithUI(ed.Host(), "editor/ui/workspace/effect_preview.go.html", nil, actions); err != nil {
		return err
	}
	w.initGallery()
	w.element("scrub").UI.ToSlider().SetBGColor(matrix.NewColor(.16, .15, .15, 1))
	w.element("scrub").UI.ToSlider().SetFGColor(matrix.NewColor(1, .55, .35, 1))
	w.fx("ParamSlider").UI.ToSlider().SetBGColor(matrix.NewColor(.16, .15, .15, 1))
	w.fx("ParamSlider").UI.ToSlider().SetFGColor(matrix.NewColor(1, .55, .35, 1))
	w.element("newMarker").UI.ToInput().SetSubmitOnBlur(false)
	for _, preset := range vfx.Library() {
		w.element("vfxPreset").UI.ToSelect().AddOption(preset.Name, preset.ID)
	}
	for _, tex := range vfx.BuiltinTextures() {
		w.fx("Texture").UI.ToSelect().AddOption(tex.Name, tex.ID)
	}
	w.subscription = ed.Events().OnRequestOpenEffect.Add(func(id string) {
		if err := ed.SelectWorkspace(ID); err != nil {
			slog.Error("opening VFX", "error", err)
			return
		}
		w.closeGallery()
		w.confirmReplace(func() { w.load(id) })
	})
	return nil
}

func (w *Workspace) element(id string) *document.Element {
	e, ok := w.Doc.GetElementById(id)
	if !ok {
		panic("VFX template missing " + id)
	}
	return e
}

func (w *Workspace) message(s string) {
	e := w.element("vfxStatus")
	e.InnerLabel().SetText(s)
	e.SetAttribute("title", s)
}

func (w *Workspace) fail(err error) {
	slog.Warn("VFX editor", "error", err)
	w.message(err.Error())
}

func (w *Workspace) Open() {
	w.CommonOpen()
	view := w.ed.StageView()
	w.previousView, _ = view.ActiveViewportKind()
	view.SetViewportUI(w.element("vfxView").UI)
	view.FocusViewportKind(editor_stage_view.StageViewportPerspective)
	view.SetViewportToolOwner(w)
	view.Open()
	w.syncPreviewView()
	if w.restoreCamera == nil {
		w.grid = view.IsGridVisible()
		// World-space colliders and headless samples share a fixed origin.
		// Retain the Stage camera separately and restore it on close.
		w.origin = matrix.Vec3Zero()
		if c, ok := w.Host.PrimaryCamera().(*cameras.TurntableCamera); ok {
			yaw, pitch, zoom, target := matrix.Rad2Deg(c.Yaw()), matrix.Rad2Deg(c.Pitch()), c.Zoom(), c.LookAt()
			w.restoreCamera = func() { c.SetYawPitchZoom(yaw, pitch, zoom); c.SetLookAt(target) }
			w.frameEffect()
		}
	}
	w.player.setVisible(true)
	if w.model == nil {
		w.openSource("", vfx.CampfireSource(), true)
	}
	w.poll = 0
}

func (w *Workspace) frameEffect() {
	if c, ok := w.Host.PrimaryCamera().(*cameras.TurntableCamera); ok {
		c.SetYawPitchZoom(0, -14, 5.4)
		c.SetLookAt(w.origin.Add(matrix.Vec3{0, 1, 0}))
	}
}

func (w *Workspace) Close() {
	w.clearVolume()
	if w.scene.entity != "" {
		w.detachStage()
	}
	w.closeGallery()
	w.capture.Close()
	w.endComparison()
	w.floor.hide()
	w.shift = nil
	w.inspector.drag = nil
	if w.restoreCamera != nil {
		w.restoreCamera()
		w.restoreCamera = nil
	}
	view := w.ed.StageView()
	view.ClearViewportToolOwner(w)
	view.SetGridVisible(w.grid)
	w.CommonClose()
	view.Close()
	view.SetViewportUI(nil)
	view.FocusViewportKind(w.previousView)
	w.player.setVisible(false)
}

func (w *Workspace) Shutdown() {
	w.capture.Close()
	if w.restoreCamera != nil {
		w.Close()
	}
	if w.ed != nil {
		w.ed.Events().OnRequestOpenEffect.Remove(w.subscription)
	}
	w.player.close()
	if w.floor.data != nil {
		w.floor.data.Destroy()
	}
	w.CommonShutdown()
	*w = Workspace{}
}

func (w *Workspace) Update(dt float64) {
	if w.UiMan.IsUpdateDisabled() || w.IsBlurred {
		return
	}
	if w.gallery.open || w.capture != nil {
		w.clearVolume()
	}
	if w.updateGallery(dt) {
		return
	}
	w.poll -= dt
	if w.poll <= 0 && !w.editing() {
		w.poll = .25
		w.checkSource()
	}
	if w.revealSelection && !w.refreshPending {
		list := w.element("trackList")
		list.UIPanel.ScrollToChild(list.Children[w.selected+1].UI)
		w.revealSelection = false
	}
	if w.refreshPending && w.model != nil {
		w.refreshPending = false
		w.refreshTimeline()
		w.refreshInspector()
	}
	if w.capture == nil && !w.UiMan.Group.HasRequests() && !w.IsFocusedOnInput() {
		if w.Host.Window.Keyboard.KeyDown(hid.KeyboardKeySpace) {
			w.player.paused = !w.player.paused
		}
		w.ed.StageView().Update(dt, w.ed.Project())
	} else {
		w.ed.StageView().SyncStageViewport()
	}
	if w.model != nil && w.capture == nil {
		w.followStage()
	}
	w.syncPreviewView()
	if w.model == nil {
		return
	}
	if w.capture != nil {
		w.syncFloor()
		w.capture.player.update(0, w.origin)
		return
	}
	if w.original.preview != nil {
		if !w.player.paused {
			w.endComparison()
		} else {
			w.original.seek(w.player.seconds())
			w.original.update(0, w.origin)
		}
	}
	w.syncFloor()
	w.player.update(dt, w.origin)
	w.updateVolume()
	w.updatePlayhead()
	w.readout -= dt
	if w.readout <= 0 || w.player.paused {
		w.refreshPlayback()
		w.readout = .075
	}
}

// The shared viewport can be recreated after layout changes. Only an explicit
// stage preview needs world geometry. Stage tools stay on the editor layer.
func (w *Workspace) syncPreviewView() {
	v := w.ed.StageView().ViewportRenderView(editor_stage_view.StageViewportPerspective)
	if v == nil {
		return
	}
	mask := rendering.RenderLayerVFXPreview
	if w.showStage() {
		mask |= rendering.RenderLayerWorld
	}
	v.SetLayerMask(mask)
	// The HDR compositor adds emission even over empty sky. With a
	// transparent background, those pixels have zero coverage in the UI.
	env := studios[w.studio]
	env.Exposure = w.exposure
	v.SetSkyEnvironment(env)
}

var studios = [...]rendering.SkyEnvironment{
	{Zenith: matrix.Vec3{.002, .003, .01}, Horizon: matrix.Vec3{.017, .019, .032}, Ground: matrix.Vec3{.004, .004, .01}},
	{Zenith: matrix.Vec3{.04, .04, .04}, Horizon: matrix.Vec3{.15, .15, .15}, Ground: matrix.Vec3{.03, .03, .03},
		SunDirection: matrix.Vec3{-.6, .48, .64}, SunRadiance: matrix.Vec3{3, 2.9, 2.75}},
	{Zenith: matrix.Vec3{.08, .25, .63}, Horizon: matrix.Vec3{.67, .82, 1}, Ground: matrix.Vec3{.1, .09, .07},
		SunDirection: matrix.Vec3{.6, .8, 0}, SunRadiance: matrix.Vec3{4, 3.8, 3.4}},
	{}, // Black backdrop for additive atlas captures.
}

type playbackReadout struct {
	execution                               string
	quality, lighting                       int
	target, live, capacity                  int
	dropped                                 uint64
	duration, speed                         float64
	paused, loop, reversed, moving, seeking bool
}

func (w *Workspace) refreshPlayback() {
	p := &w.player
	if w.original.preview != nil {
		p = &w.original
	}
	live, dropped := p.stats(-1)
	var execution string
	quality := 100
	lighting := 0
	if w.selected >= 0 && w.selected < p.plan.Layers() && p == &w.player {
		quality = p.preview.LayerQualityPercent(w.selected)
		lighting = p.preview.LayerLightingPercent(w.selected)
		switch p.preview.LayerExecution(w.selected) {
		case "analytical":
			execution = "GPU analytical    "
		case "compute":
			execution = "GPU compute    "
		case "cpu":
			execution = "CPU    "
		}
		if p.preview.GPUEventSchedule(w.selected) {
			execution = "GPU events    "
		}
	}
	next := playbackReadout{execution, quality, lighting, p.target, live, p.plan.Capacity(), dropped, p.duration, w.player.speed, p.paused, w.player.loop, w.player.reversed, p.moving, p.seeking()}
	if w.lastReadout == next {
		return
	}
	w.lastReadout = next
	name := "Pause"
	if p.paused {
		name = "Play"
	}
	w.element("playback").InnerLabel().SetText(name)
	loop := "Once"
	if next.loop {
		loop = "Loop"
	}
	w.element("loop").InnerLabel().SetText(loop)
	w.element("speed").InnerLabel().SetText(fmt.Sprintf("%gx", next.speed))
	wind := "Reverse wind"
	if next.reversed {
		wind = "Reset wind"
	}
	w.element("wind").InnerLabel().SetText(wind)
	source := "Move source"
	if next.moving {
		source = "Reset source"
	}
	w.element("moveSource").InnerLabel().SetText(source)
	state := ""
	if p.seeking() {
		state = "  Seeking"
	}
	w.element("vfxTime").InnerLabel().SetText(fmt.Sprintf("%.2f / %.2f s%s", p.seconds(), p.duration, state))
	if quality < 100 {
		execution += fmt.Sprintf("%d%%    ", quality)
	}
	if lighting > 0 && lighting < 100 {
		execution += fmt.Sprintf("Lit %d%%    ", lighting)
	}
	w.element("vfxStats").InnerLabel().SetText(fmt.Sprintf("%s%d / %d live    %d dropped", execution, live, next.capacity, dropped))
}

// Compare at the same fixed tick without touching the working document or its
// history. Only allocate the second playback while looking at the original.
func (w *Workspace) compare() {
	w.capture.Close()
	if w.original.preview != nil {
		w.endComparison()
		return
	}
	if w.model == nil || !w.model.Dirty() {
		return
	}
	plan, err := vfx.Parse(w.baseline)
	if err == nil {
		w.original.budget = w.player.budget
		err = w.original.replace(w.Host, plan, true)
	}
	if err != nil {
		w.fail(err)
		return
	}
	w.original.setDuration(w.player.duration)
	w.original.sourcePose = w.player.sourcePose
	w.original.moving = w.player.moving
	if plan.HasTrigger(w.player.trigger) {
		w.original.trigger = w.player.trigger
	}
	w.player.paused = true
	w.player.setVisible(false)
	w.element("compare").InnerLabel().SetText("Show edits")
	w.message("Original at playhead. Play or edit to return to your changes.")
}

func (w *Workspace) endComparison() {
	if w.original.preview == nil {
		return
	}
	w.original.close()
	w.player.setVisible(true)
	w.element("compare").InnerLabel().SetText("Show original")
	w.message("Showing edits")
}
