// Copyright (c) 2015-present Brent Farris. MIT License.

package lighting_workspace

import (
	"fmt"
	"runtime"
	"slices"
	"strconv"
	"time"

	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/lighting"
)

var giLimits = []string{"0", "1", "2", "4", "8", "16"}

func giForm(p *lighting.Profile) form {
	r := &p.RayTracing
	return form{ID: "gi", Name: "GI", Fields: []field{
		{Kind: "giIntro"},
		control("rayGI", "Enable GI", &r.GlobalIllumination,
			"Bounce light between nearby opaque surfaces. Turning this on also enables the Rays master switch. A new profile starts with GI alone."),
		control("rayGIQuality", "GI quality", &r.GIQuality,
			"Choose the detail and number of bounces. Use the preview below to check the cost. Custom unlocks sample count."),
		{Kind: "giPresets"},
		control("rayIndirectSamples", "Samples (1–4)", &r.IndirectSamples,
			"Paths per sample for Custom GI. Reflections share this count. More paths reduce noise and take longer to trace."),
		control("rayGIDistance", "GI reach (m)", &r.GIDistance,
			"Maximum distance per bounce. Increase this if a light source or reflecting surface is outside the current reach."),
		control("rayGIStrength", "GI strength", &r.GIStrength,
			"Brightness of bounced light. Use 1 for the original level, above 0 through 4. Clear Enable GI to turn it off."),
		{Kind: "giDiagnostics"},
		control("giTargetFPS", "Target FPS (0 auto)", &p.GITargetFPS,
			"Set a frame budget for this profile, 1 to 1000 FPS. Zero follows the suggested target. This does not limit the game's frame rate."),
		{Kind: "giBudget"},
		{Kind: "limit", ID: "giFiltering", Label: "Texture filtering", value: &p.MaxAnisotropy,
			Help: "Limit filtering on mipmapped scene textures. Higher values sharpen surfaces at grazing angles. A desktop environment cap can lower the limit."},
		{Kind: "giAdvanced"},
		{Kind: "backend", ID: "giBackend", Label: "Tracing path", value: &r.Backend,
			Help: "Shared with reflections. Auto allows hardware tracing or Vulkan software GI. The active path appears above. Hardware features may require restarting the game."},
		control("giRange", "View range (m)", &r.MaxDistance,
			"Distance from the camera at which all traced effects fade out. GI reach controls a separate distance from each surface."),
		control("giDenoise", "Denoise", &r.Denoise,
			"Reduce noise with spatial and temporal filtering. Disabling this shared setting traces GI at full resolution."),
		control("giHistory", "History (0–0.98)", &r.HistoryWeight,
			"Weight of previous frames. Lower this to follow lighting changes faster. Zero uses only current lighting."),
		control("giReflections", "Ray reflections", &r.Reflections,
			"Enable traced reflections on capable hardware. They share a full-resolution pass with GI. Adjust their range and roughness in Rays."),
		{Kind: "help", Label: "Advanced settings also affect Rays. Save to apply changes to your game."},
	}}
}

type giSuggestion struct {
	label, quality string
	fps            int
}

// Preview hardware is only a hint. A cross-platform edit cannot measure
// the target device, and DXGI reports memory rather than a Vulkan type.
func suggestGI(platform string, device gpu_types.PhysicalDeviceType, caps rendering.RayTracingCapabilities) giSuggestion {
	if platform == "android" {
		return giSuggestion{"Android", "low", 30}
	}
	if platform != "" && platform != runtime.GOOS {
		return giSuggestion{"Desktop starting point", "medium", 60}
	}
	switch {
	case caps.SoftwareGI:
		return giSuggestion{"Software tracing", "low", 30}
	case device == gpu_types.PhysicalDeviceTypeDiscreteGpu || caps.DedicatedVideoBytes >= 4<<30:
		return giSuggestion{"Dedicated GPU", "high", 120}
	case device == gpu_types.PhysicalDeviceTypeIntegratedGpu:
		return giSuggestion{"Integrated GPU", "medium", 60}
	default:
		return giSuggestion{"Desktop starting point", "medium", 60}
	}
}

