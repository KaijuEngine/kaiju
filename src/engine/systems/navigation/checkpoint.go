package navigation

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"

	"kaijuengine.com/recastnavigation/detour"
)

type layerCheckpoint struct {
	Group   string
	Tile    TileCoord
	Layer   int32
	Applied map[string]Box
	// Older checkpoints implicitly used the desired walkways for dirty layers.
	// Save an explicit (possibly empty) prior set only during a walkway change.
	Walkways *map[string][][3]Position `json:",omitempty"`
}
type requestCheckpoint struct {
	Latest      Position
	ID          RequestID
	Start, Goal Position
	Profile     string
	Job         int
	Status      PathStatus
}
type searchCheckpoint struct {
	Restricted  bool
	Profile     string
	From, To    detour.PolyRef
	Start, Goal Position
	Path        []detour.PolyRef
	Nodes, Work int
	Version     uint64
	Status      PathStatus
}
type meshCheckpoint struct {
	// Omitted by older Adventure checkpoints.
	Topology *[32]byte                `json:",omitempty"`
	Walkways map[string][][3]Position `json:",omitempty"`
	Revision uint64
	Next     RequestID
	Doors    map[string]Box
	Pending  []layerCheckpoint
	Requests []requestCheckpoint `json:"-"`
	Searches []searchCheckpoint
	Queue    []int
}

// Capture stores logical routes and bounded search progress. Polygon references
// use the immutable layer slot allocated by the bake, including after carving.
func (w *WorldMesh) Capture() ([]byte, error) {
	return w.AppendCheckpoint(nil)
}

// AppendCheckpoint writes the existing wire format into caller-owned storage.
// Positions are sampled every tick. The sorted ticket IDs and search header
// stay valid until the search set, frontier, or surface changes.
func (w *WorldMesh) AppendCheckpoint(b []byte) ([]byte, error) {
	if w.captureHeader == nil || w.captureRevision != w.Revision {
		if err := w.prepareCheckpoint(); err != nil {
			return nil, err
		}
	}
	b = slices.Grow(b, 7+len(w.captureHeader)+len(w.captureIDs)*requestRecordBytes)
	b = append(b, 'N', 'R', 1)
	b = binary.LittleEndian.AppendUint32(b, uint32(len(w.captureHeader)))
	b = append(b, w.captureHeader...)
	for _, id := range w.captureIDs {
		t := w.requests[id]
		job, status := int32(-1), t.result.Status
		if t.job != nil {
			job = int32(w.captureJobs[t.job])
			status = Pending
		}
		b = binary.LittleEndian.AppendUint64(b, uint64(id))
		b = binary.LittleEndian.AppendUint32(b, uint32(job))
		b = binary.LittleEndian.AppendUint32(b, w.profileIndex[t.profile])
		b = append(b, byte(slices.Index(requestStatuses[:], status)))
		for _, p := range [3]Position{t.start, t.goal, t.latest} {
			for _, v := range p {
				b = binary.LittleEndian.AppendUint32(b, math.Float32bits(v))
			}
		}
	}
	return b, nil
}

func (w *WorldMesh) prepareCheckpoint() error {
	s := meshCheckpoint{Walkways: w.walkways, Revision: w.Revision, Next: w.next, Searches: make([]searchCheckpoint, 0, len(w.jobs)), Queue: make([]int, 0, len(w.queue))}
	s.Topology = &w.topology
	if len(w.obstacles) > 0 {
		s.Doors = make(map[string]Box, len(w.obstacles))
		for id, b := range w.obstacles {
			s.Doors[id] = b.Box
		}
	}
	for _, op := range w.pending {
		c := layerCheckpoint{Group: op.g.profile.Name, Tile: op.l.key, Layer: op.l.baked.Layer}
		if !maps.EqualFunc(op.l.walkways, op.l.committedWalkways, slices.Equal[[][3]Position]) {
			set := op.l.committedWalkways
			if set == nil {
				set = map[string][][3]Position{}
			}
			c.Walkways = &set
		}
		if len(op.l.committed) > 0 {
			c.Applied = make(map[string]Box)
			for id, b := range op.l.committed {
				c.Applied[id] = b.Box
			}
		}
		s.Pending = append(s.Pending, c)
	}
	indices := w.captureJobs
	if indices == nil {
		indices = make(map[*search]int)
		w.captureJobs = indices
	}
	clear(indices)
	w.captureIDs = slices.AppendSeq(w.captureIDs[:0], maps.Keys(w.requests))
	slices.Sort(w.captureIDs)
	for _, id := range w.captureIDs {
		t := w.requests[id]
		if j := t.job; j != nil {
			k, ok := indices[j]
			if !ok {
				k = len(s.Searches)
				indices[j] = k
				s.Searches = append(s.Searches, searchCheckpoint{j.filter.AcceptTile != nil, j.key.profile, j.key.from, j.key.to, j.start, j.goal, j.path, j.nodes, j.work, j.version, j.status})
			}
		}
	}
	for _, j := range w.queue {
		if i, ok := indices[j]; ok {
			s.Queue = append(s.Queue, i)
		}
	}
	header, err := json.Marshal(s)
	if err != nil {
		return err
	}
	w.captureHeader, w.captureRevision = header, w.Revision
	return nil
}

