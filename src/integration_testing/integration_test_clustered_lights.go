package integration_testing

import (
	"fmt"
	"os"

	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

func init() { tests["clustered-lights"] = testClusteredLights }

// Adding a bright fifth light should work on an unconfigured view.
// Narrow its range to exclude the sphere again.
func testClusteredLights(host *engine.Host) {
	host.PrimaryCamera().SetPositionAndLookAt(matrix.Vec3{0, 0, 4}, matrix.Vec3Zero())
	draw, material := newPBRTestSphereDrawing(host)
	material.MeRoEmAo = matrix.Vec4{0, 1, 0, 1}
	host.Drawings.AddDrawing(draw)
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
	centerRed := func() int {
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		return int(img.RGBAAt(img.Bounds().Dx()/2, img.Bounds().Dy()/2).R)
	}
	host.RunAfterFrames(24, func() {
		before := centerRed()
		fifth := add(2, 3)
		host.RunAfterFrames(12, func() {
			clustered := centerRed()
			if clustered < before+50 {
				panic(fmt.Sprintf("fifth light missing, red %d -> %d", before, clustered))
			}
			fifth.SetClusterRange(.1)
			host.RunAfterFrames(12, func() {
				limited := centerRed()
				if delta := limited - before; delta < -3 || delta > 3 {
					panic(fmt.Sprintf("local range leaked, red %d -> %d -> %d", before, clustered, limited))
				}
				fmt.Printf("Clustered lighting passed, red %d -> %d -> %d\n", before, clustered, limited)
				os.Exit(0)
			})
		})
	})
}
