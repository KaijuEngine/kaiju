// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"errors"
	"math"
	"unsafe"

	"kaijuengine.com/matrix"
)

// BuildExposedPieceAtlas omits private rectangles fully inside a different
// certified convex shell. Empty PieceRect entries remain keyed by the same
// leaf. Keep all original opaque raster and trace geometry. The caller must
// retain ExteriorGuard and check ExteriorSafe for every view and light edit.
func BuildExposedPieceAtlas(parts []Placement, l Layout) (PieceAtlas, error) {
	return buildPieceAtlas(parts, l, true)
}

// ExteriorGuard retains only those shells used to omit receiver samples.
// It contains no pointers into an atlas or mutable scene data.
type ExteriorGuard struct {
	volumes []exteriorSolid
}

func (g ExteriorGuard) ExteriorBytes() int {
	size := cap(g.volumes) * int(unsafe.Sizeof(exteriorSolid{}))
	for _, v := range g.volumes {
		size += cap(v.planes) * int(unsafe.Sizeof(exteriorPlane{}))
	}
	return size
}

// ExteriorSafe requires one separating plane per shell for the complete
// near pyramid. Checking the eye alone can clip away the occluding surface.
// Each point source may be separated by a different plane. Rebuild the full
// atlas or reject the frame if any separation is uncertain.
func (g ExteriorGuard) ExteriorSafe(eye matrix.Vec3, near [4]matrix.Vec3, lights []matrix.Vec3) bool {
	if len(g.volumes) == 0 {
		return true
	}
	view := [5]matrix.Vec3{eye, near[0], near[1], near[2], near[3]}
	if !g.separated(view[:]) {
		return false
	}
	for i := range lights {
		if !g.separated(lights[i : i+1]) {
			return false
		}
	}
	return true
}

func (g ExteriorGuard) separated(points []matrix.Vec3) bool {
	lo, hi := points[0], points[0]
	scale := 1.
	for _, p := range points {
		for k, x := range p {
			if !(x >= -1e6 && x <= 1e6) {
				return false
			}
			lo[k], hi[k] = min(lo[k], x), max(hi[k], x)
			scale = max(scale, math.Abs(float64(x)))
		}
	}
	pad := contactTolerance + 8*float64(matrix.FloatEpsilon)*scale
next:
	for _, v := range g.volumes {
		for k := range 3 {
			if float64(v.bounds.lo[k])-float64(hi[k]) > pad || float64(lo[k])-float64(v.bounds.hi[k]) > pad {
				continue next
			}
		}
		for _, plane := range v.planes {
			clear := true
			for _, p := range points {
				if !(plane.distance(cacheWorld(p)) > pad) {
					clear = false
					break
				}
			}
			if clear {
				continue next
			}
		}
		return false
	}
	return true
}

type burialProof struct {
	volumes           []exteriorSolid
	owner, candidates []int
	used              []bool
	lift, adaptive    contactPoint
	work              int
}

func (b *burialProof) prepare(parts []Placement, faces []contactFace) error {
	solids, owner, err := Solids(parts)
	if err != nil {
		return err
	}
	b.owner = owner
	b.work = 1 << 27
	for id, s := range solids {
		if !s.Closed || !s.Convex || s.Uncertain {
			continue
		}
		v := exteriorSolid{owner: id, bounds: faces[s.Faces[0]].bounds(), planes: make([]exteriorPlane, len(s.Faces))}
		for j, k := range s.Faces {
			f := faces[k]
			box := f.bounds()
			v.bounds.lo = matrix.Vec3Min(v.bounds.lo, box.lo)
			v.bounds.hi = matrix.Vec3Max(v.bounds.hi, box.hi)
			p := exteriorFace(f)
			n := p[1].Subtract(p[0]).Cross(p[2].Subtract(p[0]))
			v.planes[j] = exteriorPlane{p[0], n.Normal()}
		}
		b.volumes = append(b.volumes, v)
	}
	if len(b.volumes) > 1<<26/len(faces) {
		return errors.New("charts: exposed volume budget")
	}
	b.used = make([]bool, len(b.volumes))
	return nil
}

func (b *burialProof) beginFace(id uint32, f contactFace) {
	b.candidates = b.candidates[:0]
	box := f.bounds()
	for i, v := range b.volumes {
		if b.owner[id] != v.owner && box.overlaps(v.bounds) {
			b.candidates = append(b.candidates, i)
		}
	}
	n := f.p[1].Subtract(f.p[0]).Cross(f.p[2].Subtract(f.p[0])).Normal()
	extent := matrix.Vec3Max(f.p[0].Abs(), f.p[1].Abs(), f.p[2].Abs())
	b.lift = cacheLift(f)
	b.adaptive = cacheWorld(n.Scale(max(1e-6, 16*matrix.FloatEpsilon*n.Abs().Dot(extent))))
}

// The maximum signed distance to any plane occurs at a polygon vertex.
// Require the polygon and both lifted copies inside the same shell with
// room for reconstruction error. Partial overlaps never qualify.
func (b *burialProof) buried(frame *cacheFrame, p *cachePoly) (bool, error) {
	if len(b.candidates) == 0 {
		return false, nil
	}
	var world [len(p.points)]contactPoint
	for i, q := range p.points[:p.n] {
		world[i] = frame.o.Add(frame.u.Scale(q[0])).Add(frame.v.Scale(q[1]))
	}
	pad := contactTolerance + 8*float64(matrix.FloatEpsilon)*max(1., frame.scale)
next:
	for _, i := range b.candidates {
		for _, plane := range b.volumes[i].planes {
			b.work -= p.n
			if b.work < 0 {
				return false, errors.New("charts: exposed plane budget")
			}
			extra := max(0., b.lift.Dot(plane.normal), b.adaptive.Dot(plane.normal))
			for _, q := range world[:p.n] {
				if !(plane.distance(q)+extra < -pad) {
					continue next
				}
			}
		}
		b.used[i] = true
		return true, nil
	}
	return false, nil
}

func (b *burialProof) guard() ExteriorGuard {
	var g ExteriorGuard
	for i, used := range b.used {
		if used {
			g.volumes = append(g.volumes, b.volumes[i])
		}
	}
	return g
}
