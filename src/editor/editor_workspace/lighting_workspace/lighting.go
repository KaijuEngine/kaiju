// Package lighting_workspace edits game lighting independently of Stage tools.
package lighting_workspace

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"time"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/editor_overlay/confirm_prompt"
	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/editor/editor_workspace/common_workspace"
	"kaijuengine.com/editor/editor_workspace/viewport_display"
	"kaijuengine.com/editor/editor_workspace_registry"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/lighting"
)

func init() { editor_workspace_registry.Register(&Workspace{}) }

type Workspace struct {
	common_workspace.CommonWorkspace
	ed           editor_workspace.WorkspaceEditorInterface
	base, config lighting.Config
	undo, redo   []lighting.Config
	stop         func()
	delay        float64
	invalid      bool
	slots        [3]int
	passIndex    int
	giExpanded   bool
	probes       probeUI
	vtChoices    []string
	tooltips     common_workspace.RowTooltips
	DisplayPanel viewport_display.Panel
}

func (*Workspace) ID() string                         { return "lighting" }
func (*Workspace) DisplayName() string                { return "Lighting" }
func (*Workspace) IsRequired() bool                   { return false }
func (*Workspace) Hotkeys() []common_workspace.HotKey { return nil }
func (w *Workspace) el(id string) *document.Element   { e, _ := w.Doc.GetElementById(id); return e }
func (w *Workspace) status(s string)                  { w.el("status").InnerLabel().SetText(s) }

var skyModes = []string{"off", "dynamic", "static", "baked"}
var skyDebugModes = []string{"off", "sky_visibility", "bent_normals", "occlusion"}
var platformIDs = []string{"", "windows", "linux", "darwin", "android", "js"}
var platformLabels = []string{"All platforms", "Windows", "Linux", "macOS", "Android", "WebGPU"}

type numberField struct{ ID, Label, Help string }

var skyNumbers = []numberField{
	{"skyIntensity", "Intensity", "Multiplies the brightness of ambient skylight. At 0 the sky contributes no ambient light."},
	{"skyStrength", "Occlusion strength", "Controls how much sky visibility affects ambient light. At 0 cover has no effect. At 1 the indoor and outdoor values apply fully."},
	{"skyDistance", "Distance (m)", "Sets the width of the inner grid in meters. The outer grid is four times as wide. Rebuild any bake after changing this distance."},
	{"skyIndoor", "Indoor fill", "Sets the ambient light multiplier under complete cover. Raise it to brighten enclosed spaces."},
	{"skyOutdoor", "Outdoor gain", "Sets the ambient light multiplier under open sky. A value of 1 keeps the original brightness."},
	{"skyThin", "Transmission", "Sets how much skylight passes through masked or transparent surfaces, from none (0) to all (1). Rebuild any bake after changing it."},
	{"skyR", "Red", "Scales the red channel of linear ambient skylight. At 0 it adds no red."},
	{"skyG", "Green", "Scales the green channel of linear ambient skylight. At 0 it adds no green."},
	{"skyB", "Blue", "Scales the blue channel of linear ambient skylight. At 0 it adds no blue."},
	{"skyInterval", "Update interval", "Sets the number of frames between checks for moving objects in Dynamic mode. The grids still recenter as the camera moves."},
	{"skyRadius", "Screen range (m)", "Sets how far the screen-space pass looks for nearby surfaces in meters. Zero skips the pass, including any bounce light."},
	{"skySSAO", "Screen strength", "Scales extra darkening from nearby surfaces visible on screen. Zero turns off this extra occlusion."},
}

var debugModes = []string{"off", "cascades", "contact"}
var numbers = []numberField{
	{"near", "Near range (m)", "Sets where high-detail shadows end when using multiple maps. Shorten this distance to sharpen shadows near the camera."},
	{"distance", "Shadow distance (m)", "Sets how far directional shadow maps reach from the camera, up to the far clipping plane."},
	{"blend", "Transition (0 to 0.4)", "Sets the fraction of each shadow range that blends into the next. The last fades to no shadow. Use 0 for hard transitions."},
	{"contact", "Contact reach (m)", "Sets how far to check visible surfaces toward the sun for small contact shadows. Zero skips this screen-space check."},
	{"detail", "Shadow detail", "Scales mesh detail for shadow casters independently of the camera view. Higher values select finer geometry."},
	{"radius", "Far cutoff (texels)", "Skips a group of streamed instances on the last of multiple maps if its largest radius falls below this many shadow texels. Zero keeps all sizes."},
	{"pages", "Pages per frame", "Budgets optional detail updates on the stable far map. Lower values spread the work over more frames. Zero removes the limit."},
	{"azimuth", "Azimuth (degrees)", "Turns the sun around the vertical axis. At 0° the sun is on the negative Z side, at 90° on positive X. With animation this sets noon."},
	{"elevation", "Elevation (degrees)", "Sets the sun angle above the horizon. At 0° light travels horizontally, at 90° straight down. With animation this sets noon."},
}

