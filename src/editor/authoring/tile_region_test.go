package authoring

import (
	"kaijuengine.com/engine/systems/tilemap"
	"kaijuengine.com/engine/systems/visual2d"
	"testing"
)

func TestLargeTileRegion(t *testing.T) {
	doc := visual2d.SpriteDocument{Tiles: []visual2d.Tile{{ID: "grass"}}}
	cells := tilemap.Cells{}
	edit := TileEdit{Tool: "rectangle", From: tilemap.Coord{X: 256, Y: 255}, To: tilemap.Coord{X: -256, Y: -256}, Stamp: []tilemap.Cell{{Tile: "grass"}}}
	changes, err := PaintTiles(cells, doc, edit)
	if err != nil || len(changes) != 513*512 || len(cells) != len(changes) {
		t.Fatalf("large rectangle %v %d", err, len(changes))
	}
	if changes[0].After.Coord() != edit.To || changes[len(changes)-1].After.Coord() != edit.From {
		t.Fatal("change order")
	}
	edit.To.X = -tilemap.MaxCoordinate
	edit.From.X = tilemap.MaxCoordinate
	if _, err = PaintTiles(cells, doc, edit); err == nil || len(cells) != len(changes) {
		t.Fatal("oversized edit was not atomic")
	}
	edit.Tool = "clear"
	edit.From.Y = 0
	edit.To.Y = 0
	delta, err := PaintTiles(cells, doc, edit)
	if err != nil || len(delta) != 513 || len(cells) != 513*511 {
		t.Fatalf("sparse clear %v %d", err, len(delta))
	}
	for i, c := range delta {
		if c.After.Tile != "" || c.Before.X != i-256 || c.Before.Tile != "grass" {
			t.Fatal(c)
		}
	}
}
