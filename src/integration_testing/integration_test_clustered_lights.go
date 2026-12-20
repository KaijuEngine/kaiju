package integration_testing

import (
	"fmt"
	"os"

	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

func init() { tests["clustered-lights"] = testClusteredLights }

// The four nearest point lights leave room for a bright fifth light beyond
// the legacy instance slots. Narrow its range to exclude the sphere again.
func testClusteredLights(host *engine.Host) {
	host.PrimaryCamera().SetPositionAndLookAt(matrix.Vec3{0, 0, 4}, matrix.Vec3Zero())
	draw, material := newPBRTestSphereDrawing(host)
	material.MeRoEmAo = matrix.Vec4{0, 1, 0, 1}
	host.Drawings.AddDrawing(draw)
	view, _ := host.RenderViews.Default()
	view.SetClusteredLighting(false)
	add := func(z matrix.Float, intensity float32) *rendering.Light {
		entity := engine.NewEntity(host.WorkGroup())
		position := matrix.Vec3{0, 0, z}
		entity.Transform.SetPosition(position)
		light := rendering.NewLight(host.Window.GpuInstance.PrimaryDevice(),
			host.AssetDatabase(), host.MaterialCache(), rendering.LightTypePoint)
		light.SetPosition(position)
		light.SetAmbient(matrix.Vec3Zero())
		light.SetIntensity(intensity)
		light.SetClusterRange(4)
		return &host.Lighting().Lights.Add(&entity.Transform, light).Light
	}
	for range 4 {
		add(3, .03)
	}
	fifth := add(2, 3)
	centerRed := func() int {
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		return int(img.RGBAAt(img.Bounds().Dx()/2, img.Bounds().Dy()/2).R)
	}
	host.RunAfterFrames(24, func() {
		legacy := centerRed()
		view.SetClusteredLighting(true)
		host.RunAfterFrames(12, func() {
			clustered := centerRed()
			if clustered < legacy+50 {
				panic(fmt.Sprintf("fifth light missing, red %d -> %d", legacy, clustered))
			}
			fifth.SetClusterRange(.1)
			host.RunAfterFrames(12, func() {
				limited := centerRed()
				if delta := limited - legacy; delta < -3 || delta > 3 {
					panic(fmt.Sprintf("local range leaked, red %d -> %d -> %d", legacy, clustered, limited))
				}
				fmt.Printf("Clustered lighting passed, red %d -> %d -> %d\n", legacy, clustered, limited)
				os.Exit(0)
			})
		})
	})
}
