package navigation

import (
	"math"
	"slices"
	"strings"
	"testing"

	"kaijuengine.com/engine/systems/worldstream"
)

// Reproduce the Adventure WaterDemo shoreline and cut tests without a game asset.
func TestRoutineBakeFollowsGroundAndSwimSpeeds(t *testing.T) {
	water := floorRect(10, 0, 20, 12, .73)
	for i := range water {
		water[i].Area = Swim
		water[i].Depth = [3]float32{2, 2, 2}
	}
	_, w := testWorld(t, Source{Faces: append(floorRect(0, 0, 10, 12, 0), water...)})
	route := Itinerary{Loop: true, Stops: []Stop{
		{ID: "bank", Position: Position{3, .1, 5}},
		{ID: "lake", Position: Position{17, 0, 5}},
	}}
	path, err := w.BakePath(walker.Name, route)
	if err != nil {
		t.Fatal(err)
	}
	if len(path.Legs) != 2 || route.Stops[0].Position[1] != .1 {
		t.Fatal("missing closing leg or modified input", path)
	}
	for i, leg := range path.Legs {
		from := path.Stops[i].Position
		seen := map[uint8]bool{}
		for _, edge := range leg {
			seen[edge.Area] = true
			speed := float64(edge.End.Subtract(from).Length()) / edge.Seconds
			want := walker.Speed
			if edge.Area == Swim {
				want = walker.SwimSpeed
			}
			if math.Abs(speed-float64(want)) > 1e-4 {
				t.Fatalf("area %d: speed %v, want %v", edge.Area, speed, want)
			}
			from = edge.End
		}
		if !seen[Walk] || !seen[Swim] || from != path.Stops[1-i].Position {
			t.Fatalf("incomplete shoreline crossing: %+v", leg)
		}
	}
	geo := Source{Faces: floorRect(0, 0, 20, 12, 0),
		Cuts: []Box{{Center: Position{10, 0, 5}, Half: Position{1.5, 2.5, 3}}}}
	route = Itinerary{Stops: []Stop{
		{ID: "west", Position: Position{3, 0, 5}},
		{ID: "east", Position: Position{17, 0, 5}},
	}}
	_, w = testWorld(t, geo)
	path, err = w.BakePath(walker.Name, route)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(path.Legs[0], func(s Segment) bool { return math.Abs(float64(s.End[2]-5)) > 3 }) {
		t.Fatal("nominal route crossed the wall", path)
	}
	geo.Cuts[0].Half[2] = 12.5
	_, w = testWorld(t, geo)
	if _, err = w.BakePath(walker.Name, route); err == nil || !strings.Contains(err.Error(), "west") || !strings.Contains(err.Error(), "east") {
		t.Fatal("unreachable leg needs both stop names", err)
	}
}

func TestPathSectorCrossings(t *testing.T) {
	a, b := Position{-1, 0, -1}, Position{17, 0, 17}
	p := BakedPath{
		Itinerary: Itinerary{Loop: true, Stops: []Stop{{ID: "a", Position: a}, {ID: "b", Position: b}}},
		Legs:      [][]Segment{{{End: b}}, {{End: a}}},
	}
	got, err := p.Sectors(TileSize)
	if err != nil {
		t.Fatal(err)
	}
	want := []worldstream.Coord{{X: -1, Z: -1}, {X: -1}, {Z: -1}, {}, {X: 1}, {Z: 1}, {X: 1, Z: 1}}
	slices.SortFunc(want, worldstream.Compare)
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if _, err := p.Sectors(0); err == nil {
		t.Fatal("accepted zero-sized sectors")
	}
	p.Stops[1].ID = "a"
	if err := p.Validate(); err == nil {
		t.Fatal("accepted duplicate stop")
	}
}