func (w *Workspace) suggestion() giSuggestion {
	d := w.Host.Window.GpuInstance.PrimaryDevice()
	_, platform := w.scope()
	return suggestGI(platform, d.PhysicalDevice.Properties.DeviceType, d.RayTracingCapabilities())
}

func giDescription(m *localization.Messages, quality string) string {
	switch quality {
	case "low":
		return m.Label("editor.lightDetail.low", "One bounce for mobile and software tracing. Fine details may be lost.")
	case "medium":
		return m.Label("editor.lightDetail.medium", "Two bounces with spatial filtering. A starting point for integrated GPUs.")
	case "high":
		return m.Label("editor.lightDetail.high", "Two bounces with finer surface detail and extra samples for dedicated GPUs.")
	case "ultra":
		return m.Label("editor.lightDetail.ultra", "Four paths per pixel for reference images. Expect a high GPU cost.")
	default:
		return m.Label("editor.lightDetail.custom", "Two bounces. Tune the sample count to balance noise and GPU time.")
	}
}

// A new GI-only profile should not silently replace raster shadows, AO
// and reflections. Existing profiles keep their explicitly chosen effects.
func giSettings(r lighting.RayTracing) lighting.RayTracing {
	if r != (lighting.RayTracing{}) {
		return editableRays(r)
	}
	r = editableRays(r)
	r.DirectionalShadows, r.LocalShadows, r.ContactShadows, r.AmbientOcclusion = false, false, false, false
	return r
}

func setGIEnabled(r lighting.RayTracing, on bool) lighting.RayTracing {
	r = giSettings(r)
	r.GlobalIllumination = on
	if on {
		r.Enabled = true
	} else if r.Debug == lighting.RayDebugGI || r.Debug == lighting.RayDebugCoverage {
		r.Debug = lighting.RayDebugOff
	}
	return r
}

func (w *Workspace) applyGIRecommendation() {
	if w.invalid {
		w.status(w.Host.Messages.Label("editor.lightstatus.correctTheInvalidValueFirst", "Correct the invalid value first."))
		return
	}
	p := w.config.Resolve(w.scope())
	p.RayTracing = giSettings(p.RayTracing)
	p.RayTracing.GIQuality = w.suggestion().quality
	w.change(p, false)
}

func (w *Workspace) editGI(id string) {
	w.invalid = true
	p := w.config.Resolve(w.scope())
	// Filtering and the budget can be edited without opting into ray
	// settings or overriding a game's startup defaults.
	if id != "giFiltering" && id != "giTargetFPS" {
		p.RayTracing = giSettings(p.RayTracing)
	}
	for _, f := range giForm(&p).Fields {
		if f.ID != id {
			continue
		}
		switch f.Kind {
		case "limit":
			p.MaxAnisotropy, _ = strconv.Atoi(w.el(id).UI.ToSelect().Value())
		case "backend":
			if err := p.RayTracing.Backend.UnmarshalText([]byte(w.el(id).UI.ToSelect().Value())); err != nil {
				w.status(profileDiagnostic(w.Host.Messages, err.Error()))
				return
			}
		default:
			if err := w.readField(f); err != nil {
				w.status(profileDiagnostic(w.Host.Messages, err.Error()))
				return
			}
		}
		if id == "rayGI" {
			p.RayTracing = setGIEnabled(p.RayTracing, p.RayTracing.GlobalIllumination)
			w.resetGIView()
		}
		if id == "giReflections" && !p.RayTracing.Reflections && p.RayTracing.Debug == lighting.RayDebugReflections {
			p.RayTracing.Debug = lighting.RayDebugOff
		}
		if err := p.Validate(); err != nil {
			w.status(profileDiagnostic(w.Host.Messages, err.Error()))
			return
		}
		w.change(p, false)
		return
	}
}

