// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"sync"
	"sync/atomic"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
	"kaijuengine.com/tinybvh"
)

// Integrate the projected area on the unit hemisphere by summing the
// oriented great-circle arcs. Clip to the receiver's horizon first.
// The incoming polygon winds toward the observer, hence the minus sign.
func projectedWeight(poly exteriorPolygon, eye, n contactPoint) float64 {
	var first, last contactPoint
	count := 0
	total := 0.
	arc := func(a, b contactPoint) float64 {
		u := a.Cross(b)
		s := math.Sqrt(u.Dot(u))
		if s == 0 {
			return 0
		}
		return u.Dot(n) * math.Atan2(s, a.Dot(b)) / s
	}
	emit := func(p contactPoint) {
		if count == 0 {
			first = p
		} else {
			total += arc(last, p)
		}
		count++
		last = p
	}
	a := poly[len(poly)-1].Subtract(eye)
	da := a.Dot(n)
	for _, corner := range poly {
		b := corner.Subtract(eye)
		db := b.Dot(n)
		if da*db < 0 {
			emit(a.Add(b.Subtract(a).Scale(da / (da - db))))
		}
		if db >= 0 {
			emit(b)
		}
		a, da = b, db
	}
	if count < 3 {
		return 0
	}
	return max(0, -(total+arc(last, first))/(2*math.Pi))
}

type packetTerm struct {
	id, mask int
	mass     float64
}

// Select a minimum squared error equal-weight subset. For any cardinality
// the best subset contains the largest positive coefficients. This permits
// dropping weak members without admitting a single unsupported path.
func choosePacket(start, end int, w []float64) packetTerm {
	var ids [8]int
	size := 0
	c := packetTerm{id: start >> 3}
	for i := start; i < end; i++ {
		v := w[i]
		if v <= 0 {
			continue
		}
		j := size
		for j > 0 && w[ids[j-1]] < v {
			ids[j] = ids[j-1]
			j--
		}
		ids[j] = i
		size++
		c.mass += v
	}
	best, part, mask := math.Inf(1), 0., 0
	for j, i := range ids[:size] {
		mask |= 1 << (i & 7)
		part += w[i]
		loss := (c.mass - 2*part) / float64(j+1)
		if loss < best {
			best, c.mask = loss, mask
		}
	}
	return c
}

type packetObject struct {
	group []packetTerm
	mass  float64
	k     int
}

func (b *packetBuilder) encode(weights []float64, dst []uint32) error {
	limit := len(dst)
	obj := b.budget[:0]
	pool := b.groups[:0]
	clear(dst)
	if b.intervals != nil {
		if err := encodeIntervalRow(weights, b.intervals, dst); err != nil {
			return err
		}
		if b.flux != nil {
			b.flux.refine(weights, dst)
		}
		return nil
	}
	for z, a := range b.offsets[:len(b.offsets)-1] {
		g := packetObject{k: 1}
		base := len(pool)
		for j := a; j < b.offsets[z+1]; j = (j | 7) + 1 {
			c := choosePacket(j, min((j|7)+1, b.offsets[z+1]), weights)
			if c.mask == 0 {
				continue
			}
			pool = append(pool, c)
			g.mass += c.mass
		}
		if g.mass > 0 {
			g.group = pool[base:]
			obj = append(obj, g)
		}
	}
	b.budget = obj
	b.groups = pool
	if len(obj) > limit {
		return errors.New("charts: packet object budget")
	}
	used := len(obj)
	for used < limit {
		high, best := 0., -1
		for j, g := range obj {
			if len(g.group) <= g.k {
				continue
			}
			score := g.mass / float64(g.k*(g.k+1))
			if score > high {
				high, best = score, j
			}
		}
		if best < 0 {
			break
		}
		obj[best].k++
		used++
	}

	at := 0
	emit := func(c packetTerm, w float64) {
		v := packetBits(w)
		if v != 0 {
			dst[at] = uint32(c.id) | uint32(c.mask)<<13 | v<<21
			at++
		}
	}
	for _, g := range obj {
		if len(g.group) == g.k {
			for _, c := range g.group {
				emit(c, c.mass)
			}
			continue
		}
		// Preserve projected extent per stratum. Choose its midpoint in
		// cumulative projected measure along the original surface ordering.
		step := g.mass / float64(g.k)
		j := 0
		hi := g.group[0].mass
		for slot := range g.k {
			x := (float64(slot) + .5) * step
			for x > hi && j+1 < len(g.group) {
				j++
				hi += g.group[j].mass
			}
			emit(g.group[j], step)
		}
	}
	return nil
}
func packetBits(w float64) uint32 {
	if w < 0x1p-30 {
		return uint32(math.Ldexp(w, 36))
	}
	m, e := math.Frexp(w)
	return uint32(e+30)<<6 | (uint32(m*128) - 64)
}

