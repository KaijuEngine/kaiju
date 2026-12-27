/******************************************************************************/
/* editor_camera.go                                                           */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package editor_controls

import (
	"fmt"
	"math"

	"kaijuengine.com/build"
	"kaijuengine.com/editor/editor_settings"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/engine/systems/console"
	"kaijuengine.com/engine/systems/events"
	"kaijuengine.com/klib"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/platform/windowing"
)

const (
	rotScale                = 0.005
	zoomScale3DScroll       = float32(0.05)
	zoomScale2DScroll       = float32(1.0)
	zoomScale3D             = zoomScale3DScroll * 0.1
	zoomScale2D             = zoomScale2DScroll * 0.1
	defaultFlySpeed         = float32(10)
	defaultFlyBoost         = float32(4)
	flySpeedScrollIncrement = 0.1
	flySpeedModifierMin     = 0.1
	flySpeedModifierMax     = 10
)

type EditorCameraMode = int

const (
	EditorCameraModeNone = EditorCameraMode(iota)
	EditorCameraMode3d
	EditorCameraMode2d
	EditorCameraModeTop
	EditorCameraModeFront
	EditorCameraModeSide
	EditorCameraModeLeft
	EditorCameraModeRight
)

var cameraModeStrings = []string{"None", "3D", "2D", "Top", "Front", "Side", "Left", "Right"}

type EditorCameraViewport struct {
	Left    float32
	Top     float32
	Width   float32
	Height  float32
	Enabled bool
}

type EditorCamera struct {
	OnModeChange     events.EventWithArg[EditorCameraMode]
	Settings         *editor_settings.EditorCameraSettings
	camera           cameras.Camera
	viewport         EditorCameraViewport
	mouseDown        matrix.Vec2
	focusPoint       matrix.Vec3
	yawScale         matrix.Float
	dragging         bool
	mode             EditorCameraMode
	flySpeedModifier float32
	isMovingCamera   bool
	flyDrag          *windowing.CursorDrag
}

func (e *EditorCamera) Mode() EditorCameraMode { return e.mode }
func (e *EditorCamera) IsFlyCameraActive() bool {
	return e.isMovingCamera && (e.flyDrag == nil || e.flyDrag.Active())
}

// StopFlyCamera releases the pointer when the viewport stops receiving input.
func (e *EditorCamera) StopFlyCamera() {
	e.flyDrag.End()
	e.flyDrag = nil
	e.isMovingCamera = false
}

func (e *EditorCamera) ModeString() string {
	if e.mode < 0 || e.mode >= len(cameraModeStrings) {
		return cameraModeStrings[EditorCameraModeNone]
	}
	return cameraModeStrings[e.mode]
}
func (e *EditorCamera) Camera() cameras.Camera { return e.camera }

func (e *EditorCamera) UseAsPrimary(host *engine.Host) {
	if host != nil && e.camera != nil {
		host.Cameras.Primary.ChangeCamera(e.camera)
		if build.Debug && host.Window != nil {
			console.For(host).AddCommand("camdump",
				"Dumps the primary camera information",
				func(h *engine.Host, s string) string {
					c := host.PrimaryCamera()
					p := c.Position()
					l := c.LookAt()
					return fmt.Sprintf(
						`Position: <%f, %f, %f>
Look at: <%f, %f, %f>
Near: %f
Far: %f
Width: %f
Height: %f`, p.X(), p.Y(), p.Z(), l.X(), l.Y(), l.Z(), c.NearPlane(), c.FarPlane(), c.Width(), c.Height())
				})
		}
	}
}

func (e *EditorCamera) SetViewportBounds(left, top, width, height float32) {
	if width <= 0 || height <= 0 {
		return
	}
	e.viewport = EditorCameraViewport{
		Left:    left,
		Top:     top,
		Width:   width,
		Height:  height,
		Enabled: true,
	}
	c := e.camera
	if c == nil {
		return
	}
	// A workspace can change the pane without resizing the window. The host
	// can also resize the primary camera before the pane layout is updated.
	if v := c.Viewport(); v.Width() != matrix.Float(width) || v.Height() != matrix.Float(height) {
		c.ViewportChanged(width, height)
	}
	if c.IsOrthographic() {
		// Keep the vertical zoom and match the horizontal scale to the pane.
		if w := c.Height() * (width / height); c.Width() != w {
			c.SetWidth(w)
		}
	}
}

