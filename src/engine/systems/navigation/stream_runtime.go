package navigation

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	"kaijuengine.com/engine/systems/worldstream"
)

type streamTicket struct {
	Position, Goal Position
	Profile        string
	Local          RequestID
	Short          bool
	Status         PathStatus
	// Derived from the immutable graph and current region. Checkpoints carry
	// the logical positions, so these values can be rebuilt after a restore.
	path              []Crossing
	from              int
	cached, connected bool
}
type streamRoutes struct {
	Next       RequestID
	Generation uint64
	Tickets    map[RequestID]*streamTicket
}

// StreamRuntime preserves logical request IDs across changes of tile residency.
// Its detailed search is always built in canonical bake order. Raw polygon
// references are restored only against the exact same set of immutable tiles.
type StreamRuntime struct {
	Runtime
	graph   *RegionGraph
	regions map[string]map[worldstream.Coord][]int
	sectors map[worldstream.Coord]bool
	routes  streamRoutes
}

func (w *StreamRuntime) PendingLayers() int {
	if detail, ok := w.Runtime.(interface{ PendingLayers() int }); ok {
		return detail.PendingLayers()
	}
	return 0
}

func (w *StreamRuntime) Error() error {
	if detail, ok := w.Runtime.(interface{ Error() error }); ok {
		return detail.Error()
	}
	return nil
}

func OpenStream(detail Runtime, graph *RegionGraph, sectors []worldstream.Coord) *StreamRuntime {
	w := &StreamRuntime{Runtime: detail, graph: graph, regions: map[string]map[worldstream.Coord][]int{}}
	for profile, nodes := range graph.Profiles {
		w.regions[profile] = indexRegions(nodes)
	}
	w.setDetail(sectors)
	return w
}

func (w *StreamRuntime) setDetail(sectors []worldstream.Coord) {
	w.sectors = make(map[worldstream.Coord]bool, len(sectors))
	for _, k := range sectors {
		w.sectors[k] = true
	}
	w.routes = streamRoutes{Tickets: map[RequestID]*streamTicket{}}
}

// WithDetail stages a replacement without modifying the current planner or its requests.
// Give it a fresh detail runtime. Built-in runtimes carry dynamic obstacles and
// water patches across a window change, including ones outside the old window.
func (w *StreamRuntime) WithDetail(detail Runtime, keys []worldstream.Coord) (*StreamRuntime, error) {
	if old, ok := w.Runtime.(*WorldMesh); ok {
		if next, ok := detail.(*WorldMesh); ok {
			if next == old {
				return nil, fmt.Errorf("expected a fresh navigation detail runtime")
			}
			for _, id := range old.WaterWalkways() {
				if err := next.SetWaterWalkway(id, old.walkways[id]); err != nil {
					return nil, err
				}
			}
			for _, id := range slices.Sorted(maps.Keys(old.obstacles)) {
				if err := next.SetSilhouette(id, old.obstacles[id].Box, true); err != nil {
					return nil, err
				}
			}
			if err := next.ApplyChanges(); err != nil {
				return nil, err
			}
		}
	}
	n := &StreamRuntime{Runtime: detail, graph: w.graph, regions: w.regions}
	n.setDetail(keys)
	n.routes.Next, n.routes.Generation = w.routes.Next, w.routes.Generation+1
	for _, id := range slices.Sorted(maps.Keys(w.routes.Tickets)) {
		t := *w.routes.Tickets[id]
		if err := n.plan(&t); err != nil {
			return nil, err
		}
		n.routes.Tickets[id] = &t
	}
	return n, nil
}
func (w *StreamRuntime) corridor(t *streamTicket) ([]Crossing, bool) {
	regions, index := w.graph.Profiles[t.Profile], w.regions[t.Profile]
	start := nearestRegion(regions, index[w.graph.Sector(t.Position)], t.Position)
	if !t.cached || start != t.from {
		goal := nearestRegion(regions, index[w.graph.Sector(t.Goal)], t.Goal)
		t.path, t.connected = regionCorridor(regions, start, goal)
		t.from, t.cached = start, true
	}
	return t.path, t.connected
}

// NearbyDetail requests one sector beyond the simulation window only when
// a live agent approaches the crossing on its coarse route.
func (w *StreamRuntime) NearbyDetail(inside func(worldstream.Coord) bool) []worldstream.Coord {
	var needed map[worldstream.Coord]bool
	for _, t := range w.routes.Tickets {
		at := w.graph.Sector(t.Position)
		if !inside(at) {
			continue
		}
		path, _ := w.corridor(t)
		for _, c := range path {
			next := w.graph.Profiles[t.Profile][c.Region].Sector
			if inside(next) {
				continue
			}
			dx, dz := c.Approach[0]-t.Position[0], c.Approach[2]-t.Position[2]
			if next.X >= at.X-1 && next.X <= at.X+1 && next.Z >= at.Z-1 && next.Z <= at.Z+1 && dx*dx+dz*dz <= TileSize*TileSize {
				if needed == nil {
					needed = map[worldstream.Coord]bool{}
				}
				needed[next] = true
			}
			break
		}
	}
	return slices.SortedFunc(maps.Keys(needed), worldstream.Compare)
}

