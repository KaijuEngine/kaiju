// Copyright (c) 2015-present Brent Farris. MIT License.
package main

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
)

// The same eight donor candidates as the whole-face guide. Each face gets
// a bounded grid, with half the cuts reserved for projected blocker edges.
const partitionSide = 16

type partitionWork struct {
	builds, faceTests, candidates, blockerTests, droppedCuts int
	cells, receiverRays, lampRays, boxTests, litCells        int
	selected, keptCells, densityTests, sampleTests           int
}

type cuts struct {
	edges [partitionSide + 1]float64
	count int
}

func gridCuts(center, size float64) (c cuts) {
	const base = partitionSide / 2
	for i := range base + 1 {
		c.edges[i] = center + (float64(i)/base-.5)*size
	}
	c.count = base + 1
	return
}

func (c *cuts) split(x float64, w *partitionWork) {
	if x <= c.edges[0] || x >= c.edges[c.count-1] {
		return
	}
	i, found := slices.BinarySearch(c.edges[:c.count], x)
	if found || x-c.edges[i-1] < 1e-9 || c.edges[i]-x < 1e-9 {
		return
	}
	if c.count == len(c.edges) {
		w.droppedCuts++
		return
	}
	copy(c.edges[i+1:c.count+1], c.edges[i:c.count])
	c.edges[i] = x
	c.count++
}

// Clip each blocker to the open segment in depth. Project its two end
// rectangles onto the donor plane from both endpoints of the light path.
// Oblique silhouette edges may cross a cell. These cuts affect proposal
// quality only. No cell is trusted for the actual first hit or shadow.
func projectEdges(r rectangle, origin vec, b *box, x, y *cuts, w *partitionWork) {
	w.blockerTests++
	k := r.axis
	i, j := (k+1)%3, (k+2)%3
	d := r.center[k] - origin[k]
	if d == 0 {
		return
	}
	a, z := (b.lo[k]-origin[k])/d, (b.hi[k]-origin[k])/d
	lo, hi := max(0, min(a, z)), min(1, max(a, z))
	if hi <= lo {
		return
	}
	for _, t := range [2]float64{lo, hi} {
		if t <= 0 {
			continue
		}
		x0, x1 := origin[i]+(b.lo[i]-origin[i])/t, origin[i]+(b.hi[i]-origin[i])/t
		y0, y1 := origin[j]+(b.lo[j]-origin[j])/t, origin[j]+(b.hi[j]-origin[j])/t
		if x1 <= x.edges[0] || x0 >= x.edges[x.count-1] || y1 <= y.edges[0] || y0 >= y.edges[y.count-1] {
			continue
		}
		x.split(x0, w)
		x.split(x1, w)
		y.split(y0, w)
		y.split(y1, w)
	}
}

func segmentClear(s *scene, from, to vec, skip int, w *partitionWork) bool {
	d := to.Subtract(from)
	for i := range s.Parts {
		if i == skip {
			continue
		}
		w.boxTests++
		if _, _, hit := intersect(&s.Parts[i], from, d, 1-1e-10); hit {
			return false
		}
	}
	return true
}

type partitionFace struct {
	cells [partitionSide * partitionSide]rectangle
	count int
	mass  float64
}

// The receiver projected solid angle at the center estimates the importance
// of a cell. The exact rectangular area PDF remains in the denominator.
func (f *partitionFace) build(s *scene, r rectangle, t trialPoint, w *partitionWork) bool {
	f.count, f.mass = 0, 0
	k := r.axis
	i, j := (k+1)%3, (k+2)%3
	x, y := gridCuts(r.center[i], r.size[i]), gridCuts(r.center[j], r.size[j])
	for id := range s.Parts {
		projectEdges(r, t.q.point, &s.Parts[id], &x, &y, w)
		projectEdges(r, t.l.p, &s.Parts[id], &x, &y, w)
	}
	var litArea float64
	for a := 1; a < x.count; a++ {
		for b := 1; b < y.count; b++ {
			w.cells++
			p := r.center
			p[i], p[j] = (x.edges[a-1]+x.edges[a])/2, (y.edges[b-1]+y.edges[b])/2
			if p[1] <= t.q.point[1] {
				continue
			}
			w.receiverRays++
			if !segmentClear(s, t.q.point, p, t.q.id, w) {
				continue
			}
			w.lampRays++
			if !segmentClear(s, t.l.p, p, -1, w) {
				continue
			}
			w.litCells++
			cell := rectangle{axis: k, center: p}
			cell.size[i], cell.size[j] = x.edges[a]-x.edges[a-1], y.edges[b]-y.edges[b-1]
			area := cell.size[i] * cell.size[j]
			d := p.Subtract(t.q.point)
			d2 := d.LengthSquared()
			cell.score = area * math.Abs(d[k]) * d[1] / (d2 * d2)
			litArea += area
			f.mass += cell.score
			f.cells[f.count] = cell
			f.count++
		}
	}
	// Spend a proposal on a fragmented face only if its visible linear
	// fraction times the GGX slope scale spans a full proposal stratum.
	// Otherwise retain that slot for full-support GGX.
	alpha := max(.045, t.c.rough)
	return f.mass > 0 && proposalCount*alpha*alpha*math.Sqrt(litArea/(r.size[i]*r.size[j])) >= 1
}

