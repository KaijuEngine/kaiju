package integration_testing

import (
	"fmt"
	"os"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

func init() {
	tests["temporal-transparent"] = testTemporalTransparent
}

// Move a translucent sheet across a pixel-aligned boundary. The pair of
// pixels straddling it should swap colors immediately. Both old colors are
// inside each new 3x3 neighborhood and the opaque depth never changes.
func testTemporalTransparent(host *engine.Host) {
	view, _ := host.RenderViews.Default()
	cam := host.PrimaryCamera()
	cam.SetPositionAndLookAt(matrix.Vec3{0, 0, 4}, matrix.Vec3Zero())
	view.SetSkyEnvironment(rendering.SkyEnvironment{Exposure: .25})
	view.SetTemporalAA(true)
	quad := rendering.NewMeshQuad(host.MeshCache())
	wall := engine.NewEntity(host.WorkGroup())
	wall.Transform.SetPosition(matrix.Vec3{0, 0, -1})
	wall.Transform.SetScale(matrix.Vec3{32, 32, 1})
	black := shader_data_registry.Create("basic").(*shader_data_registry.ShaderDataStandard)
	black.Color = matrix.ColorBlack()
	addBasicDrawing(host, quad, black, wall)

	mat, err := host.MaterialCache().Material(assets.MaterialDefinitionBasicTransparent)
	if err != nil {
		panic(err)
	}
	tex, err := host.TextureCache().Texture(assets.TextureSquare, textures.TextureFilterLinear)
	if err != nil {
		panic(err)
	}
	sheet := engine.NewEntity(host.WorkGroup())
	red := shader_data_registry.Create("basic").(*shader_data_registry.ShaderDataStandard)
	red.Color = matrix.Color{1, 0, 0, .65}
	host.Drawings.AddDrawing(rendering.Drawing{
		Material: mat.CreateInstance([]*rendering.Texture{tex}), Mesh: quad, ShaderData: red,
		Transform: &sheet.Transform, ViewCuller: &host.Cameras.Primary,
	})
	w := host.Window.Width()
	unit := 8 / (matrix.Float(w) * cam.Projection()[0])
	offset := matrix.Float(w/2) - matrix.Float(w)*.5
	pose := func(x matrix.Float) {
		sheet.Transform.SetPosition(matrix.Vec3{(offset + x) * unit, 0, 0})
	}
	sheet.Transform.SetScale(matrix.Vec3{96 * unit, 96 * unit, 1})
	edge := func() (int, int) {
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		x, y := img.Rect.Dx()/2, img.Rect.Dy()/2
		return int(img.RGBAAt(x-1, y).R), int(img.RGBAAt(x, y).R)
	}
	var run func(bool)
	run = func(editor bool) {
		pose(-48)
		host.RunAfterFrames(24, func() {
			lit, dark := edge()
			if lit-dark < 60 {
				panic(fmt.Sprintf("insufficient transparent edge contrast %d %d", lit, dark))
			}
			pose(48)
			host.RunAfterFrames(2, func() {
				left, right := edge()
				if matrix.Abs(left-dark) > 8 || matrix.Abs(right-lit) > 8 {
					panic(fmt.Sprintf("transparent trail editor=%t before=%d,%d after=%d,%d", editor, lit, dark, left, right))
				}
				fmt.Printf("Transparent edge moved cleanly editor=%t before=%d,%d after=%d,%d\n", editor, lit, dark, left, right)
				if editor {
					os.Exit(0)
				}
				display, _ := rendering.ViewportPreset("production")
				if err := view.SetViewportDisplay(display, rendering.GridXZ, 1); err != nil {
					panic(err)
				}
				view.ResetTemporalHistory()
				run(true)
			})
		})
	}
	run(false)
}
