package integration_testing

import (
	"fmt"
	"image"
	"os"
	"slices"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

func init() {
	tests["shadow-motion"] = func(host *engine.Host) { testShadowMotion(host, false) }
	tests["shadow-motion-persistent"] = func(host *engine.Host) { testShadowMotion(host, true) }
}

// The sun projects the sphere at (-2, y, 2) onto (0, y, 0). The center
// column of the image sees only the stationary receiver at both poses.
func testShadowMotion(host *engine.Host, persistent bool) {
	cam := host.PrimaryCamera().(*cameras.StandardCamera)
	cam.SetPositionAndLookAt(matrix.Vec3{0, 0, 6}, matrix.Vec3Zero())
	cam.SetFOV(60)
	cam.SetShadowDistance(48)
	view, _ := host.RenderViews.Default()
	view.SetStaticShadowCache(true)
	view.SetIncrementalShadows(true)
	view.SetPersistentShadowPages(persistent)

	sun := engine.NewEntity(host.WorkGroup())
	light := rendering.NewLight(host.Window.GpuInstance.PrimaryDevice(), host.AssetDatabase(),
		host.MaterialCache(), rendering.LightTypeDirectional)
	light.SetDirection(matrix.Vec3{1, 0, -1}.Normal())
	light.SetAmbient(matrix.Vec3Zero())
	light.SetIntensity(3)
	light.SetCastsShadows(true)
	entry := host.Lighting().Lights.Add(&sun.Transform, light)

	wall, material := newPBRTestSphereDrawing(host)
	wall.Mesh = rendering.NewMeshQuad(host.MeshCache())
	wall.Transform.SetScale(matrix.Vec3{16, 8, 1})
	wall.SkipShadows = true
	material.VertColors = matrix.ColorWhite()
	material.MeRoEmAo = matrix.Vec4{0, 1, 0, 1}
	host.Drawings.AddDrawing(wall)
	caster, _ := newPBRTestSphereDrawing(host)
	caster.Transform.SetScale(matrix.Vec3{.4, .4, .4})
	caster.Transform.SetPosition(matrix.Vec3{-2, -.8, 2})
	host.Drawings.AddDrawing(caster)
	if persistent {
		// A grid of stationary columns beyond the moving shadow. Some are
		// outside the camera but project onto the far side of the wall.
		box := rendering.NewMeshCube(host.MeshCache())
		for i := range 256 {
			column, _ := newPBRTestSphereDrawing(host)
			column.Mesh = box
			column.Transform.SetScale(matrix.Vec3{.12, .28, .4})
			column.Transform.SetPosition(matrix.Vec3{-7 + .2*matrix.Float(i%16), -3 + .4*matrix.Float(i/16), 1})
			host.Drawings.AddDrawing(column)
		}
	}

	capture := func() *image.RGBA {
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		return img
	}
	host.RunAfterFrames(48, func() {
		before := capture()
		if view.GeometryStats().CachedCascades != 3 {
			panic("directional shadows did not settle before caster motion")
		}
		// The transform alone must invalidate the old and new silhouettes.
		caster.Transform.SetPosition(matrix.Vec3{-2, .8, 2})
		host.RunNextFrame(func() {
			partial := capture()
			stats := view.GeometryStats()
			if stats.LocalCascades == 0 || stats.LocalCascades+stats.CachedCascades != 3 ||
				stats.ShadowPagesUpdated == 0 || stats.ShadowPagesUpdated >= 1024*stats.LocalCascades {
				panic(fmt.Sprintf("expected a local shadow update after caster motion, got %+v", stats))
			}
			x, h := before.Rect.Dx()/2, before.Rect.Dy()
			var cleared, darkened int
			for y := range h {
				delta := int(partial.RGBAAt(x, y).R) - int(before.RGBAAt(x, y).R)
				if delta > 40 {
					cleared++
				} else if delta < -40 {
					darkened++
				}
			}
			if min(cleared, darkened) < max(1, h/20) {
				panic(fmt.Sprintf("receiver shadow did not move, cleared %d and darkened %d pixels", cleared, darkened))
			}
			view.InvalidateStaticShadows()
			host.RunNextFrame(func() {
				full := capture()
				if view.GeometryStats().FullCascades != 3 || !slices.Equal(partial.Pix, full.Pix) {
					panic("moving caster did not match the forced full shadow redraw")
				}
				fmt.Printf("Moving shadow matched full redraw, %d local cascades, %d pages, %d cleared and %d darkened receiver pixels\n",
					stats.LocalCascades, stats.ShadowPagesUpdated, cleared, darkened)
				if persistent {
					checkShadowDiscontinuities(host, cam, &entry.Light, capture)
					return
				}
				os.Exit(0)
			})
		})
	})
}

func checkShadowDiscontinuities(host *engine.Host, cam *cameras.StandardCamera, sun *rendering.Light, capture func() *image.RGBA) {
	view, _ := host.RenderViews.Default()
	steps := []struct {
		name   string
		change func()
	}{
		{"rotation", func() { cam.SetPositionAndLookAt(matrix.Vec3{0, 0, 6}, matrix.Vec3{-.5, 0, 0}) }},
		{"sun", func() { sun.SetDirection(matrix.Vec3{.4, -.4, -1}.Normal()) }},
		{"teleport", func() { cam.SetPositionAndLookAt(matrix.Vec3{100, 0, 6}, matrix.Vec3{100, 0, 0}) }},
		{"return", func() { cam.SetPositionAndLookAt(matrix.Vec3{0, 0, 6}, matrix.Vec3Zero()) }},
	}
	var next func()
	next = func() {
		if len(steps) == 0 {
			os.Exit(0)
		}
		step := steps[0]
		steps = steps[1:]
		step.change()
		host.RunNextFrame(func() {
			got := capture()
			if step.name != "rotation" && view.GeometryStats().FullCascades != 3 {
				panic("expected full shadow invalidation on " + step.name)
			}
			view.InvalidateStaticShadows()
			host.RunNextFrame(func() {
				if !slices.Equal(got.Pix, capture().Pix) {
					panic("persistent shadows differ from forced redraw on " + step.name)
				}
				fmt.Println("Matched forced shadow redraw on", step.name)
				next()
			})
		})
	}
	next()
}
