// Copyright (c) 2015-present Brent Farris. MIT License.

package incident

import (
	"math"

	"kaijuengine.com/matrix"
)

// NewAreaLevels is an opt-in fixed-scene first-bounce estimator. It uses the
// same material callback, site order and ray cap as NewSampledLevels. It
// stratifies by facing surface and mixes in cosine rays for large or crowded
// footprints. Building visits every patch per site. Like sampled cosine
// fields, it retains one Vec3 per ray in addition to the geometric hit.
func NewAreaLevels(faces []Triangle, levels []uint8, directions int, sample func(face int, u, v matrix.Float) matrix.Vec3) (*Field, error) {
	return newField(faces, levels, directions, sample, true)
}

type areaPatch struct {
	a, u, v matrix.Vec3
	area    matrix.Float
	other   int // paired triangle, or this face itself
	rect    bool
}

// Pair rectangles across an unambiguous diagonal only. Unpaired triangles
// retain the exact same material lookup and first-hit visibility rules.
func donorPatches(verts []matrix.Vec3, edges []edgePair) []areaPatch {
	patches := make([]areaPatch, len(verts)/3)
	for i := range patches {
		p := verts[i*3:]
		u, v := p[1].Subtract(p[0]), p[2].Subtract(p[0])
		patches[i] = areaPatch{p[0], u, v, u.Cross(v).Length() * .5, i, false}
	}
	for _, e := range edges {
		i, j := e.a/3, e.b/3
		p := verts[i*3:]
		a := p[(e.a+2)%3]
		u, v := p[e.a%3].Subtract(a), p[(e.a+1)%3].Subtract(a)
		if u.LengthSquared() < v.LengthSquared() {
			u, v = v, u
		}
		const tol = 32 * matrix.FloatEpsilon
		delta := verts[j*3+(e.b+2)%3].Subtract(a).Subtract(u).Subtract(v)
		if matrix.Abs(u.Dot(v)) > tol*u.Length()*v.Length() || delta.LengthSquared() > tol*tol*v.LengthSquared() {
			continue
		}
		patches[i] = areaPatch{a, u, v, patches[i].area + patches[j].area, j, true}
		patches[j] = patches[i]
		patches[j].other = i
	}
	return patches
}

// The rank of i after sorting [0,count) by reversed bits. Even numbers
// precede odd numbers at each level. This preserves both marginal means
// for short non-power-of-two sets without allocating a permutation.
func reversedRank(i, count int) int {
	rank := 0
	for count > 1 {
		even := (count + 1) / 2
		if i&1 != 0 {
			rank += even
			count /= 2
		} else {
			count = even
		}
		i /= 2
	}
	return rank
}

// Stratified Hammersley sequence. The first coordinate stratifies the long
// dimension of a rectangle. A square root maps equal areas onto a triangle.
func (p areaPatch) point(i, count int) matrix.Vec3 {
	x := (matrix.Float(i) + .5) / matrix.Float(count)
	y := (matrix.Float(reversedRank(i, count)) + .5) / matrix.Float(count)
	if !p.rect {
		r := matrix.Sqrt(x)
		x, y = r*(1-y), r*y
	}
	return p.a.Add(p.u.Scale(x)).Add(p.v.Scale(y))
}

type areaProposal struct {
	priority float64
	count    int
}

// Return the number of cosine samples. Projected centroid area is only a
// scheduling heuristic. Keep full support if the number of patches exceeds
// the ray budget or if area sampling alone could give an unbounded weight.
func (f *Field) allocateArea(origin matrix.Vec3, face int, patches []areaPatch, props []areaProposal) int {
	clear(props)
	n := f.surfaces[face].normal
	var total float64
	candidates := 0
	near := false
	for k, p := range patches {
		if k == face || p.other == face || p.other < k {
			continue
		}
		d := p.a.Subtract(origin)
		height := -d.Dot(f.surfaces[k].normal)
		if height <= 0 {
			continue
		}
		a, u, v := n.Dot(d), n.Dot(p.u), n.Dot(p.v)
		front := a + max(0, u, v)
		center := d.Add(p.u.Add(p.v).Scale(1.0 / 3))
		if p.rect {
			front = a + max(0, u) + max(0, v)
			center = d.Add(p.u.Add(p.v).Scale(.5))
		}
		if front <= 0 {
			continue
		}
		near = near || p.area > math.Pi*height*height
		candidates++
		r2 := max(float64(center.LengthSquared()), 1e-30)
		priority := min(1, float64(p.area)*float64(height)*float64(front)/(math.Pi*r2*r2))
		props[k].priority = priority
		total += priority
	}
	if !(total > 0) {
		return f.directions
	}
	cosine := 0
	if near || candidates > f.directions {
		cosine = (f.directions + 1) / 2
	}
	remaining := f.directions - cosine
	base := 0
	if candidates <= remaining {
		base = 1
		remaining -= candidates
	}
	cumulative, used := 0.0, 0
	for k, p := range patches {
		if props[k].priority == 0 {
			continue
		}
		cumulative += props[k].priority
		next := int(cumulative/total*float64(remaining) + .5)
		props[k].count = base + next - used
		props[p.other].count = props[k].count
		used = next
	}
	return cosine
}

// Projected solid angle / pi divided by the balance-heuristic density.
// For an area-uniform proposal A, the density on the sphere is r²/(A cosD).
// Both proposals include zeroes for misses. The caller folds this into the
// material sample and cancels shade's common 1/directions factor.
func areaWeight(delta, receiver, donor matrix.Vec3, area matrix.Float, count, cosine int) matrix.Float {
	r2 := float64(delta.LengthSquared())
	if r2 == 0 {
		return 0
	}
	q := float64(area) * float64(delta.Dot(receiver)) * float64(-delta.Dot(donor)) / (math.Pi * r2 * r2)
	if q <= 0 {
		return 0
	}
	return matrix.Float(q / (float64(count) + float64(cosine)*q))
}