func (w *Workspace) showGIRow(id, class string, show bool) {
	e := w.el(id)
	if e.HasClass("hidden") != show {
		return
	}
	if show {
		w.Doc.SetElementClasses(e, class)
	} else {
		w.Doc.SetElementClasses(e, class, "hidden")
	}
}

func (w *Workspace) showGIOptions() {
	for _, id := range []string{"giBackend", "giRange", "giDenoise", "giHistory", "giReflections"} {
		w.showGIRow(id+"Row", "propertyRow", w.giExpanded && (id != "giHistory" || w.el("giDenoise").UI.ToCheckbox().IsChecked()))
	}
	label := w.Host.Messages.Label("editor.lighting.advanced", "Show advanced settings")
	if w.giExpanded {
		label = w.Host.Messages.Label("editor.lightDetail.hideAdvanced", "Hide advanced settings")
	}
	w.el("giAdvanced").InnerLabel().SetText(label)
}

func (w *Workspace) refreshGI(p lighting.Profile) {
	stage, platform := w.scope()
	scope := w.Host.Messages.Label("editor.lightDetail.shared", "Shared profile")
	if stage != "" || platform != "" {
		scope = w.Host.Messages.Label("editor.lightDetail.inherited", "Inherited · edit to override")
		if _, own := w.config.Overrides[stage+"@"+platform]; own {
			scope = w.Host.Messages.Label("editor.lightDetail.platform", "Platform override")
			if stage != "" {
				scope = w.Host.Messages.Label("editor.lightDetail.stage", "Stage override")
				if platform != "" {
					scope = w.Host.Messages.Label("editor.lightDetail.stagePlatform", "Stage and platform override")
				}
			}
		}
	}
	w.el("giScope").InnerLabel().SetText(" · " + scope)
	s := w.suggestion()
	w.el("giSuggestLabel").InnerLabel().SetText(lightingLabel(w.Host.Messages, s.label))
	w.el("giSuggest").InnerLabel().SetText(w.Host.Messages.FormatLabel("editor.lightDetail.use", "Use {quality}", localization.Args{"quality": giQualityLabel(w.Host.Messages, s.quality)}))
	p.RayTracing = giSettings(p.RayTracing)
	r := p.RayTracing
	for _, f := range giForm(&p).Fields {
		if f.ID == "" {
			continue
		}
		u := w.el(f.ID).UI
		switch v := f.value.(type) {
		case *bool:
			on := *v
			if f.ID == "rayGI" {
				on = on && r.Enabled
			}
			u.ToCheckbox().SetCheckedWithoutEvent(on)
		case *string:
			u.ToSelect().PickOptionWithoutEvent(slices.Index(giQualities, *v))
		case *lighting.RayBackend:
			u.ToSelect().PickOptionWithoutEvent(int(*v))
		case *int:
			if f.Kind == "limit" {
				u.ToSelect().PickOptionWithoutEvent(slices.Index(giLimits, strconv.Itoa(*v)))
			} else {
				u.ToInput().SetTextWithoutEvent(strconv.Itoa(*v))
			}
		case *matrix.Float:
			u.ToInput().SetTextWithoutEvent(strconv.FormatFloat(float64(*v), 'f', -1, 32))
		}
	}
	w.showGIRow("rayIndirectSamplesRow", "propertyRow", r.GIQuality == "custom")
	w.showGIOptions()
	w.el("giDescription").InnerLabel().SetText(giDescription(w.Host.Messages, r.GIQuality))
	fps := p.GITargetFPS
	if fps == 0 {
		fps = s.fps
	}
	w.el("giBudget").InnerLabel().SetText(w.Host.Messages.FormatLabel("editor.lightDetail.frameBudget", "{ms} ms per frame at {fps} FPS", localization.Args{"ms": fmt.Sprintf("%.2f", 1000/float64(fps)), "fps": fps}))
}

func (w *Workspace) resetGIView() {
	w.el("giView").UI.ToSelect().PickOptionWithoutEvent(0)
}

