// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"cmp"
	"errors"
	"math"
	"slices"

	"kaijuengine.com/matrix"
)

// Contact is one side of a segment shared by two triangles. Face and Other
// index Layout.FaceChart. A and B are in Chart.Texel coordinates on Face.
type Contact struct {
	Chart, Face, Other uint32
	A, B               matrix.Vec2
}

// ContactReport records both sides of each segment consecutively. Coplanar
// lists overlapping faces without a unique cut. Ambiguous lists unresolved
// pairs at the plane tolerance or texel precision limit. Callers requiring
// complete support must handle both lists before using the segments.
type ContactReport struct {
	Segments   []Contact
	Coplanar   [][2]uint32
	Ambiguous  [][2]uint32
	Candidates int
}

const (
	contactTolerance     = 1e-6 // metres, including placement roundoff at joints
	maxContactFaces      = 65536
	maxContactPairs      = 65536
	maxContactCandidates = 1 << 21
	maxContactVisits     = 1 << 24
)

type contactFace struct {
	p        [3]matrix.Vec3
	neighbor [3]uint32 // opposite manifold face + 1 for each edge
}

func contactGeometry(objects []Placement, layout Layout) ([]contactFace, error) {
	count := len(layout.FaceChart)
	if count == 0 || count > maxContactFaces || len(objects) > count || len(layout.Charts) > count {
		return nil, errors.New("charts: invalid contact input size")
	}
	faces := make([]contactFace, count)
	base, positions := 0, 0
	for _, m := range objects {
		n := len(m.Indices) / 3
		if n == 0 || n > count-base || len(m.Indices)%3 != 0 || len(m.Positions) > 3*maxContactFaces-positions {
			return nil, errors.New("charts: invalid contact mesh")
		}
		positions += len(m.Positions)
		for i := base; i < base+n; i++ {
			face := &faces[i]
			for k := range 3 {
				idx := m.Indices[3*(i-base)+k]
				if idx >= uint32(len(m.Positions)) {
					return nil, errors.New("charts: invalid contact vertex")
				}
				face.p[k] = m.Positions[idx]
				for _, x := range face.p[k] {
					if !(x >= -1e6 && x <= 1e6) {
						return nil, errors.New("charts: invalid contact position")
					}
				}
			}
			id := layout.FaceChart[i]
			axis := direction(face.p[0], face.p[1], face.p[2])
			if axis < 0 || id >= uint32(len(layout.Charts)) || layout.Charts[id].axis != axis {
				return nil, errors.New("charts: contact geometry disagrees with layout")
			}
			c := layout.Charts[id]
			lo, hi := c.Bounds()
			for _, p := range face.p {
				v := c.Texel(p)
				for k := range 2 {
					if !(c.Scale[k] > 0 && v[k] >= lo[k]-.002 && v[k] <= hi[k]+.002) {
						return nil, errors.New("charts: invalid contact projection")
					}
				}
			}
		}
		markNeighbors(faces, base, n)
		base += n
	}
	if base != count {
		return nil, errors.New("charts: missing contact faces")
	}
	return faces, nil
}

// FindContacts prepares geometric cuts for a Build or BuildCompact layout
// from the same placements. Include touching edges and penetrations. Ignore
// isolated points, coplanar boundary-only touches and ordinary mesh edges.
// Budget failures discard the entire result, including any unsupported pairs.
func FindContacts(objects []Placement, layout Layout) (ContactReport, error) {
	faces, err := contactGeometry(objects, layout)
	if err != nil {
		return ContactReport{}, err
	}
	// The median split bounds depth at 16. A subtree with n leaves has
	// exactly 2*n-1 nodes, stored in preorder. Skip a rejected subtree in
	// one step without allocating a traversal stack or candidate list.
	count := len(faces)
	order := make([]uint32, count)
	for i := range order {
		order[i] = uint32(i)
	}
	tree := make([]contactNode, 2*count-1)
	buildContactTree(tree, order, faces)
	var result ContactReport
	visits := 0
	for i, a := range faces {
		box := a.bounds()
		for k := 0; k < len(tree); {
			visits++
			if visits > maxContactVisits {
				return ContactReport{}, errors.New("charts: contact traversal limit exceeded")
			}
			node := tree[k]
			if !box.overlaps(node) {
				k += int(node.size)
				continue
			}
			k++
			if node.size != 1 || node.face <= uint32(i) {
				continue
			}
			result.Candidates++
			if result.Candidates > maxContactCandidates {
				return ContactReport{}, errors.New("charts: contact candidate limit exceeded")
			}
			result.classify(layout, faces, uint32(i), node.face)
			if len(result.Segments)/2+len(result.Coplanar)+len(result.Ambiguous) > maxContactPairs {
				return ContactReport{}, errors.New("charts: contact pair limit exceeded")
			}
		}
	}
	return result, nil
}

