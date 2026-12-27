package integration_testing

import (
	"fmt"
	"os"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/lighting"
)

func init() { tests["skylight-motion"] = testSkyMotion }

// The roof is outside the image. Nothing in the depth buffer or a sun
// shadow map can account for the change in sky visibility on the floor.
func testSkyMotion(host *engine.Host) {
	if err := os.MkdirAll(capturePath("lighting"), 0755); err != nil {
		panic(err)
	}
	eye := matrix.Vec3{0, 2, 4}
	host.PrimaryCamera().(*cameras.StandardCamera).SetPositionAndLookAt(eye, matrix.Vec3Zero())
	view, _ := host.RenderViews.Default()
	p := lighting.Default().Default
	p.Enabled = false
	p.Skylight.Debug = "sky_visibility"
	apply := func() {
		if err := view.SetLighting(p); err != nil {
			panic(err)
		}
	}
	apply()
	cube := func(pos, scale matrix.Vec3) *matrix.Transform {
		d, mat := newPBRTestSphereDrawing(host)
		mat.VertColors = matrix.ColorWhite()
		d.Mesh = rendering.NewMeshCube(host.MeshCache())
		d.Transform.SetScale(scale)
		d.Transform.SetPosition(pos)
		host.Drawings.AddDrawing(d)
		return d.Transform
	}
	cube(matrix.Vec3{0, -.1, 0}, matrix.Vec3{40, .2, 40})
	roof := cube(matrix.Vec3{0, 4, 0}, matrix.Vec3{28, .2, 28})
	sample := func(name string) int {
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		if err = writeScreenshotImage(img, capturePath("lighting/sky-"+name+".png")); err != nil {
			panic(err)
		}
		b := img.Bounds()
		l := int(img.RGBAAt(b.Dx()/2, b.Dy()/2).R)
		stats := view.SkylightStats()
		fmt.Println(name, l, stats)
		if stats.Updated != 0 || stats.UploadedBytes != 0 || stats.BufferBytes == 0 || stats.Baked != (p.Skylight.Mode == "baked") {
			panic("sky cache did not settle")
		}
		return l
	}
	host.RunAfterFrames(20, func() {
		dark := sample("closed")
		roof.SetPosition(matrix.Vec3{70, 4, 0})
		host.RunAfterFrames(14, func() {
			lit := sample("open")
			if dark > 60 || lit < 230 {
				panic("offscreen occlusion or dynamic invalidation failed")
			}
			roof.SetPosition(matrix.Vec3{0, 15, 0})
			roof.SetScale(matrix.Vec3{48, .2, 48})
			host.RunAfterFrames(14, func() {
				far := sample("far")
				if far > 150 {
					panic("distant roof did not occlude")
				}
				roof.SetPosition(matrix.Vec3{70, 15, 0})
				p.Skylight.Mode = "baked"
				view.SetSkyBake(lighting.BakeVisibility(p.Skylight, eye, func(v *lighting.Volume) { v.Box(matrix.Vec3{-24, 14.9, -24}, matrix.Vec3{24, 15.1, 24}, 255) }))
				apply()
				host.RunAfterFrames(14, func() {
					baked := sample("baked")
					if matrix.Abs(baked-far) > 5 {
						panic("CPU/GPU mismatch")
					}
					p.Skylight.Mode = "off"
					apply()
					host.RunAfterFrames(10, func() {
						if view.SkylightStats().BufferBytes != 0 {
							panic("disabled sky retained buffers")
						}
						os.Exit(0)
					})
				})
			})
		})
	})
}
