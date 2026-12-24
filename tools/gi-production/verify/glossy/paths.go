// Copyright (c) 2015-present Brent Farris. MIT License.
package main

import (
	"math"
	"math/rand/v2"

	"kaijuengine.com/matrix"
	"kaijuengine.com/tinybvh"
)

type coating struct {
	albedo       vec
	rough, metal float64
}

var white = vec{1, 1, 1}

func (c coating) fresnel(cos float64) vec {
	f0 := white.Scale(.04 * (1 - c.metal)).Add(c.albedo.Scale(c.metal))
	x := max(0, 1-cos)
	return f0.Add(white.Subtract(f0).Scale(x * x * x * x * x))
}

// D and correlated Smith visibility from pbr_lighting.glsl pbrGGX.
func (c coating) factors(nv, nl, nh float64) (float64, float64) {
	alpha := max(.045, c.rough)
	a2 := alpha * alpha * alpha * alpha
	d := 1 - nh*nh + nh*nh*a2
	v := nl * math.Sqrt(nv*nv*(1-a2)+a2)
	l := nv * math.Sqrt(nl*nl*(1-a2)+a2)
	return a2 / (math.Pi * d * d), .5 / max(1e-6, v+l)
}

// Keep primary direct specular outside the glossy indirect estimate.
// At the donor both lobes send energy toward the receiver.
func (c coating) direct(n, eye, toward vec, l lamp) (diffuse, specular vec) {
	distance := toward.Length()
	if distance <= 0 || l.power == 0 {
		return
	}
	dir := toward.Shrink(distance)
	nl := n.Dot(dir)
	if nl <= 0 || n.Dot(eye) <= 0 {
		return
	}
	h := dir.Add(eye).Normal()
	f := c.fresnel(max(0, h.Dot(eye)))
	d, v := c.factors(max(1e-4, n.Dot(eye)), nl, min(1, n.Dot(h)))
	w := nl * l.power / max(.0001, l.constant+l.linear*distance+l.quadratic*distance*distance)
	return white.Subtract(f).Multiply(c.albedo).Scale((1 - c.metal) * w / math.Pi), f.Scale(w * d * v)
}

// Sample D(h) n.h, then transform to incoming solid angle with Jacobian
// 4 v.h. Below-horizon and backfacing samples have zero contribution and
// stay in the denominator. The receiver is always an upper horizontal face.
func (c coating) direction(eye vec, u, v float64) (dir, weight vec) {
	a := max(.045, c.rough)
	slope := a * a * math.Sqrt(u/(1-u))
	s, t := math.Sincos(2 * math.Pi * v)
	h := vec{s * slope, 1, t * slope}.Normal()
	vh := eye.Dot(h)
	if vh <= 0 {
		return
	}
	dir = h.Scale(2 * vh).Subtract(eye)
	if dir[1] <= 0 {
		return vec{}, vec{}
	}
	_, visibility := c.factors(max(1e-4, eye[1]), dir[1], h[1])
	return dir, c.fresnel(vh).Scale(visibility * 4 * vh * dir[1] / h[1])
}

type glossyWorld struct {
	Gallery   scene
	Roughness map[string]float64
	N         int
	Check     bool
	Guided    bool
	Partition bool
	bvh       *tinybvh.BVH
}
type workload struct{ proposals, nearest, shadows, lit, panel int }

func (g *glossyWorld) surface(id, face int, p vec) coating {
	s := &g.Gallery
	b := &s.Parts[id]
	m := s.Materials[b.Finish]
	color := m.Tint
	if b.Finish == "Limestone" {
		color = color.Scale(s.limestone(uv(b, face, p)))
	}
	return coating{color, g.Roughness[b.Finish], m.Metal}
}

func (g *glossyWorld) trace(q probe, d vec, l lamp, trial bool, w *workload) (vec, bool) {
	s := &g.Gallery
	id, face := -1, 0
	depth := math.Inf(1)
	w.nearest++
	if trial {
		origin := fp(q.point)
		origin[1] += .00001
		hit, ok := g.bvh.Intersect(tinybvh.Ray{Origin: origin, Direction: fp(d), Limit: matrix.FloatMax})
		if !ok {
			return vec{}, false
		}
		id = int(hit.Prim) / 12
		local := int(hit.Prim) % 12
		face = (1 + local/4) * (2*((local/2)%2) - 1)
		depth = float64(hit.T)
	} else {
		for i := range s.Parts {
			if i == q.id {
				continue
			}
			z, k, ok := intersect(&s.Parts[i], q.point, d, depth)
			if ok && z > 0 {
				depth, id, face = z, i, k
			}
		}
		if id < 0 {
			return vec{}, false
		}
	}
	k, _, _, side := axes(face)
	var n vec
	n[k] = side
	p := q.point.Add(d.Scale(depth))
	if trial {
		p[1] += .00001
	}
	toward := l.p.Subtract(p)
	if n.Dot(toward) <= 0 || n.Dot(d) >= 0 {
		return vec{}, false
	}
	w.shadows++
	if trial {
		origin := fp(p.Add(n.Scale(.00001)))
		if g.bvh.IsOccluded(tinybvh.Ray{Origin: origin, Direction: fp(l.p).Subtract(origin), Limit: 1}) {
			return vec{}, false
		}
	} else if !s.visible(p, l.p, id) {
		return vec{}, false
	}
	diff, spec := g.surface(id, face, p).direct(n, d.Negative(), toward, l)
	w.lit++
	panel := s.Parts[id].Name == "Vermilion"
	if panel {
		w.panel++
	}
	return diff.Add(spec), panel
}

// Independent stratified reference batches, or a bounded rotated disk
// through the production triangle BVH. The input point, material response
// and lamp are identical. No retained diffuse result enters either path.
func (g *glossyWorld) integrate(q probe, eye vec, l lamp, c coating, count int, trial bool, w *workload) (all samples) {
	if l.power == 0 {
		return
	}
	for b := range batches {
		rng := rand.New(rand.NewPCG(90210+uint64(count), uint64(b)))
		shift := rng.Float64()
		paths := count * count
		if trial {
			paths = count
		}
		for i := range paths {
			var u, v float64
			if trial {
				u = (float64(i) + .5) / float64(paths)
				v = math.Mod(shift+float64(i)*.6180339887498949, 1)
			} else {
				u = (float64(i/count) + rng.Float64()) / float64(count)
				v = (float64(i%count) + rng.Float64()) / float64(count)
			}
			w.proposals++
			dir, weight := c.direction(eye, u, v)
			if dir[1] <= 0 {
				continue
			}
			incoming, panel := g.trace(q, dir, l, trial, w)
			contribution := weight.Multiply(incoming)
			all[b].rgb.AddAssign(contribution)
			if panel {
				all[b].panel += Y(contribution)
			}
		}
		all[b].rgb = all[b].rgb.Shrink(float64(paths))
		all[b].panel /= float64(paths)
	}
	return
}
