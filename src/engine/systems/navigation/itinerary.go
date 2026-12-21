package navigation

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	"kaijuengine.com/engine/systems/worldstream"
)

// Itinerary describes named stops in travel order. A loop returns to the first stop.
type Itinerary struct {
	Loop  bool   `json:"loop,omitempty"`
	Stops []Stop `json:"stops"`
}

type Stop struct {
	ID       string   `json:"id"`
	Position Position `json:"position"`
	Wait     float64  `json:"wait,omitempty"` // World minutes, interpreted by the caller.
	Activity string   `json:"activity,omitempty"`
}

// BakedPath holds the projected stops and the segments leaving each stop.
// Each segment ends at a corner, an area change, or the next stop.
type BakedPath struct {
	Itinerary
	Legs [][]Segment `json:"legs,omitempty"`
}

type Segment struct {
	End     Position `json:"end"`
	Area    uint8    `json:"area"`
	Seconds float64  `json:"seconds"`
}

func (r Itinerary) Validate() error {
	if len(r.Stops) == 0 {
		return fmt.Errorf("route has no stops")
	}
	seen := make(map[string]bool, len(r.Stops))
	for _, s := range r.Stops {
		if strings.TrimSpace(s.ID) == "" || seen[s.ID] {
			return fmt.Errorf("empty or duplicate stop %q", s.ID)
		}
		seen[s.ID] = true
		if !(s.Wait >= 0 && s.Wait <= 1440) {
			return fmt.Errorf("stop %q wait must be 0–1440 world minutes", s.ID)
		}
		if !validPoint(s.Position) {
			return fmt.Errorf("invalid position at stop %q", s.ID)
		}
	}
	return nil
}

// BakePath traces a route offline. Like Trace, it advances this world's planner.
// Segment times use the selected profile's speed on each surface.
func (w *WorldMesh) BakePath(profile string, route Itinerary) (BakedPath, error) {
	p, ok := w.Profile(profile)
	if !ok {
		return BakedPath{}, fmt.Errorf("unknown navigation profile %q", profile)
	}
	if err := route.Validate(); err != nil {
		return BakedPath{}, err
	}
	path := BakedPath{Itinerary: route}
	path.Stops = slices.Clone(route.Stops)
	for i, s := range path.Stops {
		pts, _, err := w.Trace(s.Position, s.Position, profile)
		if err != nil {
			return BakedPath{}, fmt.Errorf("stop %q: %w", s.ID, err)
		}
		path.Stops[i].Position = pts[0]
	}
	count := len(path.Stops) - 1
	if route.Loop && count > 0 {
		count++
	}
	for i := range count {
		a, b := path.Stops[i], path.Stops[(i+1)%len(path.Stops)]
		pts, areas, err := w.Trace(a.Position, b.Position, profile)
		if err != nil {
			return BakedPath{}, fmt.Errorf("%q to %q: %w", a.ID, b.ID, err)
		}
		from := a.Position
		var leg []Segment
		for j, area := range areas {
			end := pts[j+1]
			if j == len(areas)-1 {
				end = b.Position
			}
			if end == from {
				continue
			}
			speed := p.Speed
			if area == Swim {
				speed = p.SwimSpeed
			}
			leg = append(leg, Segment{End: end, Area: area, Seconds: float64(end.Subtract(from).Length()) / float64(speed)})
			from = end
		}
		if from != b.Position {
			return BakedPath{}, fmt.Errorf("incomplete path from %q to %q", a.ID, b.ID)
		}
		path.Legs = append(path.Legs, leg)
	}
	return path, nil
}

// Sectors returns the sorted residency set, including sectors briefly crossed
// on diagonals and both adjacent sectors when passing exactly through a corner.
func (p BakedPath) Sectors(size int) ([]worldstream.Coord, error) {
	if size <= 0 || size%TileSize != 0 {
		return nil, fmt.Errorf("sector size must be a positive multiple of tile size")
	}
	if err := p.Itinerary.Validate(); err != nil {
		return nil, err
	}
	grid := RegionGraph{Size: size}
	cells := map[worldstream.Coord]bool{}
	for i, stop := range p.Stops {
		from := stop.Position
		cells[grid.Sector(from)] = true
		if i < len(p.Legs) {
			for _, edge := range p.Legs[i] {
				if !validPoint(edge.End) {
					return nil, fmt.Errorf("invalid segment after stop %q", stop.ID)
				}
				grid.markRouteSectors(cells, from, edge.End)
				from = edge.End
			}
		}
	}
	return slices.SortedFunc(maps.Keys(cells), worldstream.Compare), nil
}

func (g *RegionGraph) markRouteSectors(out map[worldstream.Coord]bool, a, b Position) {
	k, end := g.Sector(a), g.Sector(b)
	axis := func(i int, cell int) (int, float64, float64) {
		d := float64(b[i]) - float64(a[i])
		if d == 0 {
			return 0, math.Inf(1), math.Inf(1)
		}
		step, bound := 1, cell+1
		if d < 0 {
			step, bound = -1, cell
		}
		return step, (float64(bound)*float64(g.Size) - float64(a[i])) / d, math.Abs(float64(g.Size) / d)
	}
	dx, tx, sx := axis(0, k.X)
	dz, tz, sz := axis(2, k.Z)
	out[k] = true
	for k != end {
		switch {
		case k.Z == end.Z || k.X != end.X && tx < tz:
			k.X += dx
			tx += sx
		case k.X == end.X || tz < tx:
			k.Z += dz
			tz += sz
		default:
			out[worldstream.Coord{X: k.X + dx, Z: k.Z}] = true
			out[worldstream.Coord{X: k.X, Z: k.Z + dz}] = true
			k.X += dx
			k.Z += dz
			tx += sx
			tz += sz
		}
		out[k] = true
	}
}
