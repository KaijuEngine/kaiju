// Copyright (c) 2015-present Brent Farris. MIT License.

package integration_testing

import (
	"context"
	"fmt"
	"image/color"
	"os"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/materials"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/materialbuild"
)

func init() { tests["material-studio-view"] = materialStudioView }

// Render a real stage light and a material preview at once. The sky key must
// affect the inset only, survive an edit and yield to the stage rig on demand.
func materialStudioView(host *engine.Host) {
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	host.PrimaryCamera().SetPositionAndLookAt(matrix.Vec3{0, 0, 3}, matrix.Vec3Zero())
	sun := engine.NewEntity(host.WorkGroup())
	key := rendering.NewLight(host.Window.GpuInstance.PrimaryDevice(), host.AssetDatabase(), host.MaterialCache(), rendering.LightTypeDirectional)
	key.SetDirection(matrix.Vec3Down())
	key.SetDiffuse(matrix.Vec3{1, 0, 0})
	light := host.Lighting().Lights.Add(&sun.Transform, key)
	const name = "material-studio-view"
	target, err := host.RenderTargets.Create(rendering.RenderTargetOptions{Name: name, Width: 240, Height: 180, Depth: true})
	must(err)
	sky := rendering.SkyEnvironment{Exposure: 1, SunRadiance: matrix.Vec3{0, 0, 1}, SunDirection: matrix.Vec3Up()}
	studio, err := host.RenderViews.Create(rendering.RenderViewOptions{Name: name, Target: target, Camera: host.PrimaryCamera(), Clear: true, Sort: -100, LayerMask: rendering.RenderLayerMaterialPreview, Sky: sky, SkyLightOnly: true})
	must(err)
	doc := materials.New("Incident", materials.DomainLighting)
	doc.Nodes = []materials.Node{materials.Apply("source", "light"), materials.Apply("key", "light_intensity", "source")}
	doc.Outputs["color"] = "key"
	data, err := materialbuild.Build(context.Background(), doc, materialbuild.Options{ID: name, IncludeDir: "src/editor/editor_embedded_content/editor_content/renderer/src"})
	must(err)
	mat, err := host.MaterialCache().InstallProgram(data)
	must(err)
	mesh := rendering.NewMeshQuad(host.MeshCache())
	for _, layer := range []rendering.RenderLayerMask{rendering.RenderLayerWorld, rendering.RenderLayerMaterialPreview} {
		draw, err := mat.NewInstance()
		must(err)
		host.Drawings.AddDrawing(rendering.Drawing{Mesh: mesh, Material: mat, ShaderData: draw, Layer: layer})
	}
	var manager ui.Manager
	manager.Init(host)
	var panel *ui.UI
	host.RunAfterFrames(2, func() {
		texture, err := target.Texture(rendering.RenderTargetOutputColor)
		must(err)
		panel = createRenderViewModeImage(&manager, texture, matrix.Vec4{16, 16, 256, 196})
	})
	for step, want := range []int{2, 1, 0} {
		host.RunAfterFrames(12+step*10, func() {
			img, err := captureScreenshotImage(host)
			must(err)
			mid := img.Bounds().Size().Div(2)
			rect := elementBoundsRectangle(host, img.Bounds(), panel)
			sample := rect.Min.Add(rect.Max).Div(2)
			stage, preview := img.RGBAAt(mid.X, mid.Y), img.RGBAAt(sample.X, sample.Y)
			fmt.Printf("material-studio-view %d stage %v preview %v\n", step, stage, preview)
			primary := func(c color.RGBA, k int) bool {
				channels := [3]uint8{c.R, c.G, c.B}
				return channels[k] > 100 && channels[(k+1)%3] < 32 && channels[(k+2)%3] < 32
			}
			if !primary(stage, 0) || !primary(preview, want) {
				panic("preview and stage lighting mismatch")
			}
			switch step {
			case 0:
				sky.SunRadiance = matrix.Vec3{0, 1, 0}
				studio.SetSkyEnvironment(sky)
			case 1:
				studio.SetSkyLightOnly(false)
			case 2:
				host.Lighting().Lights.Remove(light)
				os.Exit(0)
			}
		})
	}
}
