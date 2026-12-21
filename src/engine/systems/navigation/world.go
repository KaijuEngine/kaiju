package navigation

import (
	"fmt"
	"maps"
	"math/bits"
	"slices"
	"time"

	"kaijuengine.com/recastnavigation/detour"
)

// Service is the game-facing contract. A world and its requests belong to one simulation thread.
type Service interface {
	Planner
	Silhouettes
	DebugSurface
	ConstrainStep(string, Position, Position) bool
	Profile(string) (Profile, bool)
	SegmentClear(string, Position, Position) bool
}
type Runtime interface {
	SetPosition(RequestID, Position)
	Service
	ApplyChanges() error
	Capture() ([]byte, error)
	Restored([]byte) (Runtime, error)
}

// RuntimeFactory opens a baked map using the game's water field, when present.
type RuntimeFactory func(*Mesh, CurrentSampler) (Runtime, error)

func OpenRuntime(asset *Mesh, current CurrentSampler) (Runtime, error) { return Open(asset, current) }

type layerState struct {
	committedWalkways map[string][][3]Position
	walkways          map[string][][3]Position
	key               TileCoord
	baked             BakedLayer
	slot, ref         detour.TileRef
	committed         map[string]orientedBox
	cuts              map[string]orientedBox
}
type runtimeGroup struct {
	profile    Profile
	nav        detour.NavMesh
	layers     map[TileCoord][]*layerState
	base       detour.NavMeshQuery
	components map[uint16]map[detour.PolyRef]int
	sectors    map[uint16]*sectorGraph
	project    detour.NavMeshQuery
}
type WorldMesh struct {
	debugSearch     *debugSearch
	metrics         PlannerMetrics
	topology        [32]byte
	walkways        map[string][][3]Position
	captureIDs      []RequestID
	captureJobs     map[*search]int
	captureHeader   []byte
	captureRevision uint64
	profileIndex    map[string]uint32
	filters         map[string]*detour.QueryFilter
	asset           *Mesh
	profiles        map[string]Profile
	groups          map[string]*runtimeGroup
	ordered         []*runtimeGroup
	current         CurrentSampler
	obstacles       map[string]orientedBox
	requests        map[RequestID]*ticket
	shared          map[destination]map[*search]bool
	jobs            map[searchKey]*search
	queue           []*search
	next            RequestID
	dirty           map[*layerState]bool
	pending         []layerWork
	Revision        uint64
	err             error
	// Scratch space belongs to this simulation thread. Result copies waypoints to the ticket.
	straightPoints []float32
	straightFlags  []uint8
	straightRefs   []detour.PolyRef
}

// PlannerMetrics is a simulation-thread snapshot for the current detail mesh.
// Charged is the polygon budget allocated to searches in the last Step, not
// the number of distinct nodes visited. Replans counts individual requests.
type PlannerMetrics struct {
	Budget         int       `json:"budget"`
	Charged        int       `json:"charged"`
	Requests       int       `json:"requests"`
	Queued         int       `json:"queued"`
	PendingLayers  int       `json:"pendingLayers"`
	Revision       uint64    `json:"revision"`
	Edits          uint64    `json:"edits"`
	Replans        uint64    `json:"replans"`
	LastRebuildNS  int64     `json:"lastRebuildNs"`
	TotalRebuildNS int64     `json:"totalRebuildNs"`
	LastTile       TileCoord `json:"lastTile"`
	LastLayer      int32     `json:"lastLayer"`
}

func (w *WorldMesh) Metrics() PlannerMetrics {
	m := w.metrics
	m.Requests, m.Queued = len(w.requests), len(w.queue)
	m.PendingLayers, m.Revision = len(w.pending), w.Revision
	return m
}

type layerWork struct {
	g *runtimeGroup
	l *layerState
}

