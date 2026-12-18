package tilemap

import (
	"maps"
	"testing"

	"kaijuengine.com/engine/systems/visual2d"
)

func TestSparseCells(t *testing.T) {
	const raw = `[{"x":1,"y":-33,"tile":"blue","rotation":90},{"x":-32,"y":-1,"tile":"red"},{"x":-1,"y":-1,"tile":"red","flipX":true},{"x":1048575,"y":3,"tile":"red"}]`
	cells, err := Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	chunks := cells.Chunks()
	if len(chunks) != 3 || len(chunks[Coord{-1, -1}]) != 2 || chunks[Coord{0, -2}][Coord{1, -33}].Tile != "blue" {
		t.Fatal(chunks)
	}
	var flat = make(Cells)
	for _, group := range chunks {
		maps.Copy(flat, group)
	}
	encoded, err := flat.Encode()
	if err != nil || encoded != raw {
		t.Fatal(encoded, err)
	}
	doc := visual2d.SpriteDocument{Tiles: []visual2d.Tile{{ID: "blue", AllowRotate: true}, {ID: "red", AllowFlipX: true}}}
	if err := cells.Validate(doc); err != nil {
		t.Fatal(err)
	}
	doc.Tiles[0].AllowRotate = false
	if cells.Validate(doc) == nil {
		t.Error("unsupported rotation")
	}
	doc.Tiles[0].AllowRotate = true
	doc.Tiles[1].ID = "missing"
	if cells.Validate(doc) == nil {
		t.Error("stale tile")
	}
}

func TestRejectedCells(t *testing.T) {
	for _, bad := range []string{"null", "[", "{}", "[] extra", `[{"tile":"same"},{"tile":"again"}]`, `[{"tile":"red","flip":true}]`, `[{"x":1048576,"tile":"red"}]`, `[{"y":-1048576,"tile":"red"}]`, `[{"tile":"red","rotation":360}]`, `[{"tile":"red","rotation":45}]`, `[{}]`} {
		if _, err := Decode(bad); err == nil {
			t.Error("accepted", bad)
		}
	}
	if _, err := (Cells{{1, 2}: Cell{Tile: "red"}}).Encode(); err == nil {
		t.Error("mismatched coordinate")
	}
}
