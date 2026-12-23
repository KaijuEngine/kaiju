package meshgi

import (
	"cmp"
	"math"
	"slices"
	"unsafe"

	"kaijuengine.com/matrix"
)

// Integrate a complete emitting footprint, clipping it to the cosine
// hemisphere first. Projected solid angle is the area of its orthographic
// projection on the receiver disk, divided by pi. Each great circle edge
// contributes its angle times its oriented unit normal via Stokes' theorem.
// Accumulate in double precision because long thin remote slivers have
// nearly cancelling edges. Inputs may be unnormalized.
func polygonEdge(a, b, n vec) float64 {
	ax, ay, az := float64(a[0]), float64(a[1]), float64(a[2])
	bx, by, bz := float64(b[0]), float64(b[1]), float64(b[2])
	x, y, z := ay*bz-az*by, az*bx-ax*bz, ax*by-ay*bx
	length := math.Sqrt(x*x + y*y + z*z)
	if length == 0 {
		return 0
	}
	return (x*float64(n[0]) + y*float64(n[1]) + z*float64(n[2])) * (math.Atan2(length, ax*bx+ay*by+az*bz) / length)
}

func polygonMass(a, b, c, n vec) float64 {
	return math.Abs(polygonEdge(a, b, n)+polygonEdge(b, c, n)+polygonEdge(c, a, n)) / (2 * math.Pi)
}

type polygonFootprint struct {
	points       [4]vec
	first, total float64
}

func polygonClip(a, b, c, n vec) polygonFootprint {
	v := [3]vec{a, b, c}
	var p polygonFootprint
	prev, h := c, n.Dot(c)
	count := 0
	for _, x := range v {
		d := n.Dot(x)
		if (d > 0 && h < 0) || (d < 0 && h > 0) {
			p.points[count] = prev.Add(x.Subtract(prev).Scale(h / (h - d)))
			count++
		}
		if d >= 0 {
			p.points[count] = x
			count++
		}
		prev, h = x, d
	}
	if count >= 3 {
		q := &p.points
		p.first = polygonMass(q[0], q[1], q[2], n)
		p.total = p.first
		if count == 4 {
			p.total += polygonMass(q[0], q[2], q[3], n)
		}
	}
	return p
}

// Split the longest spherical side instead of an arbitrary object-space
// edge. The leaf quadrature integrates constant radiance exactly over the
// visible hemisphere in the unoccluded case. Partial visibility and varying
// radiance are approximated by distinct rays through the subtriangles.
// Use projected area to stratify all the way down to the terminal cell.
func (p *polygonFootprint) sample(n vec, u float64, levels int, cost *areaCost) vec {
	a, b, c := p.points[0], p.points[1], p.points[2]
	mass, r := p.first, p.total*u
	if r >= mass {
		b, c = p.points[2], p.points[3]
		r -= mass
		mass = p.total - mass
	}
	a, b, c = a.Normal(), b.Normal(), c.Normal()
	for range levels {
		ab, bc, ca := a.Dot(b), b.Dot(c), c.Dot(a)
		if min(ab, bc, ca) > .9995 {
			break
		}
		if bc < ab && bc < ca {
			a, b, c = b, c, a
		} else if ca < ab {
			a, b, c = c, a, b
		}
		m := a.Add(b).Normal()
		half := min(mass, polygonMass(a, m, c, n))
		cost.Regions++
		if r < half {
			b, mass = m, half
		} else {
			a, mass = m, mass-half
			r -= half
		}
	}
	return a.Add(b).Add(c)
}

// A small spatial light tree. Its approximate powers only determine
// sampling probabilities. Integrals use the actual emitting triangle and
// its projected mass. Retain a nonzero proposal floor even for unlit
// faces, both for the exact-light experiment and the white-mass control.
type polygonNode struct {
	center        vec
	radius, power scalar
	left, right   int
}
type areaPolygon struct {
	field  *areaField
	tree   []polygonNode
	budget int
}
type polygonSource struct {
	pos  vec
	face int
}

func newAreaPolygon(f *areaField, budget int) areaQuery {
	q := &areaPolygon{field: f, budget: max(1, budget), tree: make([]polygonNode, 0, 2*len(f.Faces))}
	sources := make([]polygonSource, len(f.Faces))
	var sum, area scalar
	for i := range f.Faces {
		face := &f.Faces[i]
		sources[i] = polygonSource{face.A.Add(face.B).Add(face.C).Scale(1. / 3), i}
		a := face.B.Subtract(face.A).Cross(face.C.Subtract(face.A)).Length()
		sum += a * (luminance(face.Front) + luminance(face.Back))
		area += a
	}
	if len(sources) > 0 {
		q.build(sources, .025*sum/max(area, 1e-12)+1e-12)
	}
	return q
}

