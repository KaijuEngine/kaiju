// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"errors"
	"fmt"
	"math"

	"kaijuengine.com/matrix"
)

// CacheAxes maps a placement-expanded front face to a 25 cm grid. Both
// shader stages use dot(position-Origin, U or V), clamped at the last cell.
type CacheAxes struct {
	Origin, U, V matrix.Vec3
	Cols, Rows   int
}

// CacheRegions stores immutable geometry only. Roots concatenate the grids
// in face order, x fastest. A key is a leaf index, 0xffffffff for unknown
// support or 0x80000000 | word offset into Nodes. Each node contains FP32
// a,b,c and the two child keys for a*u+b*v+c < 0 and >= 0 respectively.
// Camera visibility and lighting revisions do not affect these addresses.
type CacheRegions struct {
	Roots, Nodes []uint32
	Anchors      []matrix.Vec3
	Faces        []uint32
}

const (
	cacheMaxRegions = 1 << 18
	cacheMaxDepth   = 16
	cacheUnknown    = ^uint32(0)
	cacheBranch     = uint32(1 << 31)
)

type cacheUV = matrix.Vec2T[float64]
type cacheLine [3]float32
type cachePrism [5]cacheLine

func (l cacheLine) value(p cacheUV) float64 {
	return float64(l[0])*p[0] + float64(l[1])*p[1] + float64(l[2])
}

// A triangle clipped against four grid boundaries and sixteen planes
// has at most 23 vertices. Reserve five more for finite prism testing.
type cachePoly struct {
	points [3 + 4 + cacheMaxDepth + 5]cacheUV
	n      int
}

func (p *cachePoly) clip(l cacheLine, negative bool) (out cachePoly) {
	if p.n < 3 {
		return
	}
	a := p.points[p.n-1]
	da := l.value(a)
	for _, b := range p.points[:p.n] {
		db := l.value(b)
		if da*db < 0 {
			out.points[out.n] = a.Add(b.Subtract(a).Scale(da / (da - db)))
			out.n++
		}
		if db == 0 || (db < 0) == negative {
			out.points[out.n] = b
			out.n++
		}
		a, da = b, db
	}
	return
}

func cacheWorld(p matrix.Vec3) contactPoint {
	return contactPoint{float64(p[0]), float64(p[1]), float64(p[2])}
}

type cacheFrame struct {
	o, u, v  contactPoint
	triangle cachePoly
	scale    float64
	axes     CacheAxes
}

// Invert the actual FP32 projection on the triangle. Simply multiplying
// by the nominal inverse scale would move anchors off narrow faces.
func makeCacheFrame(a CacheAxes, f contactFace) (cacheFrame, error) {
	var frame cacheFrame
	frame.axes = a
	o, u, v := cacheWorld(a.Origin), cacheWorld(a.U), cacheWorld(a.V)
	p := exteriorFace(f)
	for i, q := range p {
		d := q.Subtract(o)
		uv := cacheUV{d.Dot(u), d.Dot(v)}
		if !(uv[0] >= -.002 && uv[0] <= float64(a.Cols)+.002 && uv[1] >= -.002 && uv[1] <= float64(a.Rows)+.002) {
			return frame, errors.New("charts: cache face outside its grid")
		}
		frame.triangle.points[i] = uv
		for _, x := range q {
			frame.scale = max(frame.scale, math.Abs(x))
		}
	}
	frame.triangle.n = 3
	n := p[1].Subtract(p[0]).Cross(p[2].Subtract(p[0])).Normal()
	det := u.Cross(v).Dot(n)
	if !(math.Abs(det-16) < .01 && math.Abs(u.LengthSquared()-16) < .01 && math.Abs(v.LengthSquared()-16) < .01 && math.Abs(u.Dot(v)) < .01) {
		return frame, errors.New("charts: invalid cache projection")
	}
	frame.u, frame.v = v.Cross(n).Scale(1/det), n.Cross(u).Scale(1/det)
	start := frame.triangle.points[0]
	frame.o = p[0].Subtract(frame.u.Scale(start[0])).Subtract(frame.v.Scale(start[1]))
	return frame, nil
}

// Keep the whole finite blocker, including ambiguous and coplanar pairs.
// Its expanded prism removes a narrow uncertainty band at each contact.
// A supported leaf lies wholly outside at least one plane per blocker.
func (f *cacheFrame) blocker(other contactFace, uncertain bool, lift contactPoint) cachePrism {
	return f.liftedBlocker(other, uncertain, lift, lift)
}

