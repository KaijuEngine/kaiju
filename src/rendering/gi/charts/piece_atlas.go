// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"cmp"
	"errors"
	"math"
	"slices"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
)

// PieceRect is private to one leaf. XY addresses the lower texel, UV the
// corresponding integer lattice point. Clamp the projected position minus
// UV to [0,W-1] x [0,H-1] before adding XY and the half texel offset.
type PieceRect struct{ X, Y, W, H, U, V int }

// PieceAtlas has one root per original triangle. Unknown keys have no
// rectangle. Each nonzero-support texel gets its own row, even when multiple
// rows sample the same physical point. Unrepresented texels stay black.
type PieceAtlas struct {
	ExteriorGuard
	bands                                          []contactBand
	shared                                         []uint32 // build-only source row plus one
	separated, ring, privateRows, projected, polar bool
	fans                                           []uint32
	nFan                                           int
	Regions                                        CacheRegions
	Axes                                           []CacheAxes
	Width, Height                                  int
	Rects                                          []PieceRect
	Queries                                        []incident.SurfaceQuery
	Taps                                           []uint32
	Fallback, Unrepresented, DepthExhausted        int
}

func pieceAxes(f contactFace) CacheAxes {
	best := 0
	edge := func(i int) matrix.Vec3 { return f.p[(i+1)%3].Subtract(f.p[i]) }
	for i := 1; i < 3; i++ {
		if edge(i).LengthSquared() > edge(best).LengthSquared() {
			best = i
		}
	}
	p, d := f.p[best], edge(best)
	c := f.p[(best+2)%3].Subtract(p)
	u := d.Normal()
	v := d.Cross(c).Normal().Cross(u)
	return CacheAxes{p, u.Scale(4), v.Scale(4), max(1, int(math.Ceil(4*float64(d.Length())))), max(1, int(math.Ceil(4*float64(c.Dot(v)))))}
}

// Walk the actual packed FP32 cuts. When poly is supplied, reconstruct the
// continuous leaf by clipping the original triangle along the same path.
func (a *PieceAtlas) owner(face uint32, p matrix.Vec3, poly *cachePoly) uint32 {
	f := a.Axes[face]
	d := p.Subtract(f.Origin)
	u, v := d.Dot(f.U), d.Dot(f.V)
	key := a.Regions.Roots[face]
	for key != cacheUnknown && key&cacheBranch != 0 {
		node := a.Regions.Nodes[key&^cacheBranch:]
		l := cacheLine{math.Float32frombits(node[0]), math.Float32frombits(node[1]), math.Float32frombits(node[2])}
		left := u*matrix.Float(l[0])+v*matrix.Float(l[1])+matrix.Float(l[2]) < 0
		if poly != nil {
			*poly = poly.clip(l, left)
		}
		key = node[4]
		if left {
			key = node[3]
		}
	}
	if key == cacheUnknown && len(a.bands) > 0 {
		return a.bandOwner(face, p)
	}
	return key
}

func pieceBounds(p *cachePoly) PieceRect {
	return latticeBounds(p, true)
}

func latticeBounds(p *cachePoly, constant bool) PieceRect {
	lo, hi := p.points[0], p.points[0]
	var span float64
	for j, x := range p.points[:p.n] {
		for i := range 2 {
			lo[i] = min(lo[i], x[i])
			hi[i] = max(hi[i], x[i])
		}
		for _, y := range p.points[:j] {
			d := x.Subtract(y)
			span = max(span, matrix.Vec2Dot(d, d))
		}
	}
	if constant && span <= 1 {
		return PieceRect{W: 1, H: 1}
	}
	u, v := int(math.Floor(lo[0])), int(math.Floor(lo[1]))
	return PieceRect{U: u, V: v, W: int(math.Ceil(hi[0])) - u + 1, H: int(math.Ceil(hi[1])) - v + 1}
}

