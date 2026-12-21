package navigation

import (
	"bytes"
	"slices"
	"testing"

	"kaijuengine.com/engine/systems/worldstream"
)

func TestStreamRouteRefinesAsDetailMoves(t *testing.T) {
	asset, _ := testWorld(t, Source{Faces: floorRect(0, 0, 320, 4, 0)})
	graph, err := CookRegionGraph(asset, 64)
	if err != nil {
		t.Fatal(err)
	}
	var planner *StreamRuntime
	install := func(sectors ...int) {
		t.Helper()
		var keys []worldstream.Coord
		for _, x := range sectors {
			keys = append(keys, worldstream.Coord{X: x})
		}
		m := *asset
		m.Groups = slices.Clone(asset.Groups)
		for i, g := range asset.Groups {
			m.Groups[i].Tiles = nil
			for _, tile := range g.Tiles {
				k := graph.Sector(Position{float32(tile.X * TileSize), 0, float32(tile.Z * TileSize)})
				if slices.Contains(keys, k) {
					m.Groups[i].Tiles = append(m.Groups[i].Tiles, tile)
				}
			}
		}
		local, err := Open(&m, nil)
		if err != nil {
			t.Fatal(err)
		}
		if planner == nil {
			planner = OpenStream(local, graph, keys)
		} else {
			planner, err = planner.WithDetail(local, keys)
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	install(0, 1)
	goal := Position{310, 0, 2}
	id, err := planner.Request(Position{4, 0, 2}, goal, walker.Name)
	if err != nil {
		t.Fatal(err)
	}
	inside := func(k worldstream.Coord) bool { return planner.sectors[k] }
	if got := planner.NearbyDetail(inside); len(got) != 0 {
		t.Fatal("distant goal requested detail before the agent approached", got)
	}
	for _, window := range [][]int{{1, 2}, {2, 3, 4}} {
		planner.Step(4096)
		route := planner.Result(id)
		if route.Status != Partial || len(route.Points) < 2 {
			t.Fatalf("expected local prefix towards distant goal, got %+v", route)
		}
		end := route.Points[len(route.Points)-1]
		if int(end[0])/64 != window[0] {
			t.Fatalf("refined endpoint %v outside next overlap", end)
		}
		planner.SetPosition(id, end)
		if got := planner.NearbyDetail(inside); !slices.Equal(got, []worldstream.Coord{{X: window[0] + 1}}) {
			t.Fatal("approaching agent requested the wrong next stretch", got)
		}
		before, err := planner.Capture()
		if err != nil {
			t.Fatal(err)
		}
		replay, err := planner.Restored(before)
		if err != nil {
			t.Fatal(err)
		}
		after, err := replay.Capture()
		if err != nil || !bytes.Equal(before, after) {
			t.Fatal("planner checkpoint changed on restore", err)
		}
		install(window...)
		if _, err = planner.Restored(before); err == nil {
			t.Fatal("accepted polygon references from a different window")
		}
	}
	planner.Step(4096)
	r := planner.Result(id)
	if r.Status != Ready || len(r.Points) < 2 || r.Points[len(r.Points)-1][0] != goal[0] {
		t.Fatalf("lost logical destination: %+v", r)
	}
	door := Box{Center: Position{270, .5, 2}, Half: Position{.25, 1, 3}}
	if err := planner.SetSilhouette("door", door, true); err != nil {
		t.Fatal(err)
	}
	planner.Step(4096)
	if r := planner.Result(id); r.Status != Blocked {
		t.Fatalf("closed door on final stretch: %+v", r)
	}
	planner.RemoveSilhouette("door")
	planner.Step(4096)
	if r := planner.Result(id); r.Status != Ready {
		t.Fatalf("reopened door: %+v", r)
	}
}

func TestLegacyOutdoorCheckpointAfterEquivalentCook(t *testing.T) {
	geo := Source{Faces: floorRect(0, 0, 48, 4, 0)}
	_, eager := testWorld(t, geo)
	id, err := eager.Request(Position{1, 0, 2}, Position{46, 0, 2}, walker.Name)
	if err != nil {
		t.Fatal(err)
	}
	eager.Step(1)
	checkpoint, err := eager.Capture()
	if err != nil {
		t.Fatal(err)
	}
	asset, detail := testWorld(t, geo)
	graph, err := CookRegionGraph(asset, TileSize)
	if err != nil {
		t.Fatal(err)
	}
	stream := OpenStream(detail, graph, []worldstream.Coord{{}, {X: 1}, {X: 2}})
	restored, err := stream.Restored(checkpoint)
	if err != nil {
		t.Fatal(err)
	}
	eager.Step(128)
	restored.Step(128)
	want, got := eager.Result(id), restored.Result(id)
	if got.Status != Ready || !slices.Equal(got.Points, want.Points) {
		t.Fatalf("lost eager route %d: got %+v, want %+v", id, got, want)
	}
}

func TestMergeRegionsAfterLocalBake(t *testing.T) {
	geo := Source{Faces: floorRect(0, 0, 80, 4, 0)}
	cook := func() *RegionGraph {
		t.Helper()
		asset, _ := testWorld(t, geo)
		graph, err := CookRegionGraph(asset, TileSize)
		if err != nil {
			t.Fatal(err)
		}
		return graph
	}
	open := cook()
	start, goal := Position{1, 0, 2}, Position{79, 0, 2}
	geo.Cuts = []Box{{Center: Position{40, .5, 2}, Half: Position{.5, 1, 3}}}
	changed := map[worldstream.Coord]bool{{X: 2}: true}
	closed := MergeRegions(open, cook(), changed)
	if _, ok := closed.Corridor(walker.Name, start, goal); ok {
		t.Fatal("corridor still crosses the cut")
	}
	restored := MergeRegions(closed, open, changed)
	for _, g := range []*RegionGraph{open, restored} {
		path, ok := g.Corridor(walker.Name, start, goal)
		if !ok || len(path) != 4 {
			t.Fatal("lost unchanged or reopened portals", path)
		}
	}
}