const requestRecordBytes = 8 + 4 + 4 + 1 + 3*3*4

var requestStatuses = [...]PathStatus{Pending, Partial, Ready, Blocked, Unreachable, Arrived}

func (s *meshCheckpoint) decode(b []byte, profiles []Profile) error {
	if len(b) < 7 || string(b[:3]) != "NR\x01" {
		return fmt.Errorf("invalid navigation planner checkpoint")
	}
	n := uint64(binary.LittleEndian.Uint32(b[3:]))
	b = b[7:]
	if n > uint64(len(b)) {
		return fmt.Errorf("invalid navigation checkpoint header")
	}
	if err := json.Unmarshal(b[:n], s); err != nil {
		return err
	}
	b = b[n:]
	if len(b)%requestRecordBytes != 0 {
		return fmt.Errorf("truncated navigation request")
	}
	s.Requests = make([]requestCheckpoint, len(b)/requestRecordBytes)
	for i := range s.Requests {
		r := &s.Requests[i]
		r.ID = RequestID(binary.LittleEndian.Uint64(b))
		r.Job = int(int32(binary.LittleEndian.Uint32(b[8:])))
		profile := binary.LittleEndian.Uint32(b[12:])
		status := int(b[16])
		if uint64(profile) >= uint64(len(profiles)) || status >= len(requestStatuses) {
			return fmt.Errorf("unknown navigation request profile or status")
		}
		r.Profile = profiles[profile].Name
		r.Status = requestStatuses[status]
		b = b[17:]
		for _, p := range [3]*Position{&r.Start, &r.Goal, &r.Latest} {
			for j := range p {
				p[j] = math.Float32frombits(binary.LittleEndian.Uint32(b))
				b = b[4:]
			}
		}
	}
	return nil
}
func (w *WorldMesh) Restore(data []byte) error {
	next, err := w.restored(data)
	if err == nil {
		*w = *next
	}
	return err
}