func (e *EditorCamera) ClearViewportBounds() {
	e.viewport.Enabled = false
}

func (e *EditorCamera) LookAtPoint() matrix.Vec3 {
	defer tracing.NewRegion("EditorCamera.LookAtPoint").End()
	return e.camera.LookAt()
}

func (e *EditorCamera) viewportSize(host *engine.Host) (float32, float32) {
	if e.viewport.Enabled {
		return e.viewport.Width, e.viewport.Height
	}
	return float32(host.Window.Width()), float32(host.Window.Height())
}

func (e *EditorCamera) screenInViewport(pos matrix.Vec2) bool {
	if !e.viewport.Enabled {
		return true
	}
	return pos.X() >= matrix.Float(e.viewport.Left) &&
		pos.X() <= matrix.Float(e.viewport.Left)+matrix.Float(e.viewport.Width) &&
		pos.Y() >= matrix.Float(e.viewport.Top) &&
		pos.Y() <= matrix.Float(e.viewport.Top)+matrix.Float(e.viewport.Height)
}

func (e *EditorCamera) mouseInViewport(host *engine.Host) bool {
	return e.screenInViewport(host.Window.Mouse.ScreenPosition())
}

func (e *EditorCamera) localScreenPosition(pos matrix.Vec2) matrix.Vec2 {
	if !e.viewport.Enabled {
		return pos
	}
	return matrix.NewVec2(pos.X()-matrix.Float(e.viewport.Left), pos.Y()-matrix.Float(e.viewport.Top))
}

func (e *EditorCamera) localPositionFromScreen(host *engine.Host, pos matrix.Vec2) matrix.Vec2 {
	if !e.viewport.Enabled {
		return matrix.NewVec2(pos.X(), matrix.Float(host.Window.Height())-pos.Y())
	}
	return matrix.NewVec2(pos.X()-matrix.Float(e.viewport.Left), matrix.Float(e.viewport.Height)-(pos.Y()-matrix.Float(e.viewport.Top)))
}

func (e *EditorCamera) mousePosition(host *engine.Host) matrix.Vec2 {
	if !e.viewport.Enabled {
		return host.Window.Mouse.Position()
	}
	return e.localPositionFromScreen(host, host.Window.Mouse.ScreenPosition())
}

func (e *EditorCamera) mouseScreenPosition(host *engine.Host) matrix.Vec2 {
	return e.localScreenPosition(host.Window.Mouse.ScreenPosition())
}

func (e *EditorCamera) mousePositionForRay(mouse *hid.Mouse) matrix.Vec2 {
	if !e.viewport.Enabled {
		return mouse.Position()
	}
	return matrix.NewVec2(mouse.ScreenPosition().X()-matrix.Float(e.viewport.Left),
		matrix.Float(e.viewport.Height)-(mouse.ScreenPosition().Y()-matrix.Float(e.viewport.Top)))
}

func (e *EditorCamera) mouseScreenPositionForRay(mouse *hid.Mouse) matrix.Vec2 {
	return e.localScreenPosition(mouse.ScreenPosition())
}

func (e *EditorCamera) SetMode(mode EditorCameraMode, host *engine.Host) {
	e.setMode(mode, host, true)
}

func (e *EditorCamera) SetModeForRenderView(mode EditorCameraMode, host *engine.Host) {
	e.setMode(mode, host, false)
}

