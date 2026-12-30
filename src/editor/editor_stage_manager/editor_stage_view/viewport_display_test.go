package editor_stage_view

import (
	"testing"
	"time"

	"kaijuengine.com/editor/editor_controls"
	"kaijuengine.com/editor/editor_settings"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

func TestPreviewSpeedRequiresSustainedGPUCost(t *testing.T) {
	v := StageView{displayContext: stageDisplay, display: rendering.DefaultViewportDisplay(), settings: &editor_settings.Settings{}}
	p := &v.previewSpeed
	p.device = new(rendering.GPUDevice)
	released := 0
	p.release = func() { released++ }
	for i := range 24 {
		n := uint64(i + 1)
		d := 50 * time.Millisecond
		if n == 12 {
			d = 10 * time.Millisecond
		}
		for range 2 {
			p.sample(rendering.GPUFrameTiming{Sequence: n, Duration: d})
		}
		if v.SlowPreviewPending() != (n == 24) || v.ReducedPreview() {
			t.Fatalf("sample %d: pending=%t reduced=%t", n, v.SlowPreviewPending(), v.ReducedPreview())
		}
	}
	if released != 1 {
		t.Fatal("GPU timing subscription was not released exactly once")
	}
	v.SetPreviewPromptShown(true)
	p.stop() // Leaving Stage must preserve "Not now".
	for i := range 24 {
		p.sample(rendering.GPUFrameTiming{Sequence: uint64(25 + i), Duration: 50 * time.Millisecond})
	}
	if v.SlowPreviewPending() || v.ReducedPreview() {
		t.Fatal("dismissal should keep standard detail without another prompt")
	}
	v.SetPreviewPromptShown(false)
	for i := range 12 {
		p.sample(rendering.GPUFrameTiming{Sequence: uint64(49 + i), Duration: 50 * time.Millisecond})
	}
	if !v.SlowPreviewPending() || v.ReducedPreview() {
		t.Fatal("selecting Ask when slow should re-enable the suggestion only")
	}
	v.display.Environment.FullQuality = true
	v.updatePreviewSpeed()
	if v.SlowPreviewPending() {
		t.Fatal("a queued suggestion survived a switch to full quality")
	}
}

func TestStagePreviewNeedsConsent(t *testing.T) {
	v := StageView{displayContext: stageDisplay, display: rendering.DefaultViewportDisplay(), settings: &editor_settings.Settings{}}
	v.settings.StagePreview = editor_settings.StagePreviewFaster
	if v.ReducedPreview() {
		t.Fatal("a saved preference should not reduce quality on an unsupported device")
	}
	v.previewSpeed.device = new(rendering.GPUDevice)
	for _, mode := range []string{editor_settings.StagePreviewAsk, editor_settings.StagePreviewStandard, editor_settings.StagePreviewFaster} {
		v.settings.StagePreview = mode
		if v.ReducedPreview() != (mode == editor_settings.StagePreviewFaster) {
			t.Fatalf("unexpected preview for %q", mode)
		}
	}
	v.display.Environment.FullQuality = true
	if v.ReducedPreview() {
		t.Fatal("full quality did not override the faster preview")
	}
	v.display.Environment.FullQuality = false
	v.display.Environment.CameraPasses = true
	if v.ReducedPreview() {
		t.Fatal("camera passes did not override the faster preview")
	}
	v.display.Environment.CameraPasses = false
	v.displayContext = lightingDisplay
	if v.ReducedPreview() {
		t.Fatal("preview quality leaked into Lighting")
	}
}

func TestGridPlaneByCamera(t *testing.T) {
	for mode, want := range map[editor_controls.EditorCameraMode]rendering.GridPlane{
		editor_controls.EditorCameraMode3d:    rendering.GridXZ,
		editor_controls.EditorCameraModeTop:   rendering.GridXZ,
		editor_controls.EditorCameraModeFront: rendering.GridXY,
		editor_controls.EditorCameraMode2d:    rendering.GridXY,
		editor_controls.EditorCameraModeSide:  rendering.GridYZ,
		editor_controls.EditorCameraModeLeft:  rendering.GridYZ,
		editor_controls.EditorCameraModeRight: rendering.GridYZ,
	} {
		if got := cameraGridPlane(mode); got != want {
			t.Errorf("camera mode %v uses plane %v, want %v", mode, got, want)
		}
	}
}

func TestViewportViewDistance(t *testing.T) {
	v := StageView{display: rendering.DefaultViewportDisplay()}
	for _, kind := range StageViewportKinds() {
		c := &editor_controls.EditorCamera{}
		c.SetViewportBounds(0, 0, 800, 600)
		c.SetModeForRenderView(kind.cameraMode(), nil)
		v.stageViewports = append(v.stageViewports, stageRenderViewport{Kind: kind, camera: c})
	}
	for i, distance := range []float32{10000, 250, 1500} {
		if i != 0 {
			d := v.ViewportDisplay()
			d.ViewDistance = distance
			if err := v.SetViewportDisplay(d); err != nil {
				t.Fatal(err)
			}
		}
		for _, pane := range v.stageViewports {
			cam := pane.camera.Camera()
			if cam.FarPlane() != distance {
				t.Fatalf("%s: far plane %v, want %v", pane.Kind.Label(), cam.FarPlane(), distance)
			}
			box := geometry.AABB{Center: cam.Position().Add(cam.Forward().Scale(550)), Extent: matrix.Vec3One()}
			if box.IntersectsFrustum(cam.Frustum()) != (distance > 550) {
				t.Fatalf("%s: incorrect culling at distance %v", pane.Kind.Label(), distance)
			}
		}
	}
}

func TestViewportDisplaySession(t *testing.T) {
	saved := rendering.DefaultViewportDisplay()
	v := StageView{settings: &editor_settings.Settings{ShowGrid: true, ViewportGrid: saved.Grid}, displayContext: stageDisplay}
	d, err := rendering.ViewportPreset("modeling")
	if err != nil {
		t.Fatal(err)
	}
	d.Grid.Spacing = 2
	if err := v.SetViewportDisplay(d); err != nil {
		t.Fatal(err)
	}
	bad := d
	bad.Grid.Spacing = 0
	if err := v.SetViewportDisplay(bad); err == nil || v.ViewportDisplay() != d {
		t.Fatal("invalid edit must be atomic")
	}
	v.displayContext = lightingDisplay
	if v.ViewportDisplay() != d || v.EffectiveViewportDisplay().Environment != rendering.AuthoredViewportDisplay().Environment || v.EffectiveViewportDisplay().Grid != d.Grid {
		t.Fatal("Lighting should suspend only Stage environment overrides")
	}
	v.displayContext = stageDisplay
	if v.EffectiveViewportDisplay() != d || v.SavedViewportDisplay() != saved {
		t.Fatal("session edits should survive workspace changes without touching settings")
	}
}