// Restored stages an independent simulation for an atomic game checkpoint restore.
func (w *WorldMesh) Restored(data []byte) (Runtime, error) { return w.restored(data) }
func (w *WorldMesh) restored(data []byte) (*WorldMesh, error) {
	next := &WorldMesh{asset: w.asset, current: w.current, profiles: w.profiles, profileIndex: w.profileIndex, filters: w.filters, groups: map[string]*runtimeGroup{}, obstacles: map[string]orientedBox{}, requests: map[RequestID]*ticket{}, shared: map[destination]map[*search]bool{}, jobs: map[searchKey]*search{}, dirty: map[*layerState]bool{}}
	next.topology = w.topology
	for _, old := range w.ordered {
		g := &runtimeGroup{profile: old.profile, nav: *old.base.Nav.CloneTopology(), base: old.base, components: old.components, sectors: old.sectors, layers: make(map[TileCoord][]*layerState, len(old.layers))}
		if err := g.project.Init(&g.nav, 32); err != nil {
			return nil, err
		}
		for key, layers := range old.layers {
			copyLayers := make([]*layerState, len(layers))
			for i, l := range layers {
				copyLayers[i] = &layerState{key: key, baked: l.baked, slot: l.slot, ref: l.slot}
			}
			g.layers[key] = copyLayers
		}
		for _, p := range w.profiles {
			if w.groups[p.Name] == old {
				next.groups[p.Name] = g
			}
		}
		next.ordered = append(next.ordered, g)
	}
	if err := next.restoreState(data); err != nil {
		return nil, err
	}
	return next, nil
}
func (next *WorldMesh) restoreState(data []byte) error {
	var s meshCheckpoint
	if len(data) > 32<<20 {
		return fmt.Errorf("navigation checkpoint is too large")
	}
	if len(data) > 0 {
		if err := s.decode(data, next.asset.Profiles); err != nil {
			return err
		}
		if s.Topology != nil && *s.Topology != next.topology {
			return fmt.Errorf("navigation checkpoint belongs to a different bake or resident layer set")
		}
	}
	var err error
	for _, id := range slices.Sorted(maps.Keys(s.Walkways)) {
		if err := next.SetWaterWalkway(id, s.Walkways[id]); err != nil {
			return err
		}
	}
	for _, id := range slices.Sorted(maps.Keys(s.Doors)) {
		if err := next.SetSilhouette(id, s.Doors[id], true); err != nil {
			return err
		}
	}
	if err = next.ApplyChanges(); err != nil {
		return err
	}
	for _, c := range s.Pending {
		g := next.groups[c.Group]
		if g == nil {
			return ErrUnavailable
		}
		var l *layerState
		for _, v := range g.layers[c.Tile] {
			if v.baked.Layer == c.Layer {
				l = v
				break
			}
		}
		if l == nil || next.dirty[l] {
			return fmt.Errorf("invalid pending navigation layer")
		}
		desired := l.cuts
		l.cuts = nil
		if len(c.Applied) > 0 {
			l.cuts = map[string]orientedBox{}
			for id, b := range c.Applied {
				if !b.Valid() || id == "" {
					return fmt.Errorf("invalid applied silhouette")
				}
				l.cuts[id] = b.oriented()
			}
		}
		desiredWalkways := l.walkways
		if c.Walkways != nil {
			for id, faces := range *c.Walkways {
				if err := validateWalkway(id, faces); err != nil {
					return err
				}
			}
			l.walkways = *c.Walkways
		}
		if err = rebuildLayer(g, l); err != nil {
			return err
		}
		l.committedWalkways = maps.Clone(l.walkways)
		l.walkways = desiredWalkways
		l.committed = l.cuts
		l.cuts = desired
		next.pending = append(next.pending, layerWork{g, l})
		next.dirty[l] = true
	}
	next.next, next.Revision = s.Next, s.Revision
	jobs := make([]*search, len(s.Searches))
	for i, v := range s.Searches {
		g := next.groups[v.Profile]
		if g == nil || !g.nav.IsValidPolyRef(v.From) || !g.nav.IsValidPolyRef(v.To) || !validPoint(v.Start) || !validPoint(v.Goal) || v.Nodes < 512 || v.Nodes > 32768 || v.Work < 0 || v.Work > 8*v.Nodes+16 {
			return fmt.Errorf("invalid navigation search")
		}
		for _, ref := range v.Path {
			if !g.nav.IsValidPolyRef(ref) {
				return fmt.Errorf("invalid navigation corridor")
			}
		}
		j := &search{group: g, key: searchKey{v.Profile, v.From, v.To}, start: v.Start, goal: v.Goal, filter: next.filters[v.Profile], path: v.Path, nodes: v.Nodes, work: v.Work, version: v.Version, status: v.Status}
		if v.Restricted {
			j.filter = g.corridorFilter(j.filter, v.From, v.To)
		}
		jobs[i] = j
		next.jobs[j.key] = j
		next.publish(j)
	}
	queued := map[int]bool{}
	for _, i := range s.Queue {
		if i < 0 || i >= len(jobs) || queued[i] {
			return fmt.Errorf("invalid navigation search queue")
		}
		queued[i] = true
		j := jobs[i]
		if j.work > 0 {
			q := detour.NewNavMeshQuery()
			if err = q.Init(&j.group.nav, j.nodes); err != nil {
				return err
			}
			if err = q.FindPathSliced(j.key.from, j.key.to, j.start, j.goal, j.filter, 0); !errors.Is(err, detour.ErrInProgress) {
				return fmt.Errorf("invalid navigation frontier")
			}
			if err = q.UpdateSlicedPath(j.work); err != nil && !errors.Is(err, detour.ErrInProgress) {
				return err
			}
			j.query = q
		}
		next.queue = append(next.queue, j)
	}
	for _, r := range s.Requests {
		if r.ID == 0 || r.ID > s.Next || next.requests[r.ID] != nil || !validPoint(r.Latest) || !validPoint(r.Start) || !validPoint(r.Goal) || next.groups[r.Profile] == nil || r.Job < -1 || r.Job >= len(jobs) {
			return fmt.Errorf("invalid navigation request")
		}
		t := &ticket{latest: r.Latest, start: r.Start, goal: r.Goal, profile: r.Profile, result: Route{Status: r.Status}}
		next.requests[r.ID] = t
		if r.Job >= 0 {
			j := jobs[r.Job]
			if j.key.profile != r.Profile {
				return fmt.Errorf("navigation profile mismatch")
			}
			var e error
			t.from, _, e = j.group.project.ClosestPointOnPoly(j.key.from, r.Start)
			if e != nil {
				return e
			}
			t.to, _, e = j.group.project.ClosestPointOnPoly(j.key.to, r.Goal)
			if e != nil {
				return e
			}
			t.job = j
			j.users++
		}
	}
	return nil
}
