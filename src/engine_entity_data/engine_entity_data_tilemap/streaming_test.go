package engine_entity_data_tilemap

import (
	"maps"
	"testing"

	"kaijuengine.com/engine/systems/tilemap"
	"kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/matrix"
)

// No host is needed to exercise cold pages. An accidental mesh build would
// access the missing renderer and fail this fixture.
func dormantLayer() *Layer {
	doc := visual2d.SpriteDocument{PixelsPerUnit: 16, Regions: []visual2d.Region{{
		ID: "r", Frame: visual2d.Frame{Source: matrix.Vec4i{0, 0, 16, 16}, Size: matrix.Vec2i{16, 16}},
	}}, Tiles: []visual2d.Tile{
		{ID: "a", Region: "r", Pivot: matrix.Vec2{8, 8}, AllowRotate: true, AllowFlipX: true, AllowFlipY: true},
		{ID: "b", Region: "r", Pivot: matrix.Vec2{8, 8}, Metadata: map[string]string{"navigation": "water", "cost": "-1"}},
	}}
	return &Layer{doc: doc, grid: GridEntityData{CellSize: matrix.Vec2{1, 1}}, settings: LayerEntityData{Stream: true}, pages: map[tilemap.Coord]*chunkPage{}}
}

func TestStreamedColdPages(t *testing.T) {
	l := dormantLayer()
	original := tilemap.Cells{}
	for _, x := range []int{-tilemap.MaxCoordinate, -33, -32, -1, 0, 31, 32, tilemap.MaxCoordinate} {
		for _, y := range []int{-33, -1, 0, 31, 32} {
			c := tilemap.Cell{X: x, Y: y, Tile: "a", Rotation: ((x + y) & 3) * 90, FlipX: x < 0, FlipY: y < 0}
			original[c.Coord()] = c
		}
	}
	if err := l.ReplaceCells(original); err != nil {
		t.Fatal(err)
	}
	if !maps.Equal(l.Cells(), original) {
		t.Fatal("packed map did not round trip")
	}
	for p, c := range original {
		if got, ok := l.Cell(p); !ok || got != c {
			t.Fatal(p, got, c)
		}
	}
	before := l.Stats()
	if before.Rebuilt != 0 || before.Resident != 0 || before.MeshBytes != 0 || before.EncodedBytes != len(original)*8 || before.Chunks != len(original.Chunks()) {
		t.Fatal(before)
	}
	preserved := l.pages[tilemap.Coord{X: 1}]
	changes := tilemap.Cells{{X: -1}: {X: -1}, {X: 1}: {X: 1, Tile: "b"}}
	if err := l.SetCells(changes); err != nil {
		t.Fatal(err)
	}
	if preserved != l.pages[tilemap.Coord{X: 1}] {
		t.Fatal("unaffected chunk replaced")
	}
	if _, ok := l.Cell(tilemap.Coord{X: -1}); ok {
		t.Fatal("cold deletion lost")
	}
	if nav, ok := l.Navigation(tilemap.Coord{X: 1}); !ok || !nav.Blocked || nav.Tag != "water" {
		t.Fatal(nav)
	}
	if l.Stats() != before {
		t.Fatal("offscreen writes materialized meshes", l.Stats())
	}
	expected := l.Cells()
	changes[tilemap.Coord{X: 33}] = tilemap.Cell{X: 33, Tile: "no-such-tile"}
	changes[tilemap.Coord{X: 1}] = tilemap.Cell{X: 1, Tile: "a"}
	if err := l.SetCells(changes); err == nil || !maps.Equal(expected, l.Cells()) {
		t.Fatal("invalid patch touched cold storage")
	}
	saved, err := tilemap.Decode(l.Settings().Cells)
	if err != nil || !maps.Equal(saved, expected) {
		t.Fatal("streaming serialization mismatch", err)
	}
}

func TestProjectedBatchesRemainOrderedAcrossStreamBoundaries(t *testing.T) {
	cells := tilemap.Cells{}
	for x := -33; x <= 33; x++ {
		for y := -33; y <= 33; y++ {
			c := tilemap.Cell{X: x, Y: y, Tile: "a"}
			cells[c.Coord()] = c
		}
	}
	for _, test := range []struct{ projection, orientation string }{
		{"orthogonal", ""}, {"isometric", "right"}, {"isometric", "left"}, {"diamond", "right"}, {"diamond", "left"},
		{"staggered", "rows"}, {"staggered", "columns"}, {"hexagonal", "flat"}, {"hexagonal", "pointy"},
	} {
		g := GridEntityData{CellSize: matrix.Vec2{1, 1}, Projection: test.projection, Orientation: test.orientation}
		owners := make(map[tilemap.Coord]tilemap.Coord)
		var last int
		for i, p := range g.Sorted(cells) {
			key := g.BatchKey(p, true)
			if prev, ok := owners[key]; ok && prev != p.Chunk() {
				t.Fatalf("%+v: page eviction would orphan batch %v", test, key)
			}
			owners[key] = p.Chunk()
			part := g.DrawOrder(LayerEntityData{}, "", key).Part
			if i > 0 && part < last {
				t.Fatalf("%+v: page order discontinuity at %v", test, p)
			}
			last = part
		}
	}
}

func TestPackedMergeDeletesAndNoops(t *testing.T) {
	l := dormantLayer()
	changes := tilemap.Cells{}
	for x := range 32 {
		changes[tilemap.Coord{X: x}] = tilemap.Cell{X: x, Tile: "a"}
	}
	if err := l.SetCells(changes); err != nil {
		t.Fatal(err)
	}
	old := l.pages[tilemap.Coord{}]
	if err := l.SetCells(changes); err != nil || old != l.pages[tilemap.Coord{}] {
		t.Fatal("unchanged page lost", err)
	}
	for p, c := range changes {
		c.Tile = ""
		changes[p] = c
	}
	if err := l.SetCells(changes); err != nil || len(l.pages) != 0 {
		t.Fatal("empty chunk retained", err)
	}
}

func BenchmarkColdTileEdits(b *testing.B) {
	for _, test := range []struct {
		name string
		x    int
	}{{"same-chunk", 30}, {"across-edge", 31}} {
		b.Run(test.name, func(b *testing.B) {
			l := dormantLayer()
			cells := tilemap.Cells{}
			for y := range 32 {
				for x := range 64 {
					cells[tilemap.Coord{X: x, Y: y}] = tilemap.Cell{X: x, Y: y, Tile: "a"}
				}
			}
			if err := l.ReplaceCells(cells); err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			changes := tilemap.Cells{}
			id := "b"
			for b.Loop() {
				for x := test.x; x <= test.x+1; x++ {
					changes[tilemap.Coord{X: x}] = tilemap.Cell{X: x, Tile: id}
				}
				if err := l.SetCells(changes); err != nil {
					b.Fatal(err)
				}
				if id == "a" {
					id = "b"
				} else {
					id = "a"
				}
			}
			b.ReportMetric(float64(l.Stats().EncodedBytes), "packed-B")
		})
	}
}