type packetBuilder struct {
	flux      *fluxScratch
	intervals []packetPanel
	offsets   []int
	budget    []packetObject
	groups    []packetTerm
}

type packetPanel struct {
	p, n   matrix.Vec3
	face   uint32
	region exteriorPolygon
}

func panelPoint(f contactFace, q incident.SurfaceQuery) (matrix.Vec3, matrix.Vec3) {
	u, v := f.p[1].Subtract(f.p[0]), f.p[2].Subtract(f.p[0])
	return f.p[0].Add(u.Scale(q.U)).Add(v.Scale(q.V)), u.Cross(v).Normal()
}

// FillPacketRows builds unlit links directly into the destination. The
// geometry-only operator is deterministic across workers. Each receiving
// footprint owns exactly four equal-area first-hit estimates. Independent
// ray origins and all original blockers apply before reducing a row.
func FillPacketRows(parts []Placement, l Layout, a *PieceAtlas, basis []incident.SurfaceQuery, stride int, dst []uint32, progress func(int)) error {
	if a == nil || len(dst) != len(a.Queries)*stride {
		return errors.New("charts: invalid packet destination")
	}
	return WritePacketBatches(parts, l, a, basis, stride, func(first int, rows []uint32) error {
		copy(dst[first*stride:], rows)
		if n := first + len(rows)/stride; progress != nil && n%1024 == 0 {
			progress(n)
		}
		return nil
	})
}

// WritePacketBatches presents at most 1024 rows in query order. The
// callback must consume them before returning. All worker storage is
// reused across batches, including when the destination is disk.
func WritePacketBatches(parts []Placement, l Layout, a *PieceAtlas, basis []incident.SurfaceQuery, stride int, consume func(first int, rows []uint32) error) error {
	return writePanelBatches(parts, l, a, basis, stride, packetRows, consume)
}

type panelMode uint8

const (
	packetRows panelMode = iota
	intervalRows
	fluxRows
)