func (w *Workspace) Initialize(ed editor_workspace.WorkspaceEditorInterface) error {
	w.ed = ed
	callbacks := map[string]func(*document.Element){
		"cameraPass":    func(e *document.Element) { w.cameraAction(e.Attribute("data-action"), e.Attribute("data-index")) },
		"toggleDisplay": func(*document.Element) { w.DisplayPanel.Toggle(false) },
		"preset":        func(e *document.Element) { p, _ := lighting.Preset(e.Attribute("data-preset")); w.change(p, false) },
		"edit":          func(*document.Element) { w.edit() },
		"streamingEdit": func(*document.Element) { w.editStreaming() },
		"scope":         func(*document.Element) { w.resetGIView(); w.refresh() },
		"undo":          func(*document.Element) { w.restore(&w.undo, &w.redo) },
		"redo":          func(*document.Element) { w.restore(&w.redo, &w.undo) },
		"save":          func(*document.Element) { w.save() },
		"reset": func(*document.Element) {
			s, t := w.scope()
			if s == "" && t == "" {
				w.change(lighting.Default().Default, false)
			} else {
				w.change(lighting.Profile{}, true)
			}
		},
		"reload": func(*document.Element) { w.requestReload() },
		"panel":  func(e *document.Element) { w.panel(e.Attribute("data-panel")) },
		"environment": func(e *document.Element) {
			if e.Attribute("data-panel") == "gi" {
				w.editGI(e.Attribute("id"))
				return
			}
			w.editEnvironment(e.Attribute("data-panel"))
		},
		"giCompare":   func(*document.Element) { w.previewGI() },
		"probeAction": func(e *document.Element) { w.probeAction(e.Attribute("data-action")) },
		"bakeSection": func(e *document.Element) { w.probeSection(e.Attribute("data-section")) },
		"bakeEdit":    func(e *document.Element) { w.editProbes(e.Attribute("id")) },
		"giExpand": func(*document.Element) {
			w.giExpanded = !w.giExpanded
			w.showGIOptions()
		},
		"giSuggest": func(*document.Element) { w.applyGIRecommendation() },
		"slot":      func(e *document.Element) { w.pickSlot(e.Attribute("data-panel")) },
		"center":    func(e *document.Element) { w.centerVolume(e.Attribute("data-panel")) },
		"asset":     func(e *document.Element) { w.asset(e.Attribute("data-asset"), e.Attribute("data-clear") == "true") },
		"skyEdit":   func(*document.Element) { w.editSky() },
		"bake":      func(*document.Element) { w.bake(false) },
		"unbake":    func(*document.Element) { w.bake(true) },
	}
	forms := w.environmentForms(&lighting.Profile{})
	messages := ed.Host().Messages
	for i := range forms {
		f := &forms[i]
		f.Name = lightingLabel(messages, f.Name)
		f.SlotLabel = lightingLabel(messages, f.SlotLabel)
		for j := range f.Fields {
			field := &f.Fields[j]
			field.Label = lightingLabel(messages, field.Label)
			if field.Kind == "slot" {
				field.Help = lightingFieldHelp(messages, "slot."+f.ID, field.Help)
			} else if field.Help != "" {
				field.Help = lightingFieldHelp(messages, field.ID, field.Help)
			}
		}
	}
	if err := w.InitializeWithUI(ed.Host(), "editor/ui/workspace/lighting_workspace.go.html", map[string]any{"Shadows": localizedNumbers(messages, numbers), "Sky": localizedNumbers(messages, skyNumbers), "ProbeFields": localizedNumbers(messages, probeNumbers), "Forms": forms, "Passes": lighting.CameraStack{}, "Controls": matrix.Vec4{}}, callbacks); err != nil {
		return err
	}
	w.tooltips.Init(&w.UiMan)
	w.tooltips.Bind(w.Doc, "propertyRow")
	options := func(id string, labels, values []string) {
		s := w.el(id).UI.ToSelect()
		for i, label := range labels {
			s.AddOption(lightingLabel(messages, label), values[i])
		}
		s.PickOptionWithoutEvent(0)
	}
	options("platform", platformLabels, platformIDs)
	options("memory", []string{"32 MiB", "64 MiB", "96 MiB"}, []string{"32", "64", "96"})
	options("debug", []string{"Shaded", "Cascades", "Contact"}, debugModes)
	options("skyMode", []string{"Off", "Dynamic", "Static", "Baked"}, skyModes)
	options("skyDebug", []string{"Shaded", "Sky visibility", "Bent normals", "Occlusion"}, skyDebugModes)
	options("skyResolution", []string{"16³ × 2", "24³ × 2", "32³ × 2", "40³ × 2", "48³ × 2"}, []string{"16", "24", "32", "40", "48"})
	catalog := w.el("cameraCatalog").UI.ToSelect()
	for _, effect := range lighting.CameraEffects() {
		catalog.AddOption(lightingLabel(messages, effect.Label), effect.Key)
	}
	catalog.PickOptionWithoutEvent(0)
	options("toneMap", []string{"ACES", "Reinhard", "Neutral", "None"}, toneMaps)
	options("rayQuality", []string{"Low", "Medium", "High", "Advanced"}, rayQualities)
	options("rayGIQuality", []string{"Low", "Medium", "High", "Ultra", "Custom"}, giQualities)
	options("giView", []string{"Shaded", "GI only", "Coverage", "GI off"}, []string{"shaded", "gi", "coverage", "off"})
	options("giFiltering", []string{"Device default", "Trilinear", "2× anisotropic", "4× anisotropic", "8× anisotropic", "16× anisotropic"}, giLimits)
	options("giBackend", []string{"Auto", "Ray queries", "Ray pipeline"}, []string{"auto", "query", "pipeline"})
	options("bakeBackend", []string{"Automatic", "CPU", "GPU compute", "GPU hardware RT"}, probeBackends)
	options("bakeQuality", []string{"Draft", "Medium", "High", "Production", "Custom"}, probeQualities)
	options("bakeDebug", []string{"Shaded", "Baked GI only", "Coverage"}, probeDebug)
	options("bakeSampling", []string{"Automatic", "Per pixel", "Per vertex"}, probeSampling)
	for _, form := range forms {
		if form.Slots == 0 {
			continue
		}
		s := w.el(form.ID + "Slot").UI.ToSelect()
		for i := range form.Slots {
			s.AddOption(form.SlotLabel+" "+strconv.Itoa(i+1), strconv.Itoa(i))
		}
		s.PickOptionWithoutEvent(0)
	}
	w.DisplayPanel.ProbePlatform = func() string { _, platform := w.scope(); return platform }
	return w.DisplayPanel.Init(ed, &w.UiMan, w.el("lightingDisplay"), true)
}
func (w *Workspace) panel(active string) {
	if active != "probes" && w.el("probesTab").HasClass("active") {
		w.ed.StageView().HideProbeLayout()
	}
	leaveGI := w.el("giTab").HasClass("active") && active != "gi"
	for _, name := range []string{"profile", "sky", "shadow", "atmosphere", "reflections", "post", "rayTracing", "gi", "probes"} {
		if name == active {
			w.Doc.SetElementClasses(w.el(name+"Panel"), "group")
			w.Doc.SetElementClasses(w.el(name+"Tab"), "tab", "active")
		} else {
			w.Doc.SetElementClasses(w.el(name+"Panel"), "group", "hidden")
			w.Doc.SetElementClasses(w.el(name+"Tab"), "tab")
		}
	}
	w.el("controls").UI.ToPanel().SetScrollY(0)
	if leaveGI {
		w.resetGIView()
	}
	if leaveGI || active == "gi" {
		w.previewGI()
	}
	if active == "probes" {
		if stage, platform := w.scope(); stage == "" && w.ed.StageView().Manager().StageId() != "" {
			w.selectScope(w.ed.StageView().Manager().StageId(), platform)
			w.refresh()
		}
		w.probes.pending = 0.6
	}
	w.delay = 0
	if w.invalid {
		w.refresh()
		w.status(w.Host.Messages.Label("editor.lightstatus.discardedInvalidInput", "Discarded invalid input."))
	}
}
func (w *Workspace) bake(remove bool) {
	if w.invalid {
		w.status(w.Host.Messages.Label("editor.lightstatus.correctTheSettingsBeforeBaking", "Correct the settings before baking."))
		return
	}
	_, platform := w.scope()
	v := w.ed.StageView()
	d := authoring.Document{Stage: v.Manager().Snapshot(), Cache: w.ed.Cache(), Files: w.ed.ProjectFileSystem()}
	cfg, err := d.BakeSkylight(context.Background(), w.config, platform, v.Camera().Camera().Position(), remove)
	if err != nil {
		w.status(profileDiagnostic(w.Host.Messages, err.Error()))
		return
	}
	w.el("stage").UI.ToCheckbox().SetCheckedWithoutEvent(true)
	w.commit(cfg)
	if remove {
		w.status(w.Host.Messages.Label("editor.lightstatus.bakeClearedSaveToPersist", "Bake cleared. Save to persist."))
	} else {
		w.status(w.Host.Messages.Label("editor.lightstatus.visibilityBakedSaveToPersist", "Visibility baked. Save to persist."))
	}
}
func (w *Workspace) editSky() {
	w.invalid = true
	stage, platform := w.scope()
	p := w.config.Resolve(stage, platform)
	s := &p.Skylight
	rgb := [3]float32{float32(s.Color[0]), float32(s.Color[1]), float32(s.Color[2])}
	values := []*float32{&s.Intensity, &s.Strength, &s.Distance, &s.Indoor, &s.Outdoor, &s.Transmission, &rgb[0], &rgb[1], &rgb[2], nil, &s.ScreenRadius, &s.ScreenStrength}
	for i, f := range skyNumbers {
		text := w.el(f.ID).UI.ToInput().Text()
		if f.ID == "skyInterval" {
			n, err := strconv.Atoi(text)
			if err != nil {
				w.status(w.Host.Messages.Label("editor.lightstatus.enterAWholeNumberOfFrames", "Enter a whole number of frames."))
				return
			}
			s.Interval = n
			continue
		}
		x, err := strconv.ParseFloat(text, 32)
		if err != nil {
			w.status(w.Host.Messages.FormatLabel("editor.lightDetail.number", "Enter a number for {field}", localization.Args{"field": lightingLabel(w.Host.Messages, f.Label)}))
			return
		}
		*values[i] = float32(x)
	}
	s.Color = matrix.Vec3FromArray(rgb)
	s.Resolution, _ = strconv.Atoi(w.el("skyResolution").UI.ToSelect().Value())
	s.Mode = w.el("skyMode").UI.ToSelect().Value()
	s.Debug = w.el("skyDebug").UI.ToSelect().Value()
	if err := s.Validate(); err != nil {
		w.status(profileDiagnostic(w.Host.Messages, err.Error()))
		return
	}
	if s.Debug != "off" {
		p.Debug = "off"
	}
	w.change(p, false)
}

