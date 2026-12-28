/******************************************************************************/
/* editor_camera_test.go                                                       */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package editor_controls

import (
	"testing"

	"kaijuengine.com/editor/editor_settings"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/platform/windowing"
)

func TestEditorCameraDistanceAcrossModes(t *testing.T) {
	e := EditorCamera{Settings: &editor_settings.EditorCameraSettings{ViewDistance: 725}}
	e.SetViewportBounds(0, 0, 800, 600)
	for _, mode := range []EditorCameraMode{EditorCameraMode3d, EditorCameraMode2d, EditorCameraModeTop, EditorCameraMode3d} {
		e.SetModeForRenderView(mode, nil)
		if got := e.Camera().FarPlane(); got != 725 {
			t.Fatalf("%s view distance = %v, want 725", e.ModeString(), got)
		}
	}
}

func TestEditorCameraOrthographicViewportResize(t *testing.T) {
	for _, mode := range []EditorCameraMode{EditorCameraMode2d, EditorCameraModeTop, EditorCameraModeFront, EditorCameraModeSide} {
		t.Run(cameraModeStrings[mode], func(t *testing.T) {
			var e EditorCamera
			e.SetViewportBounds(0, 0, 1200, 600)
			e.SetModeForRenderView(mode, nil)
			c := e.Camera()
			e.Focus(geometry.NewAABB(matrix.Vec3{3, 4, 5}, matrix.Vec3One()))
			pos, center, height := c.Position(), c.LookAt(), c.Height()
			for _, size := range []matrix.Vec2{{400, 600}, {900, 300}, {1200, 600}} {
				w, h := size.X(), size.Y()
				e.SetViewportBounds(100, 50, float32(w), float32(h))
				if c.Height() != height || c.Position() != pos || c.LookAt() != center {
					t.Fatalf("resizing to %v changed the camera pose or zoom", size)
				}
				if v := c.Viewport(); v.Width() != w || v.Height() != h {
					t.Errorf("camera viewport = %v, want size %v", v, size)
				}
				p := c.Projection()
				if matrix.Abs(matrix.Abs(p[0])*w-matrix.Abs(p[5])*h) > 0.001 {
					t.Errorf("unequal pixel scale at %v with world size %v x %v", size, c.Width(), c.Height())
				}
			}
		})
	}
}

func TestEditorCamera2DFocusInPortraitViewport(t *testing.T) {
	var e EditorCamera
	e.SetViewportBounds(0, 0, 400, 800)
	e.SetModeForRenderView(EditorCameraMode3d, nil)
	// The host may have already applied the window size to the primary camera.
	e.Camera().ViewportChanged(1200, 800)
	e.SetModeForRenderView(EditorCameraMode2d, nil)
	if c := e.Camera(); c.Width() != 5 || c.Height() != 10 {
		t.Fatalf("2D mode used the window aspect instead of the pane: %v x %v", c.Width(), c.Height())
	}
	e.Focus(geometry.NewAABB(matrix.Vec3Zero(), matrix.Vec3One()))
	if c := e.Camera(); c.Width()*2 != c.Height() {
		t.Fatalf("portrait focus produced world size %v x %v", c.Width(), c.Height())
	}
}

func TestEditorCameraFlyUsesFrameDelta(t *testing.T) {
	win := &windowing.Window{Mouse: hid.NewMouse(), Keyboard: hid.NewKeyboard()}
	host := &engine.Host{Window: win}
	e := EditorCamera{Settings: &editor_settings.EditorCameraSettings{FlyXSensitivity: 2, FlyYSensitivity: 3}}
	e.SetViewportBounds(0, 0, 800, 600)
	e.SetModeForRenderView(EditorCameraMode3d, nil)
	camera := e.Camera().(*cameras.TurntableCamera)
	win.Mouse.MoveTo(300, 150, 800, 600)
	win.Mouse.SetDown(hid.MouseButtonRight)
	e.Update(host, 0)
	win.Mouse.EndUpdate()
	for _, locked := range []bool{false, true} {
		yaw, pitch := camera.Yaw(), camera.Pitch()
		if locked {
			win.Mouse.SetMoveDelta(2, 1)
			win.Mouse.SetMoveDelta(2, 1)
		} else {
			win.Mouse.MoveTo(304, 148, 800, 600)
		}
		e.Update(host, 0)
		if matrix.Abs(camera.Yaw()-yaw+matrix.Deg2Rad(8)) > 0.0001 ||
			matrix.Abs(camera.Pitch()-pitch-matrix.Deg2Rad(6)) > 0.0001 {
			t.Fatalf("locked = %v, yaw and pitch changes = %v, %v", locked, camera.Yaw()-yaw, camera.Pitch()-pitch)
		}
		win.Mouse.EndUpdate()
	}
}