func (f *cacheFrame) liftedBlocker(other contactFace, uncertain bool, lift, end contactPoint) cachePrism {
	p := exteriorFace(other)
	u, v := p[1].Subtract(p[0]), p[2].Subtract(p[0])
	n := u.Cross(v)
	product, area := u.Length()*v.Length(), n.Length()
	if !(area > 4e-6*product) {
		return cachePrism{}
	}
	n = n.Scale(1 / area)
	scale := f.scale
	for _, q := range p {
		for _, x := range q {
			scale = max(scale, math.Abs(x))
		}
	}
	// Include the lifted segment, chart endpoint and shader rounding
	// margins. Match the extra normal uncertainty of firsthit_guards.
	pad := .00015 + 4e-6*scale
	if lift != (contactPoint{}) {
		// Test additional blockers in the translated receiver plane.
		// The lift is explicit here. Pad only for FP32 reconstruction,
		// packed plane coefficients and the FP64 plane construction.
		pad = 5e-7 + 6e-7*scale + 1e-13*(u.Length()+v.Length())*product/area
	} else if uncertain {
		pad = .000015 + 2.5e-6*scale + 5e-6*(u.Length()+v.Length())*product/area
	}
	line := func(q, axis contactPoint) cacheLine {
		return cacheLine{float32(f.u.Dot(axis)), float32(f.v.Dot(axis)), float32(f.o.Add(lift).Subtract(q).Dot(axis) - pad + min(0, end.Subtract(lift).Dot(axis)))}
	}
	b := cachePrism{line(p[0], n), line(p[0], n.Negative())}
	for i, q := range p {
		b[2+i] = line(q, p[(i+1)%3].Subtract(q).Cross(n).Normal())
	}
	return b
}

// Project the cell center onto the convex polygon, then move slightly
// inside. This keeps even the farthest corner within one cell width.
func (f *cacheFrame) anchor(poly *cachePoly, center cacheUV) (matrix.Vec3, bool) {
	near, sum, ok := closestSupport(poly, center)
	if !ok {
		return matrix.Vec3{}, false
	}
	uv := near.Scale(.75).Add(sum.Scale(.25 / float64(poly.n)))
	q := f.o.Add(f.u.Scale(uv[0])).Add(f.v.Scale(uv[1]))
	p := matrix.NewVec3(q[0], q[1], q[2])
	if !f.interior(poly, p) {
		return matrix.Vec3{}, false
	}
	return p, true
}

func closestSupport(poly *cachePoly, center cacheUV) (cacheUV, cacheUV, bool) {
	var sum, closest cacheUV
	dist, area := math.Inf(1), 0.
	inside := true
	a := poly.points[poly.n-1]
	for _, b := range poly.points[:poly.n] {
		sum = sum.Add(b)
		d, r := b.Subtract(a), center.Subtract(a)
		cross := d[0]*r[1] - d[1]*r[0]
		area += cross
		inside = inside && cross >= 0
		if m := matrix.Vec2Dot(d, d); m > 0 {
			q := a.Add(d.Scale(max(0, min(1, matrix.Vec2Dot(r, d)/m))))
			w := q.Subtract(center)
			if e := matrix.Vec2Dot(w, w); e < dist {
				closest, dist = q, e
			}
		}
		a = b
	}
	if inside {
		closest = center
	}
	return closest, sum, area > 1e-14
}

func (f *cacheFrame) interior(poly *cachePoly, p matrix.Vec3) bool {
	// Exclude slivers when the packed world point could land on the
	// other side of an edge under FP32 projection or a fused multiply.
	d := p.Subtract(f.axes.Origin)
	x, y := float64(d.Dot(f.axes.U)), float64(d.Dot(f.axes.V))
	eps := 5e-7 * (1 + math.Abs(x) + math.Abs(y))
	a := poly.points[poly.n-1]
	for _, b := range poly.points[:poly.n] {
		e := b.Subtract(a)
		if e[0]*(y-a[1])-e[1]*(x-a[0]) < eps*(math.Abs(e[0])+math.Abs(e[1])) {
			return false
		}
		a = b
	}
	return true
}

