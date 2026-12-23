// Copyright (c) 2015-present Brent Farris. MIT License.

// Independent transport over P1's FP64 closed boxes. No triangle, chart,
// donor or propagation lookup participates in computing a reference.
package main

import (
	"fmt"
	"log"
	"math"
	"math/rand/v2"
)

const depth = 64

var orders = [...]int{1, 2, 4, 8, 16, 32, depth}

type fixture struct {
	*scene
	p                         probe
	light                     lamp
	aperture, uniform, hidden bool
}

type pathSum struct {
	order [depth]vec
	panel vec // paths terminating at the hidden Vermilion wall
}

func (r pathSum) through(n int) (v vec) {
	for _, c := range r.order[:n] {
		v.AddAssign(c)
	}
	return
}

func (f fixture) direct(q vec, face, id int) float64 {
	if f.uniform {
		return 1
	}
	l := f.light
	delta := l.p.Subtract(q)
	k, _, _, side := axes(face)
	cosineNumerator := side * delta[k]
	if cosineNumerator <= 0 || !f.visible(q, l.p, id) {
		return 0
	}
	d2 := delta.LengthSquared()
	d := math.Sqrt(d2)
	return l.power * cosineNumerator / (math.Pi * d * (l.constant + l.linear*d + l.quadratic*d2))
}

// Cosine sampling cancels the Lambertian kernel. With two opposed
// reflectors and black jambs the only possible exchange is through the
// portal. Sample its center plane by area instead, including the full
// projected solid-angle weight. Both edges of the reveal still occlude.
func (f fixture) ray(p vec, face int, u, v float64) (vec, float64) {
	if f.hidden {
		// All scattering is between parallel 2x2 m faces. Sample one
		// candidate on the facing wall and let slab traversal test it.
		d := vec{float64(face) - p[0], 2*u - 1 - p[1], 2*v - 1 - p[2]}
		r2 := d.LengthSquared()
		return d, 4 * d[0] * d[0] / (math.Pi * r2 * r2)
	}
	if f.aperture {
		d := vec{-p[0], .24*(u-.5) - p[1], .24*(v-.5) - p[2]}
		r2 := d.LengthSquared()
		return d, .24 * .24 * p[0] * p[0] / (math.Pi * r2 * r2)
	}
	k, a, b, side := axes(face)
	sn, cs := math.Sincos(2 * math.Pi * v)
	var d vec
	d[k], d[a], d[b] = side*math.Sqrt(1-u), math.Sqrt(u)*cs, math.Sqrt(u)*sn
	return d, 1
}

func (f fixture) trace(out *pathSum, rng *rand.Rand, u, v float64, limit int) {
	p, id, face := f.p.point, f.p.id, f.p.face
	weight := vec{1, 1, 1}
	for n := range limit {
		if n > 0 {
			u, v = rng.Float64(), rng.Float64()
		}
		d, kernel := f.ray(p, face, u, v)
		dist, next, normal := math.Inf(1), -1, 0
		for j := range f.Parts {
			if j == id {
				continue
			}
			t, m, ok := intersect(&f.Parts[j], p, d, dist)
			if ok && t > 0 {
				dist, next, normal = t, j, m
			}
		}
		if next < 0 {
			return
		}
		b := &f.Parts[next]
		if b.rho == (vec{}) {
			return
		}
		p, id, face = p.Add(d.Scale(dist)), next, normal
		if b.Finish == "Limestone" {
			kernel *= f.limestone(uv(b, face, p))
		}
		weight = weight.Multiply(b.rho).Scale(kernel)
		c := weight.Scale(f.direct(p, face, id))
		out.order[n].AddAssign(c)
		if b.Name == "Vermilion" {
			out.panel.AddAssign(c)
		}
	}
}

type series [batches]pathSum

func (f fixture) run(n, limit int) series {
	var result series
	for batch := range result {
		// Keep the first-hit and continuation streams independent.
		first := rand.New(rand.NewPCG(uint64(n+707), uint64(batch)))
		more := rand.New(rand.NewPCG(uint64(n+943), uint64(batch)))
		r := &result[batch]
		for i := range n {
			for j := range n {
				f.trace(r, more, (float64(i)+first.Float64())/float64(n), (float64(j)+first.Float64())/float64(n), limit)
			}
		}
		for i := range r.order {
			r.order[i] = r.order[i].Shrink(float64(n * n))
		}
		r.panel = r.panel.Shrink(float64(n * n))
	}
	return result
}

func (r series) stats(limit int) (vec, float64) {
	var s samples
	for i, x := range r {
		s[i].rgb = x.through(limit)
		if limit == 0 {
			s[i].rgb = x.panel
		}
	}
	a, se := s.stats()
	return a.rgb, se
}

func (f fixture) referenceRun(n int) (series, bool) {
	coarse, fine := f.run(n/2, 32), f.run(n, depth)
	resolved := true
	fmt.Printf("\n%s frame=%d face=%d XYZ=(%s) lamp=(%s)\n", f.p.name, f.p.frame, f.p.face, rgb(f.p.point), rgb(f.light.p))
	for _, d := range orders {
		a, ase := coarse.stats(min(d, 32))
		b, se := fine.stats(d)
		y := Y(b)
		black := f.p.sealed || (f.hidden && d == 1)
		if !finite(b) || (!black && y == 0) || (black && (a != (vec{}) || b != (vec{}))) {
			log.Fatal("invalid reference for ", f.p.name)
		}
		status := "resolved"
		half, _ := fine.stats(32)
		if math.Abs(y-Y(a)) > .02*y || 2*se > .02*y || d == depth && math.Abs(y-Y(half)) > .005*y {
			status = "uncertain"
			resolved = false
		}
		fmt.Printf("  d=%02d RGB=(%s) Y=%.9g SE=%.3g coarseY=%.9g coarseSE=%.3g %s\n", d, rgb(b), y, se, Y(a), ase, status)
	}
	first, _ := fine.stats(1)
	total, _ := fine.stats(depth)
	panel, _ := fine.stats(0)
	fmt.Printf("  laterY=%.9g panelRGB=(%s)\n", Y(total.Subtract(first)), rgb(panel))
	if !f.p.sealed && !(Y(total) > Y(first)) {
		log.Fatal("missing higher orders ", f.p.name)
	}
	if f.p.name == "Plinth" && !(panel[0] > panel[1] && panel[1] > 0) {
		log.Fatal("missing off-camera transfer")
	}
	return fine, resolved
}

func finite(c vec) bool {
	for _, x := range c {
		if !(x >= 0) || math.IsInf(x, 0) {
			return false
		}
	}
	return true
}
