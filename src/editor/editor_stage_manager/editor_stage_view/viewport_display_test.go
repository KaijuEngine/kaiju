package editor_stage_view

import (
	"testing"

	"kaijuengine.com/editor/editor_controls"
	"kaijuengine.com/editor/editor_settings"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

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
