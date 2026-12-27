// Copyright (c) 2015-present Brent Farris. MIT License.

package integration_testing

import (
	"fmt"
	"image"
	"os"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

func init() {
	tests["local-shadow-door"] = func(host *engine.Host) { testLocalShadowDoor(host, false) }
	tests["ray-local-fallback"] = func(host *engine.Host) { testLocalShadowDoor(host, true) }
}

// In a sunless room the light and closed door lie on one line through
// the receiver's center. The camera never sees the door at that pixel.
// Run again with the door outside the camera frustum, and with the center
// straddling a point shadow cube seam. Both must block and release light.
func testLocalShadowDoor(host *engine.Host, distant bool) {
	cam := host.PrimaryCamera().(*cameras.StandardCamera)
	cam.SetPositionAndLookAt(matrix.Vec3{0, 0, 6}, matrix.Vec3Zero())
	cam.SetFOV(60)
	if distant {
		// Keep the same patch in view beyond the medium ray preset's 24 m
		// receiver distance but within the 34 m caster capture radius.
		cam.SetPositionAndLookAt(matrix.Vec3{0, 0, 28}, matrix.Vec3Zero())
		cam.SetFOV(14.106)
	}
	cam.SetNumCSMCascades(0)
	view, _ := host.RenderViews.Default()
	wall, surface := newPBRTestSphereDrawing(host)
	wall.Mesh = rendering.NewMeshQuad(host.MeshCache())
	wall.Transform.SetScale(matrix.Vec3{18, 10, 1})
	wall.SkipShadows = true
	surface.VertColors = matrix.ColorWhite()
	surface.MeRoEmAo = matrix.Vec4{0, 1, 0, 1}
	host.Drawings.AddDrawing(wall)
	door, _ := newPBRTestSphereDrawing(host)
	door.Mesh = rendering.NewMeshTexturableCube(host.MeshCache())
	door.Transform.SetScale(matrix.Vec3{.7, 1.2, .14})
	host.Drawings.AddDrawing(door)
	capture := func() *image.RGBA {
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		return img
	}
	// Average a strip across the seam. Check each column independently
	// so one missing face or a crack down the center cannot average out.
	at := func(img *image.RGBA, dx int) int {
		sum := 0
		for y := -5; y <= 5; y++ {
			sum += int(img.RGBAAt(img.Rect.Dx()/2+dx, img.Rect.Dy()/2+y).R)
		}
		return sum / 11
	}
	var check func(int)
	check = func(index int) {
		if index == 4 {
			if distant {
				os.Exit(0)
			}
			testDeferredShadowDoor(host, view, door.Transform, capture, at)
			return
		}
		kind, faces := rendering.LightTypePoint, 6
		if index >= 2 {
			kind, faces = rendering.LightTypeSpot, 1
		}
		closed := matrix.Vec3{-1.2, 0, 1.2}
		if index%2 != 0 {
			closed = matrix.Vec3{-4.5, 0, 4.5}
		}
		open := closed.Add(matrix.Vec3{0, 1.6, 0})
		door.Transform.SetPosition(open)
		pos := closed.Scale(1.5)
		entity := engine.NewEntity(host.WorkGroup())
		entity.Transform.SetPosition(pos)
		light := rendering.NewLight(host.Window.GpuInstance.PrimaryDevice(), host.AssetDatabase(), host.MaterialCache(), kind)
		light.SetIntensity(4)
		light.SetAmbient(matrix.Vec3{})
		light.SetRange(18)
		light.SetCastsShadows(true)
		light.SetPosition(pos)
		light.SetDirection(pos.Negative().Normal())
		entry := host.Lighting().Lights.Add(&entity.Transform, light)
		var lit, blocked, full *image.RGBA
		host.RunAfterFrames(20, func() {
			lit = capture()
			if distant {
				rays := host.Window.GpuInstance.PrimaryDevice().RayTracingStats()
				if !rays.Dispatched || !rays.LocalShadows || rays.LocalLights != 1 {
					panic(fmt.Sprintf("ray-local-fallback requires KAIJU_RAY_TRACING=medium and one traced light: %+v", rays))
				}
			}
			if s := view.LocalShadowStats(); s.Faces != faces || s.Cached != faces || s.Draws != 0 {
				panic(fmt.Sprintf("case %d expected %d cached faces, got %+v", index, faces, s))
			}
			door.Transform.SetPosition(closed)
		})
		host.RunAfterFrames(28, func() {
			blocked = capture()
			wall.Material.ReceivesShadows = false
		})
		host.RunAfterFrames(32, func() {
			unshadowed := capture()
			if d := at(unshadowed, 0) - at(lit, 0); d < -3 || d > 3 {
				panic(fmt.Sprintf("case %d non-receiver still shadowed: %d vs %d", index, at(unshadowed, 0), at(lit, 0)))
			}
			wall.Material.ReceivesShadows = true
			view.InvalidateStaticShadows()
		})
		host.RunAfterFrames(36, func() {
			full = capture()
			door.Transform.SetPosition(open)
		})
		host.RunAfterFrames(44, func() {
			restored := capture()
			for dx := -5; dx <= 5; dx++ {
				a, b, c, d := at(lit, dx), at(blocked, dx), at(full, dx), at(restored, dx)
				if a-b < 50 || max(b, c)-min(b, c) > 3 || max(a, d)-min(a, d) > 3 {
					panic(fmt.Sprintf("case %d column %+d: open=%d closed=%d redraw=%d reopened=%d", index, dx, a, b, c, d))
				}
			}
			fmt.Printf("DOOR point=%v offscreen=%v open=%d closed=%d redraw=%d reopened=%d\n", faces == 6, index%2 != 0, at(lit, 0), at(blocked, 0), at(full, 0), at(restored, 0))
			host.Lighting().Lights.Remove(entry)
			check(index + 1)
		})
	}
	check(0)
}

// Occupy the update budget with dim high-priority spots. The bright lamp
// must use the damage rectangle for the first frame after the door closes.
// A second patch outside that rectangle must remain lit.
func testDeferredShadowDoor(host *engine.Host, view *rendering.RenderView, door *matrix.Transform,
	capture func() *image.RGBA, at func(*image.RGBA, int) int) {
	closed := matrix.Vec3{-1.2, 0, 1.2}
	open := closed.Add(matrix.Vec3{0, 1.6, 0})
	door.SetPosition(open)
	pos := closed.Scale(1.5)
	entity := engine.NewEntity(host.WorkGroup())
	entity.Transform.SetPosition(pos)
	lamp := rendering.NewLight(host.Window.GpuInstance.PrimaryDevice(), host.AssetDatabase(), host.MaterialCache(), rendering.LightTypeSpot)
	lamp.SetPosition(pos)
	lamp.SetDirection(pos.Negative().Normal())
	lamp.SetAmbient(matrix.Vec3{})
	lamp.SetRange(18)
	lamp.SetCastsShadows(true)
	lamp.SetIntensity(4)
	lamp.SetShadowPriority(-2)
	main := host.Lighting().Lights.Add(&entity.Transform, lamp)
	lamp.SetIntensity(.0001)
	lamp.SetShadowPriority(2)
	for range 128 {
		host.Lighting().Lights.Add(&entity.Transform, lamp)
	}
	host.RunAfterFrames(25, func() {
		main.SetIntensity(3)
	})
	var lit, pending *image.RGBA
	var delayed int
	host.RunAfterFrames(26, func() {
		lit = capture()
		if s := view.LocalShadowStats(); s.Faces != 129 || s.Cached != s.Faces || s.Draws != 0 {
			panic(fmt.Sprintf("flicker caused shadow redraw: %+v", s))
		}
		door.SetPosition(closed)
	})
	host.RunAfterFrames(27, func() {
		pending = capture()
		delayed = view.LocalShadowStats().Deferred
		side := lit.Rect.Dy() / 2
		if delayed == 0 || at(lit, 0)-at(pending, 0) < 50 || at(lit, side) < 100 || at(lit, side)-at(pending, side) > 3 {
			panic(fmt.Sprintf("pending shadow mismatch: deferred=%d center %d -> %d, side %d -> %d", delayed, at(lit, 0), at(pending, 0), at(lit, side), at(pending, side)))
		}
	})
	host.RunAfterFrames(48, func() {
		if s := view.LocalShadowStats(); s.Deferred != 0 || at(capture(), 0) > at(pending, 0)+3 {
			panic(fmt.Sprintf("door did not settle: %+v", s))
		}
		door.SetPosition(open)
	})
	host.RunAfterFrames(70, func() {
		if s := view.LocalShadowStats(); s.Deferred != 0 || at(capture(), 0) < at(lit, 0)-3 {
			panic(fmt.Sprintf("door did not recover: %+v", s))
		}
		fmt.Printf("Local shadow door passed, %d deferred faces, center %d -> %d\n", delayed, at(lit, 0), at(pending, 0))
		os.Exit(0)
	})
}
