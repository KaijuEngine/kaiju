package navigation

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"kaijuengine.com/matrix"
	"kaijuengine.com/recastnavigation/detour"
)

type searchKey struct {
	profile  string
	from, to detour.PolyRef
}
type search struct {
	key         searchKey
	start, goal Position
	group       *runtimeGroup
	suffix      map[detour.PolyRef]int
	filter      *detour.QueryFilter
	query       *detour.NavMeshQuery
	path        []detour.PolyRef
	status      PathStatus
	version     uint64
	users       int
	nodes       int
	work        int
}
type ticket struct {
	traceAreas  []uint8 // Allocated only for an offline path trace.
	latest      Position
	start, goal Position
	from, to    Position
	profile     string
	job         *search
	version     uint64
	result      Route
}

func (w *WorldMesh) filter(p Profile) *detour.QueryFilter {
	f := detour.NewQueryFilter()
	f.IncludeFlags = 1 << Walk
	if p.SwimSpeed > 0 {
		f.IncludeFlags |= 1 << Swim
		f.AreaCost[Swim] = max(1, p.Speed/p.SwimSpeed)
	}
	if flow := w.current; flow != nil && p.SwimSpeed > 0 {
		f.TravelCost = func(a, b [3]float32, area uint8) float32 {
			d := Position(b).Subtract(a)
			dist := d.Length()
			if dist < 1e-6 {
				return 0
			}
			if area != Swim {
				return dist
			}
			c := flow((a[0]+b[0])*.5, (a[2]+b[2])*.5)
			dir := Vec2{d[0], d[2]}.Normal()
			along := c[0]*dir[0] + c[1]*dir[1]
			side := c[1]*dir[0] - c[0]*dir[1]
			sq := p.SwimSpeed*p.SwimSpeed - side*side
			if sq < 0 {
				return float32(math.Inf(1))
			}
			speed := matrix.Sqrt(sq) + along
			if speed <= .001 {
				return float32(math.Inf(1))
			}
			return dist * max(1, p.Speed/speed)
		}
	}
	return f
}
func (w *WorldMesh) Request(a, b Position, name string) (RequestID, error) {
	if w.err != nil {
		return 0, w.err
	}
	if _, ok := w.profiles[name]; !ok {
		return 0, fmt.Errorf("unknown navigation profile %q", name)
	}
	if !validPoint(a) || !validPoint(b) {
		return 0, fmt.Errorf("invalid navigation endpoint")
	}
	w.captureHeader = nil
	w.next++
	t := &ticket{latest: a, start: a, goal: b, profile: name, result: Route{Status: Pending}}
	w.requests[w.next] = t
	w.attach(t)
	return w.next, nil
}
func (w *WorldMesh) attach(t *ticket) {
	p := w.profiles[t.profile]
	g := w.groups[t.profile]
	f := w.filters[t.profile]
	h := max(p.Radius, cellSize*2)
	ext := Position{h, max(p.Step+cellHeight*2, p.Height*.8), h}
	from, a, _ := g.project.FindNearestPoly(t.start, ext, f)
	to, b, _ := g.project.FindNearestPoly(t.goal, ext, f)
	t.from, t.to = a, b
	if len(w.walkways) == 0 && !g.baseConnected(t.start, t.goal, ext, f) {
		t.result.Status = Unreachable
		return
	}
	if from == 0 || to == 0 || !w.SegmentClear(t.profile, t.start, a) || !w.SegmentClear(t.profile, b, t.goal) {
		t.result.Status = Unreachable
		if len(w.obstacles) > 0 || len(w.pending) > 0 {
			t.result.Status = Blocked
		}
		return
	}
	key := searchKey{t.profile, from, to}
	j := w.jobs[key]
	if j == nil {
		j = &search{key: key, start: a, goal: b, filter: f, group: g, status: Pending, nodes: 512, version: w.Revision << 32}
		w.jobs[key] = j
		if from == to {
			j.path = []detour.PolyRef{from}
			j.status = Ready
			j.version++
		} else if tail := w.tail(key, from); len(tail) > 0 {
			j.path = tail
			j.status = Ready
			j.version++
			w.publish(j)
		} else {
			if len(w.walkways) > 0 {
				j.filter = f
			} else {
				j.filter = g.corridorFilter(f, from, to)
			}
			w.queue = append(w.queue, j)
		}
	}
	j.users++
	t.job = j
	t.version = 0
}

// SetPosition supplies the live start for the next replan after a topology change.
func (w *WorldMesh) SetPosition(id RequestID, p Position) {
	if t := w.requests[id]; t != nil && validPoint(p) {
		t.latest = p
	}
}
func (w *WorldMesh) Cancel(id RequestID) {
	t := w.requests[id]
	if t == nil {
		return
	}
	w.captureHeader = nil
	delete(w.requests, id)
	if j := t.job; j != nil {
		j.users--
		if j.users == 0 {
			delete(w.jobs, j.key)
			d := destination{j.key.profile, j.key.to}
			delete(w.shared[d], j)
			if len(w.shared[d]) == 0 {
				delete(w.shared, d)
			}
		}
	}
}

// Step budgets polygon expansions across a bounded round-robin set of active searches.
// A long route can keep its frontier while another NPC receives a traversable prefix.
func (w *WorldMesh) Step(budget int) {
	w.metrics.Budget, w.metrics.Charged = budget, 0
	if budget <= 0 || w.err != nil {
		return
	}
	if len(w.pending) > 0 {
		w.applyOne()
		if w.err != nil {
			return
		}
	}
	const activeLimit = 32
	if len(w.queue) > 0 {
		w.captureHeader = nil
	}
	for budget > 0 && len(w.queue) > 0 {
		j := w.queue[0]
		if j.users == 0 {
			w.queue = slices.Delete(w.queue, 0, 1)
			continue
		}
		work := min(16, budget)
		w.metrics.Charged += work
		budget -= work
		if w.advanceSearch(j, work) {
			w.queue = slices.Delete(w.queue, 0, 1)
			continue
		}
		n := min(activeLimit, len(w.queue))
		copy(w.queue[:n-1], w.queue[1:n])
		w.queue[n-1] = j
	}
}

