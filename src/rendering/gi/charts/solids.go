// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"errors"
	"math"
	"math/big"

	"kaijuengine.com/matrix"
)

// Solid is an edge-connected component of one placement. Faces use the global
// triangle order of Layout.FaceChart. Closed means consistent opposite edge
// use and a single fan at each welded vertex. It alone says nothing about
// outward orientation, self intersections or suitability for clipping.
// Convex requires a closed, outward shell with a supporting plane at every
// triangle. A wholly reversed shell is Closed but never Convex. Uncertain
// flags insufficient plane separation for reliable clipping. Only Convex
// components can be used as certified subtractors.
type Solid struct {
	Faces                     []uint32
	Closed, Convex, Uncertain bool
}

// Solids welds positions exactly within each placement. Open, inconsistent
// and nonmanifold edges do not join components. IDs follow first face order.
// Malformed geometry or an exhausted predicate budget fails the entire call.
// Reserve the full face × vertex test count per candidate (2^24 total)
// and allow at most 2^16 exact orientation fallbacks across the whole batch.
func Solids(parts []Placement) ([]Solid, []int, error) {
	return classifySolids(parts, 1<<24, 1<<16)
}

func classifySolids(parts []Placement, tests, exact int) ([]Solid, []int, error) {
	if len(parts) == 0 || len(parts) > maxContactFaces {
		return nil, nil, errors.New("charts: invalid solid placement count")
	}
	total, positions := 0, 0
	for _, m := range parts {
		if len(m.Indices) == 0 || len(m.Indices)%3 != 0 || len(m.Indices)/3 > maxContactFaces-total ||
			len(m.Positions) > 3*maxContactFaces-positions {
			return nil, nil, errors.New("charts: invalid solid mesh size")
		}
		total += len(m.Indices) / 3
		positions += len(m.Positions)
	}
	faces := make([]contactFace, total)
	base := 0
	for _, m := range parts {
		for _, p := range m.Positions {
			for _, x := range p {
				if !(x >= -1e6 && x <= 1e6) {
					return nil, nil, errors.New("charts: invalid solid position")
				}
			}
		}
		for j, id := range m.Indices {
			if int64(id) >= int64(len(m.Positions)) {
				return nil, nil, errors.New("charts: invalid solid index")
			}
			faces[base+j/3].p[j%3] = m.Positions[id]
		}
		n := len(m.Indices) / 3
		for _, face := range faces[base : base+n] {
			p := face.p
			if direction(p[0], p[1], p[2]) < 0 {
				return nil, nil, errors.New("charts: degenerate solid triangle")
			}
		}
		markNeighbors(faces, base, n)
		base += n
	}
	owner := make([]int, total)
	for i := range owner {
		owner[i] = -1
	}
	var solids []Solid
	for first := range faces {
		if owner[first] >= 0 {
			continue
		}
		owner[first] = len(solids)
		s := Solid{Faces: []uint32{uint32(first)}, Closed: true}
		for j := 0; j < len(s.Faces); j++ {
			for _, id := range faces[s.Faces[j]].neighbor {
				if id == 0 {
					s.Closed = false
				} else if owner[id-1] < 0 {
					owner[id-1] = len(solids)
					s.Faces = append(s.Faces, id-1)
				}
			}
		}
		if s.Closed {
			points, closed := solidVertices(s.Faces, faces)
			s.Closed = closed
			// For a closed triangular sphere E=3F/2 and V-E+F=2.
			if closed && 2*len(points) == len(s.Faces)+4 {
				if err := s.certify(faces, points, &tests, &exact); err != nil {
					return nil, nil, err
				}
			}
		}
		solids = append(solids, s)
	}
	return solids, owner, nil
}

// A pair of opposite uses per edge still admits a pinched vertex with
// multiple fans. Walk each welded vertex link once to check connectivity.
func solidVertices(ids []uint32, faces []contactFace) ([]matrix.Vec3, bool) {
	valence := make(map[matrix.Vec3]int)
	var points []matrix.Vec3
	var start []uint32
	for _, id := range ids {
		for _, p := range faces[id].p {
			if valence[p] == 0 {
				points = append(points, p)
				start = append(start, id)
			}
			valence[p]++
		}
	}
	for i, p := range points {
		id := start[i]
		for j := 0; j < valence[p]; j++ {
			f := faces[id]
			for k, x := range f.p {
				if x == p {
					id = f.neighbor[k] - 1
					break
				}
			}
			if (id == start[i]) != (j+1 == valence[p]) {
				return nil, false
			}
		}
	}
	return points, true
}

func solidPoint(p matrix.Vec3) contactPoint {
	return contactPoint{float64(p[0]), float64(p[1]), float64(p[2])}
}

func (s *Solid) certify(faces []contactFace, points []matrix.Vec3, tests, exact *int) error {
	if len(s.Faces) > *tests/len(points) {
		return errors.New("charts: solid plane test budget exceeded")
	}
	*tests -= len(points) * len(s.Faces)
	for _, id := range s.Faces {
		f := faces[id].p
		a := solidPoint(f[0])
		b, c := solidPoint(f[1]).Subtract(a), solidPoint(f[2]).Subtract(a)
		n := b.Cross(c)
		margin := contactTolerance * math.Sqrt(n.LengthSquared())
		// A conservative roundoff bound for the scalar triple product,
		// including the preceding coordinate differences.
		var weight contactPoint
		for k := range 3 {
			i, j := (k+1)%3, (k+2)%3
			weight[k] = math.Abs(b[i]*c[j]) + math.Abs(b[j]*c[i])
		}
		inside := false
		for _, p := range points {
			if p == f[0] || p == f[1] || p == f[2] {
				continue
			}
			d := solidPoint(p).Subtract(a)
			v := n.Dot(d)
			bound := 32*0x1p-52*weight.Dot(d.Abs()) + 1e-300
			if v < -bound {
				inside = inside || v < -margin-bound
				continue
			}
			if v <= bound {
				// Exactly axis-aligned planes are common. A fourth point
				// on that same coordinate plane is coplanar by construction.
				if b[0] == 0 && c[0] == 0 && d[0] == 0 || b[1] == 0 && c[1] == 0 && d[1] == 0 || b[2] == 0 && c[2] == 0 && d[2] == 0 {
					continue
				}
				if *exact <= 0 {
					return errors.New("charts: solid exact predicate budget exceeded")
				}
				*exact--
				if solidOrientation(f, p) <= 0 {
					continue
				}
			}
			// Even a sub-micron excursion invalidates a supporting plane.
			// Look past it to distinguish a definite concavity elsewhere.
			if v > margin+bound {
				s.Uncertain = false
				return nil
			}
			s.Uncertain = true
		}
		if !inside {
			s.Uncertain = true
		}
	}
	s.Convex = !s.Uncertain
	return nil
}

// Exact slow path for cancellation in a nearly coplanar determinant.
// Start with the original finite coordinates before any rounded subtraction.
func solidOrientation(f [3]matrix.Vec3, p matrix.Vec3) int {
	var v [3][3]big.Rat
	var a, b, c big.Rat
	for i, q := range [3]matrix.Vec3{f[1], f[2], p} {
		for k := range q {
			v[i][k].Sub(a.SetFloat64(float64(q[k])), b.SetFloat64(float64(f[0][k])))
		}
	}
	for k := range 3 {
		i, j := (k+1)%3, (k+2)%3
		a.Mul(&v[0][i], &v[1][j])
		b.Mul(&v[0][j], &v[1][i])
		a.Sub(&a, &b).Mul(&a, &v[2][k])
		c.Add(&c, &a)
	}
	return c.Sign()
}
