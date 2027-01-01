package vfx_workspace

import (
	"fmt"
	"log/slog"
	"maps"
	"time"

	"kaijuengine.com/editor/authoring/vfxdoc"
	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/editor/editor_workspace/common_workspace"
	"kaijuengine.com/editor/editor_workspace_registry"
	"kaijuengine.com/engine/systems/events"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/localization"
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
	tooltips        common_workspace.RowTooltips
	selected        int
	origin          matrix.Vec3
	floor           previewFloor
	viewport        previewViewport
	environment     string
	framePending    bool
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
	w.environment = environmentEmpty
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
			w.element("studio").InnerLabel().SetText([]string{w.Host.Messages.Label("editor.vfx.night", "Night"), w.Host.Messages.Label("editor.vfx.studio", "Studio"), w.Host.Messages.Label("editor.vfx.day", "Day")}[w.studio])
		},
		"exposure": func(e *document.Element) {
			n, err := inspectorNumber(e.UI.ToInput().Text())
			if err == nil && n >= .01 && n <= 16 {
				w.exposure = n
			} else {
				w.message(w.Host.Messages.Label("editor.vfx.exposureMustBeBetween001", "Exposure must be between 0.01 and 16"))
			}
			e.UI.ToInput().SetTextWithoutEvent(fmt.Sprint(w.exposure))
		},
		"previewEnvironment": func(e *document.Element) {
			w.setEnvironment(e.UI.ToSelect().Value())
		},
		"grid":         func(_ *document.Element) { w.setGrid(!w.viewport.grid) },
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
	w.tooltips.Init(&w.UiMan)
	w.tooltips.Bind(w.Doc, "propertyRow", "toolRow", "paramValue", "line", "vfxHelp")
	// Wide toolbars contain independent actions, each with its own title.
	for _, bar := range w.Doc.GetElementsByClass("toolBar") {
		for _, control := range bar.Children {
			if control.Attribute("title") != "" {
				w.tooltips.BindRow(control)
			}
		}
	}
	w.initGallery()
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
	w.setEnvironment(environmentEmpty)
	w.setGrid(false)
	if err := w.openViewport(); err != nil {
		w.fail(err)
		return
	}
	w.player.setVisible(true)
	if w.model == nil {
		w.openSource("", vfx.CampfireSource(), true)
	}
	w.frameEffect()
	w.poll = 0
}

func (w *Workspace) setGrid(visible bool) {
	w.viewport.grid = visible
	if visible {
		w.Doc.SetElementClasses(w.element("grid"), "active")
	} else {
		w.Doc.SetElementClasses(w.element("grid"))
	}
}

// Wait for layout and any source overrides before measuring the effect.
func (w *Workspace) frameEffect() {
	w.framePending = true
}

func (w *Workspace) applyPendingFrame() {
	if w.framePending && w.model != nil {
		w.fitEffect(w.PreviewCamera())
		w.framePending = false
	}
}

func (w *Workspace) Blur() {
	w.tooltips.Hide()
	w.CommonWorkspace.Blur()
}

func (w *Workspace) Close() {
	w.tooltips.Hide()
	w.setVolume(false)
	if w.scene.entity != "" {
		w.detachStage()
	}
	w.closeGallery()
	w.capture.Close()
	w.endComparison()
	w.floor.hide()
	w.shift = nil
	w.inspector.drag = nil
	w.closeViewport()
	w.CommonClose()
	w.player.setVisible(false)
}