func TestFlyCameraCaptureWhileMoving(t *testing.T) {
	win := windowing.NewHeadless(1200, 900)
	host := &engine.Host{Window: win}
	e := EditorCamera{Settings: &editor_settings.EditorCameraSettings{FlyXSensitivity: 2, FlyYSensitivity: 3}}
	e.SetViewportBounds(200, 100, 800, 600)
	e.SetModeForRenderView(EditorCameraMode3d, nil)
	camera := e.Camera().(*cameras.TurntableCamera)
	yaw, pitch := camera.Yaw(), camera.Pitch()
	// Reproduce #790 by moving while pressing far from the viewport center.
	win.Mouse.MoveTo(600, 400, 1200, 900)
	win.Mouse.MoveTo(932, 137, 1200, 900)
	win.Mouse.SetDown(hid.MouseButtonRight)
	e.Update(host, 0)
	if !win.IsCursorLocked() || !e.IsFlyCameraActive() || win.Mouse.Moved() ||
		win.Mouse.ScreenPosition() != matrix.NewVec2(932, 137) {
		t.Fatal("expected a stationary lock at the off-center press")
	}
	win.EndUpdate()
	e.Update(host, 0)
	if camera.Yaw() != yaw || camera.Pitch() != pitch {
		t.Fatal("camera snapped on capture")
	}
	win.EndUpdate()
	win.Mouse.SetMoveDelta(1, -2)
	win.Mouse.SetMoveDelta(3, 4)
	e.Update(host, 0)
	if matrix.Abs(camera.Yaw()-yaw+matrix.Deg2Rad(8)) > 0.0001 ||
		matrix.Abs(camera.Pitch()-pitch-matrix.Deg2Rad(6)) > 0.0001 {
		t.Fatal("fly rotation did not match the first real motion")
	}
	win.EndUpdate()
	win.Keyboard.SetKeyDown(hid.KeyboardKeyLeftAlt)
	win.Mouse.SetUp(hid.MouseButtonRight)
	e.Update(host, 0)
	if win.IsCursorLocked() || e.IsFlyCameraActive() || win.Mouse.ScreenPosition() != matrix.NewVec2(932, 137) {
		t.Fatal("release with Alt held did not restore the pointer")
	}
}

func TestFlyCameraCaptureScope(t *testing.T) {
	win := windowing.NewHeadless(800, 600)
	host := &engine.Host{Window: win}
	e := EditorCamera{}
	e.SetViewportBounds(120, 40, 500, 400)
	e.SetModeForRenderView(EditorCameraMode3d, nil)
	press := func(x float32) {
		win.Mouse.MoveTo(x, 70, 800, 600)
		win.Mouse.SetDown(hid.MouseButtonRight)
		e.Update(host, 0)
		win.EndUpdate()
	}
	release := func() {
		win.Mouse.SetUp(hid.MouseButtonRight)
		win.EndUpdate() // A modal blocked the camera's update.
		if e.IsFlyCameraActive() || win.IsCursorLocked() {
			t.Fatal("skipped release left the pointer captured")
		}
	}
	press(80)
	if win.IsCursorLocked() || e.IsFlyCameraActive() {
		t.Fatal("captured outside the viewport")
	}
	release()
	win.Keyboard.SetKeyDown(hid.KeyboardKeyLeftAlt)
	press(180)
	if win.IsCursorLocked() || e.IsFlyCameraActive() {
		t.Fatal("captured Alt + right drag")
	}
	release()
	win.Keyboard.SetKeyUp(hid.KeyboardKeyLeftAlt)
	win.EndUpdate()
	press(180)
	if !win.IsCursorLocked() {
		t.Fatal("missing capture")
	}
	release()
	press(180)
	e.SetModeForRenderView(EditorCameraModeTop, nil)
	if win.IsCursorLocked() || e.IsFlyCameraActive() {
		t.Fatal("camera mode change left the pointer captured")
	}
	release()
	press(180)
	if win.IsCursorLocked() || e.IsFlyCameraActive() {
		t.Fatal("captured in an orthographic view")
	}
}