func Open(asset *Mesh, current CurrentSampler) (*WorldMesh, error) {
	var decoder layerDecoder
	if asset == nil || asset.Version != meshVersion || len(asset.Profiles) == 0 {
		return nil, ErrUnavailable
	}
	w := &WorldMesh{asset: asset, current: current, profiles: make(map[string]Profile), groups: make(map[string]*runtimeGroup), obstacles: make(map[string]orientedBox), requests: make(map[RequestID]*ticket), jobs: make(map[searchKey]*search), dirty: make(map[*layerState]bool)}
	w.shared = make(map[destination]map[*search]bool)
	w.filters = make(map[string]*detour.QueryFilter)
	w.profileIndex = make(map[string]uint32, len(asset.Profiles))
	for i, p := range asset.Profiles {
		w.profileIndex[p.Name] = uint32(i)
		w.filters[p.Name] = w.filter(p)
		if err := p.Validate(); err != nil {
			return nil, err
		}
		if _, ok := w.profiles[p.Name]; ok {
			return nil, fmt.Errorf("duplicate navigation profile %q", p.Name)
		}
		w.profiles[p.Name] = p
	}
	for _, group := range asset.Groups {
		var p Profile
		for _, v := range asset.Profiles {
			if group.matches(v) {
				p = v
				break
			}
		}
		if p.Name == "" {
			return nil, fmt.Errorf("navigation clearance group has no profile")
		}
		g := &runtimeGroup{profile: p, layers: make(map[TileCoord][]*layerState)}
		n := 0
		for _, t := range group.Tiles {
			n += len(t.Layers)
		}
		if n > 1<<18 {
			return nil, fmt.Errorf("navigation mesh has too many layers")
		}
		slots := max(1, n)
		polyBits := min(14, 22-bits.Len(uint(slots-1)))
		if err := g.nav.Init(&detour.NavMeshParams{TileWidth: TileSize, TileHeight: TileSize, MaxTiles: int32(slots), MaxPolys: 1 << polyBits}); err != nil {
			return nil, err
		}
		if err := g.project.Init(&g.nav, 32); err != nil {
			return nil, err
		}
		for _, t := range group.Tiles {
			if _, ok := g.layers[t.TileCoord]; ok {
				return nil, fmt.Errorf("duplicate navigation tile %v", t.TileCoord)
			}
			for _, b := range t.Layers {
				if !validPoint(b.Origin) || !validPoint(b.Limit) || b.Origin[0] != float32(t.X)*TileSize || b.Origin[2] != float32(t.Z)*TileSize {
					return nil, fmt.Errorf("invalid navigation layer bounds")
				}
				raw, err := decoder.unpack(b)
				if err != nil {
					return nil, err
				}
				data := slices.Clone(raw[layerCells*3:])
				ref, err := g.nav.AddTile(data, 0, 0)
				if err != nil {
					return nil, err
				}
				if g.nav.GetTileAt(t.X, t.Z, b.Layer) == nil {
					return nil, fmt.Errorf("misplaced navigation layer")
				}
				g.layers[t.TileCoord] = append(g.layers[t.TileCoord], &layerState{key: t.TileCoord, baked: b, slot: ref, ref: ref})
			}
		}
		for i := range g.nav.Tiles {
			canonicalPortals(&g.nav.Tiles[i])
		}
		g.indexBase()
		for _, v := range asset.Profiles {
			if group.matches(v) {
				g.indexComponents(w.filters[v.Name].IncludeFlags)
				if w.groups[v.Name] != nil {
					return nil, fmt.Errorf("duplicate navigation clearance group")
				}
				w.groups[v.Name] = g
			}
		}
		w.ordered = append(w.ordered, g)
	}
	if len(w.groups) != len(w.profiles) {
		return nil, fmt.Errorf("missing navigation clearance group")
	}
	w.topology = asset.topologyDigest()
	return w, nil
}
func (w *WorldMesh) Profile(name string) (Profile, bool) { p, ok := w.profiles[name]; return p, ok }
func (w *WorldMesh) Error() error                        { return w.err }

// PendingLayers reports how many dirty layers remain in the rebuild queue.
func (w *WorldMesh) PendingLayers() int { return len(w.pending) }