func writePanelBatches(parts []Placement, l Layout, a *PieceAtlas, basis []incident.SurfaceQuery, stride int, mode panelMode, consume func(first int, rows []uint32) error) error {
	intervals := mode != packetRows
	if stride <= 0 || stride > 16384 || mode > fluxRows || mode == fluxRows && stride != 1024 {
		return errors.New("charts: invalid panel batch shape")
	}
	limit := 65535
	if intervals {
		limit = 16384
	}
	if a == nil || len(a.Queries) == 0 || len(a.Queries) > 1<<19 || (!intervals && stride != 128 && stride != 384) || consume == nil || len(basis) > limit || len(basis) == 0 || len(parts) > stride {
		return errors.New("charts: invalid packet dimensions")
	}
	faces, err := contactGeometry(parts, l)
	if err != nil {
		return err
	}
	var vertices []matrix.Vec3
	for _, f := range faces {
		vertices = append(vertices, f.p[:]...)
	}
	tree, err := tinybvh.New(vertices, nil, tinybvh.Options{Layout: tinybvh.Wide8, Workers: 4})
	if err != nil {
		return err
	}
	panels := make([]packetPanel, 0, len(basis))
	generated, _, err := visitPieceDonors(parts, l, limit, true, func(p exteriorPolygon) {
		panels = append(panels, packetPanel{region: slices.Clone(p)})
	})
	if err != nil {
		return err
	}
	if !slices.Equal(generated, basis) {
		return errors.New("charts: inconsistent packet donors")
	}
	for j, q := range basis {
		panels[j].p, panels[j].n = panelPoint(faces[q.Face], q)
		panels[j].face = q.Face
	}
	offsets := make([]int, len(parts)+1)
	var face uint32
	next := 0
	for j, p := range parts {
		face += uint32(len(p.Indices) / 3)
		for next < len(panels) && panels[next].face < face {
			next++
		}
		offsets[j+1] = next
	}

	type worker struct {
		b                packetBuilder
		weights, scratch []float64
	}
	workers := make([]worker, min(10, len(a.Queries)))
	if intervals {
		workers = workers[:min(4, len(workers))]
	}
	for j := range workers {
		workers[j] = worker{
			b:       packetBuilder{offsets: offsets, groups: make([]packetTerm, 0, 8192+len(parts))},
			weights: make([]float64, len(panels)), scratch: make([]float64, len(panels)),
		}
		if intervals {
			workers[j].b.intervals = panels
		}
		if mode == fluxRows {
			workers[j].b.flux = new(fluxScratch)
		}
	}
	batch := 1024
	if intervals {
		// At most 512 KiB shared output scratch, including wide device rows.
		batch = min(IntervalPageRows, (IntervalPageRows*intervalStride)/stride)
	}
	dst := make([]uint32, min(batch, len(a.Queries))*stride)
	for start := 0; start < len(a.Queries); start += batch {
		end := min(start+batch, len(a.Queries))
		var row atomic.Int32
		row.Store(int32(start))
		var wg sync.WaitGroup
		var once sync.Once
		var failure error
		stop := func(err error) { once.Do(func() { failure = err; row.Store(int32(end)) }) }
		for j := range workers {
			wg.Go(func() {
				w := &workers[j]
				b, weights, scratch := &w.b, w.weights, w.scratch
				for {
					i := int(row.Add(1)) - 1
					if i >= end {
						return
					}
					qs, err := a.packetSamples(faces, i)
					if err != nil {
						stop(fmt.Errorf("charts: receiver %d: %w", i, err))
						return
					}
					clear(weights)
					repeat := 1
					if i >= len(a.Queries)-a.nFan {
						repeat = len(qs)
					}
					for _, q := range qs[:len(qs)/repeat] {
						f := faces[q.Face]
						p, n := panelPoint(f, q)
						extent := matrix.Vec3Max(f.p[0].Abs(), f.p[1].Abs(), f.p[2].Abs())
						o := p.Add(n.Scale(max(1e-6, 16*matrix.FloatEpsilon*n.Abs().Dot(extent))))
						eye, normal := cacheWorld(o), cacheWorld(n)
						clear(scratch)
						total := 0.
						for j := range panels {
							target := &panels[j]
							d := target.p.Subtract(o)
							if target.face == q.Face || n.Dot(d) <= 0 || target.n.Dot(d) >= 0 {
								continue
							}
							hit, ok := tree.Intersect(tinybvh.Ray{Origin: o, Direction: d, Limit: 1.0001})
							if !ok || hit.Prim != target.face {
								continue
							}
							w := projectedWeight(target.region, eye, normal)
							scratch[j] = w
							total += w
						}
						if !(total >= 0 && total < math.MaxFloat64) {
							stop(errors.New("charts: nonfinite packet gain"))
							return
						}
						scale := .25 * float64(repeat) / max(1, total)
						for j, w := range scratch {
							weights[j] += w * scale
						}
					}
					if err = b.encode(weights, dst[(i-start)*stride:(i-start+1)*stride]); err != nil {
						stop(fmt.Errorf("charts: receiver %d: %w", i, err))
						return
					}
				}
			})
		}
		wg.Wait()
		if failure != nil {
			return failure
		}
		if err := consume(start, dst[:(end-start)*stride]); err != nil {
			return err
		}
	}
	return nil
}
