// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"errors"
	"math"
	"unsafe"

	"kaijuengine.com/matrix"
)

// Each private tap is required by a region, not just by its sample point.
// Store outward bounds in eighths of a lattice unit. These coordinates
// are relative to the original triangle and independent of atlas packing.
type demandSpan [4]int16

type demandFace struct {
	o, u, v contactPoint
	size    cacheUV
	end     int
}

type PieceDemand struct {
	faces            []demandFace
	spans            []demandSpan
	need             []bool
	view, projection matrix.Mat4
	valid            bool
}

func (d *PieceDemand) Bytes() int {
	if d == nil {
		return 0
	}
	return int(unsafe.Sizeof(*d)) + cap(d.faces)*int(unsafe.Sizeof(demandFace{})) +
		cap(d.spans)*int(unsafe.Sizeof(demandSpan{})) + cap(d.need)
}

// Bound the continuous set of shader positions that can select this key.
// Follow the anchor through the same FP32 cuts. Expand every ancestor
// half-plane for dot-product rounding before clipping. An outer clamped
// texel can be required arbitrarily far beyond the nominal tap center.
func (a *PieceAtlas) demandLeaf(k int, face int, size cacheUV) (cacheUV, cacheUV) {
	lo, hi := cacheUV{-1, -1}, size.Add(cacheUV{1, 1})
	p := cachePoly{n: 4}
	p.points[0], p.points[1], p.points[2], p.points[3] = lo, cacheUV{hi[0], lo[1]}, hi, cacheUV{lo[0], hi[1]}
	axis := a.Axes[face]
	d := a.Regions.Anchors[k].Subtract(axis.Origin)
	x, y := d.Dot(axis.U), d.Dot(axis.V)
	key := a.Regions.Roots[face]
	for depth := 0; key != cacheUnknown && key&cacheBranch != 0; depth++ {
		at := int(key &^ cacheBranch)
		if depth >= cacheMaxDepth || at > len(a.Regions.Nodes)-5 {
			return lo, hi
		}
		node := a.Regions.Nodes[at:]
		l := cacheLine{math.Float32frombits(node[0]), math.Float32frombits(node[1]), math.Float32frombits(node[2])}
		left := matrix.Float(l[0])*x+matrix.Float(l[1])*y+matrix.Float(l[2]) < 0
		pad := 0x1p-17 * (1 + hi[0]*math.Abs(float64(l[0])) + hi[1]*math.Abs(float64(l[1])) + math.Abs(float64(l[2])))
		key = node[4]
		if left {
			key = node[3]
			pad = -pad
		}
		l[2] = float32(float64(l[2]) + pad)
		p = p.clip(l, left)
		if p.n < 3 {
			return lo, hi
		}
	}
	if key != uint32(k) {
		return lo, hi
	}
	lo, hi = p.points[0], p.points[0]
	for _, q := range p.points[1:p.n] {
		for j := range 2 {
			lo[j], hi[j] = min(lo[j], q[j]), max(hi[j], q[j])
		}
	}
	return lo, hi
}

func demandSupport(lo, hi cacheUV, r PieceRect, x, y int) demandSpan {
	var span demandSpan
	for j, t := range [2]int{x, y} {
		base, n := r.U, r.W
		if j == 1 {
			base, n = r.V, r.H
		}
		// Include a full texel on each side for the bilinear kernel.
		// Leave clamped tails unbounded except for the leaf itself.
		if t > 0 {
			lo[j] = max(lo[j], float64(base+t-1)-.0625)
		}
		if t+1 < n {
			hi[j] = min(hi[j], float64(base+t+1)+.0625)
		}
		if !(lo[j] <= hi[j] && lo[j] >= -4094 && hi[j] <= 4094) {
			return demandSpan{math.MinInt16, math.MinInt16, math.MaxInt16, math.MaxInt16}
		}
		// One more eighth for UV interpolation and storage rounding.
		span[j], span[j+2] = int16(math.Floor(lo[j]*8))-1, int16(math.Ceil(hi[j]*8))+1
	}
	return span
}