func (w *Workspace) Shutdown() {
	w.capture.Close()
	if w.PreviewRenderView() != nil {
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
	if w.UiMan.IsUpdateDisabled() || w.IsBlurred || w.PreviewRenderView() == nil {
		w.tooltips.Hide()
		return
	}
	w.tooltips.Update(dt)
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
	if w.model != nil && w.capture == nil {
		w.followStage()
	}
	ready := w.syncViewport()
	if ready && (w.capture == nil || w.capture.restore == nil) {
		w.applyPendingFrame()
	}
	if ready && w.capture == nil && !w.UiMan.Group.HasRequests() && !w.IsFocusedOnInput() {
		if w.Host.Window.Keyboard.KeyDown(hid.KeyboardKeySpace) {
			w.player.paused = !w.player.paused
		}
		if w.updateViewportInput(dt) {
			w.handleVolumeInput()
		}
	}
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
			execution = w.Host.Messages.Label("editor.vfx.gpuAnalytical", "GPU analytical") + "    "
		case "compute":
			execution = w.Host.Messages.Label("editor.vfx.gpuCompute", "GPU compute") + "    "
		case "cpu":
			execution = "CPU    "
		}
		if p.preview.GPUEventSchedule(w.selected) {
			execution = w.Host.Messages.Label("editor.vfx.gpuEvents", "GPU events") + "    "
		}
	}
	next := playbackReadout{execution, quality, lighting, p.target, live, p.plan.Capacity(), dropped, p.duration, w.player.speed, p.paused, w.player.loop, w.player.reversed, p.moving, p.seeking()}
	if w.lastReadout == next {
		return
	}
	w.lastReadout = next
	name := w.Host.Messages.Label("editor.vfx.pause", "Pause")
	if p.paused {
		name = w.Host.Messages.Label("editor.vfx.play", "Play")
	}
	w.element("playback").InnerLabel().SetText(name)
	loop := w.Host.Messages.Label("editor.vfx.once", "Once")
	if next.loop {
		loop = w.Host.Messages.Label("editor.vfx.loop", "Loop")
	}
	w.element("loop").InnerLabel().SetText(loop)
	w.element("speed").InnerLabel().SetText(fmt.Sprintf("%gx", next.speed))
	wind := w.Host.Messages.Label("editor.vfx.reverseWind", "Reverse wind")
	if next.reversed {
		wind = w.Host.Messages.Label("editor.vfx.resetWind", "Reset wind")
	}
	w.element("wind").InnerLabel().SetText(wind)
	source := w.Host.Messages.Label("editor.vfx.moveSource", "Move source")
	if next.moving {
		source = w.Host.Messages.Label("editor.vfx.resetSource", "Reset source")
	}
	w.element("moveSource").InnerLabel().SetText(source)
	state := ""
	if p.seeking() {
		state = "  " + w.Host.Messages.Label("editor.vfx.seeking", "Seeking")
	}
	w.element("vfxTime").InnerLabel().SetText(fmt.Sprintf("%.2f / %.2f s%s", p.seconds(), p.duration, state))
	if quality < 100 {
		execution += fmt.Sprintf("%d%%    ", quality)
	}
	if lighting > 0 && lighting < 100 {
		execution += fmt.Sprintf("%s %d%%    ", w.Host.Messages.Label("editor.vfx.lit", "Lit"), lighting)
	}
	if w.Host.Messages != nil {
		w.element("vfxStats").InnerLabel().SetText(execution + w.Host.Messages.Format("editor.vfx.playback.stats", localization.Args{"live": live, "capacity": next.capacity, "dropped": dropped}))
	} else {
		w.element("vfxStats").InnerLabel().SetText(fmt.Sprintf("%s%d / %d live    %d dropped", execution, live, next.capacity, dropped))
	}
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
	w.element("compare").InnerLabel().SetText(w.Host.Messages.Label("editor.vfx.showEdits", "Show edits"))
	w.message(w.Host.Messages.Label("editor.vfx.originalAtPlayheadPlayOrEdit", "Original at playhead. Play or edit to return to your changes."))
}

func (w *Workspace) endComparison() {
	if w.original.preview == nil {
		return
	}
	w.original.close()
	w.player.setVisible(true)
	w.element("compare").InnerLabel().SetText(w.Host.Messages.Label("editor.vfx.showOriginal", "Show original"))
	w.message(w.Host.Messages.Label("editor.vfx.showingEdits", "Showing edits"))
}
