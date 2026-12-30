package editor_stage_view

import (
	"time"

	"kaijuengine.com/editor/editor_controls"
	"kaijuengine.com/editor/editor_settings"
	"kaijuengine.com/rendering"
)

type displayContext uint8

const (
	otherDisplay displayContext = iota
	stageDisplay
	lightingDisplay
)

// Only Stage owns environment overrides. Other tools share the camera and
// grid without inheriting a muted sky or disabled post-processing.
func (v *StageView) OpenStage() {
	v.displayContext = stageDisplay
	v.previewSpeed.device = v.previewDevice()
	v.Open()
}

func (v *StageView) OpenLighting() {
	v.displayContext = lightingDisplay
	v.Open()
}

func (v *StageView) IsLighting() bool { return v.displayContext == lightingDisplay }

func (v *StageView) SavedViewportDisplay() rendering.ViewportDisplay {
	if v.settings == nil {
		return rendering.DefaultViewportDisplay()
	}
	return v.settings.SavedViewportDisplay()
}

func (v *StageView) ViewportDisplay() rendering.ViewportDisplay { return v.display }
func (v *StageView) EffectiveViewportDisplay() rendering.ViewportDisplay {
	return v.display.Effective(v.IsLighting())
}

// SetViewportDisplay is a session edit. Only explicit user preference actions
// write settings, and no viewport changes enter a stage or lighting profile.
func (v *StageView) SetViewportDisplay(d rendering.ViewportDisplay) error {
	if err := d.Validate(); err != nil {
		return err
	}
	v.display = d
	v.refreshViewportDisplay()
	return nil
}

func (v *StageView) IsGridVisible() bool { return v.display.Grid.Visible }
func (v *StageView) SetGridVisible(visible bool) {
	v.display.Grid.Visible = visible
	v.refreshViewportDisplay()
}

func (v *StageView) ViewportGridPlane() rendering.GridPlane {
	return cameraGridPlane(v.activeCamera().Mode())
}

func cameraGridPlane(mode editor_controls.EditorCameraMode) rendering.GridPlane {
	switch mode {
	case editor_controls.EditorCameraMode2d, editor_controls.EditorCameraModeFront:
		return rendering.GridXY
	case editor_controls.EditorCameraModeSide, editor_controls.EditorCameraModeLeft, editor_controls.EditorCameraModeRight:
		return rendering.GridYZ
	default:
		return rendering.GridXZ
	}
}

func (v *StageView) ViewportSnap() float32 {
	if v.settings == nil {
		return 0
	}
	return v.settings.Snapping.TranslateIncrement
}

func (v *StageView) refreshViewportDisplay() {
	v.manager.SetMarkerDisplay(v.paneDisplaySettings())
	for i := range v.stageViewports {
		p := &v.stageViewports[i]
		if p.camera == nil {
			continue
		}
		// Hidden panes keep their cameras even when their render views close.
		if cam := p.camera.Camera(); cam != nil && cam.FarPlane() != v.display.ViewDistance {
			cam.SetFarPlane(v.display.ViewDistance)
			if p.renderView != nil {
				p.renderView.ResetTemporalHistory()
			}
		}
		v.applyViewportDisplay(p)
	}
}

type paneDisplay struct {
	display        rendering.ViewportDisplay
	plane          rendering.GridPlane
	snap           float32
	stage, reduced bool
}

func (v *StageView) paneDisplaySettings() rendering.ViewportDisplay {
	d := v.EffectiveViewportDisplay()
	if v.displayContext == otherDisplay {
		d = rendering.AuthoredViewportDisplay()
		d.Grid = v.display.Grid
	}
	return d
}

func (v *StageView) applyViewportDisplay(p *stageRenderViewport) {
	if p.renderView == nil || p.camera == nil || !v.open {
		return
	}
	d := v.paneDisplaySettings()
	next := paneDisplay{d, cameraGridPlane(p.camera.Mode()), v.ViewportSnap(), v.displayContext == stageDisplay, v.ReducedPreview()}
	if next != p.applied {
		var err error
		if next.stage {
			err = p.renderView.SetStageViewportDisplay(d, next.plane, next.snap, next.reduced)
		} else {
			err = p.renderView.SetViewportDisplay(d, next.plane, next.snap)
		}
		if err == nil {
			p.applied = next
		}
	}
}

// Loading and building components can stall the CPU even on a fast graphics
// card. Only completed GPU frames can trigger a suggestion. Quality always
// comes from the developer's preference.
type previewSpeed struct {
	device     *rendering.GPUDevice
	stage      string
	release    func()
	sequence   uint64
	slowFrames int
	pending    bool
	offered    bool
}

func (p *previewSpeed) stop() {
	if p.release != nil {
		p.release()
		p.release = nil
	}
	p.slowFrames = 0
	p.pending = false
}

func (p *previewSpeed) sample(t rendering.GPUFrameTiming) {
	if t.Sequence == 0 || t.Sequence == p.sequence || p.pending || p.offered {
		return
	}
	p.sequence = t.Sequence
	if t.Duration <= time.Second/30 {
		p.slowFrames = 0
		return
	}
	p.slowFrames++
	if p.slowFrames >= 12 {
		p.stop()
		p.pending = true
	}
}

// Recheck when entering Stage so a saved choice cannot partially disable
// effects on a device where the reduced raster path is unavailable.
func (v *StageView) previewDevice() *rendering.GPUDevice {
	if v.host == nil || v.host.Window == nil || v.host.Window.GpuInstance == nil || len(v.host.Window.GpuInstance.Devices) == 0 {
		return nil
	}
	g := v.host.Window.GpuInstance.PrimaryDevice()
	caps := g.RayTracingCapabilities()
	if g.Backend() != rendering.BackendVulkan || caps.Forced || caps.DeviceEnabled {
		return nil
	}
	return g
}

func (v *StageView) canReducePreview() bool {
	e := v.display.Environment
	return v.displayContext == stageDisplay && v.previewSpeed.device != nil && !e.FullQuality && !e.CameraPasses
}

func (v *StageView) ReducedPreview() bool {
	return v.canReducePreview() && v.settings != nil && v.settings.StagePreview == editor_settings.StagePreviewFaster
}

// Switching stages keeps a dismissal. Explicitly changing the preference
// in Settings lets the developer re-enable suggestions for this session.
func (v *StageView) SetPreviewPromptShown(shown bool) {
	v.previewSpeed.stop()
	v.previewSpeed.offered = shown
}

func (v *StageView) SlowPreviewPending() bool {
	return v.previewSpeed.pending && v.canOrient()
}

func (v *StageView) updatePreviewSpeed() {
	p := &v.previewSpeed
	if stage := v.manager.StageId(); stage != p.stage {
		p.stop()
		p.stage = stage
	}
	if p.offered || !v.canReducePreview() || v.settings == nil || v.settings.StagePreview != editor_settings.StagePreviewAsk ||
		v.manager.CheckStageReady() != nil {
		p.stop()
		return
	}
	if p.pending {
		return
	}
	g := p.device
	if p.release == nil {
		p.release = g.ObserveGPUTiming()
		p.sequence = g.GPUTiming().Sequence
		return
	}
	p.sample(g.GPUTiming())
}
