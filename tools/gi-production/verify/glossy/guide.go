// Copyright (c) 2015-present Brent Farris. MIT License.
package main

import (
	"fmt"
	"math"
	"math/rand/v2"
)

const proposalCount = 32

// One uniform area proposal per selected rectangle, leaving at least
// three quarters of the path budget for full-support GGX proposals.
type rectangle struct {
	axis         int
	center, size vec
	score        float64
}
type donorGuide struct {
	faces [proposalCount / 4]rectangle
	count int
}

func (r rectangle) direction(point vec, u, v float64) vec {
	i, j := (r.axis+1)%3, (r.axis+2)%3
	d := r.center.Subtract(point)
	d[i] += (u - .5) * r.size[i]
	d[j] += (v - .5) * r.size[j]
	return d.Normal()
}

// Convert from probability per area to probability per solid angle.
// Test every selected rectangle even behind the first hit: the sampled
// quantity is a direction. The actual donor always comes from the BVH.
func (r rectangle) density(point, d vec) float64 {
	k := r.axis
	if d[k] == 0 {
		return 0
	}
	t := (r.center[k] - point[k]) / d[k]
	if t <= 0 {
		return 0
	}
	i, j := (k+1)%3, (k+2)%3
	if math.Abs(point[i]+d[i]*t-r.center[i]) > r.size[i]*.5 ||
		math.Abs(point[j]+d[j]*t-r.center[j]) > r.size[j]*.5 {
		return 0
	}
	return t * t / (r.size[i] * r.size[j] * math.Abs(d[k]))
}

// Rank diffuse reflected luminance at face centers by a projected area
// proxy. No object identities, visibility oracle, or previous results.
func (guide *donorGuide) build(g *glossyWorld, q probe, l lamp) {
	guide.count = 0
	for id, b := range g.Gallery.Parts {
		if q.id == id {
			continue
		}
		for k := range 3 {
			side := 1.
			if q.point[k] < b.Center[k] {
				side = -1
			}
			p := b.Center
			p[k] += side * b.Size[k] * .5
			if p[1] <= q.point[1] || side*(q.point[k]-p[k]) <= 0 || side*(l.p[k]-p[k]) <= 0 {
				continue
			}
			var n vec
			n[k] = side
			toEye := q.point.Subtract(p)
			face := (k + 1) * int(side)
			diffuse, _ := g.surface(id, face, p).direct(n, toEye.Normal(), l.p.Subtract(p), l)
			d2 := toEye.LengthSquared()
			area := b.Size[(k+1)%3] * b.Size[(k+2)%3]
			score := Y(diffuse) * area * n.Dot(toEye) * (-toEye[1]) / (d2 * d2)
			if score <= 0 {
				continue
			}
			at := guide.count
			for at > 0 && score > guide.faces[at-1].score {
				at--
			}
			if at == len(guide.faces) {
				continue
			}
			guide.count = min(guide.count+1, len(guide.faces))
			copy(guide.faces[at+1:guide.count], guide.faces[at:guide.count-1])
			guide.faces[at] = rectangle{k, p, b.Size, score}
		}
	}
}

// Balance heuristic with path counts included in the denominator. Do
// not divide by 32 a second time or remove misses from the quadrature.
func (guide *donorGuide) weight(c coating, point, eye, d vec) vec {
	h := eye.Add(d).Normal()
	vh := eye.Dot(h)
	dist, visibility := c.factors(max(1e-4, eye[1]), d[1], min(1, h[1]))
	density := float64(proposalCount-guide.count) * dist * h[1] / (4 * vh)
	for _, r := range guide.faces[:guide.count] {
		density += r.density(point, d)
	}
	return c.fresnel(vh).Scale(dist * visibility * d[1] / density)
}

func (g *glossyWorld) guided(t trialPoint, w *workload) (out samples) {
	if t.l.power == 0 {
		return
	}
	for b := range batches {
		var guide donorGuide
		// Even the same receiver pays for rebuilding on every rotation.
		guide.build(g, t.q, t.l)
		n := proposalCount - guide.count
		rng := rand.New(rand.NewPCG(90210+proposalCount, uint64(b)))
		shift := rng.Float64()
		for i := range proposalCount {
			w.proposals++
			var d vec
			if i < n {
				d, _ = t.c.direction(t.eye, (float64(i)+.5)/float64(n), math.Mod(shift+float64(i)*.6180339887498949, 1))
			} else {
				d = guide.faces[i-n].direction(t.q.point, rng.Float64(), rng.Float64())
			}
			if d[1] <= 0 {
				continue
			}
			weight := guide.weight(t.c, t.q.point, t.eye, d)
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

func checkGuide() {
	origin := vec{}
	eye := vec{.6, .8, 0}
	c := coating{white, .55, 1}
	var guide donorGuide
	for i := range 256 {
		d, w := c.direction(eye, (float64(i)+.5)/256, .37)
		if d[1] > 0 {
			must(guide.weight(c, origin, eye, d).Scale(proposalCount).Subtract(w).Length() < 1e-10, "GGX limit")
		}
	}
	r := rectangle{axis: 1, center: vec{0, 2, 0}, size: vec{4, 0, 2}}
	up := vec{0, 1, 0}
	must(r.density(origin, up) == .5 && r.density(origin, up.Negative()) == 0 &&
		r.density(origin, vec{1, 0, 0}) == 0 && r.density(origin, vec{0, .6, .8}) == 0, "rectangle support")
	guide.faces[0], guide.faces[1], guide.count = r, r, 2
	c.rough = 1
	d, v := c.factors(1, 1, 1)
	want := d * v / (30*d/4 + 1)
	must(math.Abs(guide.weight(c, origin, up, up)[0]-want) < 1e-12, "overlapping PDFs")
	fmt.Println("checked GGX limit, rectangle support, overlapping densities")
}