func (e *EditorCamera) setMode(mode EditorCameraMode, host *engine.Host, bindPrimary bool) {
	defer tracing.NewRegion("EditorCamera.SetMode").End()
	if e.mode == mode && e.camera != nil {
		if bindPrimary {
			e.UseAsPrimary(host)
		}
		return
	}
	e.StopFlyCamera()
	e.flySpeedModifier = 1
	e.mode = mode
	switch e.mode {
	case EditorCameraMode3d:
		w, h := e.viewportSize(host)
		cam := cameras.NewStandardCamera(w, h, w, h, matrix.Vec3Backward())
		tc := cameras.ToTurntable(cam)
		tc.SetYawPitchZoom(0, -25, 16)
		tc.SetLookAt(matrix.Vec3Zero())
		tc.SetZoom(15)
		e.camera = tc
	case EditorCameraMode2d:
		vw, vh := e.viewportSize(host)
		vw, vh = max(1, vw), max(1, vh)
		const height = 10
		e.camera = cameras.NewStandardCameraOrthographic(height*(vw/vh), height, vw, vh, matrix.NewVec3(0, 0, 100))
	case EditorCameraModeTop, EditorCameraModeFront, EditorCameraModeSide,
		EditorCameraModeLeft, EditorCameraModeRight:
		vw, vh := e.viewportSize(host)
		e.camera = newFixedOrthographicStageCamera(e.mode, vw, vh)
	}
	if e.camera != nil {
		e.camera.SetFarPlane(e.Settings.EffectiveViewDistance())
	}
	if bindPrimary {
		e.UseAsPrimary(host)
	}
	e.OnModeChange.Execute(e.mode)
}

// ApplyNavigation consumes only view navigation, without interpreting
// keyboard shortcuts or mouse presses intended for an editor control.
func (e *EditorCamera) ApplyNavigation(host *engine.Host) bool {
	if !e.isMovingCamera && !e.dragging && e.camera != nil && e.mode != EditorCameraModeNone {
		if g, ok := host.Window.Navigation.Take(e, e.screenInViewport(host.Window.NavigationPosition())); ok {
			anchor := g.Anchor
			if _, perspective := e.camera.(*cameras.TurntableCamera); !perspective {
				anchor = g.BeforePan(anchor)
			}
			e.navigate(host, e.localPositionFromScreen(host, anchor), g.Pan, g.Scale, g.Alt)
			return true
		}
	}
	return false
}

func (e *EditorCamera) Update(host *engine.Host, delta float64) (changed bool) {
	defer tracing.NewRegion("EditorCamera.Update").End()
	changed = e.ApplyNavigation(host)
	switch e.mode {
	case EditorCameraMode3d:
		win := host.Window
		m := &win.Mouse
		kb := &win.Keyboard
		if e.flyDrag != nil && !e.flyDrag.Active() {
			e.StopFlyCamera()
		}
		if m.Pressed(hid.MouseButtonRight) && !kb.HasAlt() && e.mouseInViewport(host) {
			// Start at the pointer and skip motion accumulated before the click.
			// If the OS refuses capture, fly with visible, unlocked frame deltas.
			if !e.isMovingCamera {
				e.flyDrag = win.BeginCursorDrag(hid.MouseButtonRight)
				e.isMovingCamera = true
			}
			return true
		}
		if !e.isMovingCamera {
			return e.update3d(host, delta) || changed
		}
		if !m.Held(hid.MouseButtonRight) {
			e.StopFlyCamera()
			return false
		}
		if !kb.HasAlt() {
			e.update3dFly(host, delta)
		}
		return true
	case EditorCameraMode2d:
		return e.update2d(host, delta) || changed
	case EditorCameraModeTop, EditorCameraModeFront, EditorCameraModeSide,
		EditorCameraModeLeft, EditorCameraModeRight:
		return e.updateFixedOrthographic(host, delta) || changed
	case EditorCameraModeNone:
		fallthrough
	default:
		return false
	}
}

func (e *EditorCamera) RayCast(mouse *hid.Mouse) geometry.Ray {
	defer tracing.NewRegion("EditorCamera.RayCast").End()
	if e.camera.IsOrthographic() {
		return e.camera.RayCast(e.mouseScreenPositionForRay(mouse))
	} else {
		return e.camera.RayCast(e.mousePositionForRay(mouse))
	}
}