// Comparison modes are local render snapshots. In particular, saving while
// looking at GI off or Coverage must never save a different game profile.
func giPreview(p lighting.Profile, mode string) lighting.Profile {
	if mode == "" {
		return p
	}
	if mode == "shaded" {
		p.RayTracing.Debug = lighting.RayDebugOff
		return p
	}
	p.Debug = "off"
	if p.Skylight.Active() {
		p.Skylight.Debug = "off"
	}
	p.RayTracing = setGIEnabled(p.RayTracing, mode != "off")
	p.RayTracing.Debug = lighting.RayDebugOff
	switch mode {
	case "gi":
		p.RayTracing.Debug = lighting.RayDebugGI
	case "coverage":
		p.RayTracing.Debug = lighting.RayDebugCoverage
	}
	return p
}

func (w *Workspace) previewGI() {
	stage, platform := w.scope()
	p := w.config.Resolve(stage, platform)
	if w.el("giTab").HasClass("active") {
		mode := w.el("giView").UI.ToSelect().Value()
		p = giPreview(p, mode)
		r := p.RayTracing
		help := w.Host.Messages.Label("editor.lightDetail.live", "Live on the editor GPU. Save to apply to the game.")
		switch mode {
		case "gi":
			help = w.Host.Messages.Label("editor.lightDetail.tracedHidden", "Preview only. Traced reflections are hidden.")
		case "coverage":
			help = w.Host.Messages.Label("editor.lightDetail.coverage", "Cyan samples · Blue reconstruction · Orange gaps")
		case "off":
			help = w.Host.Messages.Label("editor.lightDetail.hidden", "Preview only. GI is hidden until you switch views.")
		}
		note := ""
		switch {
		case r.Enabled && r.GlobalIllumination && !r.Denoise && r.Reflections:
			note = w.Host.Messages.Label("editor.lightDetail.fullRes", "Reflections and disabled denoising both force full-resolution tracing.")
		case r.Enabled && r.GlobalIllumination && !r.Denoise:
			note = w.Host.Messages.Label("editor.lightDetail.slow", "Denoising is off. GI traces every pixel, which can be much slower.")
		case r.Enabled && r.GlobalIllumination && r.Reflections && mode != "gi":
			note = w.Host.Messages.Label("editor.lightDetail.fullReflections", "Traced reflections force full-resolution GI on hardware. See advanced settings.")
		case !r.Enabled && p.RayTracing != (lighting.RayTracing{}) && (r.Reflections || r.AmbientOcclusion || r.DirectionalShadows || r.LocalShadows || r.ContactShadows):
			note = w.Host.Messages.Label("editor.lightDetail.resume", "Enabling GI also resumes effects selected in Rays.")
		}
		w.showGIRow("giNotice", "giInfo", note != "")
		if note != "" {
			w.el("giNotice").InnerLabel().SetText(note)
		}
		w.el("giViewHelp").InnerLabel().SetText(help)
	}
	current := w.ed.StageView().Manager().StageId()
	probes := w.config.GIFor(current, platform)
	if w.probes.preview != nil && w.probes.stage == current && w.probes.platform == platform {
		probes = w.probes.preview
		p.BakedGI.Enabled = true
	}
	w.ed.StageView().PreviewLightingGI(p, w.config.BakeFor(stage, platform), probes, platform)
	w.delay = 0
}

type giReadout struct {
	grid, cost, frame, memory string
	fraction                  float64
}