func (f *partitionFace) direction(point vec, u, v float64, w *partitionWork) vec {
	x := u * f.mass
	for i := range f.count {
		w.sampleTests++
		r := &f.cells[i]
		if x < r.score || i == f.count-1 {
			return r.direction(point, min(x/r.score, 1), v)
		}
		x -= r.score
	}
	panic("empty donor partition")
}

func (f *partitionFace) density(point, d vec, w *partitionWork) float64 {
	var sum float64
	for i := range f.count {
		w.densityTests++
		cell := &f.cells[i]
		sum += cell.score * cell.density(point, d)
	}
	return sum / f.mass
}

type partitionGuide struct {
	faces [proposalCount / 4]partitionFace
	count int
}

func (p *partitionGuide) build(g *glossyWorld, t trialPoint, w *partitionWork) {
	var guide donorGuide
	guide.build(g, t.q, t.l)
	w.builds++
	w.faceTests += 3 * (len(g.Gallery.Parts) - 1)
	w.candidates += guide.count
	p.count = 0
	for _, r := range guide.faces[:guide.count] {
		f := &p.faces[p.count]
		if f.build(&g.Gallery, r, t, w) {
			w.selected++
			w.keptCells += f.count
			p.count++
		}
	}
}

func (p *partitionGuide) weight(t trialPoint, d vec, w *partitionWork) vec {
	h := t.eye.Add(d).Normal()
	vh := t.eye.Dot(h)
	dist, visibility := t.c.factors(max(1e-4, t.eye[1]), d[1], min(1, h[1]))
	density := float64(proposalCount-p.count) * dist * h[1] / (4 * vh)
	for i := range p.count {
		density += p.faces[i].density(t.q.point, d, w)
	}
	return t.c.fresnel(vh).Scale(dist * visibility * d[1] / density)
}

func (g *glossyWorld) partitioned(t trialPoint, w *workload, extra *partitionWork) (out samples) {
	if t.l.power == 0 {
		return
	}
	var p partitionGuide
	for b := range batches {
		p.build(g, t, extra)
		n := proposalCount - p.count
		rng := rand.New(rand.NewPCG(90210+proposalCount, uint64(b)))
		shift := rng.Float64()
		for i := range proposalCount {
			w.proposals++
			var d vec
			if i < n {
				d, _ = t.c.direction(t.eye, (float64(i)+.5)/float64(n), math.Mod(shift+float64(i)*.6180339887498949, 1))
			} else {
				d = p.faces[i-n].direction(t.q.point, rng.Float64(), rng.Float64(), extra)
			}
			if d[1] <= 0 {
				continue
			}
			weight := p.weight(t, d, extra)
			incoming, panel := g.trace(t.q, d, t.l, true, w)
			energy := weight.Multiply(incoming)
			out[b].rgb.AddAssign(energy)
			if panel {
				out[b].panel += Y(energy)
			}
		}
	}
	return
}

func checkPartition() {
	var p partitionGuide
	var w partitionWork
	t := trialPoint{eye: vec{0, 1, 0}, c: coating{white, 1, 1}}
	base := donorGuide{}
	must(p.weight(t, t.eye, &w) == base.weight(t.c, vec{}, t.eye, t.eye), "empty partition GGX limit")
	r := rectangle{axis: 1, center: vec{0, 2, 0}, size: vec{2, 0, 2}, score: 1}
	f := &p.faces[0]
	f.cells[0], f.cells[1], f.count, f.mass = r, r, 2, 4
	f.cells[1].center[2], f.cells[1].score = 2, 3
	must(f.direction(vec{}, .125, .5, &w) == t.eye && f.density(vec{}, t.eye, &w) == .25, "cell probability")
	d := f.direction(vec{}, .625, .5, &w)
	must(math.Abs(f.density(vec{}, d, &w)-.75*f.cells[1].density(vec{}, d)) < 1e-12, "unequal cell mass")
	p.count, p.faces[1] = 2, *f
	dist, v := t.c.factors(1, 1, 1)
	must(math.Abs(p.weight(t, t.eye, &w)[0]-dist*v/(30*dist/4+.5)) < 1e-12, "overlapping partition PDFs")
	x, y := gridCuts(0, 2), gridCuts(0, 2)
	projectEdges(r, vec{}, &box{lo: vec{-.1, 1, -.1}, hi: vec{.1, 1.5, .1}}, &x, &y, &w)
	_, ok := slices.BinarySearch(x.edges[:x.count], .2)
	must(ok && x == y, "projected blocker edge")
	for i := range 100 {
		x.split(float64(i)/100, &w)
	}
	must(x.count == partitionSide+1 && w.droppedCuts > 0, "cell bound")
	fmt.Println("checked projected blocker edges, cell cap, unequal mass, GGX limit and overlapping partition densities")
}