func (r *ContactReport) classify(layout Layout, faces []contactFace, i, j uint32) {
	pair := [2]uint32{i, j}
	a, b := faces[i], faces[j]
	adjacent := slices.Contains(a.neighbor[:], j+1)
	if adjacent {
		// A pair sharing an edge can only overlap elsewhere by folding
		// back onto itself in the same plane, with reversed orientation.
		first := layout.Charts[layout.FaceChart[i]].axis
		second := layout.Charts[layout.FaceChart[j]].axis
		if (first+3)%6 != second {
			return
		}
	}
	p, q := intersectFaces(a, b)
	switch {
	case p.flat && q.flat:
		// Positive area has no single cutting segment. A shared
		// boundary in the same plane cannot bisect either face.
		axis := layout.Charts[layout.FaceChart[i]].axis
		var u, v [3]matrix.Vec2
		for k := range 3 {
			u[k], v[k] = project(a.p[k], axis), project(b.p[k], axis)
		}
		if layout.Charts[layout.FaceChart[j]].axis%3 != axis%3 {
			r.Ambiguous = append(r.Ambiguous, pair)
		} else if !separated(u, v) && !separated(v, u) {
			r.Coplanar = append(r.Coplanar, pair)
		}
	case adjacent, p.count < 2, q.count < 2:
		return
	case p.flat || q.flat:
		r.Ambiguous = append(r.Ambiguous, pair)
	case clipContact(&p, &q):
		// Near-parallel faces amplify the plane tolerance. A matched
		// interval on one axis alone cannot certify both endpoints.
		gap := max(p.points[0].Subtract(q.points[0]).LengthSquared(),
			p.points[1].Subtract(q.points[1]).LengthSquared())
		first, second := p.project(layout, i, j), q.project(layout, j, i)
		if gap > 3*contactTolerance*contactTolerance || first.A == first.B || second.A == second.B {
			r.Ambiguous = append(r.Ambiguous, pair)
		} else {
			r.Segments = append(r.Segments, first, second)
		}
	}
}

// Match the layout builder's welded positions within a single placement.
// Sorting corner IDs keeps scratch to three uint32 values per triangle.
func markNeighbors(faces []contactFace, base, n int) {
	corners := make([]uint32, 3*n)
	for i := range corners {
		corners[i] = uint32(3*base + i)
	}
	key := func(c uint32) (matrix.Vec3, matrix.Vec3, bool) {
		v := &faces[c/3].p
		a, b := v[c%3], v[(c+1)%3]
		if slices.Compare(a[:], b[:]) > 0 {
			return b, a, true
		}
		return a, b, false
	}
	compare := func(i, j uint32) int {
		a, b, _ := key(i)
		c, d, _ := key(j)
		if s := slices.Compare(a[:], c[:]); s != 0 {
			return s
		}
		return slices.Compare(b[:], d[:])
	}
	slices.SortFunc(corners, compare)
	for len(corners) != 0 {
		end := 1
		for end < len(corners) && compare(corners[0], corners[end]) == 0 {
			end++
		}
		if end == 2 {
			i, j := corners[0], corners[1]
			_, _, a := key(i)
			_, _, b := key(j)
			if a != b {
				faces[i/3].neighbor[i%3] = j/3 + 1
				faces[j/3].neighbor[j%3] = i/3 + 1
			}
		}
		corners = corners[end:]
	}
}

type contactNode struct {
	lo, hi     matrix.Vec3
	size, face uint32
}

func (a contactFace) bounds() (b contactNode) {
	for k := range 3 {
		b.lo[k] = min(a.p[0][k], a.p[1][k], a.p[2][k])
		b.hi[k] = max(a.p[0][k], a.p[1][k], a.p[2][k])
	}
	return b
}

func (a contactNode) overlaps(b contactNode) bool {
	for k := range 3 {
		if a.lo[k]-b.hi[k] > contactTolerance || b.lo[k]-a.hi[k] > contactTolerance {
			return false
		}
	}
	return true
}