type cacheBuilder struct {
	CacheRegions
	frame   cacheFrame
	surface contactFace
	face    uint32
	center  cacheUV
	work    int
	prisms  int
	pieces  *pieceStats
}

// Count discarded polygons before branches with identical unknown children
// are collapsed. The packed tree alone cannot recover this information.
type pieceStats struct {
	depthExhausted int
	spatial        bool
	finite         bool
}

// Partition large busy faces before extending any obstacle planes. Counts
// decide only where to split. Each child still checks the full obstacle
// list, including the conservative tail, so this cannot cull a blocker.
func (b *cacheBuilder) spatialSplit(p *cachePoly, obstacles []cachePrism, depth int) (uint32, error) {
	if depth >= 8 || len(obstacles) <= 4 || p.n < 3 {
		return b.split(p, obstacles, 0, depth)
	}
	lo, hi := p.points[0], p.points[0]
	for _, q := range p.points[1:p.n] {
		for k := range 2 {
			lo[k] = min(lo[k], q[k])
			hi[k] = max(hi[k], q[k])
		}
	}
	d := hi.Subtract(lo)
	axis := 0
	if d[1] > d[0] {
		axis = 1
	}
	if d[axis] <= 1 {
		return b.split(p, obstacles, 0, depth)
	}
	active := 0
	for _, obstacle := range obstacles {
		h := *p
		for _, line := range obstacle {
			b.work -= h.n
			if b.work < 0 {
				return 0, errors.New("charts: piece clipping work exceeded")
			}
			h = h.clip(line, true)
			if h.n < 3 {
				break
			}
		}
		if h.n >= 3 {
			active++
			if active > 4 {
				break
			}
		}
	}
	if active <= 4 {
		return b.split(p, obstacles, 0, depth)
	}
	line := cacheLine{0, 0, -float32((lo[axis] + hi[axis]) * .5)}
	line[axis] = 1
	in, out := p.clip(line, true), p.clip(line, false)
	left, err := b.spatialSplit(&in, obstacles, depth+1)
	if err != nil {
		return 0, err
	}
	right, err := b.spatialSplit(&out, obstacles, depth+1)
	if err != nil {
		return 0, err
	}
	return b.branch(line, left, right)
}

func (b *cacheBuilder) split(p *cachePoly, obstacles []cachePrism, plane, depth int) (uint32, error) {
	if p.n < 3 {
		return cacheUnknown, nil
	}
next:
	for len(obstacles) > 0 {
		cut := -1
		for k := plane; k < 5; k++ {
			l := obstacles[0][k]
			lo, hi := math.Inf(1), math.Inf(-1)
			b.work -= p.n
			if b.work < 0 {
				return 0, errors.New("charts: cache clipping work exceeded")
			}
			for _, q := range p.points[:p.n] {
				d := l.value(q)
				lo, hi = min(lo, d), max(hi, d)
			}
			if lo > 0 {
				obstacles, plane = obstacles[1:], 0
				continue next
			}
			// Ordinary cuts split at the two sides of the plane.
			// The last entries are ambiguous or coplanar. Clip
			// those prisms at the remaining three side planes too.
			if hi > 0 && cut < 0 && (k < 2 || len(obstacles) <= b.prisms) {
				cut = k
			}
		}
		if cut < 0 || depth == cacheMaxDepth && (b.pieces == nil || !b.pieces.spatial) {
			if b.pieces != nil && cut >= 0 {
				b.pieces.depthExhausted++
			}
			return cacheUnknown, nil
		}
		// A projected prism can miss the polygon without one of its
		// facets separating it. Do not split at an unrelated extension.
		if plane == 0 {
			h := *p
			for _, line := range obstacles[0] {
				h = h.clip(line, true)
				if h.n < 3 {
					obstacles = obstacles[1:]
					continue next
				}
			}
		}
		if depth == cacheMaxDepth {
			b.pieces.depthExhausted++
			return cacheUnknown, nil
		}
		l := obstacles[0][cut]
		in, out := p.clip(l, true), p.clip(l, false)
		left, err := b.split(&in, obstacles, cut+1, depth+1)
		if err != nil {
			return 0, err
		}
		right, err := b.split(&out, obstacles[1:], 0, depth+1)
		if err != nil {
			return 0, err
		}
		return b.branch(l, left, right)
	}
	center := b.center
	if b.pieces != nil {
		// A split can be far from the source triangle's center. Use the
		// mean of this convex piece's vertices, strictly inside any
		// nondegenerate polygon. Retain the usual FP32 edge checks.
		center = cacheUV{}
		for _, v := range p.points[:p.n] {
			center = center.Add(v)
		}
		center = center.Scale(1 / float64(p.n))
	}
	q, ok := b.frame.anchor(p, center)
	if ok && b.pieces != nil && b.pieces.finite {
		// Reject narrow pieces whose barycentric reconstruction can
		// cross a boundary, even if the world-space anchor was safe.
		_, point, valid := pieceQuery(b.face, b.surface, q)
		ok = valid && b.frame.interior(p, point)
	}
	if !ok {
		return cacheUnknown, nil
	}
	if len(b.Faces) >= cacheMaxRegions {
		return 0, errors.New("charts: cache leaf budget exceeded")
	}
	key := uint32(len(b.Faces))
	b.Faces = append(b.Faces, b.face)
	b.Anchors = append(b.Anchors, q)
	return key, nil
}