func (e *EditorCamera) Focus(bounds geometry.AABB) {
	defer tracing.NewRegion("EditorCamera.Focus").End()
	z := bounds.Extent.Length()
	if z <= 0.01 {
		z = 5
	} else {
		z *= 5
	}
	if e.camera.IsOrthographic() {
		c := e.camera.(*cameras.StandardCamera)
		offset := c.Position().Subtract(c.LookAt())
		c.SetPositionAndLookAtWithUp(bounds.Center.Add(offset), bounds.Center, c.Up())
		r := c.Width() / c.Height()
		if c.Width() > c.Height() {
			c.Resize(float32(z*matrix.Float(r)), float32(z))
		} else {
			c.Resize(float32(z), float32(z/matrix.Float(r)))
		}
	} else {
		c := e.camera.(*cameras.TurntableCamera)
		c.SetLookAt(bounds.Center)
		c.SetZoom(z)
	}
}

// FrameBounds fits the bounding sphere inside the narrower field of view.
// Keep Focus's wider framing for interactive selection.
func (e *EditorCamera) FrameBounds(bounds geometry.AABB) {
	c, ok := e.camera.(*cameras.TurntableCamera)
	radius := bounds.Extent.Length()
	if !ok || radius <= 0.01 {
		e.Focus(bounds)
		return
	}
	projection := c.Projection()
	cot := max(matrix.Abs(projection[0]), matrix.Abs(projection[5]))
	c.SetLookAt(bounds.Center)
	c.SetZoom(1.1 * radius * matrix.Sqrt(1+cot*cot))
}

// navigate works in viewport coordinates. Preserve the point beneath the
// anchor when resizing, even in the fixed side and top projections.
func (e *EditorCamera) navigate(host *engine.Host, anchor, pan matrix.Vec2, scale matrix.Float, orbit bool) {
	scale = matrix.Clamp(scale, 0.05, 20)
	if tc, ok := e.camera.(*cameras.TurntableCamera); ok {
		if orbit {
			tc.Orbit(matrix.Vec3{-pan[1] * rotScale, -pan[0] * rotScale, 0})
		} else if pan != (matrix.Vec2{}) {
			before, a := tc.ForwardPlaneHit(anchor, tc.LookAt())
			after, b := tc.ForwardPlaneHit(anchor.Add(matrix.Vec2{pan[0], -pan[1]}), tc.LookAt())
			if a && b {
				tc.SetLookAt(tc.LookAt().Add(before.Subtract(after)))
			}
		}
		if scale != 1 {
			if hit, ok := tc.ForwardPlaneHit(anchor, tc.LookAt()); ok {
				tc.DollyTo(1/scale-1, hit)
			} else {
				tc.Dolly(1/scale - 1)
			}
		}
		return
	}
	oc, ok := e.camera.(*cameras.StandardCamera)
	if !ok {
		return
	}
	vw, vh := e.viewportSize(host)
	if vw <= 0 || vh <= 0 {
		return
	}
	w, h := matrix.Float(oc.Width()), matrix.Float(oc.Height())
	nw, nh := w/scale, h/scale
	if nw <= matrix.FloatSmallestNonzero || nh <= matrix.FloatSmallestNonzero {
		return
	}
	dx := (anchor[0]/matrix.Float(vw)-.5)*(w-nw) - pan[0]*nw/matrix.Float(vw)
	dy := (anchor[1]/matrix.Float(vh)-.5)*(h-nh) + pan[1]*nh/matrix.Float(vh)
	d := oc.Right().Scale(dx).Add(oc.Up().Scale(dy))
	oc.SetPositionAndLookAt(oc.Position().Add(d), oc.LookAt().Add(d))
	if scale != 1 {
		oc.Resize(float32(nw), float32(nh))
	}
}

func (e *EditorCamera) pan3d(tc *cameras.TurntableCamera, mp matrix.Vec2) {
	defer tracing.NewRegion("EditorCamera.pan3d").End()
	if hitPoint, ok := tc.ForwardPlaneHit(mp, tc.LookAt()); ok {
		if matrix.Vec3Approx(e.focusPoint, matrix.Vec3Zero()) {
			e.focusPoint = hitPoint
		}
		delta := e.focusPoint.Subtract(hitPoint)
		if delta.Equals(matrix.Vec3Zero()) {
			return
		}
		tc.SetLookAt(tc.LookAt().Add(delta))
		e.focusPoint, _ = tc.ForwardPlaneHit(mp, tc.LookAt())
	}
}

