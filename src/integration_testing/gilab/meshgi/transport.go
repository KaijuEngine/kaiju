package meshgi

import (
	"math"
	"math/bits"
	"runtime"
	"slices"
	"sync"
	"time"

	"kaijuengine.com/matrix"
)

func parallel(n int, f func(int)) {
	workers := min(runtime.GOMAXPROCS(0), 16, (n+127)/128)
	if workers < 2 {
		for i := range n {
			f(i)
		}
		return
	}
	var g sync.WaitGroup
	for i := range workers {
		g.Go(func() {
			for j := i * n / workers; j < (i+1)*n/workers; j++ {
				f(j)
			}
		})
	}
	g.Wait()
}

func hash(x uint32) uint32 {
	x ^= x >> 16
	x *= 0x7feb352d
	x ^= x >> 15
	x *= 0x846ca68b
	x ^= x >> 16
	return x
}
func unit(i uint32) scalar { return scalar(i>>8) * (1.0 / 16777216) }
func direction(n vec, id, seq uint32) vec {
	// Cranley-Patterson rotated R2 points. Sequences follow the patch,
	// independent of worker order and the number of triangles.
	seed := hash(id + 1)
	u, v := unit(seed+seq*0xc13fa9a9), unit(hash(seed)+seq*0x91e10da5)
	a := vec{0, 1, 0}
	if matrix.Abs(n[1]) > .95 {
		a = vec{1, 0, 0}
	}
	b := n.Cross(a).Normal()
	r := matrix.Sqrt(u)
	return b.Scale(r * matrix.Cos(v*2*math.Pi)).Add(n.Cross(b).Scale(r * matrix.Sin(v*2*math.Pi))).Add(n.Scale(matrix.Sqrt(1 - u)))
}

func (s *Solver) direct(p, n, rho vec, l Light, seed uint32) vec {
	dest := l.Position
	area := l.U.Cross(l.V).Length()
	if area > 0 {
		dest = dest.Add(l.U.Scale(unit(hash(seed)) - .5)).Add(l.V.Scale(unit(hash(seed+0x91e10da5)) - .5))
	}
	start := p.Add(n.Scale(offset))
	d := dest.Subtract(start)
	a := n.Dot(d)
	if a <= 0 {
		return vec{}
	}
	r2 := max(scalar(.01), d.LengthSquared())
	b := scalar(1)
	if area > 0 {
		cos := max(0, -l.Normal.Dot(d)/matrix.Sqrt(r2))
		b = cos * area
		if l.Spot {
			b *= min(1, max(0, (cos-.96)*40))
		}
	}
	if b <= 0 || s.Screen.blocks(start, dest) || s.scene.Occluded(start, d, .99999) {
		return vec{}
	}
	return l.Power.Multiply(rho).Scale(a * b / (math.Pi * r2 * matrix.Sqrt(r2)))
}
func (s *Solver) Direct(h Hit, l Light) vec { return s.direct(h.Position, h.Normal, h.Albedo, l, 1) }

type candidate struct {
	hit            Hit
	path           link
	ordinal        uint32
	fresh, blocked bool
}
type task struct {
	start, n, fresh int
	invalid         int
	next            uint32
	result          [depth]vec
	direct          vec
	previous        vec
}

// Budget optionally fixes the total number of hemisphere samples and
// attempted fresh rays. Stale references ALWAYS force fresh queries.
// Compare the actual counts in Stats before claiming equal work.
type Budget struct{ Total, Fresh int }

