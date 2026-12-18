package authoring

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"kaijuengine.com/engine/systems/tilemap"
	v "kaijuengine.com/engine/systems/visual2d"
	grid "kaijuengine.com/engine_entity_data/engine_entity_data_tilemap"
	"kaijuengine.com/matrix"
)

func TestTerrainWeightedRules(t *testing.T) {
	doc := v.SpriteDocument{Tiles: []v.Tile{
		{ID: "base", Terrain: "grass"},
		{ID: "edge", Terrain: "grass", Neighbors: map[string]string{"E": "empty"}},
		{ID: "common", Terrain: "grass", Neighbors: map[string]string{"E": "empty", "W": "same", "NW": "sand"}, Weight: 4},
		{ID: "rare", Terrain: "grass", Neighbors: map[string]string{"E": "empty", "W": "same", "NW": "sand"}},
	}}
	reversed := doc.Clone()
	slices.Reverse(reversed.Tiles)
	layout := map[string]string{"W": "same", "NW": "sand"}
	rare := 0
	varied := false
	for x := -200; x < 200; x++ {
		at := tilemap.Coord{X: x, Y: -33}
		got, err := PreviewTerrain(doc, "grass", layout, at, 10)
		if err != nil || !got.Matched || !slices.Equal(got.Candidates, []string{"common", "rare"}) {
			t.Fatal(got, err)
		}
		if got.Tile == "rare" {
			rare++
		}
		other, _ := PreviewTerrain(reversed, "grass", layout, at, 10)
		if got.Tile != other.Tile {
			t.Fatal("palette order changed choice")
		}
		seed, _ := PreviewTerrain(doc, "grass", layout, at, 11)
		varied = varied || seed.Tile != got.Tile
	}
	if rare < 50 || rare > 110 || !varied {
		t.Fatal("variant distribution", rare, varied)
	}
	for label, want := range map[string]string{"other": "grass", "same": "grass", "different": "grass", "occupied": "occupied", "empty": ""} {
		if terrainTest(label, "grass", want) != (label != "other" && label != "different") {
			t.Error(label)
		}
	}
	if !terrainTest("other", "grass", "water") || terrainTest("other", "grass", "occupied") || !terrainTest("different", "grass", "") {
		t.Fatal("neighbor labels")
	}
	for _, sample := range []map[string]string{{"left": "same"}, {"N": "other"}, {"S": "different"}} {
		if _, err := PreviewTerrain(doc, "grass", sample, tilemap.Coord{}, 0); err == nil {
			t.Errorf("accepted %v", sample)
		}
	}
}

func TestTerrainStrokeSeamsAndErase(t *testing.T) {
	doc := v.SpriteDocument{Tiles: []v.Tile{
		{ID: "base", Terrain: "grass"},
		{ID: "west", Terrain: "grass", Neighbors: map[string]string{"E": "same"}},
		{ID: "east", Terrain: "grass", Neighbors: map[string]string{"W": "same"}},
		{ID: "water", Terrain: "water", Neighbors: map[string]string{"S": "grass"}},
	}}
	g := grid.GridEntityData{CellSize: matrix.Vec2{1, 1}}
	for _, seam := range []int{0, 32, -32} {
		a, b := tilemap.Coord{X: seam - 1}, tilemap.Coord{X: seam}
		cells := tilemap.Cells{a: {X: a.X, Tile: "base"}}
		before := maps.Clone(cells)
		out, issues, err := ResolveTerrain(doc, cells, []tilemap.Coord{b}, "grass", 9, g)
		if err != nil || len(issues) != 0 || out[a].Tile != "west" || out[b].Tile != "east" || !maps.Equal(cells, before) {
			t.Fatal(out, issues, err)
		}
		together, _, err := ResolveTerrain(doc, nil, []tilemap.Coord{b, a, b}, "grass", 9, g)
		if err != nil || !maps.Equal(out, together) {
			t.Fatal(together, err)
		}
		clear, _, err := ResolveTerrain(doc, out, []tilemap.Coord{a}, "", 9, g)
		if err != nil || len(clear) != 2 || clear[a].Tile != "" || clear[b].Tile != "base" {
			t.Fatal(clear, err)
		}
	}
	q := tilemap.Coord{X: -1, Y: 2}
	out, issues, err := ResolveTerrain(doc, nil, []tilemap.Coord{q}, "water", 0, g)
	if err != nil || len(out) != 0 || len(issues) != 1 || issues[0].X != -1 || !strings.Contains(issues[0].Message, "no occupied neighbors") {
		t.Fatal(out, issues, err)
	}
	if _, _, err := ResolveTerrain(doc, nil, []tilemap.Coord{q}, "missing", 0, g); err == nil {
		t.Fatal("unknown terrain")
	}
}

func TestTerrainProjectionDirections(t *testing.T) {
	doc := v.SpriteDocument{Tiles: []v.Tile{
		{ID: "base", Terrain: "road"},
		{ID: "bend", Terrain: "road", Neighbors: map[string]string{"NE": "same", "NW": "empty"}},
		{ID: "north", Terrain: "road", Neighbors: map[string]string{"NE": "same", "NW": "empty", "N": "empty"}},
	}}
	p := tilemap.Coord{X: -1, Y: -1}
	for _, projection := range []string{"orthogonal", "isometric", "diamond", "staggered", "hexagonal"} {
		g := grid.GridEntityData{CellSize: matrix.Vec2{2, 1}, Projection: projection}
		ne := g.NeighborOffsets(p)["NE"]
		out, issues, err := ResolveTerrain(doc, nil, []tilemap.Coord{p, ne}, "road", 0, g)
		expected := "north"
		if projection == "hexagonal" {
			expected = "bend"
		}
		if err != nil || len(issues) > 0 || out[p].Tile != expected {
			t.Fatal(projection, out, issues, err)
		}
	}
}