// The receiver and its anchor are points on the same original face. If
// another triangle is in that exact axis plane, the segment lifted along
// the receiver normal is parallel to both and cannot touch either one.
// Use the transformed vertices, never a plane tolerance or material ID.
// Reject large coordinates where the FP32 lift may round back to the face.
// This proof is local to reconstruction. Neither ray traversal nor the
// generic contact report may omit the other triangle.
func cacheLiftAxis(a, b contactFace) int {
	for k := range 3 {
		z := a.p[0][k]
		if z != a.p[1][k] || z != a.p[2][k] || z != b.p[0][k] || z != b.p[1][k] || z != b.p[2][k] {
			continue
		}
		n := a.p[1].Subtract(a.p[0]).Cross(a.p[2].Subtract(a.p[0])).Normal()
		lift := n.Scale(1e-5)
		if matrix.Abs(n[k]) >= .99999 && matrix.Abs(n[k]) <= 1.00001 && z+lift[k] != z {
			return k
		}
	}
	return -1
}

// A face that misses the surface can still intersect the reconstruction
// segment above it. Test the translated triangle against the original
// blocker in FP64. Keep uncertain pairs. A separating plane can come from
// either triangle normal or the cross product of one edge from each.
func cacheLiftOverlap(a, b [3]contactPoint, pad float64) bool {
	separate := func(axis contactPoint) bool {
		lo, hi := 0., 0.
		for _, p := range a[1:] {
			d := p.Subtract(a[0]).Dot(axis)
			lo, hi = min(lo, d), max(hi, d)
		}
		x := b[0].Subtract(a[0]).Dot(axis)
		y := b[1].Subtract(a[0]).Dot(axis)
		z := b[2].Subtract(a[0]).Dot(axis)
		margin := pad * (math.Abs(axis[0]) + math.Abs(axis[1]) + math.Abs(axis[2]))
		return min(x, y, z) > hi+margin || max(x, y, z) < lo-margin
	}
	for _, p := range [2][3]contactPoint{a, b} {
		if separate(p[1].Subtract(p[0]).Cross(p[2].Subtract(p[0]))) {
			return false
		}
	}
	for i, p := range a {
		u := a[(i+1)%3].Subtract(p)
		for j, q := range b {
			if separate(u.Cross(b[(j+1)%3].Subtract(q))) {
				return false
			}
		}
	}
	return true
}

const cacheLiftedFace = uint32(1 << 31)
const cacheAdaptiveFace = uint32(1 << 30)

func cacheLift(f contactFace) contactPoint {
	n := f.p[1].Subtract(f.p[0]).Cross(f.p[2].Subtract(f.p[0])).Normal()
	return cacheWorld(n.Scale(1e-5))
}

// Preserve all surface cuts and uncertain pairs. The additional query is
// directed because every receiver has its own lift. The tree is temporary
// and no pair list is constructed per pixel or view.
func cacheLiftContacts(faces []contactFace, rows [][]uint32, prisms []int) error {
	return cacheLiftContactsFor(faces, rows, prisms, false)
}