func (w *WorldMesh) advanceSearch(j *search, work int) bool {
	if j.query == nil {
		q := detour.NewNavMeshQuery()
		err := q.Init(&j.group.nav, j.nodes)
		if err == nil {
			err = q.FindPathSliced(j.key.from, j.key.to, j.start, j.goal, j.filter, 0)
		}
		if err != nil && !errors.Is(err, detour.ErrInProgress) {
			j.status = Unreachable
			j.version++
			return true
		}
		j.query = q
	}
	err := j.query.UpdateSlicedPath(work)
	j.work += work
	if errors.Is(err, detour.ErrOutOfNodes) && j.nodes < 32768 {
		j.nodes *= 2
		j.work = 0
		j.query = nil
		return false
	}
	if best := j.query.QueryData.LastBestNode; best != nil && (len(j.path) == 0 || j.path[len(j.path)-1] != best.ID) {
		count := j.query.NodePool.GetNodeCount()
		if cap(j.path) < count {
			j.path = make([]detour.PolyRef, 0, max(count, 2*cap(j.path)))
		}
		j.path = j.path[:j.query.SlicedPrefix(j.path[:cap(j.path)])]
		j.version++
		j.status = Partial
	}
	if errors.Is(err, detour.ErrInProgress) {
		if len(j.path) == 0 {
			return false
		}
		tail := w.tail(j.key, j.path[len(j.path)-1])
		if len(tail) == 0 {
			return false
		}
		j.path = append(j.path, tail[1:]...)
	}
	if w.debugSearch != nil {
		*w.debugSearch = debugSearch{j, j.query}
	}
	j.query = nil
	if len(j.path) > 0 && j.path[len(j.path)-1] == j.key.to {
		j.status = Ready
		w.publish(j)
	} else if j.filter.AcceptTile != nil {
		j.filter = w.filters[j.key.profile]
		j.work = 0
		j.path = nil
		j.status = Pending
		j.version++
		return false
	} else if len(w.obstacles) > 0 || len(w.pending) > 0 {
		j.status = Blocked
	} else {
		j.status = Unreachable
	}
	j.version++
	return true
}

// Result returns a borrowed immutable route, valid through the next simulation step.
func (w *WorldMesh) Result(id RequestID) Route {
	t := w.requests[id]
	if t == nil {
		return Route{Status: Unreachable}
	}
	if w.err != nil {
		return Route{Status: Blocked}
	}
	j := t.job
	if len(w.pending) > 0 {
		if j == nil || j.status == Blocked || t.result.Status == Blocked {
			return Route{Status: Pending}
		}
		for i := 1; i < len(t.result.Points); i++ {
			if !w.SegmentClear(t.profile, t.result.Points[i-1], t.result.Points[i]) {
				return Route{Status: Pending}
			}
		}
	}
	if j == nil || t.version == j.version {
		return t.result
	}
	t.version = j.version
	t.result.Version = j.version
	t.result.Status = j.status
	t.result.Points = t.result.Points[:0]
	t.result.Links = t.result.Links[:0]
	if t.traceAreas != nil {
		t.traceAreas = t.traceAreas[:0]
	}
	if len(j.path) == 0 {
		return t.result
	}
	last := j.path[len(j.path)-1]
	end := t.to
	if last != j.key.to {
		pt, _, err := j.group.project.ClosestPointOnPoly(last, end)
		if err != nil {
			return t.result
		}
		end = pt
	}
	n := len(j.path) + 2
	w.straightPoints = slices.Grow(w.straightPoints[:0], n*3)[:n*3]
	w.straightFlags = slices.Grow(w.straightFlags[:0], n)[:n]
	w.straightRefs = slices.Grow(w.straightRefs[:0], n)[:n]
	points, flags, refs := w.straightPoints, w.straightFlags, w.straightRefs
	crossings := detour.StraightPathAreaCrossings
	if t.traceAreas != nil {
		// Retain terrain height changes inside a single walking or swimming area.
		crossings = detour.StraightPathAllCrossings
	}
	count, err := j.straightPath(t.from, end, points, flags, refs, crossings)
	if err != nil {
		t.result.Status = Unreachable
		return t.result
	}
	for i := 0; i < count; i++ {
		pt := Position(points[i*3 : i*3+3])
		if i > 0 {
			last := t.result.Points[i-1]
			ref := refs[i-1]
			if ref == 0 {
				ref = j.key.from
			}
			_, poly, err := j.group.nav.GetTileAndPolyByRef(ref)
			if t.traceAreas != nil && err == nil {
				t.traceAreas = append(t.traceAreas, poly.GetArea())
			}
			if !w.SegmentClear(t.profile, last, pt) {
				t.result.Status = Blocked
				break
			}
			if err == nil && poly.GetType() == detour.PolyTypeOffMeshConnection {
				t.result.Links = append(t.result.Links, i)
			}
			if err == nil && j.filter.TravelCost != nil && math.IsInf(float64(j.filter.TravelCost(last, pt, poly.GetArea())), 1) {
				t.result.Status = Unreachable
				break
			}
		}
		t.result.Points = append(t.result.Points, pt)
	}
	return t.result
}