func (e *EditorCamera) pan2d(oc *cameras.StandardCamera, mp matrix.Vec2, host *engine.Host) {
	defer tracing.NewRegion("EditorCamera.pan2d").End()
	hitPoint := matrix.NewVec3(mp.X(), mp.Y(), 0)
	if matrix.Vec3Approx(e.focusPoint, matrix.Vec3Zero()) {
		e.focusPoint = hitPoint
	}
	vw, vh := e.viewportSize(host)
	cw := oc.Width() / vw
	ch := oc.Height() / vh
	delta := e.focusPoint.Subtract(hitPoint).Multiply(matrix.NewVec3(cw, ch, 0))
	oc.SetPositionAndLookAt(oc.Position().Add(delta), oc.LookAt().Add(delta))
	e.focusPoint = hitPoint.Add(delta)
}

func (e *EditorCamera) update3dFly(host *engine.Host, deltaTime float64) (changed bool) {
	defer tracing.NewRegion("EditorCamera.update3dFly").End()
	xSensitivity := e.Settings.FlyXSensitivity
	ySensitivity := e.Settings.FlyYSensitivity
	tc := e.camera.(*cameras.TurntableCamera)
	mouse := &host.Window.Mouse
	kb := &host.Window.Keyboard
	motion := mouse.Delta()
	if e.flyDrag.Active() {
		motion = mouse.RelativeMotion()
	}
	if motion != matrix.Vec2Zero() {
		tc.FlyRotate(-motion.X()*matrix.Float(xSensitivity), motion.Y()*matrix.Float(ySensitivity))
	}
	cp := e.camera.Position()
	cl := e.camera.LookAt()
	var delta matrix.Vec3
	if mouse.Scrolled() {
		v := e.flySpeedModifier
		if mouse.ScrollY > 0 {
			v += flySpeedScrollIncrement
		} else {
			v -= flySpeedScrollIncrement
		}
		e.flySpeedModifier = klib.Clamp(v, flySpeedModifierMin, flySpeedModifierMax)
	}
	flySpeed := e.flySpeed()
	if kb.HasShift() {
		flySpeed *= e.flyBoostMultiplier()
	}
	flySpeed *= e.flySpeedModifier
	if kb.KeyHeld(hid.KeyboardKeyW) {
		delta = e.camera.Forward().Scale(matrix.Float(deltaTime) * matrix.Float(flySpeed))
		changed = true
	} else if kb.KeyHeld(hid.KeyboardKeyS) {
		delta = e.camera.Forward().Negative().Scale(matrix.Float(deltaTime) * matrix.Float(flySpeed))
		changed = true
	}
	if kb.KeyHeld(hid.KeyboardKeyA) {
		delta.AddAssign(e.camera.Right().Negative().Scale(matrix.Float(deltaTime) * matrix.Float(flySpeed)))
		changed = true
	} else if kb.KeyHeld(hid.KeyboardKeyD) {
		delta.AddAssign(e.camera.Right().Scale(matrix.Float(deltaTime) * matrix.Float(flySpeed)))
		changed = true
	}
	if kb.KeyHeld(hid.KeyboardKeyQ) {
		delta.AddAssign(e.camera.Up().Negative().Scale(matrix.Float(deltaTime) * matrix.Float(flySpeed)))
		changed = true
	} else if kb.KeyHeld(hid.KeyboardKeyE) {
		delta.AddAssign(e.camera.Up().Scale(matrix.Float(deltaTime) * matrix.Float(flySpeed)))
		changed = true
	}
	if changed {
		e.camera.SetPositionAndLookAt(cp.Add(delta), cl.Add(delta))
	}
	return changed
}

func (e *EditorCamera) flySpeed() float32 {
	if e.Settings == nil || e.Settings.FlySpeed <= 0 {
		return defaultFlySpeed
	}
	return e.Settings.FlySpeed
}