func (s *Solver) valid(l link) bool {
	// A static hit with no resident donor remains a zero contribution
	// until its next refresh. Never redirect it to another surface.
	if l.slot < 0 {
		return l.slot != -3
	}
	return s.pages[int(l.slot)/cells].generation == l.generation
}
func (s *Solver) gather(j int) {
	id := s.active[j]
	t, a := &s.tiles[id], &s.work[id]
	seq := t.next
	avail := min(uint32(window), seq)
	for k := range a.n {
		q := &s.candidates[a.start+k]
		*q = candidate{}
		// Walk a different portion of the ring on each frame.
		if k >= a.fresh && uint32(k-a.fresh) < avail {
			ix := (uint32(k-a.fresh) + hash(uint32(id)+uint32(s.frame)*0x91e10da5)) % avail
			l := t.links[ix]
			if s.valid(l) {
				q.path = l
				q.blocked = l.slot >= 0 && s.Screen.blocks(t.Position, l.point)
				continue
			}
			a.invalid++
		}
		q.fresh = true
		q.ordinal = seq
		seq++
		origin := t.Position.Add(t.Normal.Scale(offset))
		d := direction(t.Normal, uint32(id), q.ordinal)
		q.path.slot = -1
		q.path.point = d
		if h, ok := s.scene.Trace(origin, d, matrix.FloatMax); ok {
			q.hit = h
			q.path = link{slot: -2, point: h.Position}
			q.blocked = s.Screen.blocks(t.Position, h.Position)
		}
	}
	a.next = seq
}

// After a refit, paths ending on the old placement fail their generation
// check. Previously clear segments through the new bounds also need a trace.
// Unknown endpoints are conservative. A batch of changes discards all pages.
func (s *Solver) refit() {
	world := s.scene
	if world.revision != s.revision+1 {
		clear(s.buckets)
		clear(s.pages)
		s.free = 0
	} else {
		for i := range s.free {
			p := &s.pages[i]
			if int(p.key.instance) == world.changed {
				p.generation++
				p.mask = 0
				p.last = -4
			}
		}
		parallel(s.free, func(i int) {
			for m := s.pages[i].mask; m != 0; m &= m - 1 {
				t := &s.tiles[i*cells+bits.TrailingZeros16(m)]
				start := t.Position.Add(t.Normal.Scale(offset))
				for j := range min(t.next, window) {
					l := &t.links[j]
					if l.slot == -2 || !s.valid(*l) || overlaps(start, *l, world.changedMin, world.changedMax) {
						l.slot = -3
					}
				}
			}
		})
	}
	s.revision = world.revision
}

func overlaps(o vec, l link, lo, hi vec) bool {
	d, end := l.point.Subtract(o), scalar(1)
	if l.slot == -1 {
		d, end = l.point, matrix.FloatMax
	}
	start := scalar(0)
	for k := range 3 {
		a, b := lo[k]-offset-o[k], hi[k]+offset-o[k]
		if d[k] == 0 {
			if a > 0 || b < 0 {
				return false
			}
			continue
		}
		x, y := a/d[k], b/d[k]
		start = max(start, min(x, y))
		end = min(end, max(x, y))
		if end < start {
			return false
		}
	}
	return true
}

func (s *Solver) prepareVictims() {
	s.victimsReady = true
	s.victims = s.victims[:0]
	for i := range s.free {
		s.victims = append(s.victims, i)
	}
	slices.SortFunc(s.victims, func(x, y int) int { return s.pages[y].last - s.pages[x].last })
}

