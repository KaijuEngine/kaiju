// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"errors"
	"math"
)

// Exterior models where to place receiver samples, never what to rasterize
// or trace. The camera and all transport queries retain the original surface.
// A convex closed volume may hide the interior of another patch even when
// none of their edges intersect. Test bounds against whole volumes.
type Exterior struct {
	Faces                                           []uint32
	Offsets                                         []uint32 // first corner per polygon, followed by a sentinel
	Corners                                         []contactPoint
	Hidden, Partial, Uncertified, Candidates, Tests int
}

type exteriorPlane struct{ origin, normal contactPoint }

func (p exteriorPlane) distance(q contactPoint) float64 { return p.normal.Dot(q.Subtract(p.origin)) }

type exteriorSolid struct {
	owner  int
	bounds contactNode
	planes []exteriorPlane
}

func exteriorFace(f contactFace) [3]contactPoint {
	var result [3]contactPoint
	for i, v := range f.p {
		for j, x := range v {
			result[i][j] = float64(x)
		}
	}
	return result
}

type exteriorPolygon []contactPoint

// Subtract only the certified interior. Moving planes in by a micrometre
// leaves coincident faces intact. The resulting narrow strip is uncertain
// and may not serve as a visibility proof or a bridge between domains.
func exteriorSplitInto(in exteriorPolygon, p exteriorPlane, inside, outside exteriorPolygon) (exteriorPolygon, exteriorPolygon) {
	var local [32]float64
	distances := local[:0]
	for _, v := range in {
		distances = append(distances, p.distance(v)+contactTolerance)
	}
	return clipExterior(in, distances, inside, outside)
}

// Reuse the classifications from the range test, including the closing
// edge. Fused and unfused arithmetic at different call sites can disagree
// on the sign at a contact. A product can also underflow to signed zero.
func clipExterior(in exteriorPolygon, distances []float64, inside, outside exteriorPolygon) (exteriorPolygon, exteriorPolygon) {
	a := in[len(in)-1]
	da := distances[len(in)-1]
	for i, b := range in {
		db := distances[i]
		if da < 0 && db > 0 || da > 0 && db < 0 {
			q := a.Add(b.Subtract(a).Scale(da / (da - db)))
			inside = append(inside, q)
			outside = append(outside, q)
		}
		if db <= 0 {
			inside = append(inside, b)
		}
		if db >= 0 {
			outside = append(outside, b)
		}
		a, da = b, db
	}
	return inside, outside
}

// Preserve the original unsplit polygon if any half-space excludes it.
// In particular, the continuation of a finite edge cannot cut a face.
func (e *Exterior) subtract(in exteriorPolygon, solid exteriorSolid, dst []exteriorPolygon) ([]exteriorPolygon, error) {
	poly := in
	start := len(dst)
	for _, plane := range solid.planes {
		e.Tests += len(poly)
		if e.Tests > 1<<26 || len(poly) > 256 || len(dst) > 4096 {
			return nil, errors.New("charts: exterior clipping budget")
		}
		low, high := math.Inf(1), math.Inf(-1)
		var distances [256]float64
		for i, p := range poly {
			d := plane.distance(p) + contactTolerance
			distances[i] = d
			low = min(low, d)
			high = max(high, d)
		}
		if low >= 0 {
			return append(dst[:start], in), nil
		}
		if high <= 0 {
			continue
		}
		inner, outer := clipExterior(poly, distances[:len(poly)], nil, nil)
		if len(inner) < 3 || len(outer) < 3 {
			return nil, errors.New("charts: degenerate exterior cut")
		}
		dst = append(dst, outer)
		poly = inner
	}
	return dst, nil
}

// ExteriorSupport is a preparation diagnostic. The result is in face order
// with distinct sides at each cut. An uncertified shape remains in the input
// and can still divide an output patch. Never treat this as final visibility.
func ExteriorSupport(parts []Placement, l Layout) (Exterior, error) {
	faces, err := contactGeometry(parts, l)
	if err != nil {
		return Exterior{}, err
	}
	solids, ids, err := Solids(parts)
	if err != nil {
		return Exterior{}, err
	}
	var e Exterior
	var volumes []exteriorSolid
	for s, b := range solids {
		if !b.Convex {
			e.Uncertified++
			continue
		}
		v := exteriorSolid{owner: s, bounds: faces[b.Faces[0]].bounds()}
		for _, id := range b.Faces {
			f := faces[id]
			box := f.bounds()
			for k := range 3 {
				v.bounds.lo[k] = min(v.bounds.lo[k], box.lo[k])
				v.bounds.hi[k] = max(v.bounds.hi[k], box.hi[k])
			}
			p := exteriorFace(f)
			n := p[1].Subtract(p[0]).Cross(p[2].Subtract(p[0]))
			length := math.Sqrt(n.LengthSquared())
			if !(length > 0) {
				return Exterior{}, errors.New("charts: degenerate convex boundary")
			}
			v.planes = append(v.planes, exteriorPlane{p[0], n.Scale(1 / length)})
		}
		volumes = append(volumes, v)
	}
	if len(volumes) > 1<<26/len(faces) {
		return Exterior{}, errors.New("charts: exterior volume budget")
	}
	for i, f := range faces {
		box := f.bounds()
		input := exteriorFace(f)
		pieces := []exteriorPolygon{input[:]}
		for _, v := range volumes {
			if v.owner == ids[i] || !box.overlaps(v.bounds) {
				continue
			}
			e.Candidates++
			if e.Candidates > 1<<21 {
				return Exterior{}, errors.New("charts: exterior pair budget")
			}
			var result []exteriorPolygon
			for _, poly := range pieces {
				result, err = e.subtract(poly, v, result)
				if err != nil {
					return Exterior{}, err
				}
			}
			pieces = result
			if len(pieces) == 0 {
				break
			}
		}
		if len(pieces) == 0 {
			e.Hidden++
		} else if len(pieces) != 1 || &pieces[0][0] != &input[0] {
			e.Partial++
		}
		for _, poly := range pieces {
			if len(poly) > 256 || len(e.Corners)+len(poly) > 1<<20 {
				return Exterior{}, errors.New("charts: exterior output capacity")
			}
			e.Faces = append(e.Faces, uint32(i))
			e.Offsets = append(e.Offsets, uint32(len(e.Corners)))
			e.Corners = append(e.Corners, poly...)
		}
	}
	e.Offsets = append(e.Offsets, uint32(len(e.Corners)))
	return e, nil
}
