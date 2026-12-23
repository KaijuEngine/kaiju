// Copyright (c) 2015-present Brent Farris. MIT License.

// The reference works exclusively on closed boxes in FP64. No renderer,
// incident field, triangle queries, site interpolation or donor grouping.
package main

import (
	"math"
	"math/rand/v2"

	"kaijuengine.com/matrix"
)

type vec = matrix.Vec3T[float64]
type box struct {
	Name, Finish string
	Center, Size vec
	lo, hi, rho  vec
}

type finish struct {
	Tint  vec
	Metal float64
}

type scene struct {
	Parts     []box
	Materials map[string]finish
	Stone     []byte
	texels    [128 * 128]float64
}

type lamp struct {
	p                                  vec
	power, constant, linear, quadratic float64
}

// face = +/- (axis + 1). The segment parameter is measured in units of
// direction, so (0,1) covers exactly the path from a donor to a point lamp.
func intersect(b *box, origin, dir vec, end float64) (near float64, face int, ok bool) {
	near, far := math.Inf(-1), end
	for k, x := range origin {
		d := dir[k]
		if d == 0 {
			if x < b.lo[k] || x > b.hi[k] {
				return 0, 0, false
			}
			continue
		}
		a, c, normal := (b.lo[k]-x)/d, (b.hi[k]-x)/d, -(k + 1)
		if a > c {
			a, c, normal = c, a, -normal
		}
		if a > near {
			near, face = a, normal
		}
		far = min(far, c)
		if far <= near || far <= 1e-10 {
			return 0, 0, false
		}
	}
	return near, face, true
}

func (s *scene) visible(a, b vec, skip int) bool {
	d := b.Subtract(a)
	for j := range s.Parts {
		if j == skip {
			continue
		}
		if _, _, ok := intersect(&s.Parts[j], a, d, 1-1e-10); ok {
			return false
		}
	}
	return true
}

func axes(face int) (k, u, v int, side float64) {
	side = 1
	if face < 0 {
		face, side = -face, -1
	}
	k = face - 1
	return k, (k + 1) % 3, (k + 2) % 3, side
}

// gallery.py maps 1 m to a texture period and reverses U on negative faces.
func uv(b *box, face int, p vec) (float64, float64) {
	_, i, j, sign := axes(face)
	return sign*(p[i]-b.Center[i]) + b.Size[i]/2, p[j] - b.lo[j]
}

func (s *scene) limestone(u, v float64) float64 {
	x, y := 128*u-.5, 128*v-.5
	i, j := int(math.Floor(x)), int(math.Floor(y))
	f, g := x-float64(i), y-float64(j)
	get := func(i, j int) float64 { return s.texels[(j&127)*128+(i&127)] }
	x0 := get(i, j)*(1-f) + get(i+1, j)*f
	x1 := get(i, j+1)*(1-f) + get(i+1, j+1)*f
	t := x0*(1-g) + x1*g
	if t <= .04045 {
		return t / 12.92
	}
	return math.Pow((t+.055)/1.055, 2.4)
}

func (s *scene) bounce(p, d vec, receiver int, l lamp) (vec, bool) {
	dist, id, face := math.Inf(1), -1, 0
	for j := range s.Parts {
		if j == receiver {
			continue
		}
		t, n, ok := intersect(&s.Parts[j], p, d, dist)
		if ok && t > 0 {
			dist, id, face = t, j, n
		}
	}
	if id < 0 {
		return vec{}, false
	}
	b := &s.Parts[id]
	q := p.Add(d.Scale(dist))
	delta := l.p.Subtract(q)
	k, _, _, side := axes(face)
	projected := side * delta[k]
	if projected <= 0 || b.rho == (vec{}) || !s.visible(q, l.p, id) {
		return vec{}, false
	}
	r2 := delta.LengthSquared()
	r := math.Sqrt(r2)
	weight := l.power * projected / (math.Pi * r * (l.constant + l.linear*r + l.quadratic*r2))
	if b.Finish == "Limestone" {
		weight *= s.limestone(uv(b, face, q))
	}
	return b.rho.Scale(weight), b.Name == "Vermilion"
}

type estimate struct {
	rgb   vec
	panel float64
}

func Y(v vec) float64 { return .2126*v[0] + .7152*v[1] + .0722*v[2] }

// One independent jittered sample per equal-area stratum of the projected
// unit disk. Misses stay in the denominator. A paired pose reuses the seed.
func (s *scene) integrate(p vec, face, receiver int, l lamp, n, seed int) estimate {
	k, u, v, side := axes(face)
	rng := rand.New(rand.NewPCG(uint64(20261223+n), uint64(seed)))
	var out estimate
	for i := range n {
		for j := range n {
			r2 := (float64(i) + rng.Float64()) / float64(n)
			sin, cos := math.Sincos(2 * math.Pi * (float64(j) + rng.Float64()) / float64(n))
			r := math.Sqrt(r2)
			var d vec
			d[u], d[v], d[k] = r*cos, r*sin, side*math.Sqrt(1-r2)
			c, panel := s.bounce(p, d, receiver, l)
			out.rgb.AddAssign(c)
			if panel {
				out.panel += Y(c)
			}
		}
	}
	out.rgb = out.rgb.Shrink(float64(n * n))
	out.panel /= float64(n * n)
	return out
}