func (s *Solver) begin(camera Camera, b Budget) {
	old := s.previous
	s.frame++
	s.stats = Stats{Bytes: s.stats.Bytes}
	changed := s.revision != s.scene.revision
	if changed {
		s.refit()
	}
	if s.frame == 1 || camera != old || changed {
		s.discover(camera)
		s.previous = camera
	}
	s.victimsReady = false
	// Touch existing visible pages before allowing new ones to evict.
	for _, h := range s.view {
		if h.Instance >= 0 {
			k, _, _ := s.coordinates(h)
			if i := s.find(k); i >= 0 {
				s.pages[i].seen = s.frame
			}
		}
	}
	for _, h := range s.view {
		if h.Instance < 0 {
			continue
		}
		s.stats.Visible++
		if s.request(h, true) < 0 {
			s.stats.Misses++
		}
	}
	s.active = s.active[:0]
	for pi := range s.free {
		p := &s.pages[pi]
		if p.last < s.frame-2 {
			continue
		}
		p.pinned = s.frame // pin through the parallel gather and publication
		for m := p.mask; m != 0; m &= m - 1 {
			s.active = append(s.active, pi*cells+bits.TrailingZeros16(m))
		}
	}
	n := len(s.active)
	s.stats.Active = n
	if n == 0 {
		return
	}
	total := n * s.cfg.Rays
	if b.Total > 0 {
		total = min(total, b.Total)
	}
	fresh := total / 8
	if b.Total > 0 {
		fresh = min(total, max(0, b.Fresh))
	}
	// Rotate who gets the extra sample when the budget is fractional.
	offset := int(hash(uint32(s.frame))) % n
	phase := int(hash(uint32(s.frame)+17)) % total
	used := 0
	for j, id := range s.active {
		rank := (j + offset) % n
		count := (rank+1)*total/n - rank*total/n
		// Distribute fresh rays over the samples actually assigned,
		// including budgets smaller than the active receiver count.
		f := ((used+count)*fresh+phase)/total - (used*fresh+phase)/total
		if b.Total == 0 && s.tiles[id].next < window {
			f = count
		}
		s.work[id] = task{start: used, n: count, fresh: min(count, f)}
		used += count
	}
	// New camera samples have no replay history. Spend the fresh quota
	// there first and remove the same amount from warm receivers.
	if b.Total > 0 {
		debt := 0
		for _, id := range s.active {
			a := &s.work[id]
			need := max(0, a.n-int(min(s.tiles[id].next, window))-a.fresh)
			a.fresh += need
			debt += need
		}
		for _, id := range s.active {
			if debt == 0 {
				break
			}
			a := &s.work[id]
			give := min(debt, a.fresh-max(0, a.n-int(min(s.tiles[id].next, window))))
			a.fresh -= give
			debt -= give
		}
	}
}
func (s *Solver) commit() {
	// Only a serial pass changes page identities. No worker can retain
	// a pointer into the pool across this boundary.
	for _, id := range s.active {
		t, a := &s.tiles[id], &s.work[id]
		p := &s.pages[id/cells]
		s.stats.Invalidated += a.invalid
		for k := range a.n {
			q := &s.candidates[a.start+k]
			if !q.fresh {
				s.stats.Replayed++
				if p.seen == s.frame && q.path.slot >= 0 && s.valid(q.path) {
					s.pages[int(q.path.slot)/cells].last = s.frame
				}
				continue
			}
			s.stats.Fresh++
			if q.path.slot == -2 {
				// Restrict admission to the first ring of hidden donors. Deeper
				// bounces follow the existing resident graph.
				var slot int
				if p.seen == s.frame {
					slot = s.request(q.hit, false)
				} else {
					slot = s.locate(q.hit)
				}
				if slot >= 0 {
					q.path.slot = int32(slot)
					q.path.generation = s.pages[slot/cells].generation
				}
			}
			t.links[q.ordinal%window] = q.path
		}
		t.next = a.next
	}
	// A page seen indirectly only by other hidden pages must eventually
	// expire. Refresh recency from visible receivers and their real donors.
	for i := range s.free {
		p := &s.pages[i]
		if p.seen == s.frame {
			p.last = s.frame
		}
		s.stats.Resident += bits.OnesCount16(p.mask)
	}
	s.stats.Pages = s.free
}
func (s *Solver) locate(h Hit) int {
	k, x, y := s.coordinates(h)
	j := s.find(k)
	if j < 0 {
		return -1
	}
	off := int(floor(x)&3) + side*int(floor(y)&3)
	id := j*cells + off
	if s.pages[j].mask&(1<<off) == 0 || !s.compatible(h, &s.tiles[id]) {
		return -1
	}
	return id
}