func (q *areaPolygon) Bytes() int { return int(unsafe.Sizeof(*q)) + size(q.tree) }

func (q *areaPolygon) build(s []polygonSource, floor scalar) int {
	i := len(q.tree)
	q.tree = append(q.tree, polygonNode{})
	node := &q.tree[i]
	lo, hi := s[0].pos, s[0].pos
	var mn, mx vec
	for j, x := range s {
		lo = matrix.Vec3Min(lo, x.pos)
		hi = matrix.Vec3Max(hi, x.pos)
		f := &q.field.Faces[x.face]
		if j == 0 {
			mn, mx = f.A, f.A
		}
		mn = matrix.Vec3Min(mn, f.A, f.B, f.C)
		mx = matrix.Vec3Max(mx, f.A, f.B, f.C)
	}
	node.center = mn.Add(mx).Scale(.5)
	node.radius = mx.Subtract(mn).Length() * .5
	if len(s) == 1 {
		face := s[0].face
		f := &q.field.Faces[face]
		node.left = -face - 1
		node.power = f.B.Subtract(f.A).Cross(f.C.Subtract(f.A)).Length() * (floor + luminance(f.Front) + luminance(f.Back))
	} else {
		size := hi.Subtract(lo)
		axis := 0
		for k := 1; k < 3; k++ {
			if size[k] > size[axis] {
				axis = k
			}
		}
		slices.SortFunc(s, func(a, b polygonSource) int { return cmp.Compare(a.pos[axis], b.pos[axis]) })
		node.left = q.build(s[:len(s)/2], floor)
		node.right = q.build(s[len(s)/2:], floor)
		node.power = q.tree[node.left].power + q.tree[node.right].power
	}
	return i
}

// Estimate importance using radius-padded incident cosine and softened
// squared distance. Only back-hemisphere support is culled.
func (b *polygonNode) score(p, n vec) float64 {
	d := b.center.Subtract(p)
	c := n.Dot(d) + b.radius
	if c <= 0 {
		return 0
	}
	r2 := max(d.LengthSquared(), .125*b.radius*b.radius, 1e-12)
	return float64(b.power * min(1, c/matrix.Sqrt(r2)) / r2)
}

// Carry one randomized, equally spaced lattice per receiver. Each split
// redistributes only sample positions. Contributions keep their inverse
// selection probability, with zero weight for every rejected connection.
type polygonWalk struct {
	q              *areaPolygon
	origin, normal vec
	cost           areaCost
	sum            vec
}

func (q *areaPolygon) Query(h Hit) (vec, areaCost) {
	if len(q.tree) == 0 || h.Albedo == (vec{}) {
		return vec{}, areaCost{}
	}
	walk := polygonWalk{q: q, origin: h.Position.Add(h.Normal.Scale(offset)), normal: h.Normal}
	seed := hash(uint32(h.Instance) ^ hash(uint32(h.Triangle)) ^ hash(math.Float32bits(float32(h.U))) ^ math.Float32bits(float32(h.V)))
	step := 1 / float64(q.budget)
	walk.visit(0, (float64(seed)+.5)*(step/4294967296), step, q.budget)
	return walk.sum.Multiply(h.Albedo), walk.cost
}

func (p *polygonWalk) visit(index int, start, step float64, count int) {
	q := p.q
	node := &q.tree[index]
	p.cost.Regions++
	if node.left >= 0 {
		a, b := q.tree[node.left].score(p.origin, p.normal), q.tree[node.right].score(p.origin, p.normal)
		if a+b == 0 {
			return
		}
		split := a / (a + b)
		left := min(count, max(0, int(math.Ceil((split-start)/step))))
		if left > 0 {
			p.visit(node.left, start/split, step/split, left)
		}
		if left < count {
			p.visit(node.right, max(0, (start+float64(left)*step-split)/(1-split)), step/(1-split), count-left)
		}
		return
	}
	id := -1 - node.left
	face := &q.field.Faces[id]
	a := face.A.Subtract(p.origin)
	if face.N.Dot(a) == 0 {
		return
	}
	patch := polygonClip(a, face.B.Subtract(p.origin), face.C.Subtract(p.origin), p.normal)
	if !(patch.total > 0) {
		return
	}
	weight := scalar(patch.total * step)
	for j := range count {
		u := min(.999999999999, start+step*float64(j))
		dir := patch.sample(p.normal, u, 10, &p.cost)
		p.cost.Taps++
		p.cost.Rays++
		h, ok := q.field.W.Trace(p.origin, dir, matrix.FloatMax)
		if !ok || q.field.Start[h.Instance]+h.Triangle != id || q.field.S.blocks(p.origin, h.Position) {
			continue
		}
		p.cost.Mass += weight
		if q.field.Exact {
			p.cost.Shadows++
		}
		p.sum.AddAssign(q.field.Radiance(h).Scale(weight))
	}
}
