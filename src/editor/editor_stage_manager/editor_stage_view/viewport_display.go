package editor_stage_view

import (
	"kaijuengine.com/editor/editor_controls"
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
	display rendering.ViewportDisplay
	plane   rendering.GridPlane
	snap    float32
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
	next := paneDisplay{d, cameraGridPlane(p.camera.Mode()), v.ViewportSnap()}
	if next != p.applied {
		if err := p.renderView.SetViewportDisplay(d, next.plane, next.snap); err == nil {
			p.applied = next
		}
	}
}