func (s *Solver) Update(camera Camera, light Light) Stats {
	return s.UpdateBudget(camera, light, Budget{})
}
func (s *Solver) UpdateBudget(camera Camera, light Light, b Budget) Stats {
	if s.graph != nil {
		return s.graph.update(camera, light, b)
	}
	start := time.Now()
	changed := s.revision != s.scene.revision
	s.begin(camera, b)
	ready := time.Now()
	parallel(len(s.active), s.gather)
	s.commit()
	traced := time.Now()
	moved := changed || light != s.lastLight || s.Screen != s.lastScreen
	prevScreen := s.lastScreen
	s.lastLight = light
	s.lastScreen = s.Screen
	parallel(len(s.active), func(j int) {
		id := s.active[j]
		t := &s.tiles[id]
		a := &s.work[id]
		a.previous = t.Direct
		if moved || t.age == 0 || t.touched != s.frame-1 || light.U != (vec{}) {
			a.direct = s.direct(t.Position, t.Normal, t.Albedo, light, uint32(s.frame)*0x91e10da5+uint32(id))
		} else {
			a.direct = t.Direct
		}
	})
	for _, id := range s.active {
		t := &s.tiles[id]
		if moved || t.age == 0 || t.touched != s.frame-1 || light.U != (vec{}) {
			s.stats.Direct++
		}
		if t.touched != s.frame-1 {
			t.age = 0
			s.work[id].previous = s.work[id].direct
			t.bounce = [depth]vec{}
			t.Indirect = vec{}
		}
		t.touched = s.frame
		t.Direct = s.work[id].direct
	}
	if !s.cfg.DisableHierarchy && moved {
		s.project(prevScreen)
	}
	parallel(len(s.active), s.transport)
	for _, id := range s.active {
		t, a := &s.tiles[id], &s.work[id]
		if a.n == 0 {
			// The display filter must never feed on its own previous output.
			t.Indirect = vec{}
			for _, v := range t.bounce {
				t.Indirect.AddAssign(v)
			}
			continue
		}
		t.age++
		t.Indirect = vec{}
		for k, v := range a.result {
			prior := t.bounce[k]
			alpha := 1 / scalar(min(t.age, 32))
			if moved {
				alpha = max(alpha, .16)
				if !s.cfg.DisableHierarchy {
					p := &s.fine[id/cells]
					delta := p.change[min(k, 1)]
					prior.ScaleAssign(1 + .45*delta)
				}
			}
			t.bounce[k] = prior.Add(v.Subtract(prior).Scale(alpha))
			t.Indirect.AddAssign(t.bounce[k])
		}
	}
	parallel(len(s.active), s.resolve)
	for _, id := range s.active {
		s.tiles[id].Indirect = s.work[id].result[0]
	}
	end := time.Now()
	s.stats.DiscoverTime = ready.Sub(start)
	s.stats.TraceTime = traced.Sub(ready)
	s.stats.LightingTime = end.Sub(traced)
	s.stats.Total = end.Sub(start)
	return s.stats
}

func (s *Solver) transport(j int) {
	id := s.active[j]
	a, t := &s.work[id], &s.tiles[id]
	if a.n == 0 {
		return
	}
	for _, q := range s.candidates[a.start : a.start+a.n] {
		if q.blocked || q.path.slot < 0 || !s.valid(q.path) {
			continue
		}
		donor := &s.tiles[q.path.slot]
		if donor.touched != s.frame {
			continue
		}
		a.result[0].AddAssign(donor.Direct)
		for k := 1; k < depth; k++ {
			a.result[k].AddAssign(donor.bounce[k-1])
		}
	}
	rho := t.Albedo.Scale(1 / scalar(a.n))
	for k := range a.result {
		a.result[k].MultiplyAssign(rho)
	}
}

// Filter only the displayed radiance. The unmixed per-bounce history
// stays available for subsequent transport and camera disocclusion.
func (s *Solver) resolve(j int) {
	id := s.active[j]
	t := &s.tiles[id]
	p := &s.pages[id/cells]
	key := p.key
	var sum vec
	var weight scalar
	x := int(p.key.u)*side + id%side
	y := int(p.key.v)*side + id%cells/side
	for v := y - 1; v <= y+1; v++ {
		for u := x - 1; u <= x+1; u++ {
			key.u, key.v = int32(u>>2), int32(v>>2)
			i := id / cells
			if key != p.key {
				i = s.find(key)
			}
			off := (u & 3) + (v&3)*4
			if i < 0 || s.pages[i].mask&(1<<off) == 0 {
				continue
			}
			q := &s.tiles[i*cells+off]
			if q.touched != s.frame || q.age == 0 || q.Normal.Dot(t.Normal) < .95 ||
				matrix.Abs(t.Position.Subtract(q.Position).Dot(t.Normal)) > s.cfg.Spacing*.15 ||
				t.Albedo.Subtract(q.Albedo).LengthSquared() > .04 {
				continue
			}
			w := scalar(1) / scalar(1+(x-u)*(x-u)+(y-v)*(y-v))
			sum.AddAssign(q.Indirect.Scale(w))
			weight += w
		}
	}
	if weight > 0 {
		s.work[id].result[0] = sum.Scale(1 / weight)
	}
}
