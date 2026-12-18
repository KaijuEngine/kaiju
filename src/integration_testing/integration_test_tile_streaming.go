//go:build editor && debug

package integration_testing

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"

	"kaijuengine.com/editor/authoring"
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

func init() { tests["tile-streaming"] = integrationTileStreaming }

// A new neighbor at x=32 changes a terrain variant at x=31. An unrelated
// resident page and 256 cold pages must retain their previous resources.
func integrationTileStreaming(h *engine.Host) {
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	check := func(ok bool, detail any) {
		if !ok {
			panic(fmt.Sprint("tile streaming: ", detail))
		}
	}
	ed, err := newWorkspaceTestEditor(h)
	must(err)
	fs, cache := ed.ProjectFileSystem(), ed.Cache()
	must(fs.MkdirAll("Content", 0755))
	img := image.NewNRGBA(image.Rect(0, 0, 32, 16))
	draw.Draw(img, image.Rect(0, 0, 16, 16), image.NewUniform(color.NRGBA{255, 0, 0, 255}), image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(16, 0, 32, 16), image.NewUniform(color.NRGBA{0, 255, 0, 255}), image.Point{}, draw.Src)
	var buf bytes.Buffer
	must(png.Encode(&buf, img))
	must(fs.WriteFile("Content/Stream.png", buf.Bytes(), 0644))
	must(cache.Build(fs))
	src, err := authoring.NewSprite(fs, cache, "Content/Stream.png", "Content/Stream.sprite")
	must(err)
	doc := src.Document()
	doc.PixelsPerUnit = 16
	doc.Regions = nil
	for i, id := range []string{"base", "joined"} {
		f := visual2d.Frame{Source: matrix.Vec4i{16 * int32(i), 0, 16, 16}, Size: matrix.Vec2i{16, 16}, Pivot: matrix.Vec2{8, 8}}
		doc.Regions = append(doc.Regions, visual2d.Region{ID: id, Name: id, Frame: f})
		doc.Tiles = append(doc.Tiles, visual2d.Tile{ID: id, Name: id, Region: id, Pivot: f.Pivot, Terrain: "path"})
	}
	doc.Tiles[1].Neighbors = map[string]string{"E": "same"}
	doc.Tiles[1].Metadata = map[string]string{"navigation": "path", "cost": "0.5"}
	must(src.Edit(doc))
	must(src.Save())
	db := h.AssetDatabase().(*editor_embedded_content.EditorContent)
	db.Pfs = fs
	db.SetProjectContentIndex(cache.List())
	cam := cameras.NewStandardCameraOrthographic(72, 8, 720, 80, matrix.Vec3{32, 0, 5})
	focus := func(x float32) { cam.SetPositionAndLookAt(matrix.Vec3{x, 0, 5}, matrix.Vec3{x, 0, 0}) }
	focus(32)
	h.Cameras.Primary.ChangeCamera(cam)
	target, err := h.RenderTargets.Create(rendering.RenderTargetOptions{Name: "tile-streaming", Width: 720, Height: 80, Depth: true, ColorFormat: gpu_types.FormatR8g8b8a8Unorm})
	must(err)
	_, err = h.RenderViews.Create(rendering.RenderViewOptions{Name: target.Name(), Target: target, Camera: cam, LayerMask: rendering.RenderLayerWorld, Clear: true})
	must(err)
	parent, e := h.NewEntity(), h.NewEntity()
	e.SetParent(parent)
	g := grid.GridEntityData{CellSize: matrix.Vec2{1, 1}, Origin: matrix.Vec2{0, -.5}}
	g.Init(parent, h)
	cells := tilemap.Cells{}
	const distant = 16000
	add := func(x int) { cells[tilemap.Coord{X: x}] = tilemap.Cell{X: x, Tile: "base"} }
	for i := range 256 {
		add(distant + i*128)
	}
	add(-1)
	add(31)
	add(36)
	raw, err := cells.Encode()
	must(err)
	d := grid.LayerEntityData{Stream: true, Tileset: content_id.Sprite(doc.ContentID), Visible: true, Cells: raw}
	d.Init(e, h)
	l := grid.LayerFor(e)
	check(l != nil, "layer unavailable")
	far := tilemap.Coord{X: distant}
	projections := []string{"isometric", "diamond", "staggered", "hexagonal"}
	var projected func(int)
	projected = func(i int) {
		if i == len(projections) {
			l.Close()
			check(l.Stats() == (grid.StreamStats{}), "streaming resources survived Close")
			ed.cleanup()
			fmt.Println("tile-streaming passed")
			os.Exit(0)
			return
		}
		g.Projection = projections[i]
		near := tilemap.Coord{X: -32, Y: 31}
		center := func(p tilemap.Coord) {
			q := g.Center(p)
			cam.SetPositionAndLookAt(matrix.Vec3{q[0], q[1], 5}, matrix.Vec3{q[0], q[1], 0})
		}
		center(near)
		d.Cells = `[{"x":-32,"y":31,"tile":"joined"},{"x":16000,"y":0,"tile":"base"}]`
		must(l.Refresh(g, d))
		check(l.Resident(near.Chunk()) && !l.Resident(far.Chunk()), g.Projection+" initial pages")
		must(l.SetCell(tilemap.Cell{X: distant, Tile: "joined"}))
		center(far)
		h.RunAfterFrames(5, func() {
			check(l.Resident(far.Chunk()) && !l.Resident(near.Chunk()), g.Projection+" streamed pages")
			c := captureTemporalPane(h, target).RGBAAt(360, 40)
			check(int(c.G) > int(c.R)+60, g.Projection+" streamed artwork")
			projected(i + 1)
		})
	}
	var verify func(int)
	verify = func(step int) {
		stats := l.Stats()
		fmt.Printf("stream step %d %+v\n", step, stats)
		pixels := captureTemporalPane(h, target)
		green := func(x int) bool { c := pixels.RGBAAt(x, 40); return int(c.G) > int(c.R)+60 }
		switch step {
		case 0:
			check(stats.Chunks == 259 && stats.Resident == 3 && stats.Rebuilt == 3 && stats.EncodedBytes == 259*8, stats)
			check(!l.Resident(far.Chunk()), "far chunk loaded early")
			before := l.Drawings()
			delta, issues, err := authoring.ResolveTerrain(doc, cells, []tilemap.Coord{{X: 32}}, "path", 1, g)
			must(err)
			check(len(issues) == 0 && len(delta) == 2 && delta[tilemap.Coord{X: 31}].Tile == "joined", delta)
			must(l.SetCells(delta))
			check(l.Stats().Rebuilt == stats.Rebuilt+2, "dirty neighbor pages")
			check(before[0].Mesh == l.Drawings()[0].Mesh, "unrelated batch replaced")
			must(l.SetCell(tilemap.Cell{X: distant, Tile: "joined"}))
			check(l.Stats().Rebuilt == 5 && !l.Resident(far.Chunk()), "offscreen write built a mesh")
			nav, ok := l.Navigation(far)
			check(ok && nav.Tag == "path" && nav.Cost == .5, "cold navigation")
			check(l.SetCells(tilemap.Cells{far: {X: distant, Tile: "missing"}}) != nil, "invalid cold edit")
		case 1:
			check(green(355), "resident neighbor did not update")
			focus(distant + .5)
		case 2:
			check(stats.Resident == 1 && stats.Loaded == 4 && stats.Evicted == 3 && stats.Rebuilt == 6 && l.Resident(far.Chunk()), stats)
			check(green(360), "offscreen edit missing after streaming")
			saved, err := tilemap.Decode(l.Settings().Cells)
			must(err)
			check(len(saved) == 260 && saved[far].Tile == "joined", "cold data lost")
			// Move the parent without moving the camera. The chunk set must
			// update on the same transform as the mesh and inverse query.
			parent.Transform.SetPosition(matrix.Vec3{distant + .5 - 32, 0, 0})
		case 3:
			check(stats.Resident == 3 && stats.Loaded == 7 && stats.Evicted == 4 && stats.Rebuilt == 9, stats)
			check(green(355), "edited neighbor missing on re-entry")
			l.SetIsolatedOut(true)
		case 4:
			check(stats.Resident == 0 && stats.MeshBytes == 0 && stats.Evicted == 7, stats)
			l.SetIsolatedOut(false)
		case 5:
			check(stats.Resident == 3 && green(355), "restoring isolation")
			parent.Transform.SetPosition(matrix.Vec3{})
			h.RunAfterFrames(2, func() { projected(0) })
			return
		}
		h.RunAfterFrames(5, func() { verify(step + 1) })
	}
	h.RunAfterFrames(5, func() { verify(0) })
}
