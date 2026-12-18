package visual2d

import (
	"kaijuengine.com/engine/systems/shape2d"
	"kaijuengine.com/matrix"
	"testing"
)

func TestTileShapeValidationAndClone(t *testing.T) {
	d, err := DecodeSprite([]byte(spriteFixture), "sheet")
	if err != nil {
		t.Fatal(err)
	}
	shape := shape2d.Shape{Kind: "polygon", Points: []matrix.Vec2{{-.5, -.5}, {.5, -.5}, {.5, .5}}}
	d.TileShapes = map[string]shape2d.Shape{"ramp": shape}
	d.Tiles = []Tile{{ID: "stone", Name: "Stone", Region: "idle", Collision: "ramp"}}
	copy := d.Clone()
	copy.TileShapes["ramp"].Points[0][0] = -.25
	delete(copy.TileShapes, "ramp")
	raw, err := d.RuntimeBytes(matrix.Vec2i{128, 64})
	if err != nil {
		t.Fatal(err)
	}
	saved, err := DecodeSprite(raw, "sheet")
	if err != nil || saved.TileShapes["ramp"].Points[0][0] != -.5 || saved.Tiles[0].Collision != "ramp" {
		t.Fatal("mutated source", err)
	}
	for key, bad := range map[string]shape2d.Shape{
		"solid": shape, "": shape, "outside": {Kind: "circle", Center: matrix.Vec2{0, .25}, Radius: .3}, "empty": {Kind: "edge"},
	} {
		d.TileShapes = map[string]shape2d.Shape{key: bad}
		if err := d.Validate(matrix.Vec2i{128, 64}); err == nil {
			t.Fatalf("accepted invalid tile shape %q", key)
		}
	}
}
