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
	"kaijuengine.com/rendering/lighting"
)

func init() {
	tests["shadow-motion"] = func(host *engine.Host) { testShadowMotion(host, false) }
	tests["lighting-motion"] = func(host *engine.Host) { testShadowMotion(host, true) }
}

// The sun projects the sphere at (-2, y, 2) onto the x=0 line of the wall. The center
// column of the image sees only the stationary receiver at both poses.
func testShadowMotion(host *engine.Host, profiled bool) {
	cam := host.PrimaryCamera().(*cameras.StandardCamera)
	cam.SetPositionAndLookAt(matrix.Vec3{0, 0, 6}, matrix.Vec3Zero())
	cam.SetFOV(60)
	cam.SetShadowDistance(48)
	view, _ := host.RenderViews.Default()
	view.SetStaticShadowCache(true)
	view.SetIncrementalShadows(true)
	cascades := rendering.MaxCascades
	beam := matrix.Vec3{1, 0, -1}
	if profiled {
		p := lighting.Default().Default
		// Keep the sun above the horizon so sunset extinction doesn't mask
		// the shadow contrast. Both projected silhouettes stay on the wall.
		beam[1] = -.3
		// Put the moving caster in the distant cache with refinement credit exhausted.
		p.Stable, p.Pages, p.Near, p.Distance = true, 1, 3, 48
		if err := view.SetLighting(p); err != nil {
			panic(err)
		}
		cascades = p.Cascades()
	}

	sun := engine.NewEntity(host.WorkGroup())
	light := rendering.NewLight(host.Window.GpuInstance.PrimaryDevice(), host.AssetDatabase(),
		host.MaterialCache(), rendering.LightTypeDirectional)
	light.SetDirection(beam.Normal())
	light.SetAmbient(matrix.Vec3Zero())
	light.SetIntensity(3)
	light.SetCastsShadows(true)
	host.Lighting().Lights.Add(&sun.Transform, light)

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

	capture := func() *image.RGBA {
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		return img
	}
	host.RunAfterFrames(48, func() {
		before := capture()
		if view.GeometryStats().CachedCascades != cascades {
			panic("directional shadows did not settle before caster motion")
		}
		// The transform alone must invalidate the old and new silhouettes.
		caster.Transform.SetPosition(matrix.Vec3{-2, .8, 2})
		host.RunNextFrame(func() {
			partial := capture()
			stats := view.GeometryStats()
			if stats.LocalCascades == 0 || stats.LocalCascades+stats.CachedCascades != cascades ||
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
				if view.GeometryStats().FullCascades != cascades || !slices.Equal(partial.Pix, full.Pix) {
					panic("moving caster did not match the forced full shadow redraw")
				}
				fmt.Printf("Moving shadow matched full redraw, %d local cascades, %d pages, %d cleared and %d darkened receiver pixels\n",
					stats.LocalCascades, stats.ShadowPagesUpdated, cleared, darkened)
				os.Exit(0)
			})
		})
	})
}