func (e *EditorCamera) flyBoostMultiplier() float32 {
	if e.Settings == nil || e.Settings.FlyBoostMultiplier <= 0 {
		return defaultFlyBoost
	}
	return e.Settings.FlyBoostMultiplier
}

func (e *EditorCamera) update3d(host *engine.Host, _ float64) (changed bool) {
	defer tracing.NewRegion("EditorCamera.update3d").End()

	tc := e.camera.(*cameras.TurntableCamera)
	mouse := &host.Window.Mouse
	kb := &host.Window.Keyboard
	mp := e.mousePosition(host)
	mouseInside := e.mouseInViewport(host)

	if mouseInside && (kb.HasAlt() || kb.KeyHeld(hid.KeyboardKeySpace)) {
		changed = true
	}

	if mouseInside && (mouse.Pressed(hid.MouseButtonLeft) || mouse.Pressed(hid.MouseButtonMiddle) ||
		(mouse.Pressed(hid.MouseButtonRight) && kb.HasAlt())) {
		e.dragging = true
		e.mouseDown = mp
		rg := int(math.Abs(float64(int(matrix.Rad2Deg(tc.Pitch())) % 360)))
		if rg < 90 || rg > 270 {
			e.yawScale = rotScale
		} else {
			e.yawScale = -rotScale
		}
		if mouse.Pressed(hid.MouseButtonMiddle) {
			changed = true
		}
	} else if e.dragging && mouse.Held(hid.MouseButtonLeft) {
		if kb.HasAlt() {
			x := mouse.DY * rotScale
			y := matrix.Float(-mouse.DX) * e.yawScale
			tc.Orbit(matrix.Vec3{matrix.Float(x), y, 0.0})
			changed = true
		} else if kb.KeyHeld(hid.KeyboardKeySpace) {
			e.pan3d(tc, mp)
			changed = true
		}
	} else if e.dragging && mouse.Held(hid.MouseButtonMiddle) {
		e.pan3d(tc, mp)
		changed = true
	} else if e.dragging && mouse.Held(hid.MouseButtonRight) && kb.HasAlt() {
		dragDelta := mouse.DX - mouse.DY
		zoom := tc.Zoom()
		scale := zoomScale3D
		if zoom < 1.0 {
			scale *= float32(zoom / 1.0)
		}
		tc.Dolly(matrix.Float(dragDelta * scale))
		changed = true
	} else if mouse.Released(hid.MouseButtonLeft) || mouse.Released(hid.MouseButtonMiddle) ||
		mouse.Released(hid.MouseButtonRight) {
		e.focusPoint = matrix.Vec3Zero()
		if mouse.Released(hid.MouseButtonMiddle) {
			changed = true
		}
		e.dragging = false
	}
	if mouseInside && mouse.ScrollY != 0 {
		zoom := tc.Zoom()
		scale := -zoomScale3DScroll
		if zoom < 1.0 {
			scale *= float32(zoom / 1.0)
		}
		scroll := klib.ClampAbs(mouse.Scroll().Y(), matrix.Float(e.zoomSpeed()))
		// Accumulated wheel events must not take the camera through its pivot.
		delta := max(scroll*matrix.Float(scale), -0.95)
		if hitPoint, ok := tc.ForwardPlaneHit(mp, tc.LookAt()); ok {
			tc.DollyTo(delta, hitPoint)
		} else {
			tc.Dolly(delta)
		}
		changed = true
	}
	return changed
}

