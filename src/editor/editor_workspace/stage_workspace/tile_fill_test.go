package stage_workspace

import (
	"maps"
	"testing"
	"unsafe"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/engine/systems/tilemap"
	"kaijuengine.com/engine/systems/visual2d"
	grid "kaijuengine.com/engine_entity_data/engine_entity_data_tilemap"
)

func fillFixture() (visual2d.SpriteDocument, authoring.TileEdit) {
	doc := visual2d.SpriteDocument{Tiles: []visual2d.Tile{{ID: "grass", AllowFlipX: true}, {ID: "stone", AllowRotate: true}}}
	return doc, authoring.TileEdit{Tool: "rectangle", Stamp: []tilemap.Cell{{Tile: "grass"}}, From: tilemap.Coord{X: -128, Y: -128}, To: tilemap.Coord{X: 127, Y: 127}}
}

func TestTileFillSnapshotAndUndo(t *testing.T) {
	doc, e := fillFixture()
	for _, sparse := range []bool{false, true} {
		before := tilemap.Cells{}
		for y := -128; y < 128; y++ {
			for x := -128; x < 128; x++ {
				c := tilemap.Cell{X: x, Y: y, Tile: "stone", Rotation: 90}
				if sparse && x%2 == 0 {
					continue
				}
				before[c.Coord()] = c
			}
		}
		original := maps.Clone(before)
		r := buildFill(before, doc, grid.GridEntityData{}, e, nil)
		if r.err != nil || !maps.Equal(before, original) || len(r.cells) != 65536 || r.history == nil {
			t.Fatalf("non-atomic fill: %v", r.err)
		}
		got, err := tilemap.Decode(r.raw)
		if err != nil || !maps.Equal(got, r.cells) {
			t.Fatalf("bad snapshot: %v", err)
		}
		if !sparse && len(r.history.runs) != 256 || sparse && len(r.history.changes) != 65536 {
			t.Fatalf("unexpected row representation %d / %d", len(r.history.runs), len(r.history.changes))
		}
		extra := tilemap.Cell{X: 302, Tile: "grass", FlipX: true}
		got[extra.Coord()] = extra
		original[extra.Coord()] = extra
		r.cells[extra.Coord()] = extra
		r.history.replay(got, false)
		if !maps.Equal(got, original) {
			t.Fatal("undo changed unrelated cells")
		}
		r.history.replay(got, true)
		if !maps.Equal(got, r.cells) {
			t.Fatal("redo lost tile changes")
		}
	}
}
func TestTileFillClearAndFailure(t *testing.T) {
	doc, e := fillFixture()
	if !largeFill(e, 0) {
		t.Fatal("large rectangle ran inline")
	}
	r := buildFill(tilemap.Cells{}, doc, grid.GridEntityData{}, e, nil)
	if r.err != nil {
		t.Fatal(r.err)
	}
	e.Tool = "clear"
	clear := buildFill(r.cells, doc, grid.GridEntityData{}, e, nil)
	if clear.err != nil || len(clear.cells) != 0 || len(clear.history.runs) != 256 {
		t.Fatal("clear failed", clear.err)
	}
	clear.history.replay(clear.cells, false)
	if !maps.Equal(clear.cells, r.cells) {
		t.Fatal("undo clear failed")
	}
	e.Tool = "rectangle"
	e.Stamp[0].Tile = "missing"
	bad := buildFill(tilemap.Cells{}, doc, grid.GridEntityData{}, e, nil)
	if bad.err == nil || bad.history != nil || bad.commit != nil {
		t.Fatal("invalid fill can commit")
	}
	e.To = e.From
	if largeFill(e, 0) {
		t.Fatal("tiny edits should commit in the same gesture")
	}
}

func BenchmarkTileFillHistory(b *testing.B) {
	doc, e := fillFixture()
	changes, err := authoring.PaintTileRegion(tilemap.Cells{}, doc, e)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	var h tileHistory
	for b.Loop() {
		h = tileHistory{}
		h.record(changes)
	}
	b.ReportMetric(float64(len(changes))*float64(unsafe.Sizeof(authoring.TileChange{})), "original-B")
	b.ReportMetric(float64(len(h.runs))*float64(unsafe.Sizeof(tileRun{})), "retained-B")
}
