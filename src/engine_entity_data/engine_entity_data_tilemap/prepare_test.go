package engine_entity_data_tilemap

import (
	"maps"
	"testing"

	"kaijuengine.com/engine/systems/tilemap"
	"kaijuengine.com/matrix"
)

func TestCompressedPageExtrema(t *testing.T) {
	l := dormantLayer()
	l.doc.Tiles[1].Offset = matrix.Vec2{14, 32}
	cells := tilemap.Cells{}
	for y := -32; y < 32; y++ {
		for x := -32; x < 32; x++ {
			c := tilemap.Cell{X: x, Y: y, Tile: "a"}
			if y%3 == 0 {
				c.FlipX = x < 12
				c.Rotation = 90
			}
			if y%5 == 0 && x > 3 && x < 23 {
				c.Tile = "b"
				c.Rotation = 0
				c.FlipX = false
			}
			if x%7 != 0 {
				cells[c.Coord()] = c
			}
		}
	}
	for _, projection := range []string{"", "isometric", "diamond", "staggered", "hexagonal"} {
		g := l.grid
		g.Projection = projection
		for _, orientation := range []string{"", "columns", "flat", "left"} {
			g.Orientation = orientation
			if g.Validate() != nil {
				continue
			}
			for key, page := range packPages(cells, l.doc) {
				lo, hi, ok := g.boundsFor(l.doc, page.iter(key, l.doc))
				small, large, valid := g.boundsFor(l.doc, page.extrema(key, g, l.doc))
				if !ok || !valid || lo != small || hi != large {
					t.Fatalf("lost bounds on %s %s: %v %v vs %v %v", projection, orientation, lo, hi, small, large)
				}
			}
		}
	}
}
func TestPreparedReplacementRejectsStaleLayer(t *testing.T) {
	l := dormantLayer()
	cells := tilemap.Cells{{}: {Tile: "a"}}
	commit, err := l.ReplacementBuilder()(cells)
	if err != nil {
		t.Fatal(err)
	}
	if len(l.Cells()) != 0 {
		t.Fatal("worker mutated layer")
	}
	l.grid.Origin[0] = 1
	if err = commit(); err == nil || len(l.Cells()) != 0 {
		t.Fatal("commit overwrote changed grid")
	}
	commit, err = l.ReplacementBuilder()(cells)
	if err != nil {
		t.Fatal(err)
	}
	if err = commit(); err != nil || !maps.Equal(l.Cells(), cells) {
		t.Fatal("prepared fill missing", err)
	}
}
