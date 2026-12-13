//go:build debug && editor

package integration_testing

import (
	"fmt"
	"os"

	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
)

func init() { tests["current-depth"] = testCurrentDepth }

// Keep all camera and static placement inputs unchanged. Moving only the
// occluder must expose the masked field in the very first rendered frame.
func testCurrentDepth(host *engine.Host) {
	if os.Getenv("KAIJU_HIZ_CURRENT") != "1" {
		panic("current-depth requires KAIJU_HIZ_CURRENT=1")
	}
	cam := host.PrimaryCamera()
	cam.SetProperties(60, .1, 20, float32(host.Window.Width()), float32(host.Window.Height()))
	cam.SetPositionAndLookAt(matrix.Vec3{0, 0, 5}, matrix.Vec3Zero())
	view, _ := host.RenderViews.Default()

	sphere, red := newPBRTestSphereDrawing(host)
	front := matrix.Vec3{0, 0, 2}
	sphere.Transform.SetPosition(front)
	host.Drawings.AddDrawing(sphere)

	// Tile the central square with an odd number of quads so the sampled
	// center falls inside a card in either odd or even framebuffer sizes.
	const side = 65
	const step = matrix.Float(1.0 / 64)
	quad := rendering.NewMeshUnitQuad(host.MeshCache())
	models := make([]matrix.Mat4, side*side)
	for i := range models {
		x, y := matrix.Float(i%side-side/2), matrix.Float(i/side-side/2)
		models[i] = matrix.Mat4Identity()
		models[i].Scale(matrix.Vec3{step / 2, step / 2, 1})
		models[i].Translate(matrix.Vec3{x * step, y * step, 0})
	}
	instances, err := rendering.NewStaticInstances(quad, models)
	if err != nil {
		panic(err)
	}
	masked, err := host.MaterialCache().Material("pbr_masked.material")
	if err != nil {
		panic(err)
	}
	green := shader_data_registry.Create("pbr").(*shader_data_registry.ShaderDataPBR)
	green.VertColors = matrix.ColorGreen()
	host.Drawings.AddDrawing(rendering.Drawing{
		Mesh: quad, Static: instances, ShaderData: green,
		Material: masked.CreateInstance(sphere.Material.Textures),
	})

	checkPixel := func(covered bool) {
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		p := img.RGBAAt(img.Bounds().Dx()/2, img.Bounds().Dy()/2)
		if (covered && p.R <= p.G) || (!covered && p.G <= p.R) {
			panic(fmt.Sprintf("current-depth covered=%t, unexpected center pixel %v", covered, p))
		}
	}
	checkCounts := func(covered bool) {
		stats := view.GeometryStats().Static
		want := 0
		if covered {
			want = len(models)
		}
		fmt.Printf("Current depth covered=%t, static %+v\n", covered, stats)
		if stats.Placements != len(models) || stats.Visible != len(models)-want || stats.Occluded != want ||
			stats.IndirectDraws == 0 || stats.DirectDraws != 0 {
			panic("current-depth visibility mismatch")
		}
	}
	// A synchronous screenshot on the next update sees the first frame
	// after each move. Statistics arrive later through a fenced slot.
	host.RunAfterFrames(24, func() {
		checkPixel(true)
		checkCounts(true)
		// Keep the occluder in view so both phases continue to run.
		sphere.Transform.SetPosition(matrix.Vec3{1.75, 0, 2})
		host.RunNextFrame(func() { checkPixel(false) })
	})
	host.RunAfterFrames(36, func() {
		checkCounts(false)
		sphere.Transform.SetPosition(front)
		host.RunNextFrame(func() { checkPixel(true) })
	})
	host.RunAfterFrames(48, func() {
		checkCounts(true)
		red.Destroy()
		green.Destroy()
		os.Exit(0)
	})
}