// Descending shelves keep all 1x1 constants together at the bottom. The
// original face and leaf order remain unchanged.
func (a *PieceAtlas) pack() error {
	order := make([]uint32, len(a.Rects))
	for i := range order {
		order[i] = uint32(i)
	}
	slices.SortFunc(order, func(i, j uint32) int {
		x, y := a.Rects[i], a.Rects[j]
		return cmp.Or(cmp.Compare(y.H, x.H), cmp.Compare(y.W, x.W), cmp.Compare(i, j))
	})
	for _, size := range [][2]int{{256, 256}, {512, 256}, {512, 512}, {1024, 512}} {
		x, y, h := 0, 0, 0
		ok := true
		for _, k := range order {
			r := &a.Rects[k]
			if *r == (PieceRect{}) {
				continue
			}
			if x+r.W > size[0] {
				x, y, h = 0, y+h, 0
			}
			if r.W > size[0] || y+r.H > size[1] {
				ok = false
				break
			}
			r.X, r.Y = x, y
			x += r.W
			h = max(h, r.H)
		}
		if ok {
			a.Width, a.Height = size[0], size[1]
			return nil
		}
	}
	return errors.New("charts: piece atlas capacity exceeded")
}

// The floor/ceil bounds already test both lattice axes. The remaining
// separating axes come from the polygon. Boundary-only contact has weight 0.
func pieceSupported(p *cachePoly, x, y float64) bool {
	a := p.points[p.n-1]
	for _, b := range p.points[:p.n] {
		e := b.Subtract(a)
		if e != (cacheUV{}) && e[0]*(y-a[1])-e[1]*(x-a[0])+math.Abs(e[0])+math.Abs(e[1]) <= 0 {
			return false
		}
		a = b
	}
	return true
}

func (a *PieceAtlas) query(key int, f contactFace, point matrix.Vec3) (incident.SurfaceQuery, bool) {
	q, p, ok := pieceQuery(a.Regions.Faces[key], f, point)
	return q, ok && a.owner(q.Face, p, nil) == uint32(key)
}

func pieceQuery(face uint32, f contactFace, point matrix.Vec3) (incident.SurfaceQuery, matrix.Vec3, bool) {
	tri := exteriorFace(f)
	u, v := tri[1].Subtract(tri[0]), tri[2].Subtract(tri[0])
	n, w := u.Cross(v), cacheWorld(point).Subtract(tri[0])
	q := incident.SurfaceQuery{Face: face, U: matrix.Float(w.Cross(v).Dot(n) / n.LengthSquared()), V: matrix.Float(u.Cross(w).Dot(n) / n.LengthSquared())}
	if !(q.U >= 0 && q.V >= 0 && q.U+q.V <= 1) {
		return incident.SurfaceQuery{}, matrix.Vec3{}, false
	}
	// Check the actual point firsthit reconstructs, including rounding.
	p := f.p[0].Add(f.p[1].Subtract(f.p[0]).Scale(q.U)).Add(f.p[2].Subtract(f.p[0]).Scale(q.V))
	return q, p, true
}

// Retain the physical lattice point whenever possible. On a cut, try
// the nearest point first and only move as far into the clipped support
// as needed for both FP32 reconstruction and the one-sided owner test.
func (a *PieceAtlas) projectQuery(key int, f contactFace, frame *cacheFrame, p *cachePoly, target cacheUV) (incident.SurfaceQuery, bool) {
	near, sum, ok := closestSupport(p, target)
	if ok {
		center := sum.Scale(1 / float64(p.n))
		for shift := 0.; shift <= 1; shift = max(0x1p-20, 2*shift) {
			uv := near.Add(center.Subtract(near).Scale(shift))
			pt := frame.o.Add(frame.u.Scale(uv[0])).Add(frame.v.Scale(uv[1]))
			q, world, valid := pieceQuery(a.Regions.Faces[key], f, bandVec(pt))
			if valid && frame.interior(p, world) && a.owner(q.Face, world, nil) == uint32(key) {
				return q, true
			}
		}
	}
	return incident.SurfaceQuery{}, false
}

func (a *PieceAtlas) fill(key int, f contactFace, frame *cacheFrame, p *cachePoly) {
	r := a.Rects[key]
	center, valid := a.query(key, f, a.Regions.Anchors[key])
	for j := range r.H {
		for i := range r.W {
			q, ok := center, valid
			if r.W != 1 || r.H != 1 {
				x, y := r.U+i, r.V+j
				if !pieceSupported(p, float64(x), float64(y)) {
					continue
				}
				h := p.clip(cacheLine{1, 0, -float32(x - 1)}, false)
				h = h.clip(cacheLine{1, 0, -float32(x + 1)}, true)
				h = h.clip(cacheLine{0, 1, -float32(y - 1)}, false)
				h = h.clip(cacheLine{0, 1, -float32(y + 1)}, true)
				ok = false
				if h.n >= 3 {
					if a.projected {
						q, ok = a.projectQuery(key, f, frame, &h, cacheUV{float64(x), float64(y)})
					} else if point, found := frame.anchor(&h, cacheUV{float64(x), float64(y)}); found {
						q, ok = a.query(key, f, point)
					}
				}
				if !ok {
					a.Fallback++
					q, ok = center, valid
				}
			}
			if !ok {
				a.Unrepresented++
				continue
			}
			a.Queries = append(a.Queries, q)
			a.Taps = append(a.Taps, uint32((r.Y+j)*a.Width+r.X+i))
		}
	}
}