func buildContactTree(tree []contactNode, ids []uint32, faces []contactFace) {
	root := faces[ids[0]].bounds()
	root.size, root.face = uint32(len(tree)), ids[0]
	for _, id := range ids[1:] {
		box := faces[id].bounds()
		for k := range 3 {
			root.lo[k] = min(root.lo[k], box.lo[k])
			root.hi[k] = max(root.hi[k], box.hi[k])
		}
	}
	tree[0] = root
	if len(ids) == 1 {
		return
	}
	size := root.hi.Subtract(root.lo)
	axis := slices.Index(size[:], slices.Max(size[:]))
	center := func(id uint32) matrix.Float {
		p := &faces[id].p
		return p[0][axis] + p[1][axis] + p[2][axis]
	}
	slices.SortFunc(ids, func(a, b uint32) int {
		return cmp.Or(cmp.Compare(center(a), center(b)), cmp.Compare(a, b))
	})
	m := len(ids) / 2
	buildContactTree(tree[1:2*m], ids[:m], faces)
	buildContactTree(tree[2*m:], ids[m:], faces)
}

// Use double precision for plane equations, interpolation and clipping.
// Convert to the renderer's position precision only at Chart.Texel.
type contactPoint = matrix.Vec3T[float64]

type planeSlice struct {
	points [2]contactPoint
	count  int
	flat   bool
}

func intersectFaces(a, b contactFace) (planeSlice, planeSlice) {
	var p, q [3]contactPoint
	for k := range 3 {
		for i := range 3 {
			p[k][i], q[k][i] = float64(a.p[k][i]), float64(b.p[k][i])
		}
	}
	return cutPlane(p, q), cutPlane(q, p)
}

func cutPlane(p, q [3]contactPoint) (s planeSlice) {
	n := q[1].Subtract(q[0]).Cross(q[2].Subtract(q[0]))
	tol := contactTolerance * math.Sqrt(n.LengthSquared())
	var d [3]float64
	for i, v := range p {
		// A shared corner lies exactly on the plane even when computing
		// a dot product would leave a tiny signed rounding residual.
		if v != q[1] && v != q[2] {
			d[i] = n.Dot(v.Subtract(q[0]))
		}
	}
	for i, v := range p {
		if math.Abs(d[i]) <= tol {
			// A lone vertex just through the other plane can still
			// cut a substantial segment from a shallow triangle.
			j, k := (i+1)%3, (i+2)%3
			if d[i]*d[j] < 0 && d[i]*d[k] < 0 && math.Abs(d[j]) > tol && math.Abs(d[k]) > tol {
				continue
			}
			if s.count == 2 {
				s.flat = true
				return s
			}
			d[i] = 0
			s.points[s.count] = v
			s.count++
		}
	}
	for i, v := range p {
		j := (i + 1) % 3
		if d[i]*d[j] < 0 {
			s.points[s.count] = v.Add(p[j].Subtract(v).Scale(d[i] / (d[i] - d[j])))
			s.count++
		}
	}
	return s
}

// Both slices lie on the intersection line. Compare intervals on its longest
// axis, then interpolate independently on each surface for touching edges.
func clipContact(p, q *planeSlice) bool {
	d := p.points[1].Subtract(p.points[0])
	k := 0
	for i := 1; i < 3; i++ {
		if math.Abs(d[i]) > math.Abs(d[k]) {
			k = i
		}
	}
	for _, s := range []*planeSlice{p, q} {
		if s.points[0][k] > s.points[1][k] {
			s.points[0], s.points[1] = s.points[1], s.points[0]
		}
	}
	lo := max(p.points[0][k], q.points[0][k])
	hi := min(p.points[1][k], q.points[1][k])
	if lo >= hi {
		return false
	}
	for _, s := range []*planeSlice{p, q} {
		a, b := s.points[0], s.points[1]
		d := b.Subtract(a)
		if lo > a[k] {
			s.points[0] = a.Add(d.Scale((lo - a[k]) / d[k]))
		}
		if hi < b[k] {
			s.points[1] = a.Add(d.Scale((hi - a[k]) / d[k]))
		}
	}
	return true
}

func (s planeSlice) project(layout Layout, face, other uint32) Contact {
	id := layout.FaceChart[face]
	c := layout.Charts[id]
	a, b := s.points[0], s.points[1]
	return Contact{id, face, other, c.Texel(matrix.NewVec3(a[0], a[1], a[2])), c.Texel(matrix.NewVec3(b[0], b[1], b[2]))}
}