func (w *StreamRuntime) plan(t *streamTicket) error {
	t.Local, t.Short, t.Status = 0, false, Pending
	if !w.sectors[w.graph.Sector(t.Position)] {
		return nil
	}
	path, ok := w.corridor(t)
	// The baked graph cannot represent temporary walkways. When both
	// endpoints are resident, let the detail mesh decide connectivity
	// and retain the request so later walkway edits can wake it.
	if !ok && !w.sectors[w.graph.Sector(t.Goal)] {
		t.Status = Unreachable
		return nil
	}
	target := t.Goal
	for _, c := range path {
		if w.sectors[w.graph.Profiles[t.Profile][c.Region].Sector] {
			continue
		}
		t.Short = true
		target = c.Approach
		break
	}
	id, err := w.Runtime.Request(t.Position, target, t.Profile)
	t.Local = id
	return err
}
func (w *StreamRuntime) Request(a, b Position, profile string) (RequestID, error) {
	if _, ok := w.Profile(profile); !ok || !validPoint(a) || !validPoint(b) {
		return 0, fmt.Errorf("invalid streamed navigation request for %q", profile)
	}
	t := &streamTicket{Position: a, Goal: b, Profile: profile}
	if err := w.plan(t); err != nil {
		return 0, err
	}
	w.routes.Next++
	w.routes.Tickets[w.routes.Next] = t
	return w.routes.Next, nil
}
func (w *StreamRuntime) Cancel(id RequestID) {
	if t := w.routes.Tickets[id]; t != nil {
		w.Runtime.Cancel(t.Local)
		delete(w.routes.Tickets, id)
	}
}
func (w *StreamRuntime) SetPosition(id RequestID, p Position) {
	if t := w.routes.Tickets[id]; t != nil && validPoint(p) {
		t.Position = p
		w.Runtime.SetPosition(t.Local, p)
	}
}
func (w *StreamRuntime) Result(id RequestID) Route {
	t := w.routes.Tickets[id]
	if t == nil {
		return Route{Status: Unreachable}
	}
	if t.Local == 0 {
		return Route{Status: t.Status}
	}
	r := w.Runtime.Result(t.Local)
	if t.Short && r.Status == Ready {
		r.Status = Partial
	}
	r.Version += w.routes.Generation << 40
	return r
}

type streamNavCheckpoint struct {
	Routes  streamRoutes
	Detail  []byte
	Sectors []worldstream.Coord
}

func (w *StreamRuntime) Capture() ([]byte, error) {
	b, err := w.Runtime.Capture()
	if err != nil {
		return nil, err
	}
	return json.Marshal(streamNavCheckpoint{w.routes, b, slices.SortedFunc(maps.Keys(w.sectors), worldstream.Compare)})
}
func (w *StreamRuntime) Restored(data []byte) (Runtime, error) {
	if len(data) == 0 {
		local, err := w.Runtime.Restored(nil)
		if err != nil {
			return nil, err
		}
		return OpenStream(local, w.graph, slices.SortedFunc(maps.Keys(w.sectors), worldstream.Compare)), nil
	}
	// A verified conversion of an eager map first installs its original complete
	// tile set. Adopt existing request IDs before returning to bounded detail.
	if bytes.HasPrefix(data, []byte{'N', 'R', 1}) {
		mesh, ok := w.Runtime.(*WorldMesh)
		if !ok {
			return nil, fmt.Errorf("incompatible legacy navigation checkpoint")
		}
		var prior meshCheckpoint
		if err := prior.decode(data, mesh.asset.Profiles); err != nil {
			return nil, err
		}
		local, err := w.Runtime.Restored(data)
		if err != nil {
			return nil, err
		}
		n := *w
		n.Runtime, n.routes = local, streamRoutes{Next: prior.Next, Tickets: map[RequestID]*streamTicket{}}
		for _, t := range prior.Requests {
			n.routes.Tickets[t.ID] = &streamTicket{Position: t.Latest, Goal: t.Goal, Profile: t.Profile, Local: t.ID, Status: t.Status}
		}
		return &n, nil
	}
	var s streamNavCheckpoint
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, err
	}
	if !slices.Equal(s.Sectors, slices.SortedFunc(maps.Keys(w.sectors), worldstream.Compare)) {
		return nil, fmt.Errorf("streamed navigation checkpoint belongs to a different tile set")
	}
	for id, t := range s.Routes.Tickets {
		if t == nil || id == 0 || id > s.Routes.Next || !validPoint(t.Position) || !validPoint(t.Goal) {
			return nil, fmt.Errorf("invalid streamed navigation checkpoint")
		}
		if _, ok := w.Profile(t.Profile); !ok {
			return nil, fmt.Errorf("unknown streamed navigation profile %q", t.Profile)
		}
	}
	local, err := w.Runtime.Restored(s.Detail)
	if err != nil {
		return nil, err
	}
	if s.Routes.Tickets == nil {
		s.Routes.Tickets = map[RequestID]*streamTicket{}
	}
	n := *w
	n.Runtime, n.routes = local, s.Routes
	return &n, nil
}