func giTiming(m *localization.Messages, caps rendering.RayTracingCapabilities, stats rendering.RayTracingStats, t rendering.GPUFrameTiming, fps int) giReadout {
	budget := 1000 / float64(max(1, fps))
	report := giReadout{grid: m.Label("editor.lightDetail.idle", "GI idle · check visible surfaces"), cost: m.Label("editor.lightDetail.noIndirect", "No active indirect pass"), frame: m.Label("editor.lightstatus.waitingForGpuTimestamps", "Waiting for GPU timestamps")}
	if !caps.DeviceEnabled && !caps.SoftwareGI {
		report.grid = m.Label("editor.lightDetail.unsupported", "GI unavailable on this device")
	}
	if stats.Dispatched && stats.GlobalIllumination {
		path := lightingLabel(m, "Ray queries")
		if stats.DedicatedPipeline {
			path = lightingLabel(m, "Ray pipeline")
		} else if stats.SoftwareGI {
			path = m.Label("editor.lightDetail.softwareGI", "Software GI")
		}
		report.grid = fmt.Sprintf("%s · %s · %d×%d", path, giQualityLabel(m, stats.GIQuality), stats.SurfaceWidth, stats.SurfaceHeight)
		var cost time.Duration
		for _, pass := range t.Passes[:t.Count] {
			if pass.Name == "ray_indirect" {
				cost += pass.Duration
			}
		}
		report.cost = m.Label("editor.lightDetail.unavailable", "Indirect timing unavailable")
		if t.Supported && t.Sequence != 0 && cost > 0 {
			name := "GI"
			if stats.Reflections {
				name = m.Label("editor.lightDetail.giReflections", "GI + reflections")
			}
			ms := float64(cost) / 1e6
			report.cost = m.FormatLabel("editor.lightDetail.cost", "{pass} {ms} ms · {percent}% of budget", localization.Args{"pass": name, "ms": fmt.Sprintf("%.2f", ms), "percent": fmt.Sprintf("%.0f", 100*ms/budget)})
		}
	}
	if t.Supported && t.Sequence != 0 && t.Duration > 0 {
		ms := float64(t.Duration) / 1e6
		report.fraction = ms / budget
		report.frame = fmt.Sprintf("GPU %.2f / %.2f ms · %.0f%%", ms, budget, 100*report.fraction)
	}
	indirect := stats.IndirectHistoryBytes + stats.IndirectOutputBytes
	scene := stats.MaterialBytes + stats.AccelerationBytes + stats.MaskBytes
	report.memory = m.FormatLabel("editor.lightDetail.memory", "Indirect {indirect} MiB · scene {scene} MiB", localization.Args{"indirect": fmt.Sprintf("%.1f", float64(indirect)/(1<<20)), "scene": fmt.Sprintf("%.1f", float64(scene)/(1<<20))})
	return report
}

func (w *Workspace) updateGITiming(d *rendering.GPUDevice, t rendering.GPUFrameTiming) {
	p := w.config.Resolve(w.scope())
	fps := p.GITargetFPS
	if fps == 0 {
		fps = w.suggestion().fps
	}
	caps, stats := d.RayTracingCapabilities(), d.RayTracingStats()
	r := giTiming(w.Host.Messages, caps, stats, t, fps)
	if !stats.GlobalIllumination {
		if w.el("giView").UI.ToSelect().Value() == "off" {
			r.grid = w.Host.Messages.Label("editor.lightDetail.compare", "GI hidden for comparison")
		} else if !p.RayTracing.Enabled || !p.RayTracing.GlobalIllumination {
			r.grid = w.Host.Messages.Label("editor.lightDetail.disabled", "GI disabled in this profile")
		}
	}
	w.el("giGrid").InnerLabel().SetText(r.grid)
	w.el("giCost").InnerLabel().SetText(r.cost)
	w.el("giFrame").InnerLabel().SetText(r.frame)
	w.el("giMemory").InnerLabel().SetText(r.memory)
	w.el("giMeter").UI.ToProgressBar().SetValue(float32(r.fraction))
	msg := caps.DeviceName + "   /   " + w.Host.Messages.FormatLabel("editor.lightDetail.fps", "Editor GPU · {fps} FPS budget", localization.Args{"fps": fps})
	if !stats.GlobalIllumination && caps.FallbackReason != "" {
		msg += "   /   " + probeLabel(w.Host.Messages, caps.FallbackReason)
	} else if stats.Dispatched && stats.GlobalIllumination {
		msg += "   /   " + w.Host.Messages.FormatLabel("editor.lightDetail.raster", "{w}×{h} raster   /   {count} instances", localization.Args{"w": stats.TraceWidth, "h": stats.TraceHeight, "count": stats.Instances})
	}
	w.el("timing").InnerLabel().SetText(msg)
}