func cacheLiftContactsFor(faces []contactFace, rows [][]uint32, prisms []int, adaptive bool) error {
	order, seen := make([]uint32, len(faces)), make([]uint32, len(faces))
	for i := range order {
		order[i] = uint32(i)
	}
	tree := make([]contactNode, 2*len(faces)-1)
	buildContactTree(tree, order, faces)
	visits, candidates, pairs := 0, 0, 0
	for i, f := range faces {
		stamp := uint32(i + 1)
		seen[i] = stamp
		for _, id := range rows[i] {
			seen[id&^(cacheLiftedFace|cacheAdaptiveFace)] = stamp
		}
		box := f.bounds()
		scale := 0.
		for k := range 3 {
			scale = max(scale, math.Abs(float64(box.lo[k])), math.Abs(float64(box.hi[k])))
		}
		pad := 1e-7 + 3e-7*scale
		lift := cacheLift(f)
		if adaptive {
			lift = adaptiveContactLift(f)
			// Test the FP64 translated triangle directly. The existing
			// fixed-lift broad phase also covers near contacts. Project
			// FP32 reconstruction margins into every retained prism.
			pad = 1e-10 * max(1, scale)
		}
		p := exteriorFace(f)
		for k := range 3 {
			p[k] = p[k].Add(lift)
			margin := 1e-5
			if adaptive {
				margin = max(margin, math.Abs(lift[k]))
			}
			box.lo[k] -= matrix.Float(margin + 2*pad)
			box.hi[k] += matrix.Float(margin + 2*pad)
		}
		for at := 0; at < len(tree); {
			visits++
			if visits > maxContactVisits {
				return errors.New("charts: cache lift traversal capacity")
			}
			node := tree[at]
			if !box.overlaps(node) {
				at += int(node.size)
				continue
			}
			at++
			if node.size != 1 || seen[node.face] == stamp {
				continue
			}
			candidates++
			if candidates > maxContactCandidates {
				return errors.New("charts: cache lift candidate capacity")
			}
			other := faces[node.face]
			if cacheLiftAxis(f, other) >= 0 || !cacheLiftOverlap(p, exteriorFace(other), pad) {
				continue
			}
			pairs++
			if pairs > maxContactPairs {
				return errors.New("charts: cache lift pair capacity")
			}
			marker := cacheLiftedFace
			if adaptive {
				marker = cacheAdaptiveFace
			}
			rows[i] = append(rows[i], node.face|marker)
			prisms[i]++
		}
	}
	return nil
}

// Keep both prior contact policies available for the regression replay.
type cacheContactPolicy uint8

const (
	cacheSurfaceOnly cacheContactPolicy = iota
	cacheAxisOnly
	cacheLifted
	cacheSwept
)

// BuildCacheRegions constructs a bounded convex partition per original
// triangle. Empty cells, uncertain contacts and depth exhaustion return
// unknown keys. Callers must handle these explicitly before using light.
func BuildCacheRegions(objects []Placement, layout Layout, axes []CacheAxes) (CacheRegions, error) {
	return buildCacheRegions(objects, layout, axes, cacheLifted)
}

func buildCacheRegions(objects []Placement, layout Layout, axes []CacheAxes, policy cacheContactPolicy) (CacheRegions, error) {
	return buildRegionPartition(objects, layout, axes, policy, nil)
}

// buildPieceRegions keeps the same lifted contact tests and projection
// units but starts with a single root per face. A lookup uses Roots[face]
// directly, without changing the face's original U and V axes.
func buildPieceRegions(objects []Placement, layout Layout, axes []CacheAxes) (CacheRegions, error) {
	return buildRegionPartition(objects, layout, axes, cacheLifted, &pieceStats{})
}

func (b *cacheBuilder) branch(l cacheLine, left, right uint32) (uint32, error) {
	if left == right {
		return left, nil
	}
	if len(b.Nodes) >= 5*cacheMaxRegions {
		return 0, fmt.Errorf("charts: cache node budget exceeded face %d bin %d leaves %d", b.face, len(b.Roots), len(b.Faces))
	}
	key := cacheBranch | uint32(len(b.Nodes))
	b.Nodes = append(b.Nodes, math.Float32bits(l[0]), math.Float32bits(l[1]), math.Float32bits(l[2]), left, right)
	return key, nil
}