func (w *WorldMesh) SetSilhouette(id string, box Box, enabled bool) error {
	if id == "" || len(id) > 128 {
		return fmt.Errorf("invalid silhouette ID")
	}
	if !enabled {
		w.RemoveSilhouette(id)
		return nil
	}
	if !box.Valid() {
		return fmt.Errorf("invalid silhouette box")
	}
	old, exists := w.obstacles[id]
	if exists && old.Box == box {
		return nil
	}
	w.metrics.Edits++
	w.captureHeader = nil
	if exists {
		w.mark(id, old, false)
	}
	b := box.oriented()
	w.obstacles[id] = b
	w.mark(id, b, true)
	return nil
}
func (w *WorldMesh) RemoveSilhouette(id string) {
	if b, ok := w.obstacles[id]; ok {
		w.metrics.Edits++
		w.captureHeader = nil
		delete(w.obstacles, id)
		w.mark(id, b, false)
	}
}
func (g *runtimeGroup) visitBounds(b bounds, pad float32, fn func(*layerState)) {
	each := func(k TileCoord) {
		for _, l := range g.layers[k] {
			fn(l)
		}
	}
	nx := int64(coord(b.hi[0]+pad) - coord(b.lo[0]-pad) + 1)
	nz := int64(coord(b.hi[2]+pad) - coord(b.lo[2]-pad) + 1)
	if nx*nz <= int64(len(g.layers)+16) {
		eachCoord(b, pad, each)
		return
	}
	// Keep very large sparse queries proportional to occupied space.
	keys := make([]TileCoord, 0)
	for k := range g.layers {
		if tileOverlaps(k, b, pad) {
			keys = append(keys, k)
		}
	}
	slices.SortFunc(keys, lessCoord)
	for _, k := range keys {
		each(k)
	}
}
func (w *WorldMesh) mark(id string, b orientedBox, enable bool) {
	for _, g := range w.ordered {
		g.visitBounds(b.bounds, g.profile.Radius+cellSize, func(l *layerState) {
			if l.baked.Limit[1]+g.profile.Height < b.bounds.lo[1] || l.baked.Origin[1] > b.bounds.hi[1]+cellHeight {
				return
			}
			if enable {
				if l.cuts == nil {
					l.cuts = make(map[string]orientedBox)
				}
				l.cuts[id] = b
			} else {
				if _, ok := l.cuts[id]; !ok {
					return
				}
				delete(l.cuts, id)
			}
			if !w.dirty[l] {
				w.dirty[l] = true
				w.pending = append(w.pending, layerWork{g, l})
			}
		})
	}
}
func (w *WorldMesh) SegmentClear(name string, a, b Position) bool {
	p, ok := w.profiles[name]
	if !ok || !validPoint(a) || !validPoint(b) {
		return false
	}
	if len(w.obstacles) == 0 {
		return true
	}
	box := bounds{a, a}
	box.add(b)
	clear := true
	w.groups[name].visitBounds(box, p.Radius, func(l *layerState) {
		if !clear {
			return
		}
		for _, o := range l.cuts {
			if o.intersects(a, b, p) {
				clear = false
				break
			}
		}
	})
	return clear
}
func rebuildLayer(g *runtimeGroup, l *layerState) error {
	var decoder layerDecoder
	raw, err := decoder.unpack(l.baked)
	if err != nil {
		return err
	}
	poly := raw[3*layerCells:]
	if len(l.cuts) != 0 || len(l.walkways) != 0 {
		h, a, c := raw[:layerCells], raw[layerCells:2*layerCells], raw[2*layerCells:3*layerCells]
		paintLayer(g, l, h, a)
		bounds := l.baked
		// The baked swim polygon is at a swimmer's feet. Ice raises the surface
		// beyond the original tile's vertical query bounds.
		for _, faces := range l.walkways {
			for _, face := range faces {
				for _, v := range face {
					bounds.Limit[1] = max(bounds.Limit[1], v[1]+cellHeight)
				}
			}
		}
		// Restore authored links from the rest mesh even when this layer was
		// completely removed by a previous cut.
		base := g.base.Nav.GetTileAt(l.key.X, l.key.Z, l.baked.Layer)
		var links []Link
		for _, con := range base.OffMeshCons {
			links = append(links, linkFrom(con))
		}
		poly, err = buildLayer(l.key, bounds, h, a, c, g.profile, links)
		if err != nil {
			return err
		}
	}
	if l.ref != 0 {
		if _, err = g.nav.RemoveTile(l.ref); err != nil {
			return err
		}
		l.ref = 0
	}
	if len(poly) > 0 {
		l.ref, err = g.nav.AddTile(slices.Clone(poly), 0, l.slot)
	}
	if err == nil {
		g.sortPortalsAround(l.key)
	}
	return err
}