func (w *Workspace) refreshNumber(id string, value matrix.Float) {
	input := w.el(id).UI.ToInput()
	// Live preview refreshes the form on every keystroke. Preserve the caret
	// and edits like "1." and "1.0" only where the field accepts decimals.
	if input.IsFocused() && id != "skyInterval" && id != "pages" {
		if x, err := strconv.ParseFloat(input.Text(), 32); err == nil && matrix.Float(x) == value {
			return
		}
	}
	input.SetTextWithoutEvent(strconv.FormatFloat(float64(value), 'f', -1, 32))
}

func (w *Workspace) refreshSky(s lighting.Skylight) {
	if s.Resolution == 0 {
		s = lighting.SkyPreset("off")
	}
	w.el("skyMode").UI.ToSelect().PickOptionWithoutEvent(slices.Index(skyModes, s.Mode))
	w.el("skyDebug").UI.ToSelect().PickOptionWithoutEvent(slices.Index(skyDebugModes, s.Debug))
	w.el("skyResolution").UI.ToSelect().PickOptionWithoutEvent(s.Resolution/8 - 2)
	for i, x := range []float32{s.Intensity, s.Strength, s.Distance, s.Indoor, s.Outdoor, s.Transmission, float32(s.Color[0]), float32(s.Color[1]), float32(s.Color[2]), float32(s.Interval), s.ScreenRadius, s.ScreenStrength} {
		w.refreshNumber(skyNumbers[i].ID, matrix.Float(x))
	}
	size := s.SlotBytes() / 1024
	msg := fmt.Sprintf("%d KiB per frame slot", size)
	if w.Host.Messages.Locale() != "" {
		msg = w.Host.Messages.Format("editor.lightstatus.slotSize", localization.Args{"size": size})
	}
	stage, platform := w.scope()
	if s.Mode == "baked" && !w.config.BakeFor(stage, platform).Matches(s) {
		msg = w.Host.Messages.Label("editor.lightstatus.bakeNeeded", "Bake needed for this stage and grid.")
	}
	w.el("skyCost").InnerLabel().SetText(msg)
}
func (w *Workspace) Open() {
	w.CommonOpen()
	w.resetGIView()
	w.panel("sky")
	v := w.ed.StageView()
	v.SetViewportUI(w.el("view").UI)
	v.OpenLighting()
	v.OnOpenDisplay = func() { w.DisplayPanel.Toggle(false) }
	w.stop = w.Host.Window.GpuInstance.PrimaryDevice().ObserveGPUTiming()
	w.undo = nil
	w.redo = nil
	if w.Host.LightingProfiles.Default.MemoryMiB == 0 || v.SavedLighting.Default.MemoryMiB == 0 {
		w.reload()
	} else {
		w.config, w.base = w.Host.LightingProfiles, v.SavedLighting
		w.selectEffective(w.config)
		w.refresh()
		w.status(w.Host.Messages.Label("editor.lightstatus.livePreviewSaveToApplyToThe", "Live preview. Save to apply to the game."))
	}
	v.OnLightingChange = func(c lighting.Config, saved bool) {
		if saved {
			w.base = c
		}
		w.selectEffective(c)
		w.commit(c)
		w.status(w.Host.Messages.Label("editor.lightstatus.lightingUpdatedByAutomation", "Lighting updated by automation"))
	}
	v.OnGIPreview = func(platform string, preview *lighting.GIBake) {
		w.selectScope(v.Manager().StageId(), platform)
		w.refresh()
		w.probes.preview, w.probes.pending = preview, 0
		w.previewGI()
		w.probeSummary(preview)
		w.probeMessage(w.Host.Messages.Label("editor.lightstatus.temporaryPreviewBakeProductionToSave", "Temporary preview. Bake production to save."))
	}
}