func buildRegionPartition(objects []Placement, layout Layout, axes []CacheAxes, policy cacheContactPolicy, pieces *pieceStats) (CacheRegions, error) {
	if matrix.FloatBits != 32 || len(axes) != len(layout.FaceChart) {
		return CacheRegions{}, errors.New("charts: expected one FP32 cache grid per face")
	}
	size := 0
	for _, a := range axes {
		if pieces != nil {
			if a.Cols < 1 || a.Rows < 1 || size >= cacheMaxRegions {
				return CacheRegions{}, errors.New("charts: invalid piece capacity")
			}
			size++
			continue
		}
		if a.Cols < 1 || a.Rows < 1 || a.Cols > (cacheMaxRegions-size)/a.Rows {
			return CacheRegions{}, errors.New("charts: invalid cache grid capacity")
		}
		size += a.Cols * a.Rows
	}
	report, err := FindContacts(objects, layout)
	if err != nil {
		return CacheRegions{}, err
	}
	faces, err := contactGeometry(objects, layout)
	if err != nil {
		return CacheRegions{}, err
	}
	rows := make([][]uint32, len(faces))
	prisms := make([]int, len(faces))
	for _, c := range report.Segments {
		rows[c.Face] = append(rows[c.Face], c.Other)
	}
	liftAxes := make([]int8, len(faces))
	for _, pairs := range [][][2]uint32{report.Ambiguous, report.Coplanar} {
		for _, pair := range pairs {
			for i, id := range pair {
				if policy >= cacheAxisOnly {
					if k := cacheLiftAxis(faces[id], faces[pair[1-i]]); k >= 0 {
						liftAxes[id] = int8(k + 1)
						continue
					}
				}
				prisms[id]++
				rows[id] = append(rows[id], pair[1-i])
			}
		}
	}
	if policy >= cacheLifted {
		if err := cacheLiftContacts(faces, rows, prisms); err != nil {
			return CacheRegions{}, err
		}
		if policy == cacheSwept {
			if err := cacheLiftContactsFor(faces, rows, prisms, true); err != nil {
				return CacheRegions{}, err
			}
		}
	}
	b := cacheBuilder{work: 1 << 28, pieces: pieces}
	b.Roots = make([]uint32, 0, size)
	var obstacles []cachePrism
	for i, a := range axes {
		firstAnchor := len(b.Anchors)
		b.prisms = prisms[i]
		b.face = uint32(i)
		b.frame, err = makeCacheFrame(a, faces[i])
		if err != nil {
			return CacheRegions{}, err
		}
		obstacles = obstacles[:0]
		for j, other := range rows[i] {
			if policy == cacheSwept {
				marker := other & (cacheLiftedFace | cacheAdaptiveFace)
				obstacles = append(obstacles, b.frame.sweptContact(faces[i], faces[other&^marker], marker, j < len(rows[i])-b.prisms))
				continue
			}
			var lift contactPoint
			if other&cacheLiftedFace != 0 {
				lift = cacheLift(faces[i])
				other &^= cacheLiftedFace
			}
			obstacles = append(obstacles, b.frame.blocker(faces[other], j >= len(rows[i])-b.prisms, lift))
		}
		if pieces != nil {
			var root uint32
			if pieces.finite {
				b.surface = faces[i]
				root, err = b.finiteSplit(&b.frame.triangle, obstacles, 0)
			} else if pieces.spatial {
				root, err = b.spatialSplit(&b.frame.triangle, obstacles, 0)
			} else {
				root, err = b.split(&b.frame.triangle, obstacles, 0, 0)
			}
			if err != nil {
				return CacheRegions{}, err
			}
			b.Roots = append(b.Roots, root)
		} else {
			for y := range a.Rows {
				row := b.frame.triangle.clip(cacheLine{0, 1, -float32(y)}, false)
				row = row.clip(cacheLine{0, 1, -float32(y + 1)}, true)
				for x := range a.Cols {
					p := row.clip(cacheLine{1, 0, -float32(x)}, false)
					p = p.clip(cacheLine{1, 0, -float32(x + 1)}, true)
					b.center = cacheUV{float64(x) + .5, float64(y) + .5}
					root, err := b.split(&p, obstacles, 0, 0)
					if err != nil {
						return CacheRegions{}, err
					}
					b.Roots = append(b.Roots, root)
				}
			}
		}
		if k := int(liftAxes[i]) - 1; k >= 0 {
			for _, q := range b.Anchors[firstAnchor:] {
				if q[k] != faces[i].p[0][k] {
					return CacheRegions{}, errors.New("charts: lifted anchor left its receiver plane")
				}
			}
		}
	}
	return b.CacheRegions, nil
}