func paintLayer(g *runtimeGroup, l *layerState, h, a []byte) {
	l.paintWalkways(h, a, g.profile)
	p := g.profile
	p.Radius += cellSize * .71
	for _, box := range l.cuts {
		origin := l.baked.Origin
		x0 := max(0, int((box.bounds.lo[0]-p.Radius-origin[0])/cellSize)-1)
		x1 := min(width-1, int((box.bounds.hi[0]+p.Radius-origin[0])/cellSize)+1)
		z0 := max(0, int((box.bounds.lo[2]-p.Radius-origin[2])/cellSize)-1)
		z1 := min(width-1, int((box.bounds.hi[2]+p.Radius-origin[2])/cellSize)+1)
		for z := z0; z <= z1; z++ {
			for x := x0; x <= x1; x++ {
				i := x + z*width
				if a[i] == 0 {
					continue
				}
				v := Position{origin[0] + (float32(x)+.5)*cellSize, origin[1] + float32(h[i])*cellHeight, origin[2] + (float32(z)+.5)*cellSize}
				if box.intersects(v, v, p) {
					a[i] = 0
				}
			}
		}
	}
}
func (w *WorldMesh) VisitPolygons(profile string, lo, hi Position, visit func([]Position, uint8)) {
	g := w.groups[profile]
	if g == nil || visit == nil || !validPoint(lo) || !validPoint(hi) {
		return
	}
	g.visitBounds(bounds{lo, hi}, 0, func(l *layerState) {
		if l.ref == 0 {
			return
		}
		t := g.nav.GetTileAt(l.key.X, l.key.Z, l.baked.Layer)
		if t == nil {
			return
		}
		var points [detour.VertsPerPolygon]Position
		for i := range t.Polys {
			p := &t.Polys[i]
			if p.GetArea() == Swim && w.profiles[profile].SwimSpeed == 0 {
				continue
			}
			for j := 0; j < int(p.VertCount); j++ {
				v := int(p.Verts[j]) * 3
				points[j] = Position(t.Verts[v : v+3])
			}
			visit(points[:p.VertCount], p.GetArea())
		}
	})
}

// ApplyChanges flushes authored boxes before an editor snapshot or initial world tick.
func (w *WorldMesh) ApplyChanges() error {
	for len(w.pending) > 0 && w.err == nil {
		w.applyOne()
	}
	return w.err
}
func (w *WorldMesh) applyOne() {
	op := w.pending[0]
	w.pending = w.pending[1:]
	delete(w.dirty, op.l)
	started := time.Now()
	w.err = rebuildLayer(op.g, op.l)
	w.metrics.LastRebuildNS = time.Since(started).Nanoseconds()
	w.metrics.TotalRebuildNS += w.metrics.LastRebuildNS
	w.metrics.LastTile, w.metrics.LastLayer = op.l.key, op.l.baked.Layer
	op.l.committed = maps.Clone(op.l.cuts)
	op.l.committedWalkways = maps.Clone(op.l.walkways)
	w.Revision++
	// Detour nodes and finished corridors only need a new search when they touch
	// the edited layer. A waiting request is also awakened by an opening.
	stale := make(map[*search]bool)
	slot := op.g.nav.DecodePolyIdTile(detour.PolyRef(op.l.slot))
	touches := func(ref detour.PolyRef) bool { return op.g.nav.DecodePolyIdTile(ref) == slot }
	for key, j := range w.jobs {
		if j.group != op.g {
			continue
		}
		changed := w.err != nil || j.status == Blocked || touches(key.from) || touches(key.to) || slices.ContainsFunc(j.path, touches)
		if !changed && j.query != nil {
			for i := 1; i <= j.query.NodePool.GetNodeCount(); i++ {
				ref := j.query.NodePool.GetNodeAtIdx(uint32(i)).ID
				t := op.g.nav.Tiles[op.g.nav.DecodePolyIdTile(ref)].Header
				if touches(ref) || t != nil && t.X >= op.l.key.X-1 && t.X <= op.l.key.X+1 && t.Y >= op.l.key.Z-1 && t.Y <= op.l.key.Z+1 {
					changed = true
					break
				}
			}
		}
		if changed {
			stale[j] = true
			delete(w.jobs, key)
			delete(w.shared[destination{key.profile, key.to}], j)
		}
	}
	w.queue = slices.DeleteFunc(w.queue, func(j *search) bool { return stale[j] || j.users == 0 })
	var ids []RequestID
	for id, t := range w.requests {
		if stale[t.job] || t.job == nil && (t.result.Status == Blocked || len(w.walkways) > 0 && t.result.Status == Unreachable) {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	w.metrics.Replans += uint64(len(ids))
	for _, id := range ids {
		t := w.requests[id]
		t.start = t.latest
		t.job = nil
		t.version = 0
		t.result = Route{Status: Pending}
		if w.err == nil {
			w.attach(t)
		} else {
			t.result.Status = Blocked
		}
	}
}