// BuildDemand uses the same face and row order as both generated and
// prepared piece atlases. Missing or inconsistent addresses fail closed.
// Unusual world extents and profiles outside the bookkeeping budget fall
// back to the full field (nil mask).
func (a *PieceAtlas) BuildDemand(parts []Placement) (*PieceDemand, error) {
	bad := errors.New("charts: inconsistent demand support")
	if a == nil || a.Width <= 0 || a.Height <= 0 || len(a.Taps) == 0 || len(a.Taps) > 40000 ||
		len(a.Queries) != len(a.Taps) || len(a.Rects) != len(a.Regions.Faces) || len(a.Rects) != len(a.Regions.Anchors) ||
		len(a.Axes) == 0 || len(a.Regions.Roots) != len(a.Axes) {
		return nil, bad
	}
	if len(a.Axes) > 4096 || matrix.FloatBits != 32 {
		return nil, nil
	}
	d := &PieceDemand{faces: make([]demandFace, len(a.Axes)), spans: make([]demandSpan, len(a.Taps)), need: make([]bool, len(a.Taps))}
	id, key, row := 0, 0, 0
	for _, part := range parts {
		if len(part.Indices)%3 != 0 {
			return nil, bad
		}
		for i := 0; i < len(part.Indices); i += 3 {
			if id >= len(d.faces) {
				return nil, bad
			}
			var f contactFace
			for j := range f.p {
				index := part.Indices[i+j]
				if index >= uint32(len(part.Positions)) {
					return nil, bad
				}
				f.p[j] = part.Positions[index]
			}
			ax := a.Axes[id]
			frame, err := makeCacheFrame(ax, f)
			if err != nil || frame.scale > 1024 || ax.Cols > 4092 || ax.Rows > 4092 {
				return nil, nil
			}
			size := cacheUV{float64(ax.Cols), float64(ax.Rows)}
			for ; key < len(a.Rects) && a.Regions.Faces[key] == uint32(id); key++ {
				r := a.Rects[key]
				if r == (PieceRect{}) {
					continue
				}
				if r.X < 0 || r.Y < 0 || r.W <= 0 || r.H <= 0 || r.X > a.Width-r.W || r.Y > a.Height-r.H {
					return nil, bad
				}
				lo, hi := a.demandLeaf(key, id, size)
				for y := range r.H {
					for x := range r.W {
						if row == len(d.spans) || a.Taps[row] != uint32((r.Y+y)*a.Width+r.X+x) {
							continue
						}
						if a.Queries[row].Face != uint32(id) {
							return nil, bad
						}
						d.spans[row] = demandSupport(lo, hi, r, x, y)
						row++
					}
				}
			}
			d.faces[id] = demandFace{frame.o, frame.u, frame.v, size, row}
			id++
		}
	}
	if id != len(d.faces) || key != len(a.Rects) || row != len(d.spans) {
		return nil, bad
	}
	return d, nil
}

type demandPlane struct {
	n contactPoint
	c float64
}

// Only side planes, with an expanded viewport and a world-space guard.
// No divide by W, depth convention, back-face, or occlusion assumptions.
func demandPlanes(v, p matrix.Mat4) ([4]demandPlane, bool) {
	var planes [4]demandPlane
	if v[3] != 0 || v[7] != 0 || v[11] != 0 || v[15] != 1 || p[11] != -1 ||
		!(p[0] > 0 && p[5] < 0 && p[14] < 0 && p[10] <= -1) {
		return planes, false
	}
	for i := range v {
		if !(math.Abs(float64(v[i])) <= 1024 && math.Abs(float64(p[i])) <= 16) ||
			i < 12 && math.Abs(float64(v[i])) > 2 ||
			i != 0 && i != 5 && i != 8 && i != 9 && i != 10 && i != 11 && i != 14 && p[i] != 0 {
			return planes, false
		}
	}
	for i := range planes {
		axis := i / 2
		sign := float64(1 - 2*(i%2))
		side, depth := sign*float64(p[5*axis]), sign*float64(p[8+axis])-1.03125
		for j := range 3 {
			planes[i].n[j] = side*float64(v[4*j+axis]) + depth*float64(v[4*j+2])
		}
		planes[i].c = side*float64(v[12+axis]) + depth*float64(v[14]) + .025*(math.Abs(side)+math.Abs(depth))
	}
	return planes, true
}

// Mask returns read-only storage borrowed through the next call. A tap is culled only when
// one homogeneous side plane excludes its whole reconstruction support.
// Projection is linear on the original plane in the exact inverse frame.
func (d *PieceDemand) Mask(view, projection matrix.Mat4) []bool {
	if d == nil {
		return nil
	}
	if d.valid && d.view == view && d.projection == projection {
		return d.need
	}
	planes, ok := demandPlanes(view, projection)
	if !ok {
		return nil
	}
	first := 0
	for _, f := range d.faces {
		if f.end == first {
			continue
		}
		type test struct {
			a, b, c float64
			x, y    int
		}
		var crossing [4]test
		n, outside := 0, false
		for _, plane := range planes {
			a, b, c := plane.n.Dot(f.u), plane.n.Dot(f.v), plane.n.Dot(f.o)+plane.c
			x, y := a*f.size[0], b*f.size[1]
			pad := .25 * (math.Abs(a) + math.Abs(b))
			if c+max(x, 0)+max(y, 0) < -pad {
				outside = true
				break
			}
			if c+min(x, 0)+min(y, 0) >= pad {
				continue
			}
			t := test{a, b, 8 * c, 2, 3}
			if a < 0 {
				t.x = 0
			}
			if b < 0 {
				t.y = 1
			}
			crossing[n] = t
			n++
		}
		if outside {
			clear(d.need[first:f.end])
		} else {
			for i := first; i < f.end; i++ {
				r, visible := d.spans[i], true
				for _, t := range crossing[:n] {
					if t.c+t.a*float64(r[t.x])+t.b*float64(r[t.y]) < 0 {
						visible = false
						break
					}
				}
				d.need[i] = visible
			}
		}
		first = f.end
	}
	d.view, d.projection, d.valid = view, projection, true
	return d.need
}
