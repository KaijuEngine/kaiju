package visual2d

import (
	"reflect"
	"testing"

	"kaijuengine.com/matrix"
)

func TestTileRoundTripAndValidation(t *testing.T) {
	d, err := DecodeSprite([]byte(spriteFixture), "sheet")
	if err != nil {
		t.Fatal(err)
	}
	size := matrix.Vec2i{128, 64}
	d.Tiles = []Tile{{ID: "arch", Name: "Stone arch", Region: "idle", Offset: matrix.Vec2{2, -4}, Pivot: matrix.Vec2{16, 8}, AllowRotate: true, AllowFlipY: true, Metadata: map[string]string{"surface": "stone"}, Collision: "ledge"}}
	d.Clips = []FrameClip{{ID: "loop", Name: "Loop", FPS: 8, Frames: []ClipFrame{{Region: "idle", Hold: 1}}}}
	d.Tiles[0].Terrain = "castle"
	d.Tiles[0].Neighbors = map[string]string{"SW": "sand", "N": "same"}
	d.Tiles[0].Weight = 7
	d.Tiles[0].Clip = "loop"
	b, err := d.RuntimeBytes(size)
	if err != nil {
		t.Fatal(err)
	}
	disk, err := DecodeSprite(b, "sheet")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := disk.Tile("Stone arch"); ok {
		t.Fatal("tile name resolved as an ID")
	}
	tile, ok := disk.Tile("arch")
	if !ok || !reflect.DeepEqual(tile, d.Tiles[0]) {
		t.Fatal(tile)
	}
	if !tile.Allows(0, false, false) || !tile.Allows(3, false, true) || tile.Allows(1, true, false) || tile.Allows(4, false, false) || tile.Allows(-1, false, false) {
		t.Fatal("transform permissions")
	}
	if p := tile.Point(matrix.Vec2{18, 12}, 1, false, true); p != (matrix.Vec2{6, -2}) {
		t.Fatal(p)
	}
	clone := disk.Clone()
	clone.Tiles[0].Neighbors["N"] = "empty"
	if disk.Tiles[0].Neighbors["N"] != "same" {
		t.Fatal("shared neighbor rules")
	}
	clone.Tiles[0].Metadata["surface"] = "sand"
	if disk.Tiles[0].Metadata["surface"] != "stone" {
		t.Fatal("clone shared mutable metadata")
	}
	for _, edit := range []func(*Tile){
		func(t *Tile) { t.Name = " " },
		func(t *Tile) { t.ID = "bad/key" },
		func(t *Tile) { t.Region = "missing" },
		func(t *Tile) { t.Collision = "path/file" },
		func(t *Tile) { t.Metadata[""] = "empty" },
		func(t *Tile) { t.Neighbors["R"] = "same" },
		func(t *Tile) { t.Neighbors["E"] = "" },
		func(t *Tile) { t.Terrain = "same" },
		func(t *Tile) { t.Terrain = "" },
		func(t *Tile) { t.Weight = -1 },
		func(t *Tile) { t.Clip = "missing" },
	} {
		copy := d.Clone()
		edit(&copy.Tiles[0])
		if err := copy.Validate(size); err == nil {
			t.Errorf("accepted %+v", copy.Tiles)
		}
	}
	d.Tiles = append(d.Tiles, d.Tiles[0])
	if err := d.Validate(size); err == nil {
		t.Fatal("duplicate tile ID")
	}
}