func TestEditorCamera3DWheelKeepsCursorAnchor(t *testing.T) {
	win := windowing.NewHeadless(1400, 900)
	host := &engine.Host{Window: win}
	e := EditorCamera{Settings: &editor_settings.EditorCameraSettings{ZoomSpeed: 120}}
	e.SetViewportBounds(210, 96, 800, 600)
	e.SetModeForRenderView(EditorCameraMode3d, nil)
	cam := e.Camera().(*cameras.TurntableCamera)
	cam.SetYawPitchZoom(37, -28, 12)
	cam.SetLookAt(matrix.Vec3{3, 2, -4})
	yaw, pitch := cam.Yaw(), cam.Pitch()
	for _, pixel := range []matrix.Vec2{{682, 105}, {90, 470}, {400, 300}} {
		win.Mouse.MoveTo(210+float32(pixel.X()), 96+float32(pixel.Y()), 1400, 900)
		// Use a point on the cursor ray at a different depth from the orbit pivot.
		anchor := e.RayCast(&win.Mouse).Point(8)
		for _, scroll := range []float32{1, -2, 0.5} {
			before := cam.Zoom()
			win.Mouse.SetScroll(0, scroll)
			if !e.Update(host, 0) || (before-cam.Zoom())*matrix.Float(scroll) <= 0 {
				t.Fatalf("scroll %v: zoom went from %v to %v", scroll, before, cam.Zoom())
			}
			got, ok := matrix.Mat4ToScreenSpace(anchor, cam.View(), cam.Projection(), cam.Viewport())
			if !ok || matrix.Abs(got.X()-pixel.X()) > 0.01 || matrix.Abs(got.Y()-pixel.Y()) > 0.01 {
				t.Fatalf("scroll %v moved anchor from %v to %v", scroll, pixel, got)
			}
			if cam.Yaw() != yaw || cam.Pitch() != pitch {
				t.Fatal("scroll rotated camera")
			}
			win.EndUpdate()
		}
	}
	before := cam.Position()
	win.Mouse.MoveTo(150, 200, 1400, 900)
	win.Mouse.SetScroll(0, 1)
	if e.Update(host, 0) || cam.Position() != before {
		t.Fatal("scroll outside the viewport moved the camera")
	}
}

func TestEditorCamera3DWheelZoomLimits(t *testing.T) {
	win := windowing.NewHeadless(800, 600)
	host := &engine.Host{Window: win}
	e := EditorCamera{}
	e.SetViewportBounds(0, 0, 800, 600)
	e.SetModeForRenderView(EditorCameraMode3d, nil)
	cam := e.Camera().(*cameras.TurntableCamera)
	cam.SetLookAt(matrix.Vec3{0, 0, -10})
	win.Mouse.MoveTo(400, 300, 800, 600)
	for _, tc := range []struct{ zoom, scroll float32 }{{0.1, 0.5}, {5, 24}} {
		cam.SetZoom(matrix.Float(tc.zoom))
		win.Mouse.SetScroll(0, tc.scroll)
		e.Update(host, 0)
		if !(cam.Zoom() > 0 && cam.Zoom() < matrix.Float(tc.zoom)) {
			t.Fatalf("scroll %v at distance %v produced distance %v", tc.scroll, tc.zoom, cam.Zoom())
		}
		win.EndUpdate()
	}
}

func TestEditorCameraOrbitAxes(t *testing.T) {
	win := &windowing.Window{Mouse: hid.NewMouse(), Keyboard: hid.NewKeyboard()}
	host := &engine.Host{Window: win}
	e := EditorCamera{}
	e.SetViewportBounds(0, 0, 800, 600)
	e.SetModeForRenderView(EditorCameraMode3d, nil)
	camera := e.Camera().(*cameras.TurntableCamera)
	win.Keyboard.SetKeyDown(hid.KeyboardKeyLeftAlt)
	win.Mouse.MoveTo(300, 150, 800, 600)
	win.Mouse.SetDown(hid.MouseButtonLeft)
	e.Update(host, 0)
	win.Mouse.EndUpdate()
	win.Keyboard.EndUpdate()
	yaw, pitch := camera.Yaw(), camera.Pitch()
	win.Mouse.MoveTo(310, 146, 800, 600)
	e.Update(host, 0)
	if matrix.Abs(camera.Yaw()-yaw+10*rotScale) > 0.0001 ||
		matrix.Abs(camera.Pitch()-pitch-4*rotScale) > 0.0001 {
		t.Fatalf("orbit yaw and pitch changes = %v, %v", camera.Yaw()-yaw, camera.Pitch()-pitch)
	}
}

