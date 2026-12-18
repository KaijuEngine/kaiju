package engine_entity_data_tilemap

import (
	"slices"
	"testing"

	"kaijuengine.com/engine/systems/tilemap"
	"kaijuengine.com/engine/systems/visual2d"
)

func TestTileMaterialRuns(t *testing.T) {
	doc := testPalette()
	doc.Tiles = append(doc.Tiles, visual2d.Tile{ID: "a"}, visual2d.Tile{ID: "b"})
	cells := tilemap.Cells{}
	for i, id := range []string{"a", "b", "t", "t", "a"} {
		cells[tilemap.Coord{X: i}] = tilemap.Cell{X: i, Tile: id}
	}
	g := GridEntityData{}
	for _, tt := range []struct {
		raw  string
		want []materialRun
	}{
		{`{"fade":0.75}`, []materialRun{{0, ""}}},
		{`{"$parts":{"t":{"fade":0.75}}}`, []materialRun{{0, ""}, {2, "t"}, {4, ""}}},
	} {
		d := LayerEntityData{Material: "graph", MaterialResponses: tt.raw}
		o, err := d.Overrides(doc)
		if err != nil {
			t.Fatal(err)
		}
		var got []materialRun
		n := 0
		for run, group := range g.materialRuns(cells, o) {
			got = append(got, run)
			for _, p := range g.Sorted(group) {
				if o.Key(group[p].Tile) != run.key || p.X != n {
					t.Fatal("reordered or mixed batch", run, p)
				}
				n++
			}
		}
		if n != len(cells) || !slices.Equal(got, tt.want) {
			t.Fatal(tt.raw, got)
		}
	}
}