func (w *Workspace) requestReload() {
	if len(w.UnsavedChanges()) == 0 {
		w.reload()
		return
	}
	w.ed.BlurInterface()
	_, err := confirm_prompt.Show(w.Host, confirm_prompt.Config{
		Title:       w.Host.Messages.Label("editor.lightstatus.discardUnsavedLightingChanges", "Discard unsaved lighting changes?"),
		Description: w.Host.Messages.Label("editor.lightstatus.reloadingFromDiskWillDiscardYourLighting", "Reloading from disk will discard your lighting preview and clear undo and redo history."),
		ConfirmText: w.Host.Messages.Label("editor.lightstatus.discardAndReload", "Discard and reload"), CancelText: w.Host.Messages.Label("editor.lightstatus.cancel", "Cancel"),
		OnCancel: w.ed.FocusInterface,
		OnConfirm: func() {
			w.ed.FocusInterface()
			w.reload()
		},
	})
	if err != nil {
		w.ed.FocusInterface()
		w.status(profileDiagnostic(w.Host.Messages, err.Error()))
	}
}

func (w *Workspace) reload() {
	c, err := lighting.ReadProject(w.ed.ProjectFileSystem())
	if err != nil {
		w.status(profileDiagnostic(w.Host.Messages, err.Error()))
		return
	}
	w.ed.StageView().SavedLighting = c
	w.base = c
	w.config = c
	w.undo = nil
	w.redo = nil
	w.Host.LightingProfiles = c
	w.selectEffective(c)
	w.refresh()
	w.probeMessage(w.Host.Messages.Label("editor.lightstatus.inspectCoverageBeforeBaking", "Inspect coverage before baking."))
	w.status(w.Host.Messages.Label("editor.lightstatus.previewLiveSaveToApplyToThe", "Preview live. Save to apply to the game."))
}
func (w *Workspace) Blur() {
	w.tooltips.Hide()
	w.CommonWorkspace.Blur()
}
func (w *Workspace) Close() {
	w.probes.preview = nil
	w.tooltips.Hide()
	w.DisplayPanel.Close()
	if w.stop != nil {
		w.stop()
		w.stop = nil
	}
	v := w.ed.StageView()
	v.OnLightingChange = nil
	v.OnGIPreview = nil
	v.PreviewLighting(w.config.Resolve(v.Manager().StageId(), runtime.GOOS), w.config.BakeFor(v.Manager().StageId(), runtime.GOOS))
	v.SetViewportUI(nil)
	v.Close()
	w.CommonClose()
}
func (w *Workspace) Shutdown() {
	w.ed.StageView().GIJobs.Shutdown()
	if w.stop != nil {
		w.Close()
	}
	w.DisplayPanel.Destroy()
	w.tooltips = common_workspace.RowTooltips{}
	w.CommonShutdown()
}
func (w *Workspace) selectEffective(c lighting.Config) {
	s, t := c.Scope(w.ed.StageView().Manager().StageId(), runtime.GOOS)
	w.selectScope(s, t)
}
func (w *Workspace) selectScope(s, t string) {
	w.resetGIView()
	w.el("stage").UI.ToCheckbox().SetCheckedWithoutEvent(s != "")
	w.el("platform").UI.ToSelect().PickOptionWithoutEvent(slices.Index(platformIDs, t))
}
func (w *Workspace) scope() (string, string) {
	stage := ""
	if w.el("stage").UI.ToCheckbox().IsChecked() {
		stage = w.ed.StageView().Manager().StageId()
	}
	return stage, w.el("platform").UI.ToSelect().Value()
}
func (w *Workspace) refresh() {
	w.invalid = false
	w.Host.LightingProfiles = w.config
	stage, platform := w.scope()
	p := w.config.Resolve(stage, platform)
	w.refreshNumber("streamingPoolMiB", matrix.Float(p.StreamingPoolMiB))
	w.refreshNumber("streamingCompressedPoolMiB", matrix.Float(p.StreamingCompressedPoolMiB))
	w.el("streamingCompression").UI.ToCheckbox().SetCheckedWithoutEvent(p.StreamingCompression)
	w.refreshNumber("streamingUploadsPerFrame", matrix.Float(p.StreamingUploadsPerFrame))
	w.refreshSky(p.Skylight)
	w.refreshProbes(p.BakedGI)
	w.refreshEnvironment(p)
	w.refreshPasses(p.Post)
	for i, val := range []matrix.Float{p.Near, p.Distance, p.Blend, p.Contact, p.Detail, p.MinRadius, matrix.Float(p.Pages), p.Azimuth, p.Elevation} {
		w.refreshNumber(numbers[i].ID, val)
	}
	for id, val := range map[string]bool{"enabled": p.Enabled, "stable": p.Stable, "cache": p.Cache, "sun": p.OverrideSun} {
		w.el(id).UI.ToCheckbox().SetCheckedWithoutEvent(val)
	}
	w.el("memory").UI.ToSelect().PickOptionWithoutEvent(p.MemoryMiB/32 - 1)
	w.el("debug").UI.ToSelect().PickOptionWithoutEvent(slices.Index(debugModes, p.Debug))
	w.previewGI()
	if stage == "" && w.el("stage").UI.ToCheckbox().IsChecked() {
		w.status(w.Host.Messages.Label("editor.lightstatus.saveTheStageBeforeAddingAnOverride", "Save the stage before adding an override."))
	}
}
func (w *Workspace) editStreaming() {
	w.invalid = true
	p := w.config.Resolve(w.scope())
	p.StreamingCompression = w.el("streamingCompression").UI.ToCheckbox().IsChecked()
	for _, f := range []field{
		{ID: "streamingPoolMiB", Label: "Atlas target", value: &p.StreamingPoolMiB},
		{ID: "streamingCompressedPoolMiB", Label: "Compressed pool", value: &p.StreamingCompressedPoolMiB},
		{ID: "streamingUploadsPerFrame", Label: "Pages per frame", value: &p.StreamingUploadsPerFrame},
	} {
		if err := w.readField(f); err != nil {
			w.status(profileDiagnostic(w.Host.Messages, err.Error()))
			return
		}
	}
	if err := p.Validate(); err != nil {
		w.status(profileDiagnostic(w.Host.Messages, err.Error()))
		return
	}
	w.change(p, false)
}