func TestEditorCameraFocusPreservesFixedOrthographicView(t *testing.T) {
	t.Parallel()

	for _, mode := range []EditorCameraMode{
		EditorCameraModeTop,
		EditorCameraModeFront,
		EditorCameraModeSide,
	} {
		t.Run(cameraModeStrings[mode], func(t *testing.T) {
			t.Parallel()

			editorCamera := &EditorCamera{}
			editorCamera.SetViewportBounds(0, 0, 800, 600)
			editorCamera.SetModeForRenderView(mode, nil)

			camera := editorCamera.Camera().(*cameras.StandardCamera)
			forward := camera.Forward()
			up := camera.Up()
			offset := camera.Position().Subtract(camera.LookAt())
			bounds := geometry.NewAABB(
				matrix.NewVec3(3, 4, 5),
				matrix.NewVec3(1, 2, 3),
			)

			editorCamera.Focus(bounds)

			if !matrix.Vec3ApproxTo(camera.LookAt(), bounds.Center, 0.0001) {
				t.Fatalf("look at = %v, want %v", camera.LookAt(), bounds.Center)
			}
			if got := camera.Position().Subtract(camera.LookAt()); !matrix.Vec3ApproxTo(got, offset, 0.0001) {
				t.Fatalf("position offset = %v, want %v", got, offset)
			}
			if !matrix.Vec3ApproxTo(camera.Forward(), forward, 0.0001) {
				t.Fatalf("forward = %v, want %v", camera.Forward(), forward)
			}
			if !matrix.Vec3ApproxTo(camera.Up(), up, 0.0001) {
				t.Fatalf("up = %v, want %v", camera.Up(), up)
			}
		})
	}
}

func TestTouchPinchFollowsMidpoint(t *testing.T) {
	for _, mode := range []EditorCameraMode{EditorCameraMode3d, EditorCameraMode2d, EditorCameraModeTop} {
		t.Run(cameraModeStrings[mode], func(t *testing.T) {
			w := windowing.NewHeadless(1200, 800)
			host := &engine.Host{Window: w}
			w.Navigation.Mode = func() windowing.ScrollMode { return windowing.ScrollAutomatic }
			var e EditorCamera
			e.SetViewportBounds(100, 50, 800, 600)
			e.SetModeForRenderView(mode, nil)
			c := e.Camera()
			plane := c.LookAt()
			// Match EditorCamera.RayCast's coordinate convention for each projection.
			hit := func(screen matrix.Vec2) (matrix.Vec3, bool) {
				if c.IsOrthographic() {
					return c.ForwardPlaneHit(e.localScreenPosition(screen), plane)
				}
				return c.ForwardPlaneHit(e.localPositionFromScreen(host, screen), plane)
			}
			// The mouse is outside this view. Move both fingers while doubling their span.
			w.Touch.SetDown(1, 350, 250, 800)
			w.Touch.SetDown(2, 450, 250, 800)
			w.Poll()
			w.PrepareNavigation()
			if !e.ApplyNavigation(host) {
				t.Fatal("did not capture contacts")
			}
			before, ok := hit(matrix.Vec2{400, 250})
			if !ok {
				t.Fatal("missing initial anchor")
			}
			w.EndUpdate()
			w.Touch.SetMoved(1, 370, 280, 800)
			w.Touch.SetMoved(2, 570, 280, 800)
			w.Poll()
			w.PrepareNavigation()
			if !e.ApplyNavigation(host) {
				t.Fatal("pinch was not routed")
			}
			after, ok := hit(matrix.Vec2{470, 280})
			if !ok || !matrix.Vec3ApproxTo(before, after, .002) {
				t.Fatalf("pinch moved anchor from %v to %v", before, after)
			}
		})
	}
}

