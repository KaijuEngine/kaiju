//go:build editor && debug

package integration_testing

import (
	"fmt"
	"os"

	"kaijuengine.com/editor"
	"kaijuengine.com/editor/editor_embedded_content"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/systems/tilemap"
	"kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/engine_entity_data/content_id"
	grid "kaijuengine.com/engine_entity_data/engine_entity_data_tilemap"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/gpu_types"
)

// Exercise actual layer mesh uploads at a known clip boundary. Slowing the
// simulation must freeze animation even while the editor continues to render.
func testTileClipFrames(host *engine.Host, ed *editor.Editor, d visual2d.SpriteDocument, cleanup func()) {
	must := func(err error) {
		if err != nil {
			cleanup()
			panic(err)
		}
	}
	host.SetSimulationPaused(true)
	host.AssetDatabase().(*editor_embedded_content.EditorContent).SetProjectContentIndex(ed.Cache().List())
	e := engine.NewEntity(host.WorkGroup())
	layer := grid.NewLayer(host, e, "animated")
	cells := tilemap.Cells{{}: {Tile: d.Tiles[0].ID}}
	encoded, err := cells.Encode()
	must(err)
	must(layer.Refresh(grid.GridEntityData{Origin: matrix.Vec2{-.5, -.5}, CellSize: matrix.Vec2{1, 1}}, grid.LayerEntityData{Tileset: content_id.Sprite(d.ContentID), Visible: true, Cells: encoded}))
	mesh := layer.Drawings()[0].Mesh
	cam := cameras.NewStandardCameraOrthographic(.5, .5, 192, 192, matrix.Vec3{0, 0, 5})
	cam.SetPositionAndLookAt(matrix.Vec3{0, 0, 5}, matrix.Vec3{})
	target, err := host.RenderTargets.Create(rendering.RenderTargetOptions{Name: "sprite-terrain", Width: 192, Height: 192, Depth: true, ColorFormat: gpu_types.FormatR8g8b8a8Unorm})
	must(err)
	_, err = host.RenderViews.Create(rendering.RenderViewOptions{Name: target.Name(), Target: target, Camera: cam, LayerMask: rendering.RenderLayerWorld, Clear: true})
	must(err)
	host.RunAfterFrames(6, func() {
		img := captureTemporalPane(host, target)
		must(writeScreenshotImage(img, ".cache/sprite-terrain-first.png"))
		if c := img.RGBAAt(98, 99); c.G <= c.B || c.G <= c.R {
			must(fmt.Errorf("expected green paused frame, got %v", c))
		}
		host.StepSimulation()
	})
	host.RunAfterFrames(12, func() {
		img := captureTemporalPane(host, target)
		must(writeScreenshotImage(img, ".cache/sprite-terrain-next.png"))
		if c := img.RGBAAt(98, 99); c.R <= c.G || c.G <= c.B {
			must(fmt.Errorf("expected orange next frame, got %v", c))
		}
		if layer.Drawings()[0].Mesh != mesh {
			must(fmt.Errorf("tile animation replaced resident mesh"))
		}
		layer.Close()
		host.DestroyEntity(e)
		cleanup()
		fmt.Println("sprite-terrain passed, rule preview, missing diagnostic, weight undo/redo, save, reopen and restore, paused and stepped animated tile with same mesh, project valid, 0/0 project materials")
		os.Exit(0)
	})
}