func (w *Workspace) edit() {
	w.invalid = true
	stage, platform := w.scope()
	p := w.config.Resolve(stage, platform)
	values := []*matrix.Float{&p.Near, &p.Distance, &p.Blend, &p.Contact, &p.Detail, &p.MinRadius, nil, &p.Azimuth, &p.Elevation}
	for i, f := range numbers {
		value := w.el(f.ID).UI.ToInput().Text()
		if f.ID == "pages" {
			n, err := strconv.Atoi(value)
			if err != nil {
				w.status(w.Host.Messages.Label("editor.lightstatus.enterAWholeNumberOfPages", "Enter a whole number of pages."))
				return
			}
			p.Pages = n
			continue
		}
		v, err := strconv.ParseFloat(value, 32)
		if err != nil {
			w.status(w.Host.Messages.FormatLabel("editor.lightDetail.number", "Enter a number for {field}", localization.Args{"field": lightingLabel(w.Host.Messages, f.Label)}))
			return
		}
		*values[i] = matrix.Float(v)
	}
	p.Enabled = w.el("enabled").UI.ToCheckbox().IsChecked()
	p.Stable = w.el("stable").UI.ToCheckbox().IsChecked()
	p.Cache = w.el("cache").UI.ToCheckbox().IsChecked()
	p.OverrideSun = w.el("sun").UI.ToCheckbox().IsChecked()
	p.Debug = w.el("debug").UI.ToSelect().Value()
	if p.Debug != "off" && p.Skylight.Active() {
		p.Skylight.Debug = "off"
	}
	p.MemoryMiB, _ = strconv.Atoi(w.el("memory").UI.ToSelect().Value())
	if err := p.Validate(); err != nil {
		w.status(profileDiagnostic(w.Host.Messages, err.Error()))
		return
	}
	w.change(p, false)
}
func (w *Workspace) change(p lighting.Profile, remove bool) {
	s, t := w.scope()
	if s == "" && w.el("stage").UI.ToCheckbox().IsChecked() {
		w.status(w.Host.Messages.Label("editor.lightstatus.saveTheStageFirst", "Save the stage first."))
		return
	}
	w.commit(w.config.With(s, t, p, remove))
}
func (w *Workspace) commit(c lighting.Config) {
	w.undo = append(w.undo, w.config)
	if len(w.undo) > 64 {
		w.undo = w.undo[1:]
	}
	w.redo = nil
	w.config = c
	w.refresh()
	w.status(w.Host.Messages.Label("editor.lightstatus.unsavedPreview", "Unsaved preview"))
}
func (w *Workspace) restore(from, to *[]lighting.Config) {
	if len(*from) == 0 {
		return
	}
	*to = append(*to, w.config)
	i := len(*from) - 1
	w.config = (*from)[i]
	*from = (*from)[:i]
	w.refresh()
	w.status(w.Host.Messages.Label("editor.lightstatus.reviewAndSaveToApply", "Review and save to apply"))
}
func (w *Workspace) UnsavedChanges() []editor_workspace.PendingChange {
	if !w.invalid && reflect.DeepEqual(w.Host.LightingProfiles, w.ed.StageView().SavedLighting) {
		return nil
	}
	return []editor_workspace.PendingChange{{Save: func(done func(error)) {
		// Automation can change lighting while this workspace is inactive.
		w.base, w.config = w.ed.StageView().SavedLighting, w.Host.LightingProfiles
		done(w.save())
	}}}
}

