package authoring

import (
	"maps"
	"testing"

	"kaijuengine.com/engine/systems/tilemap"
	"kaijuengine.com/engine/systems/visual2d"
)

func tileAt(x, y int) tilemap.Coord { return tilemap.Coord{X: x, Y: y} }
func testPalette() visual2d.SpriteDocument {
	return visual2d.SpriteDocument{Tiles: []visual2d.Tile{
		{ID: "red", AllowRotate: true, AllowFlipX: true, AllowFlipY: true},
		{ID: "blue", AllowRotate: true, AllowFlipX: true, AllowFlipY: true},
		{ID: "fixed"},
	}}
}
func TestTileStrokeFastDragAndOverlap(t *testing.T) {
	cells := tilemap.Cells{}
	brush := TileEdit{Tool: "brush", Path: []tilemap.Coord{tileAt(-33, -32), tileAt(34, -32), tileAt(0, -32), tileAt(0, 33)}, Stamp: []tilemap.Cell{{Tile: "red"}}}
	changed, err := PaintTiles(cells, testPalette(), brush)
	if err != nil || len(changed) != 133 || len(cells) != 133 {
		t.Fatal(len(changed), len(cells), err)
	}
	for x := -33; x <= 34; x++ {
		if cells[tileAt(x, -32)].Tile != "red" {
			t.Fatal("hole in brush", x)
		}
	}
	for y := -32; y <= 33; y++ {
		if cells[tileAt(0, y)].Tile != "red" {
			t.Fatal("hole in brush", y)
		}
	}
	if changes, err := PaintTiles(cells, testPalette(), brush); err != nil || len(changes) != 0 {
		t.Fatal("repaint was not a no-op", err)
	}
	// A single delta per position suffices to reverse a self-intersecting drag.
	for _, c := range changed {
		if c.Before.Tile != "" || c.Before.Coord() != c.After.Coord() {
			t.Fatal(c)
		}
		delete(cells, c.Before.Coord())
	}
	if len(cells) > 0 {
		t.Fatal("undo residue")
	}
	brush.Path = []tilemap.Coord{tileAt(42, 40), tileAt(-27, -39)}
	if _, err = PaintTiles(cells, testPalette(), brush); err != nil || len(cells) != 80 {
		t.Fatal(len(cells), err)
	}
	brush.Tool = "erase"
	if _, err = PaintTiles(cells, testPalette(), brush); err != nil || len(cells) != 0 {
		t.Fatal(len(cells), err)
	}
}
func TestTilePaintingBoundedFillAndRejection(t *testing.T) {
	cells := tilemap.Cells{}
	edit := TileEdit{Tool: "rectangle", From: tileAt(1, 3), To: tileAt(0, -2), Stamp: []tilemap.Cell{{Tile: "fixed"}}}
	delta, err := PaintTiles(cells, testPalette(), edit)
	if err != nil || len(delta) != 12 {
		t.Fatal(len(delta), err)
	}
	edit = TileEdit{Tool: "fill", From: tileAt(-2, -1), To: tileAt(3, 2), Path: []tilemap.Coord{tileAt(-1, 2)}, Stamp: []tilemap.Cell{{Tile: "blue"}}}
	delta, err = PaintTiles(cells, testPalette(), edit)
	if err != nil || len(delta) != 8 || cells[tileAt(2, 1)].Tile != "" || cells[tileAt(1, 1)].Tile != "fixed" {
		t.Fatal(delta, err)
	}
	before := maps.Clone(cells)
	for _, bad := range []TileEdit{
		{Tool: "brush", Stamp: []tilemap.Cell{{Tile: "unknown"}}, Path: edit.Path},
		{Tool: "brush", Stamp: []tilemap.Cell{{Tile: "red"}, {Tile: "fixed", X: 1}}, Rotation: 90, Path: edit.Path},
		{Tool: "brush", Stamp: edit.Stamp, Path: []tilemap.Coord{tileAt(0, 0), tileAt(tilemap.MaxCoordinate+1, 0)}},
		{Tool: "fill", From: tileAt(-2000, -2000), To: tileAt(2000, 2000), Path: edit.Path, Stamp: edit.Stamp},
		{Tool: "fill", From: tileAt(1, 1), To: tileAt(2, 2), Path: edit.Path, Stamp: edit.Stamp},
		{Tool: "move", From: tileAt(0, 0), To: tileAt(1, 2), Path: []tilemap.Coord{tileAt(tilemap.MaxCoordinate, 0)}},
		{Tool: "paste", Stamp: []tilemap.Cell{{Tile: "red"}, {Tile: "blue"}}, Path: edit.Path},
		{Tool: "move", From: tileAt(100, 100), To: tileAt(101, 101), Path: edit.Path, Rotation: 45},
		{Tool: "brush", Stamp: edit.Stamp, Path: []tilemap.Coord{tileAt(-tilemap.MaxCoordinate, 0), tileAt(tilemap.MaxCoordinate, 0)}},
		{Tool: "brush", Stamp: []tilemap.Cell{{Tile: "blue"}, {Tile: "blue", X: 1}}, Path: []tilemap.Coord{tileAt(0, 0), tileAt(0, maxTileWrites/2)}},
		{Tool: "erase", Path: []tilemap.Coord{tileAt(0, 0), tileAt(0, -maxTileWrites)}},
	} {
		if _, err = PaintTiles(cells, testPalette(), bad); err == nil || !maps.Equal(before, cells) {
			t.Fatal("partial or invalid edit", bad, err)
		}
	}
}
func TestTileMoveDuplicateCopyPaste(t *testing.T) {
	cells := tilemap.Cells{}
	pair := []tilemap.Cell{{Tile: "red"}, {X: 1, Tile: "blue", Rotation: 90, FlipY: true}}
	apply := func(edit TileEdit) []TileChange {
		t.Helper()
		delta, err := PaintTiles(cells, testPalette(), edit)
		if err != nil {
			t.Fatal(err)
		}
		return delta
	}
	apply(TileEdit{Tool: "brush", Stamp: pair, Path: []tilemap.Coord{tileAt(-1, 0)}})
	m := TileEdit{Tool: "move", From: tileAt(0, 0), To: tileAt(-1, 0), Path: []tilemap.Coord{tileAt(0, 0)}}
	if len(apply(m)) != 3 || len(cells) != 2 || cells[tileAt(0, 0)].Tile != "red" || cells[tileAt(1, 0)].Tile != "blue" {
		t.Fatal(cells)
	}
	m.Tool = "duplicate"
	m.From = tileAt(0, 0)
	m.To = tileAt(1, 0)
	m.Path[0] = tileAt(31, -32)
	if len(apply(m)) != 2 || len(cells) != 4 {
		t.Fatal(cells)
	}
	copy, err := CopyTiles(cells, tileAt(32, -32), tileAt(31, -32))
	if err != nil || len(copy) != 2 || copy[1] != pair[1] {
		t.Fatal(copy, err)
	}
	paste := TileEdit{Tool: "paste", Path: []tilemap.Coord{tileAt(-7, -3)}, Rotation: 90, FlipX: true, Stamp: copy}
	ghost, err := TileStamp(paste, paste.Path[0])
	if err != nil || len(ghost) != 2 {
		t.Fatal(err)
	}
	apply(paste)
	second := cells[tileAt(-7, -2)]
	if second != ghost[1] || second.Tile != "blue" || second.Rotation != 0 || !second.FlipX || !second.FlipY || copy[1] != pair[1] {
		t.Fatal(second, copy)
	}
}
