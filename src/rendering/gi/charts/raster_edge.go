// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"cmp"
	"errors"
	"math"
	"slices"

	"kaijuengine.com/matrix"
)

// RasterEdge certifies one inward strip on an original triangle. For
// points projected onto that face with Low < p[Along] < High, the lookup
// may set p[Axis] to Bound+Step. Step == 0 indicates no certificate.
type RasterEdge struct {
	Axis, Along            int
	Bound, Low, High, Step matrix.Float
}

// Signed side in the receiver projection. For cancellation fall back to
// the exact orientation of the vertical plane containing the edge.
func rasterSide(a, b, p matrix.Vec3, normal int) int {
	x, y := (normal+1)%3, (normal+2)%3
	u := (float64(b[x]) - float64(a[x])) * (float64(p[y]) - float64(a[y]))
	v := (float64(b[y]) - float64(a[y])) * (float64(p[x]) - float64(a[x]))
	if math.Abs(u-v) > 8*0x1p-52*(math.Abs(u)+math.Abs(v)) {
		return cmp.Compare(u, v)
	}
	a[normal], b[normal], p[normal] = 0, 0, 0
	if p == a || p == b {
		return 0
	}
	up := a
	up[normal] = 1
	return -solidOrientation([3]matrix.Vec3{a, b, up}, p)
}

// A strict receiver interior cannot meet a blocker wholly in the
// opposite closed half-space. This includes boundary-only coplanar
// neighbors. No proximity test may turn an intrusion into a touch.
func rasterOutside(f, g contactFace, normal int) bool {
	for i, a := range f.p {
		b := f.p[(i+1)%3]
		side := rasterSide(a, b, f.p[(i+2)%3], normal)
		out := side != 0
		for _, p := range g.p {
			if rasterSide(a, b, p, normal) == side {
				out = false
				break
			}
		}
		if out {
			return true
		}
	}
	return false
}

type rasterSpan struct{ lo, hi matrix.Float }

func rasterStrip(f contactFace, edge int) (RasterEdge, contactNode, bool) {
	a, b, c := f.p[edge], f.p[(edge+1)%3], f.p[(edge+2)%3]
	normal := direction(f.p[0], f.p[1], f.p[2]) % 3
	if normal < 0 || a[normal] != b[normal] || a[normal] != c[normal] {
		return RasterEdge{}, contactNode{}, false
	}
	x, t := (normal+1)%3, (normal+2)%3
	if a[x] != b[x] {
		x, t = t, x
	}
	if a[x] != b[x] || a[t] == b[t] || a[x] == c[x] {
		return RasterEdge{}, contactNode{}, false
	}
	if a[t] > b[t] {
		a, b = b, a
	}
	sign := matrix.Float(1)
	if c[x] < a[x] {
		sign = -1
	}
	// Round the far plane outwards and certify that enclosing strip,
	// including the FP32 sum used for the inward lookup.
	next := func(bound matrix.Float, delta float64) matrix.Float {
		return matrix.Float(math.Nextafter32(float32(float64(bound)+delta), float32(math.Copysign(math.Inf(1), delta))))
	}
	far := next(a[x], float64(sign)*.0005)
	step := sign * .00025
	shift := sign * ((a[x] + step) - a[x])
	fraction := (float64(far) - float64(a[x])) / (float64(c[x]) - float64(a[x]))
	if !(shift >= .0002 && shift <= .0003 && fraction > 0 && fraction < 1) {
		return RasterEdge{}, contactNode{}, false
	}
	// Shrink to the intersection of tangential support at both ends of
	// the slab. Recheck the rounded rectangle by triangle half-spaces.
	lo, hi := float64(a[t]), float64(b[t])
	pad := max(.000064, 8*0x1p-23*max(math.Abs(lo), math.Abs(hi)))
	r := RasterEdge{
		Axis: x, Along: t, Bound: a[x], Step: step,
		Low:  matrix.Float(lo + max(0, fraction*(float64(c[t])-lo)) + pad),
		High: matrix.Float(hi + min(0, fraction*(float64(c[t])-hi)) - pad),
	}
	if !(a[t] < r.Low && r.Low < r.High && r.High < b[t]) {
		return RasterEdge{}, contactNode{}, false
	}
	for _, v := range [2]matrix.Float{r.Low, r.High} {
		q := a
		q[x], q[t] = far, v
		if rasterSide(a, c, q, normal) != rasterSide(a, c, b, normal) || rasterSide(b, c, q, normal) != rasterSide(b, c, a, normal) {
			return RasterEdge{}, contactNode{}, false
		}
	}
	fixed, adaptive := cacheLift(f), adaptiveContactLift(f)
	if !(fixed[normal]*adaptive[normal] > 0) {
		return RasterEdge{}, contactNode{}, false
	}
	lift := math.Copysign(max(1e-5, math.Abs(fixed[normal]), math.Abs(adaptive[normal])), fixed[normal])
	end := next(a[normal], lift)
	var box contactNode
	box.lo[x], box.hi[x] = min(a[x], far), max(a[x], far)
	box.lo[t], box.hi[t] = r.Low, r.High
	box.lo[normal], box.hi[normal] = min(a[normal], end), max(a[normal], end)
	return r, box, true
}

// RasterEdges certifies the open inward distance (0,0.5 mm] through
// every height from the receiver to the larger of the two lifts. The
// output retains original face and edge order. Conservatively remove
// each unresolved blocker's entire tangential projection, then choose
// just one connected interval. Off-plane and unsupported faces stay off.
func RasterEdges(parts []Placement, l Layout) ([][3]RasterEdge, error) {
	if matrix.FloatBits != 32 || len(l.FaceChart) > 1_000_000/(3*32) {
		return nil, errors.New("charts: raster edge budget")
	}
	faces, err := contactGeometry(parts, l)
	if err != nil {
		return nil, err
	}
	ids := make([]uint32, len(faces))
	for i := range ids {
		ids[i] = uint32(i)
	}
	tree := make([]contactNode, 2*len(faces)-1)
	buildContactTree(tree, ids, faces)
	out := make([][3]RasterEdge, len(faces))
	var spans []rasterSpan
	visits := 0
	for id, f := range faces {
		for edge := range 3 {
			r, box, ok := rasterStrip(f, edge)
			if !ok {
				continue
			}
			x, t := r.Axis, r.Along
			spans = spans[:0]
			for i := 0; i < len(tree); {
				visits++
				if visits > maxContactVisits {
					return nil, errors.New("charts: raster edge traversal limit")
				}
				n := tree[i]
				if !box.overlaps(n) || r.Step > 0 && n.hi[x] <= r.Bound || r.Step < 0 && n.lo[x] >= r.Bound {
					i += int(n.size)
					continue
				}
				i++
				if n.size != 1 || n.face == uint32(id) || rasterOutside(f, faces[n.face], 3-x-t) {
					continue
				}
				spans = append(spans, rasterSpan{n.lo[t] - .000064, n.hi[t] + .000064})
			}
			slices.SortFunc(spans, func(a, b rasterSpan) int { return cmp.Compare(a.lo, b.lo) })
			lo := r.Low
			best := rasterSpan{}
			for _, s := range spans {
				if min(s.lo, r.High)-lo > best.hi-best.lo {
					best = rasterSpan{lo, min(s.lo, r.High)}
				}
				lo = max(lo, s.hi)
			}
			if r.High-lo > best.hi-best.lo {
				best = rasterSpan{lo, r.High}
			}
			if best.lo < best.hi {
				r.Low, r.High = best.lo, best.hi
				out[id][edge] = r
			}
		}
	}
	return out, nil
}