func (e *EditorCamera) update2d(host *engine.Host, _ float64) (changed bool) {
	defer tracing.NewRegion("EditorCamera.update2d").End()
	oc := e.camera.(*cameras.StandardCamera)
	mouse := &host.Window.Mouse
	kb := &host.Window.Keyboard
	mp := e.mousePosition(host)
	mouseInside := e.mouseInViewport(host)
	if mouseInside && (mouse.Pressed(hid.MouseButtonMiddle) ||
		(mouse.Pressed(hid.MouseButtonRight) && kb.HasAlt())) {
		e.dragging = true
		e.mouseDown = mp
		if mouse.Pressed(hid.MouseButtonMiddle) {
			changed = true
		}
	} else if e.dragging && mouse.Held(hid.MouseButtonMiddle) {
		e.pan2d(oc, mp, host)
		changed = true
	} else if e.dragging && mouse.Held(hid.MouseButtonRight) && kb.HasAlt() {
		cam := host.PrimaryCamera()
		cw := cam.Width()
		ch := cam.Height()
		w := oc.Width()
		h := oc.Height()
		r := cw / ch
		dragDelta := mouse.DX - mouse.DY
		w += (cw / cw) * r * -zoomScale2D * dragDelta
		h += (ch / cw) * r * -zoomScale2D * dragDelta
		if matrix.Float(w) > matrix.FloatSmallestNonzero && matrix.Float(h) > matrix.FloatSmallestNonzero {
			oc.Resize(w, h)
			changed = true
		}
	} else if mouse.Released(hid.MouseButtonMiddle) ||
		mouse.Released(hid.MouseButtonRight) {
		e.focusPoint = matrix.Vec3Zero()
		if mouse.Released(hid.MouseButtonMiddle) {
			changed = true
		}
		e.dragging = false
	} else if mouseInside && kb.KeyHeld(hid.KeyboardKeySpace) {
		e.pan2d(oc, mp, host)
		changed = true
	}
	if mouseInside && mouse.Scrolled() {
		cam := host.PrimaryCamera()
		cw := cam.Width()
		ch := cam.Height()
		w := oc.Width()
		h := oc.Height()
		r := cw / ch
		zoomFloor := klib.ClampAbs(mouse.Scroll().Y(), matrix.Float(e.Settings.ZoomSpeed))
		// Compute mouse world position before zoom (using consistent mapping from pan2d)
		winW, winH := e.viewportSize(host)
		sx := w / winW
		sy := h / winH
		centerX := oc.LookAt().X()
		centerY := oc.LookAt().Y()
		mouseWorldX := centerX + (mp.X()-matrix.Float(winW*0.5))*matrix.Float(sx)
		mouseWorldY := centerY + (mp.Y()-matrix.Float(winH*0.5))*matrix.Float(sy)
		// Compute new size (additive zoom, preserving aspect via r)
		dw := matrix.Float((cw/cw)*r*-zoomScale2DScroll) * zoomFloor
		dh := matrix.Float((ch/cw)*r*-zoomScale2DScroll) * zoomFloor
		newW := matrix.Float(w) + dw
		newH := matrix.Float(h) + dh
		if newW > matrix.FloatSmallestNonzero && newH > matrix.FloatSmallestNonzero {
			// Adjust center so mouse world point stays under cursor after resize
			newSx := newW / matrix.Float(winW)
			newSy := newH / matrix.Float(winH)
			newCenterX := mouseWorldX - (mp.X()-matrix.Float(winW*0.5))*newSx
			newCenterY := mouseWorldY - (mp.Y()-matrix.Float(winH*0.5))*newSy
			delta := matrix.NewVec3(newCenterX-centerX, newCenterY-centerY, 0)
			pos := oc.Position()
			look := oc.LookAt()
			oc.SetPositionAndLookAt(pos.Add(delta), look.Add(delta))
			oc.Resize(float32(newW), float32(newH))
			changed = true
		}
	}
	return changed
}

