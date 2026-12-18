package engine_entity_data_tilemap

import (
	"slices"
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/systems/tilemap"
	v "kaijuengine.com/engine/systems/visual2d"
)

func TestTileAnimationResidency(t *testing.T) {
	l := NewLayer(&engine.Host{}, nil, "test")
	d := testPalette()
	next := d.Regions[0]
	next.ID = "next"
	d.Regions = append(d.Regions, next)
	d.Clips = []v.FrameClip{{ID: "spin", Name: "Spin", FPS: 10, Loop: true, Frames: []v.ClipFrame{{Region: "r", Hold: 1}, {Region: "next", Duration: 200}}}}
	d.Tiles[0].Clip = "spin"
	extra := d.Tiles[0]
	extra.ID = "s"
	d.Tiles = append(d.Tiles, extra, v.Tile{ID: "static", Region: "r"})
	if !slices.Equal(d.TileRegions(extra), []string{"r", "next"}) {
		t.Fatal(d.TileRegions(extra))
	}
	l.doc = d
	l.resetTileAnimations()
	a := &l.animation
	if len(a.clocks) != 1 || len(a.clocks["spin"].tiles) != 2 {
		t.Fatal("expected shared clock")
	}
	p, q, r := tilemap.Coord{}, tilemap.Coord{X: -1}, tilemap.Coord{X: 1}
	l.chunks[p] = chunk{cells: tilemap.Cells{{}: {Tile: "s"}, {X: 2}: {X: 2, Tile: "t"}}}
	l.chunks[q] = chunk{cells: tilemap.Cells{{X: -1}: {X: -1, Tile: "t"}}}
	l.chunks[r] = chunk{cells: tilemap.Cells{{X: 32}: {X: 32, Tile: "static"}}}
	for _, k := range []tilemap.Coord{p, q, r} {
		l.trackAnimations(k)
	}
	a.advance(.05)
	if len(a.dirty) != 0 {
		t.Fatal("unnecessary uploads")
	}
	a.advance(.05)
	if len(a.dirty) != 2 || !a.dirty[p] || !a.dirty[q] || a.pose.Tiles[0].Region != "next" || a.pose.Tiles[1].Region != "next" || l.doc.Tiles[0].Region != "r" {
		t.Fatal("pose or dirty batches", a)
	}
	l.untrackAnimations(q)
	a.advance(.21)
	if len(a.dirty) != 1 || !a.dirty[p] || a.pose.Tiles[0].Region != "r" {
		t.Fatal("evicted batch updated")
	}
	l.untrackAnimations(p)
	a.advance(.1)
	if len(a.dirty) != 0 || a.pose.Tiles[0].Region != "next" {
		t.Fatal("offscreen clock")
	}
	l.stopTileAnimations()
	if a.clocks != nil || a.cancel != nil {
		t.Fatal("stale playback")
	}
}
