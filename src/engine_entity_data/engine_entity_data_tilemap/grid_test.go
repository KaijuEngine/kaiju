package engine_entity_data_tilemap

import (
	"testing"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/engine/systems/tilemap"
	"kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

func testPalette() visual2d.SpriteDocument {
	return visual2d.SpriteDocument{PixelsPerUnit: 8,
		Regions: []visual2d.Region{{ID: "r", Frame: visual2d.Frame{Source: matrix.Vec4i{8, 0, 8, 8}, Size: matrix.Vec2i{8, 8}}}},
		Tiles:   []visual2d.Tile{{ID: "t", Region: "r", Pivot: matrix.Vec2{4, 4}, AllowRotate: true, AllowFlipX: true, AllowFlipY: true}}}
}

func TestGridTransforms(t *testing.T) {
	g := GridEntityData{Origin: matrix.Vec2{5, -3}, CellSize: matrix.Vec2{2, 4}}
	if g.Validate() != nil || (GridEntityData{}).Validate() == nil {
		t.Fatal(g)
	}
	p := tilemap.Coord{X: -3, Y: 4}
	if g.Local(p) != (matrix.Vec2{-1, 13}) || g.Cell(g.Local(p)) != p {
		t.Fatal(g.Local(p))
	}
	world := matrix.Mat4Identity()
	world.Scale(matrix.Vec3{2, 3, 1})
	world.Rotate(matrix.Vec3{0, 0, 90})
	world.Translate(matrix.Vec3{-100, 21, 2})
	center := world.TransformPoint(matrix.Vec3{0, 15, 0})
	ray := geometry.Ray{Origin: center.Add(matrix.Vec3{0, 0, 8}), Direction: matrix.Vec3{0, 0, -1}}
	if got, ok := g.RayCell(world, ray); !ok || got != p {
		t.Fatal(got, ok)
	}
	ray.Direction[2] = 1
	if _, ok := g.RayCell(world, ray); ok {
		t.Fatal("ray hit from behind")
	}
	ray.Direction = matrix.Vec3{1, 0, 0}
	if _, ok := g.RayCell(world, ray); ok {
		t.Fatal("parallel ray hit")
	}
}

func TestTileGeometry(t *testing.T) {
	g := GridEntityData{CellSize: matrix.Vec2{1, 1}}
	doc := testPalette()
	doc.Tiles[0].Pivot = matrix.Vec2{0, 2}
	doc.Tiles[0].Offset = matrix.Vec2{4, -2}
	for _, rotation := range []int{0, 90, 180, 270} {
		cells := tilemap.Cells{{X: -1}: {X: -1, Tile: "t", Rotation: rotation, FlipX: true}}
		v, indices, err := g.Geometry(doc, matrix.Vec2i{16, 8}, cells, matrix.ColorWhite())
		if err != nil || len(v) != 4 || len(indices) != 6 {
			t.Fatal(v, indices, err)
		}
		lo, hi, ok := g.Bounds(doc, cells)
		if !ok {
			t.Fatal("missing tile bounds")
		}
		for _, vertex := range v {
			if vertex.UV0[0] < .5 || vertex.UV0[0] > 1 || vertex.Tangent[2] != -.5 {
				t.Fatal("atlas bleed", vertex)
			}
			pixel := matrix.Vec2{vertex.UV0[0]*16 - 8, vertex.UV0[1] * 8}
			offset := doc.Tiles[0].Point(pixel, rotation/90, true, false)
			want := matrix.Vec3{-.5 + offset[0]/8, .5 - offset[1]/8, 0}
			if vertex.Position != want {
				t.Fatal(rotation, pixel, want, vertex.Position)
			}
			for i := range 2 {
				if want[i] != lo[i] && want[i] != hi[i] {
					t.Fatal(want, lo, hi)
				}
			}
		}
	}
}

func TestChunkTransparentOrder(t *testing.T) {
	g := GridEntityData{CellSize: matrix.Vec2{1, 1}}
	doc := testPalette()
	if g.needsRows(doc) {
		t.Fatal("non-overlapping palette should batch full chunks")
	}
	doc.PixelsPerUnit = 4
	rows := g.needsRows(doc)
	if !rows {
		t.Fatal("overlap across chunk boundaries")
	}
	d := LayerEntityData{}
	first := d.DrawOrder("layer", batchKey(tilemap.Coord{X: 32, Y: 1}, rows))
	next := d.DrawOrder("layer", batchKey(tilemap.Coord{X: 31, Y: 2}, rows))
	if rendering.CompareDrawOrder(&first, &next) >= 0 {
		t.Fatal(first, next)
	}
}