// BuildPieceAtlas keeps all supported receiver pieces, including buried
// ones. No visibility assumptions about the eye or moving source are used.
func BuildPieceAtlas(parts []Placement, l Layout) (PieceAtlas, error) {
	return buildPieceAtlas(parts, l, false)
}

func buildPieceAtlas(parts []Placement, l Layout, exposed bool) (PieceAtlas, error) {
	return buildPartitionAtlas(parts, l, exposed, false, cacheLifted)
}

// BuildFinitePieceAtlas retains the full exposed atlas guard and uses
// all five facets of each finite padded contact prism.
func BuildFinitePieceAtlas(parts []Placement, l Layout) (PieceAtlas, error) {
	return buildPartitionAtlas(parts, l, true, true, cacheLifted)
}

func buildPartitionAtlas(parts []Placement, l Layout, exposed, finite bool, policy cacheContactPolicy) (PieceAtlas, error) {
	return buildLatticeAtlas(parts, l, exposed, finite, policy, false, false)
}

func buildLatticeAtlas(parts []Placement, l Layout, exposed, finite bool, policy cacheContactPolicy, planar, projected bool) (PieceAtlas, error) {
	faces, err := contactGeometry(parts, l)
	if err != nil {
		return PieceAtlas{}, err
	}
	a := PieceAtlas{Axes: make([]CacheAxes, len(faces)), projected: projected}
	for i, f := range faces {
		a.Axes[i] = pieceAxes(f)
	}
	if planar {
		a.Axes = planarAxes(faces)
	}
	stats := pieceStats{spatial: true, finite: finite}
	a.Regions, err = buildRegionPartition(parts, l, a.Axes, policy, &stats)
	if err != nil {
		return PieceAtlas{}, err
	}
	if len(a.Regions.Faces) == 0 {
		return PieceAtlas{}, errors.New("charts: no supported pieces")
	}
	a.DepthExhausted = stats.depthExhausted
	a.Rects = make([]PieceRect, len(a.Regions.Faces))
	var proof burialProof
	if exposed {
		if err := proof.prepare(parts, faces); err != nil {
			return PieceAtlas{}, err
		}
	}
	// Reconstruct twice to avoid retaining a polygon per leaf.
	capacity := 0
	for pass := range 2 {
		var frame cacheFrame
		for key, id := range a.Regions.Faces {
			if key == 0 || id != a.Regions.Faces[key-1] {
				if pass == 0 && exposed {
					proof.beginFace(id, faces[id])
				}
				frame, err = makeCacheFrame(a.Axes[id], faces[id])
				if err != nil {
					return PieceAtlas{}, err
				}
			}
			p := frame.triangle
			if a.owner(id, a.Regions.Anchors[key], &p) != uint32(key) || p.n < 3 {
				return PieceAtlas{}, errors.New("charts: piece anchor changed owner")
			}
			if pass == 0 {
				if exposed {
					hidden, err := proof.buried(&frame, &p)
					if err != nil {
						return PieceAtlas{}, err
					}
					if hidden {
						continue
					}
				}
				r := latticeBounds(&p, !planar || !varyingPlane(faces[id]))
				if r.W < 1 || r.W > 1024 || r.H < 1 || r.H > 512 || capacity+r.W*r.H > 1024*512 {
					return PieceAtlas{}, errors.New("charts: piece rectangle capacity exceeded")
				}
				capacity += r.W * r.H
				a.Rects[key] = r
			} else if a.Rects[key].W != 0 {
				a.fill(key, faces[id], &frame, &p)
			}
		}
		if pass == 0 {
			a.ExteriorGuard = proof.guard()
			proof = burialProof{}
			if err := a.pack(); err != nil {
				return PieceAtlas{}, err
			}
			a.Queries = make([]incident.SurfaceQuery, 0, capacity)
			a.Taps = make([]uint32, 0, capacity)
		}
	}
	if len(a.Queries) == 0 {
		return PieceAtlas{}, errors.New("charts: no representable piece samples")
	}
	return a, nil
}
