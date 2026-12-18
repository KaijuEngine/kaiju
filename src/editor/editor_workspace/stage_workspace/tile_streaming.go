package stage_workspace

import (
	"fmt"

	"kaijuengine.com/editor/editor_stage_manager/data_binding_renderer"
	"kaijuengine.com/editor/editor_stage_manager/editor_stage_view"
	"kaijuengine.com/engine/systems/tilemap"
	"kaijuengine.com/matrix"
)

func (t *tilePainter) toggleChunks() {
	t.state.chunks = !t.state.chunks
	t.syncPalette()
}

func (t *tilePainter) toggleSolo() {
	t.state.solo = !t.state.solo
	t.syncPalette()
}

func (t *tilePainter) syncStreamingButtons() {
	c := &t.w.contentUI
	if t.state.chunks {
		c.doc.SetElementClassesWithoutApply(c.element("tileChunks"), "active")
	}
	if t.state.solo {
		c.doc.SetElementClassesWithoutApply(c.element("tileSolo"), "active")
		data_binding_renderer.IsolateTileLayer(t.w.stageView.Manager(), t.e)
	} else {
		t.stopStreaming()
	}
}
func (t *tilePainter) stopStreaming() {
	data_binding_renderer.IsolateTileLayer(t.w.stageView.Manager(), nil)
}

func chunkBounds(k tilemap.Coord) (tilemap.Coord, tilemap.Coord) {
	const n = tilemap.ChunkSize
	x, y := k.X*n, k.Y*n
	return tilemap.Coord{X: x, Y: y}, tilemap.Coord{X: x + n - 1, Y: y + n - 1}
}

func (t *tilePainter) paintChunks(v *editor_stage_view.StageView, at tilemap.Coord) {
	if !t.state.chunks {
		return
	}
	current := at.Chunk()
	// Limit helper geometry on zoomed-out maps. Mark occupied resident
	// pages in green and the hovered chunk in gold, including empty space.
	for y := -2; y <= 2; y++ {
		for x := -2; x <= 2; x++ {
			key := tilemap.Coord{X: current.X + x, Y: current.Y + y}
			if key == current {
				continue
			}
			a, b := chunkBounds(key)
			if !a.Valid() && !b.Valid() {
				continue
			}
			color := matrix.Color{.60, .69, .75, .54}
			if data_binding_renderer.TileResident(t.e, key) {
				color = matrix.Color{.2, 1, .6, .85}
			}
			t.outline(v, a, b, color)
		}
	}
	from, to := chunkBounds(current)
	t.outline(v, from, to, matrix.Color{1, .65, .07, 1})
	s := data_binding_renderer.TileStats(t.e)
	msg := fmt.Sprintf("Chunk (%d, %d)   %d / %d resident   %d builds   %.1f KiB mesh", current.X, current.Y, s.Resident, s.Chunks, s.Rebuilt, float64(s.MeshBytes)/1024)
	scale := t.w.Host.Window.UIScale()
	t.w.tileUI.overlay.Label(matrix.Vec2{12, 42}.Scale(scale), msg, matrix.ColorWhite())
	if c, ok := t.cells[at]; ok {
		tile, _ := t.doc.Tile(c.Tile)
		nav := tilemap.NavigationFor(tile)
		value := fmt.Sprintf("cost %g", nav.Cost)
		if nav.Blocked {
			value = "blocked"
		}
		t.w.tileUI.overlay.Label(matrix.Vec2{12, 72}.Scale(scale), "Navigation   "+nav.Tag+"   "+value, matrix.ColorWhite())
	}
}