func TestEditorCameraPanMovesFixedOrthographicCamera(t *testing.T) {
	t.Parallel()

	for _, mode := range []EditorCameraMode{
		EditorCameraModeTop,
		EditorCameraModeFront,
		EditorCameraModeSide,
	} {
		t.Run(cameraModeStrings[mode], func(t *testing.T) {
			t.Parallel()

			editorCamera := &EditorCamera{}
			editorCamera.SetViewportBounds(0, 0, 800, 600)
			editorCamera.SetModeForRenderView(mode, nil)

			camera := editorCamera.Camera().(*cameras.StandardCamera)
			from := matrix.NewVec2(400, 300)
			to := matrix.NewVec2(450, 330)
			beforePosition := camera.Position()
			beforeLookAt := camera.LookAt()
			beforeForward := camera.Forward()
			beforeUp := camera.Up()
			dx := (from.X() - to.X()) * matrix.Float(camera.Width()) / 800
			dy := (from.Y() - to.Y()) * matrix.Float(camera.Height()) / 600
			wantDelta := camera.Right().Scale(dx).Add(camera.Up().Scale(dy))

			mouse := hid.NewMouse()
			mouse.TeleportTo(float32(from.X()), float32(600-from.Y()), 800, 600)
			mouse.MoveTo(float32(to.X()), float32(600-to.Y()), 800, 600)
			editorCamera.panFixedOrthographic(camera, &mouse, nil)

			if !matrix.Vec3ApproxTo(camera.LookAt(), beforeLookAt.Add(wantDelta), 0.0001) {
				t.Fatalf("look at = %v, want %v", camera.LookAt(), beforeLookAt.Add(wantDelta))
			}
			if !matrix.Vec3ApproxTo(camera.Position(), beforePosition.Add(wantDelta), 0.0001) {
				t.Fatalf("position = %v, want %v", camera.Position(), beforePosition.Add(wantDelta))
			}
			if !matrix.Vec3ApproxTo(camera.Forward(), beforeForward, 0.0001) {
				t.Fatalf("forward = %v, want %v", camera.Forward(), beforeForward)
			}
			if !matrix.Vec3ApproxTo(camera.Up(), beforeUp, 0.0001) {
				t.Fatalf("up = %v, want %v", camera.Up(), beforeUp)
			}
		})
	}
}

func TestEditorCameraFlyBoostMultiplierUsesSettingsAndFallback(t *testing.T) {
	t.Parallel()

	editorCamera := &EditorCamera{
		Settings: &editor_settings.EditorCameraSettings{
			FlySpeed:           12,
			FlyBoostMultiplier: 3,
		},
	}
	if got := editorCamera.flySpeed(); got != 12 {
		t.Fatalf("fly speed = %v, want 12", got)
	}
	if got := editorCamera.flyBoostMultiplier(); got != 3 {
		t.Fatalf("fly boost multiplier = %v, want 3", got)
	}

	editorCamera.Settings.FlySpeed = 0
	editorCamera.Settings.FlyBoostMultiplier = 0
	if got := editorCamera.flySpeed(); got != defaultFlySpeed {
		t.Fatalf("default fly speed = %v, want %v", got, defaultFlySpeed)
	}
	if got := editorCamera.flyBoostMultiplier(); got != defaultFlyBoost {
		t.Fatalf("default fly boost multiplier = %v, want %v", got, defaultFlyBoost)
	}
}

func TestEditorCameraReportsActiveFlyCamera(t *testing.T) {
	t.Parallel()

	editorCamera := &EditorCamera{}
	if editorCamera.IsFlyCameraActive() {
		t.Fatalf("fly camera should start inactive")
	}

	editorCamera.isMovingCamera = true
	if !editorCamera.IsFlyCameraActive() {
		t.Fatalf("fly camera should report active after it starts")
	}
}

func TestCameraTapDoesNotStartDrag(t *testing.T) {
	host := &engine.Host{Window: windowing.NewHeadless(800, 600)}
	m := &host.Window.Mouse
	m.MoveTo(400, 300, 800, 600)
	for _, mode := range []EditorCameraMode{EditorCameraMode3d, EditorCameraMode2d, EditorCameraModeTop} {
		for _, button := range []int{hid.MouseButtonLeft, hid.MouseButtonMiddle, hid.MouseButtonRight} {
			e := EditorCamera{Settings: &editor_settings.EditorCameraSettings{}}
			e.SetViewportBounds(0, 0, 800, 600)
			e.SetModeForRenderView(mode, host)
			m.SetDown(button)
			m.SetUp(button)
			e.Update(host, 0)
			if e.dragging || e.IsFlyCameraActive() || host.Window.IsCursorLocked() {
				t.Errorf("mode %v button %d started a camera drag on tap", mode, button)
			}
			m.EndUpdate()
		}
	}
}