func (w *Workspace) save() error {
	if w.invalid {
		message := w.Host.Messages.Label("editor.lightDetail.fix", "Fix the invalid value before saving.")
		w.status(message)
		return errors.New(message)
	}
	d := w.probeDocument()
	if err := d.SaveLighting(w.base, w.config); err != nil {
		w.status(profileDiagnostic(w.Host.Messages, err.Error()))
		return err
	}
	w.base = w.config
	w.ed.StageView().SavedLighting = w.config
	w.Host.LightingProfiles = w.config
	w.ed.ContentPreviewer().LightingSaved()
	if err := w.ed.Project().PackageDebug(); err != nil {
		err = fmt.Errorf("%s: %w", w.Host.Messages.Label("editor.lightDetail.savedStale", "Saved lighting, debug assets are stale"), err)
		w.status(profileDiagnostic(w.Host.Messages, err.Error()))
		return err
	}
	w.status(w.Host.Messages.Label("editor.lightstatus.savedGameLighting", "Saved game lighting"))
	if w.stop != nil && w.probes.preview == nil {
		w.probeMessage(w.Host.Messages.Label("editor.lightstatus.lightingSaved", "Lighting saved."))
	}
	return nil
}
func (w *Workspace) Update(dt float64) {
	if w.IsBlurred || w.UiMan.IsUpdateDisabled() {
		return
	}
	v := w.ed.StageView()
	displayOpen := w.DisplayPanel.Update()
	if displayOpen {
		w.tooltips.Hide()
	} else {
		w.tooltips.Update(dt)
	}
	if displayOpen || w.UiMan.Group.HasRequests() || w.IsFocusedOnInput() {
		v.SyncStageViewport()
	} else {
		v.Update(dt, w.ed.Project())
	}
	w.delay -= dt
	w.updateProbes(dt)
	if w.delay <= 0 {
		w.delay = .3
		if w.el("profileTab").HasClass("active") {
			w.updateVirtualTextures()
		}
		device := w.Host.Window.GpuInstance.PrimaryDevice()
		t := device.GPUTiming()
		_, platform := w.scope()
		if platform == "" {
			platform = runtime.GOOS
		}
		if w.el("rayTracingTab").HasClass("active") {
			w.el("timing").InnerLabel().SetText(rayTiming(w.Host.Messages, device.RayTracingCapabilities(), device.RayTracingStats(), t.Passes[:t.Count]))
			return
		}
		if w.el("giTab").HasClass("active") {
			w.updateGITiming(device, t)
			return
		}
		var cached, deferred int
		for _, c := range t.ShadowCache {
			cached += int(c.Cached)
			deferred += int(c.Deferred)
		}
		if !t.Supported || t.Sequence == 0 || t.Duration == 0 {
			w.el("timing").InnerLabel().SetText(w.Host.Messages.Label("editor.lightstatus.waitingForGpuTimestamps", "Waiting for GPU timestamps"))
			return
		}
		name := platform
		if i := slices.Index(platformIDs, platform); i >= 0 {
			name = lightingLabel(w.Host.Messages, platformLabels[i])
		}
		prefix := fmt.Sprintf("%s   /   %.2f ms GPU   /   ", name, float64(t.Duration)/1e6)
		if w.el("postTab").HasClass("active") {
			var cameraMS float64
			for _, pass := range t.Passes[:t.Count] {
				if pass.Name == "camera passes" {
					cameraMS += float64(pass.Duration) / 1e6
				}
			}
			label := w.Host.Messages.Label("editor.lightstatus.noCamera", "No camera passes timed")
			if cameraMS > 0 {
				label = w.Host.Messages.Format("editor.lightstatus.cameraTiming", localization.Args{"time": fmt.Sprintf("%.2f", cameraMS)})
			}
			w.el("timing").InnerLabel().SetText(prefix + label)
			return
		}
		detail := w.Host.Messages.Format("editor.lightstatus.timings", localization.Args{"pages": t.ShadowPagesUpdated, "cached": cached, "deferred": deferred, "depth": w.config.CapacityFor(platform) * 32, "sky": t.Skylight.BufferBytes / 1024, "probes": t.Skylight.Updated})
		w.el("timing").InnerLabel().SetText(prefix + detail)
	}
}