func (e *EditorCamera) updateFixedOrthographic(host *engine.Host, _ float64) (changed bool) {
	defer tracing.NewRegion("EditorCamera.updateFixedOrthographic").End()
	oc := e.camera.(*cameras.StandardCamera)
	mouse := &host.Window.Mouse
	kb := &host.Window.Keyboard
	mp := e.mousePosition(host)
	mouseInside := e.mouseInViewport(host)
	if mouseInside && (mouse.Pressed(hid.MouseButtonMiddle) ||
		(mouse.Pressed(hid.MouseButtonRight) && kb.HasAlt())) {
		e.dragging = true
		e.mouseDown = mp
		if mouse.Pressed(hid.MouseButtonMiddle) {
			changed = true
		}
	} else if e.dragging && mouse.Held(hid.MouseButtonMiddle) {
		e.panFixedOrthographic(oc, mouse, host)
		changed = true
	} else if e.dragging && mouse.Held(hid.MouseButtonRight) && kb.HasAlt() {
		dragDelta := mouse.DX - mouse.DY
		r := oc.Width() / oc.Height()
		newW := oc.Width() + r*-zoomScale2D*dragDelta
		newH := oc.Height() + -zoomScale2D*dragDelta
		if matrix.Float(newW) > matrix.FloatSmallestNonzero && matrix.Float(newH) > matrix.FloatSmallestNonzero {
			oc.Resize(newW, newH)
			changed = true
		}
	} else if mouse.Released(hid.MouseButtonMiddle) ||
		mouse.Released(hid.MouseButtonRight) {
		e.focusPoint = matrix.Vec3Zero()
		if mouse.Released(hid.MouseButtonMiddle) {
			changed = true
		}
		e.dragging = false
	} else if mouseInside && kb.KeyHeld(hid.KeyboardKeySpace) && mouse.Moved() {
		e.panFixedOrthographic(oc, mouse, host)
		changed = true
	}
	if mouseInside && mouse.Scrolled() {
		zoomFloor := klib.ClampAbs(mouse.Scroll().Y(), matrix.Float(e.zoomSpeed()))
		r := oc.Width() / oc.Height()
		newW := matrix.Float(oc.Width()) + matrix.Float(r*-zoomScale2DScroll)*zoomFloor
		newH := matrix.Float(oc.Height()) + matrix.Float(-zoomScale2DScroll)*zoomFloor
		if newW > matrix.FloatSmallestNonzero && newH > matrix.FloatSmallestNonzero {
			oc.Resize(float32(newW), float32(newH))
			changed = true
		}
	}
	return changed
}

func (e *EditorCamera) panFixedOrthographic(oc *cameras.StandardCamera, mouse *hid.Mouse, host *engine.Host) {
	defer tracing.NewRegion("EditorCamera.panFixedOrthographic").End()
	vw, vh := e.viewportSize(host)
	dx := -mouse.DX * oc.Width() / vw
	dy := -mouse.DY * oc.Height() / vh
	delta := oc.Right().Scale(matrix.Float(dx)).Add(oc.Up().Scale(matrix.Float(dy)))
	oc.SetPositionAndLookAt(oc.Position().Add(delta), oc.LookAt().Add(delta))
}

func (e *EditorCamera) zoomSpeed() float32 {
	if e.Settings == nil || e.Settings.ZoomSpeed <= 0 {
		return 120
	}
	return e.Settings.ZoomSpeed
}

func newFixedOrthographicStageCamera(mode EditorCameraMode, viewWidth, viewHeight float32) cameras.Camera {
	if viewWidth <= 0 {
		viewWidth = 1
	}
	if viewHeight <= 0 {
		viewHeight = 1
	}
	const size float32 = 20
	width := size * (viewWidth / viewHeight)
	height := size
	const distance matrix.Float = 50
	position := matrix.NewVec3(0, 0, distance)
	up := matrix.Vec3Up()
	switch mode {
	case EditorCameraModeTop:
		position = matrix.NewVec3(0, distance, 0)
		up = matrix.Vec3Forward()
	case EditorCameraModeFront:
		position = matrix.NewVec3(0, 0, distance)
		up = matrix.Vec3Up()
	case EditorCameraModeSide:
		position = matrix.NewVec3(distance, 0, 0)
		up = matrix.Vec3Up()
	case EditorCameraModeLeft:
		position = matrix.NewVec3(-distance, 0, 0)
		up = matrix.Vec3Up()
	case EditorCameraModeRight:
		position = matrix.NewVec3(distance, 0, 0)
		up = matrix.Vec3Up()
	}
	cam := cameras.NewStandardCameraOrthographic(width, height, viewWidth, viewHeight, position)
	cam.SetLookAtWithUp(matrix.Vec3Zero(), up)
	return cam
}
