// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"math"

	"kaijuengine.com/matrix"
)

// BuildSweptPieceAtlas checks the original receiver plane and both
// reconstruction heights. The exterior guard has the same obligations
// as BuildExposedPieceAtlas. Ambiguous contacts retain their wider band.
func BuildSweptPieceAtlas(parts []Placement, l Layout) (PieceAtlas, error) {
	return buildPartitionAtlas(parts, l, true, true, cacheSwept)
}

func adaptiveContactLift(f contactFace) contactPoint {
	n := f.p[1].Subtract(f.p[0]).Cross(f.p[2].Subtract(f.p[0])).Normal()
	extent := matrix.Vec3Max(f.p[0].Abs(), f.p[1].Abs(), f.p[2].Abs())
	return cacheWorld(n.Scale(max(1e-6, 16*matrix.FloatEpsilon*n.Abs().Dot(extent))))
}

// Keep separate treatment for displaced-only blockers. They can pass
// entirely over the receiver and cut just one of the lifted triangles.
func (f *cacheFrame) sweptContact(receiver, other contactFace, marker uint32, ordinary bool) cachePrism {
	if ordinary {
		return f.sweptBlocker(receiver, other)
	}
	if marker == 0 {
		return f.blocker(other, true, contactPoint{})
	}
	adaptive := adaptiveContactLift(receiver)
	if marker == cacheAdaptiveFace {
		return f.blocker(other, true, adaptive)
	}
	fixed := cacheLift(receiver)
	p := exteriorFace(receiver)
	for k := range p {
		p[k] = p[k].Add(adaptive)
	}
	if cacheLiftOverlap(p, exteriorFace(other), 1e-10*max(1, f.scale)) {
		return f.liftedBlocker(other, true, fixed, adaptive)
	}
	return f.blocker(other, true, fixed)
}

// A positive side must separate the receiver and both lifted copies.
// For an affine plane its minimum over the entire lift interval occurs
// at an endpoint. The displacement is signed: lifting parallel to an
// upright partition does not consume the horizontal clearance.
func (f *cacheFrame) sweptBlocker(receiver, other contactFace) cachePrism {
	p := exteriorFace(other)
	u, v := p[1].Subtract(p[0]), p[2].Subtract(p[0])
	n := u.Cross(v)
	product, area := u.Length()*v.Length(), n.Length()
	if !(area > 4e-6*product) {
		return cachePrism{}
	}
	n = n.Scale(1 / area)
	fixed, adaptive := cacheLift(receiver), adaptiveContactLift(receiver)
	o := cacheWorld(f.axes.Origin)
	a, b := cacheWorld(f.axes.U).Abs(), cacheWorld(f.axes.V).Abs()
	var maxU, maxV float64
	var extent contactPoint
	for _, q := range exteriorFace(receiver) {
		d := q.Subtract(o).Abs()
		maxU, maxV = max(maxU, d.Dot(a)), max(maxV, d.Dot(b))
		for k, x := range q {
			extent[k] = max(extent[k], math.Abs(x))
		}
	}
	const unit = 0x1p-24
	line := func(q, axis contactPoint) cacheLine {
		x, y := f.u.Dot(axis), f.v.Dot(axis)
		c := f.o.Subtract(q).Dot(axis) + min(0, fixed.Dot(axis), adaptive.Dot(axis))
		// Subtract, three-component dot, plane rounding and final dot.
		// Use sums of absolute products over the entire receiver, including
		// cancellation in the local dot products. Separately guard rounding of
		// the world endpoints, lift addition and segment direction.
		projection := 12 * unit * (maxU*math.Abs(x) + maxV*math.Abs(y) + math.Abs(c))
		world := 8 * unit * extent.Dot(axis.Abs())
		construction := 1e-13 * (u.Length() + v.Length() + f.scale) * product / area
		pad := contactTolerance + projection + world + construction
		return cacheLine{float32(x), float32(y), float32(c - pad)}
	}
	out := cachePrism{line(p[0], n), line(p[0], n.Negative())}
	for j, q := range p {
		out[2+j] = line(q, p[(j+1)%3].Subtract(q).Cross(n).Normal())
	}
	return out
}