func rayTiming(m *localization.Messages, caps rendering.RayTracingCapabilities, stats rendering.RayTracingStats, passes []rendering.GPUPassTiming) string {
	if !stats.Dispatched {
		if caps.SoftwareGI {
			return m.Label("editor.lightDetail.softwareIdle", "Software GI idle. Check Enabled, Global illumination and visible geometry. Shadows, AO and reflections use raster lighting.")
		}
		if !caps.DeviceEnabled {
			return m.Label("editor.lightDetail.noQueries", "Ray queries unavailable on this device. Preview uses raster lighting.")
		}
		return m.Label("editor.lightDetail.noPass", "No ray tracing pass in the latest view. Check Enabled, effects and visible geometry.")
	}
	msg := lightingLabel(m, "Ray queries")
	if stats.DedicatedPipeline {
		msg = lightingLabel(m, "Ray pipeline")
	} else if stats.SoftwareGI {
		msg = m.Label("editor.lightDetail.softwareGI", "Software GI")
	}
	if stats.GlobalIllumination {
		msg += "   /   " + m.FormatLabel("editor.lightDetail.quality", "{level} quality   /   {w}×{h} GI grid", localization.Args{"level": giQualityLabel(m, stats.GIQuality), "w": stats.SurfaceWidth, "h": stats.SurfaceHeight})
		if stats.SurfaceWidth != stats.TraceWidth || stats.SurfaceHeight != stats.TraceHeight {
			msg += " " + m.FormatLabel("editor.lightDetail.for", "for {w}×{h}", localization.Args{"w": stats.TraceWidth, "h": stats.TraceHeight})
		}
	}
	var build, effects, indirect time.Duration
	for _, p := range passes {
		switch p.Name {
		case "ray_build":
			build += p.Duration
		case "ray_effects":
			effects += p.Duration
		case "ray_indirect":
			indirect += p.Duration
		}
	}
	if stats.Reflections || stats.GlobalIllumination {
		if indirect > 0 {
			msg += "   /   " + m.FormatLabel("editor.lightDetail.indirect", "{ms} ms indirect", localization.Args{"ms": fmt.Sprintf("%.2f", float64(indirect)/1e6)})
		} else {
			msg += "   /   " + m.Label("editor.lightDetail.noTiming", "No indirect timing")
		}
	}
	if build > 0 {
		msg += "   /   " + m.FormatLabel("editor.lightDetail.build", "{ms} ms build", localization.Args{"ms": fmt.Sprintf("%.2f", float64(build)/1e6)})
	}
	if effects > 0 && !stats.SoftwareGI {
		msg += "   /   " + m.FormatLabel("editor.lightDetail.effects", "{ms} ms effects", localization.Args{"ms": fmt.Sprintf("%.2f", float64(effects)/1e6)})
	}
	if stats.Reflections || stats.GlobalIllumination {
		return msg + "   /   " + m.FormatLabel("editor.lightDetail.materials", "{count} instances   /   {materials} materials", localization.Args{"count": stats.Instances, "materials": stats.Materials})
	}
	return msg + "   /   " + m.FormatLabel("editor.lightDetail.instances", "{count} instances   /   {animated} animated   /   {masked} masked   /   {lights} local lights", localization.Args{
		"count":    stats.Instances,
		"animated": stats.AnimatedInstances,
		"masked":   stats.MaskedInstances,
		"lights":   stats.LocalLights,
	})
}
