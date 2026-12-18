package authoring

import (
	"kaijuengine.com/engine/systems/tilemap"
	grid "kaijuengine.com/engine_entity_data/engine_entity_data_tilemap"
	"maps"
	"testing"
)

func TestTileAreaBrushes(t *testing.T) {
	apply := func(cells tilemap.Cells, b TileEdit) int {
		t.Helper()
		changes, err := PaintTiles(cells, testPalette(), b)
		if err != nil {
			t.Fatal(err)
		}
		return len(changes)
	}
	b := TileEdit{Tool: "ellipse", From: tileAt(2, 2), To: tileAt(-2, -2), Stamp: []tilemap.Cell{{Tile: "red"}}}
	cells := tilemap.Cells{}
	if apply(cells, b) != 21 || cells[tileAt(-2, 2)].Tile != "" {
		t.Fatal(cells)
	}
	b.Tool = "replace"
	b.Path = []tilemap.Coord{{}}
	b.Stamp[0].Tile = "blue"
	if apply(cells, b) != 21 || cells[tileAt(1, 1)].Tile != "blue" {
		t.Fatal(cells)
	}
	b.Tool = "line"
	b.Stamp[0].Tile = "red"
	if apply(cells, b) != 5 || cells[tileAt(0, 0)].Tile != "red" {
		t.Fatal(cells)
	}
	b.Tool = "pattern"
	b.Stamp = append(b.Stamp, tilemap.Cell{X: 2, Tile: "blue"})
	b.Path = nil
	apply(cells, b)
	if cells[tileAt(-1, -1)].Tile != "red" || cells[tileAt(0, -1)].Tile != "blue" || cells[tileAt(1, -1)].Tile != "red" {
		t.Fatal("sparse pattern overwrote a hole", cells)
	}
	b.Rotation = 90
	apply(cells, b)
	if cells[tileAt(0, -2)].Tile != "blue" || cells[tileAt(0, 0)].Rotation != 90 {
		t.Fatal("rotated pattern", cells)
	}
}

func TestTileScatterSeed(t *testing.T) {
	a, b := tilemap.Cells{}, tilemap.Cells{}
	edit := TileEdit{Tool: "scatter", From: tileAt(-65, -3), To: tileAt(64, 3), Stamp: []tilemap.Cell{{Tile: "red"}, {Tile: "blue", X: 1}}, Seed: 117, Density: 30}
	paint := func(m tilemap.Cells) {
		t.Helper()
		if _, err := PaintTiles(m, testPalette(), edit); err != nil {
			t.Fatal(err)
		}
	}
	paint(a)
	edit.To.X = -1
	paint(b)
	edit.From.X = 0
	edit.To.X = 64
	paint(b)
	if len(a) < 200 || len(a) > 350 || !maps.Equal(a, b) {
		t.Fatal("scatter split", len(a), len(b))
	}
	edit.Seed++
	paint(b)
	if maps.Equal(a, b) {
		t.Fatal("seed ignored")
	}
	edit.Density = 101
	if _, err := PaintTiles(a, testPalette(), edit); err == nil {
		t.Fatal("invalid density")
	}
}
func TestTileConnectedMask(t *testing.T) {
	cells := tilemap.Cells{}
	for _, p := range []tilemap.Coord{{}, {X: 1}, {X: 2}, {Y: 1}, {Y: 2}, {X: 2, Y: 2}} {
		cells[p] = tilemap.Cell{X: p.X, Y: p.Y, Tile: "red"}
	}
	mask, lo, hi, err := ConnectedTiles(cells, grid.GridEntityData{}, tileAt(1, 0))
	if err != nil || len(mask) != 5 || lo != tileAt(0, 0) || hi != tileAt(2, 2) {
		t.Fatal(mask, lo, hi, err)
	}
	edit := TileEdit{Tool: "move", Mask: mask, From: lo, To: hi, Path: []tilemap.Coord{{X: 10}}}
	delta, err := PaintTiles(cells, testPalette(), edit)
	if err != nil || len(delta) != 10 || cells[tileAt(2, 2)].Tile != "red" || cells[tileAt(12, 2)].Tile != "" {
		t.Fatal(cells, err)
	}
	if _, _, _, err := ConnectedTiles(cells, grid.GridEntityData{}, lo); err == nil {
		t.Fatal("unbounded empty selection")
	}
}
