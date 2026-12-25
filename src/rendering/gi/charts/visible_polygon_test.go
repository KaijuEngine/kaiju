// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"container/heap"
	"math"
	"os"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/chartref"
	"kaijuengine.com/rendering/gi/incident"
	"kaijuengine.com/tinybvh"
)

// CPU ceiling only. One relight per world leaf. Keep the original triangles
// for both occlusion and projected area, including when several faces share a
// leaf. The angular replay measures the same leaf field independently, through
// every actual nearest hit. Neither gather is a bounded runtime implementation.
type polygonPiece struct {
	face   int
	points []contactPoint
}

type polygonNode struct {
	area, cut, priority float64
	axis, id            int
	child               [2]*polygonNode
	pieces              []polygonPiece
}

type polygonQueue []*polygonNode

func (q polygonQueue) Len() int { return len(q) }
func (q polygonQueue) Less(i, j int) bool {
	return q[i].priority > q[j].priority || q[i].priority == q[j].priority && q[i].id < q[j].id
}
func (q polygonQueue) Swap(i, j int) { q[i], q[j] = q[j], q[i] }
func (q *polygonQueue) Push(x any)   { *q = append(*q, x.(*polygonNode)) }
func (q *polygonQueue) Pop() any {
	old := *q
	last := old[len(old)-1]
	*q = old[:len(old)-1]
	return last
}

// Half-space Sutherland-Hodgman clipping, retaining the input winding.
func polygonClip(dst, src []contactPoint, n contactPoint, cut float64) []contactPoint {
	a := src[len(src)-1]
	da := n.Dot(a) - cut
	for _, b := range src {
		db := n.Dot(b) - cut
		if da*db < 0 {
			dst = append(dst, a.Add(b.Subtract(a).Scale(da/(da-db))))
		}
		if db >= 0 {
			dst = append(dst, b)
		}
		a, da = b, db
	}
	return dst
}

func polygonGeometry(p []contactPoint) (float64, contactPoint) {
	var area float64
	var moment contactPoint
	for j := 2; j < len(p); j++ {
		a, b, c := p[0], p[j-1], p[j]
		size := .5 * b.Subtract(a).Cross(c.Subtract(a)).Length()
		area += size
		moment = moment.Add(a.Add(b).Add(c).Scale(size / 3))
	}
	if area > 0 {
		moment = moment.Scale(1 / area)
	}
	return area, moment
}

// Projected solid angle divided by pi. The spherical vector area integral
// reduces to half the sum of oriented great-circle arcs. Front-facing donor
// winding is clockwise as seen from outside the receiver hemisphere.
func polygonWeight(p []contactPoint, o, n contactPoint) (float64, contactPoint) {
	var tmp [16]contactPoint
	p = polygonClip(tmp[:0], p, n, n.Dot(o))
	if len(p) < 3 {
		return 0, contactPoint{}
	}
	a := p[len(p)-1].Subtract(o)
	var mass float64
	var center contactPoint
	for _, v := range p {
		b := v.Subtract(o)
		edge := a.Cross(b)
		size := edge.Length()
		if size > 0 {
			mass -= n.Dot(edge) * math.Atan2(size, a.Dot(b)) / size
		}
		center = center.Add(v)
		a = b
	}
	return mass / (2 * math.Pi), center.Scale(1 / float64(len(p)))
}

type polygonPool struct {
	w      *areaWorld
	roots  []*polygonNode
	leaves polygonQueue
	pool   []areaSample
}

// Weld only opposite manifold edge uses within a placement. A cluster
// shares the signed normal, material and constant paint. UV variation
// within each leaf remains an explicit source of shading error.
func polygonRoots(t *testing.T, w *areaWorld, parts []Placement) *polygonPool {
	p := &polygonPool{w: w, roots: make([]*polygonNode, len(w.faces))}
	links := make([][]int, len(w.faces))
	type key [2]matrix.Vec3
	base := 0
	for _, part := range parts {
		uses := make(map[key][]int)
		count := len(part.Indices) / 3
		for i := base; i < base+count; i++ {
			for j, a := range w.faces[i].P {
				b := w.faces[i].P[(j+1)%3]
				k := key{a, b}
				if slices.Compare(a[:], b[:]) > 0 {
					k = key{b, a}
				}
				uses[k] = append(uses[k], i)
			}
		}
		for i := base; i < base+count; i++ {
			for j, a := range w.faces[i].P {
				b := w.faces[i].P[(j+1)%3]
				if slices.Compare(a[:], b[:]) > 0 {
					continue
				}
				row := uses[key{a, b}]
				if len(row) != 2 {
					continue
				}
				other := row[0] + row[1] - i
				for k, c := range w.faces[other].P {
					if c == b && w.faces[other].P[(k+1)%3] == a {
						links[i] = append(links[i], other)
						links[other] = append(links[other], i)
					}
				}
			}
		}
		base += count
	}
	if base != len(w.faces) {
		t.Fatal("missing placement")
	}
	for i, d := range w.donors {
		if p.roots[i] != nil {
			continue
		}
		root := &polygonNode{id: len(p.leaves)}
		p.roots[i] = root
		queue := []int{i}
		for len(queue) > 0 {
			j := queue[0]
			queue = queue[1:]
			tri := w.faces[j].P
			v := []contactPoint{visibleWorld(tri[0]), visibleWorld(tri[1]), visibleWorld(tri[2])}
			area, _ := polygonGeometry(v)
			root.pieces = append(root.pieces, polygonPiece{j, v})
			root.area += area
			for _, k := range links[j] {
				x := w.donors[k]
				if p.roots[k] == nil && d.paint[0] == d.paint[1] && d.paint[1] == d.paint[2] &&
					x.paint == d.paint && x.tint == d.tint && x.base == d.base && x.orm == d.orm &&
					w.normals[i].Dot(w.normals[k]) > .99999 {
					p.roots[k] = root
					queue = append(queue, k)
				}
			}
		}
		p.leaves = append(p.leaves, root)
	}
	return p
}

// Bisect the largest supported area through its longest world extent.
// Children retain every original polygon fragment. Reject missing area
// separately on every source face, independent of the camera or lamp.
func (p *polygonPool) build(t *testing.T, limit int, lamp matrix.Vec3) {
	directed := os.Getenv("KAIJU_GI_POLYGON_LIGHT") == "1"
	// The lamp subtends a larger part of the world at nearby faces.
	// Use the exact spherical area of the original clipped fan as a
	// priority, without using any reference value or dropping dark faces.
	priority := func(n *polygonNode) {
		if !directed {
			n.priority = n.area
			return
		}
		for _, piece := range n.pieces {
			if p.w.normals[piece.face].Dot(lamp.Subtract(p.w.faces[piece.face].P[0])) <= 0 {
				continue
			}
			origin := visibleWorld(lamp)
			a := piece.points[0].Subtract(origin).Normal()
			for i := 2; i < len(piece.points); i++ {
				b, c := piece.points[i-1].Subtract(origin).Normal(), piece.points[i].Subtract(origin).Normal()
				n.priority += 2 * math.Atan2(math.Abs(a.Dot(b.Cross(c))), 1+a.Dot(b)+b.Dot(c)+c.Dot(a))
			}
		}
	}
	for _, root := range p.leaves {
		priority(root)
	}
	rootCount := len(p.leaves)
	if rootCount > limit || limit > 32768 {
		t.Fatalf("unsupported leaf cap roots=%d limit=%d", rootCount, limit)
	}
	heap.Init(&p.leaves)
	for len(p.leaves) < limit {
		parent := heap.Pop(&p.leaves).(*polygonNode)
		lo, hi := parent.pieces[0].points[0], parent.pieces[0].points[0]
		for _, piece := range parent.pieces {
			for _, v := range piece.points {
				for k := range 3 {
					lo[k], hi[k] = min(lo[k], v[k]), max(hi[k], v[k])
				}
			}
		}
		k := 0
		for j := 1; j < 3; j++ {
			if hi[j]-lo[j] > hi[k]-lo[k] {
				k = j
			}
		}
		parent.axis, parent.cut = k, (hi[k]+lo[k])/2
		for side := range 2 {
			scale := float64(side*2 - 1)
			var n contactPoint
			n[k] = scale
			child := &polygonNode{id: 2*len(p.leaves) + side}
			for _, piece := range parent.pieces {
				points := polygonClip(make([]contactPoint, 0, len(piece.points)+1), piece.points, n, parent.cut*scale)
				area, _ := polygonGeometry(points)
				if area > 0 {
					child.pieces = append(child.pieces, polygonPiece{piece.face, points})
					child.area += area
				}
			}
			if child.area <= 0 {
				t.Fatal("empty patch")
			}
			parent.child[side] = child
			priority(child)
			heap.Push(&p.leaves, child)
		}
		parent.pieces = nil
	}
	coverage := make([]float64, len(p.roots))
	p.pool = make([]areaSample, len(p.leaves))
	pieces, mixed := 0, 0
	for i, node := range p.leaves {
		node.id = i
		var center contactPoint
		if len(node.pieces) > 1 {
			mixed++
		}
		for _, piece := range node.pieces {
			size, c := polygonGeometry(piece.points)
			center = center.Add(c.Scale(size / node.area))
			coverage[piece.face] += size
			pieces++
		}
		// Pick an interior source triangle sample, never a location
		// suspended over a hole or on the wrong side of the mesh.
		best := math.Inf(1)
		for _, piece := range node.pieces {
			_, c := polygonGeometry(piece.points)
			dist := c.Subtract(center).LengthSquared()
			if dist >= best {
				continue
			}
			best = dist
			q := chartref.Query{Face: piece.face, Position: matrix.NewVec3(c[0], c[1], c[2])}
			p.pool[i] = areaSample{face: piece.face, p: q.Position, rho: visibleAlbedo(q, p.w.faces[piece.face], &p.w.donors[piece.face])}
		}
	}
	for i, c := range coverage {
		v := p.w.faces[i].P
		want, _ := polygonGeometry([]contactPoint{visibleWorld(v[0]), visibleWorld(v[1]), visibleWorld(v[2])})
		if !(c > 0 && math.Abs(c-want) < want*1e-7) {
			t.Fatalf("coverage face=%d %.9g vs %.9g", i, c, want)
		}
	}
	t.Logf("faces %d compatible roots %d leaves %d multi-face leaves %d source pieces %d", len(coverage), rootCount, len(p.pool), mixed, pieces)
}

func (p *polygonPool) lookup(face int, u, v matrix.Float) (int, matrix.Vec3) {
	f := p.w.faces[face].P
	pos := f[0].Add(f[1].Subtract(f[0]).Scale(u)).Add(f[2].Subtract(f[0]).Scale(v))
	n := p.roots[face]
	for n.child[0] != nil {
		k := 0
		if float64(pos[n.axis]) >= n.cut {
			k = 1
		}
		n = n.child[k]
	}
	return n.id, pos
}

func (p *polygonPool) outgoing(face int, u, v matrix.Float) matrix.Vec3 {
	id, _ := p.lookup(face, u, v)
	return p.pool[id].light
}

// All lit leaves visit every original query. Exact nearest face visibility
// at each clipped fragment's vertex average still approximates partial
// visibility of a wide patch. Compare with outgoing() on chartref rays.
func (p *polygonPool) gather(q chartref.Query, work *areaWork) matrix.Vec3 {
	w := p.w
	o := q.Position.Add(w.lifts[q.Face])
	n := visibleWorld(w.normals[q.Face])
	var result contactPoint
	mass := 0.
	for i, leaf := range p.leaves {
		l := p.pool[i].light
		if l == (matrix.Vec3{}) {
			continue
		}
		for _, piece := range leaf.pieces {
			if w.normals[piece.face].Dot(o.Subtract(w.faces[piece.face].P[0])) <= 0 {
				continue
			}
			weight, center := polygonWeight(piece.points, visibleWorld(o), n)
			if weight <= 0 {
				continue
			}
			dir := matrix.NewVec3(center[0], center[1], center[2]).Subtract(o).Normal()
			work.segments++
			h, ok := w.tree.Intersect(tinybvh.Ray{Origin: o, Direction: dir, Limit: matrix.FloatMax})
			if !ok || int(h.Prim) != piece.face {
				continue
			}
			work.seen++
			mass += weight
			result = result.Add(visibleWorld(l).Scale(weight))
		}
	}
	work.peak = max(work.peak, mass)
	return matrix.NewVec3(result[0], result[1], result[2])
}

func TestVisiblePolygon(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || matrix.FloatBits != 32 || os.Getenv("KAIJU_GI_VISIBLE_REF") != "1" {
		t.Skip("set KAIJU_GI_CHART_INPUT and KAIJU_GI_VISIBLE_REF=1")
	}
	for _, name := range []string{"gallery", "textured", "nocturne"} {
		t.Run(name, func(t *testing.T) {
			parts := visibleParts(t, dir, name)
			faces, donors := visibleDonors(t, dir, name, parts)
			w := newAreaWorld(t, faces, donors)
			p := polygonRoots(t, w, parts)
			l, power := visibleLamp(name, 12)
			p.build(t, 32768, l.Position)
			layout, err := BuildCompact(parts, 512, 256, 4)
			if err != nil {
				t.Fatal(err)
			}
			r := newVisibleRaster(t, parts, layout)
			support := newVisibleSupport(t, parts, layout)
			support.detail = newVisibleDetail(t, parts, layout)
			r.project(t, visibleTourView(name, 12))
			if power <= 0 {
				t.Fatal("missing source")
			}
			pairs, weights, _ := r.samples(t, support)
			q := make([]chartref.Query, len(weights))
			for i := range q {
				q[i] = pairs[2*i]
			}
			covered, hits := 0, 0
			for _, v := range weights {
				covered += v
			}
			for _, v := range r.owner {
				if v != 0 {
					hits++
				}
			}
			if covered != hits || hits == 0 {
				t.Fatal("missing receivers")
			}
			work := w.relight(t, p.pool, l)
			seed, rays := uint64(0xc5be3741), 16384
			if os.Getenv("KAIJU_GI_POLYGON_DENSE") == "1" {
				seed, rays = 0x194e7ab, 65536
			}
			ref, err := chartref.Evaluate(faces, []incident.Source{l}, w.rho, q, rays, seed)
			if err != nil {
				t.Fatal(err)
			}
			nearest, err := chartref.EvaluateEmissive(faces, nil, nil, p.outgoing, q, rays, seed)
			if err != nil {
				t.Fatal(err)
			}
			var errs [2]visibleError
			var lost [2]int
			positive := 0
			for i, x := range q {
				if ref[i].RGB != (matrix.Vec3{}) {
					positive++
				}
				rho := visibleAlbedo(x, faces[x.Face], &donors[x.Face])
				for j, a := range [2]chartref.Estimate{{RGB: p.gather(x, &work)}, nearest[i]} {
					if ref[i].RGB != (matrix.Vec3{}) && a.RGB == (matrix.Vec3{}) {
						lost[j]++
					}
					errs[j].add(ref[i], a, rho, weights[i])
				}
			}
			t.Logf("queries %d foreground %d lamp tests %d lit %d unshared query×lit %d clipped segment tests %d nearest accepted %d peak lit mass %.6f angular replay %d", len(q), hits, work.shadow, work.lit, len(q)*work.lit, work.segments, work.seen, work.peak, len(q)*rays)
			for k, e := range errs {
				if !(e.truth > 0 && e.estimate >= 0 && e.estimate < math.MaxFloat64) {
					t.Fatal("invalid estimate")
				}
				t.Logf("%s error %.3f%% brightness %.3f%% truth %.6g observed %.6g combined SE %.3f%% lost %d/%d", []string{"polygon", "angular"}[k], 100*e.absolute/e.truth, 100*e.estimate/e.truth, e.truth, e.estimate, 100*e.noise/e.truth, lost[k], positive)
			}
			if name == "nocturne" {
				p.attributes(t, l, q, weights, ref, rays, seed)
			}
			for _, plane := range []bool{false, true} {
				checkPolygonCube(t, w, l, plane, q, weights, ref, rays, seed)
			}
		})
	}
}

// Optimistic pointShadowCalculation in kaiju.glsl and point_shadows.py.
// Evaluate a 512² nearest texel on demand against *all* original triangles
// using the perspective point camera's .01..50 major-axis depth and D16.
// The shader and caster's two Y reflections cancel. No raster cracks, PCF,
// missing casters, camera culling or normal-map displacement. The second
// diagnostic compares the texel-center ray's intersection with the local
// tangent plane using the same bias. Outside its range use ordinary depth.
func polygonCubeBlocked(w *areaWorld, lamp, x, normal matrix.Vec3, plane bool) bool {
	const near, far = matrix.Float(.01), matrix.Float(50)
	const scale = far / (far - near)
	d := x.Subtract(lamp)
	k := 0
	for j := 1; j < 3; j++ {
		if matrix.Abs(d[j]) > matrix.Abs(d[k]) {
			k = j
		}
	}
	major := matrix.Abs(d[k])
	if major <= near || major >= far {
		return false
	}
	ray := d.Shrink(major)
	for j := range 3 {
		if j != k {
			t := min(511, max(0, int(matrix.Floor((1+ray[j])*256))))
			ray[j] = (matrix.Float(t)+.5)/256 - 1
		}
	}
	hit, ok := w.tree.Intersect(tinybvh.Ray{Origin: lamp.Add(ray.Scale(near)), Direction: ray, Limit: far - near})
	if !ok {
		return false
	}
	z := scale * (1 - near/(near+hit.T))
	stored := matrix.Float(math.RoundToEven(float64(z)*65535) / 65535)
	facing := max(0, min(1, -d.Normal().Dot(normal)))
	if plane && normal.Dot(ray) < 0 {
		at := normal.Dot(d) / normal.Dot(ray)
		if at > near && at < far {
			major = at
		}
	}
	slope := matrix.Sqrt(max(0, 1-facing*facing)) / max(.15, facing)
	biased := major * (1 - (.35+slope)/512)
	return scale*(1-near/biased)-1.5/65535 > stored
}

// Evaluate at actual source hit including original paint, normal and UV.
// Separately count emitted energy on geometrically blocked lamp segments.
// No compensation or rejection of these errors in the estimate.
func polygonCubeReplay(t *testing.T, w *areaWorld, l incident.Source, plane, blockedOnly bool, q []chartref.Query, rays int, seed uint64) []chartref.Estimate {
	callback := func(face int, u, v matrix.Float) matrix.Vec3 {
		rho := w.rho(face, u, v)
		if rho == (matrix.Vec3{}) {
			return matrix.Vec3{}
		}
		f := w.faces[face].P
		x := f[0].Add(f[1].Subtract(f[0]).Scale(u)).Add(f[2].Subtract(f[0]).Scale(v))
		d := l.Position.Subtract(x)
		dist := d.Length()
		if dist == 0 {
			return matrix.Vec3{}
		}
		n := w.normals[face]
		cosine := min(1, n.Dot(d.Shrink(dist)))
		if cosine <= 0 || polygonCubeBlocked(w, l.Position, x, n, plane) {
			return matrix.Vec3{}
		}
		if blockedOnly {
			o := x.Add(w.lifts[face])
			if !w.tree.IsOccluded(tinybvh.Ray{Origin: o, Direction: l.Position.Subtract(o), Limit: 1}) {
				return matrix.Vec3{}
			}
		}
		scale := 1 / max(.0001, l.Constant+l.Linear*dist+l.Quadratic*dist*dist)
		return l.Radiance.Scale(cosine * scale).Multiply(rho).Scale(1 / math.Pi)
	}
	answer, err := chartref.EvaluateEmissive(w.faces, nil, nil, callback, q, rays, seed)
	if err != nil {
		t.Fatal(err)
	}
	return answer
}

func checkPolygonCube(t *testing.T, w *areaWorld, l incident.Source, plane bool, q []chartref.Query, weights []int, ref []chartref.Estimate, rays int, seed uint64) {
	estimate := polygonCubeReplay(t, w, l, plane, false, q, rays, seed)
	blocked := polygonCubeReplay(t, w, l, plane, true, q, rays, seed)
	var e, leak visibleError
	var lost int
	for i, x := range q {
		rho := visibleAlbedo(x, w.faces[x.Face], &w.donors[x.Face])
		e.add(ref[i], estimate[i], rho, weights[i])
		leak.add(ref[i], blocked[i], rho, weights[i])
		if ref[i].RGB != (matrix.Vec3{}) && estimate[i].RGB == (matrix.Vec3{}) {
			lost++
		}
	}
	t.Logf("nearest D16 cube plane=%t error %.4f%% brightness %.4f%% blocked energy %.4f%% missing %.4f%% lost incident %d", plane, 100*e.absolute/e.truth, 100*e.estimate/e.truth, 100*leak.estimate/e.truth, 100*(e.truth+leak.estimate-e.estimate)/e.truth, lost)
}

// Independent nearest-hit ablation. One bit replaces only that attribute by
// its leaf sample. A visibility bit transfers only the binary shadow test,
// leaving incidence, attenuation, diffuse colour and the actual first-hit ray
// untouched. Opposite-facing hits terminate in chartref before this callback.
func (p *polygonPool) attributes(t *testing.T, l incident.Source, q []chartref.Query, weights []int, ref []chartref.Estimate, rays int, seed uint64) {
	const (
		posBit = 1 << iota
		normalBit
		rhoBit
		shadowBit
	)
	w := p.w
	shadow := func(face int, x matrix.Vec3) bool {
		origin := x.Add(w.lifts[face])
		return w.tree.IsOccluded(tinybvh.Ray{Origin: origin, Direction: l.Position.Subtract(origin), Limit: 1})
	}
	occluded := make([]bool, len(p.pool))
	for i, s := range p.pool {
		occluded[i] = shadow(s.face, s.p)
	}
	for _, arm := range []struct {
		name string
		bits int
	}{
		{"exact", 0}, {"position", posBit}, {"normal", normalBit}, {"reflectance", rhoBit}, {"shadow", shadowBit},
		{"perfect shadow", posBit | normalBit | rhoBit}, {"all leaf", posBit | normalBit | rhoBit | shadowBit},
	} {
		callback := func(face int, u, v matrix.Float) matrix.Vec3 {
			i, x := p.lookup(face, u, v)
			s := p.pool[i]
			point, n, rho := x, w.normals[face], w.rho(face, u, v)
			if arm.bits&posBit != 0 {
				point = s.p
			}
			if arm.bits&normalBit != 0 {
				n = w.normals[s.face]
			}
			if arm.bits&rhoBit != 0 {
				rho = s.rho
			}
			d := l.Position.Subtract(point)
			dist := d.Length()
			if dist == 0 {
				return matrix.Vec3{}
			}
			cosine := min(1, n.Dot(d.Shrink(dist)))
			if cosine <= 0 {
				return matrix.Vec3{}
			}
			blocked := occluded[i]
			if arm.bits&shadowBit == 0 {
				blocked = shadow(face, x)
			}
			if blocked {
				return matrix.Vec3{}
			}
			scale := 1 / max(.0001, l.Constant+l.Linear*dist+l.Quadratic*dist*dist)
			return l.Radiance.Scale(cosine * scale).Multiply(rho).Scale(1 / math.Pi)
		}
		estimate, err := chartref.EvaluateEmissive(w.faces, nil, nil, callback, q, rays, seed)
		if err != nil {
			t.Fatal(err)
		}
		var e visibleError
		for i, x := range q {
			e.add(ref[i], estimate[i], visibleAlbedo(x, w.faces[x.Face], &w.donors[x.Face]), weights[i])
		}
		t.Logf("nearest %s error %.4f%% brightness %.4f%%", arm.name, 100*e.absolute/e.truth, 100*e.estimate/e.truth)
		if arm.bits == 0 && e.absolute > e.truth*1e-6 {
			t.Fatal("inconsistent source evaluator")
		}
	}
}

func TestVisiblePolygonWeight(t *testing.T) {
	// A unit square [-1,1]^2 one unit above the receiver has edge
	// central angles acos(1/3), each with normal component 1/sqrt(2).
	v := []contactPoint{{-1, -1, 1}, {-1, 1, 1}, {1, 1, 1}, {1, -1, 1}}
	m, _ := polygonWeight(v, contactPoint{}, contactPoint{0, 0, 1})
	if math.Abs(m-math.Sqrt2*math.Acos(1./3)/math.Pi) > 1e-12 {
		t.Fatal(m)
	}
	x, _ := polygonWeight(v, contactPoint{}, contactPoint{1, 0, 0})
	y, _ := polygonWeight(v, contactPoint{}, contactPoint{-1, 0, 0})
	if x <= 0 || math.Abs(x-y) > 1e-12 {
		t.Fatal(x, y)
	}
}

func TestVisiblePolygonDivider(t *testing.T) {
	// Same synthetic point-lit white panel, blocking surfaces and all
	// public phases as TestVisibleAreaDivider. All surfaces receive leaves.
	l := incident.Source{Position: matrix.Vec3{-.625, .375, 0}, Radiance: matrix.Vec3One(), Constant: 1, Linear: .05, Quadratic: .45}
	for _, sealed := range []bool{true, false} {
		var errs [2]visibleError
		var cube [2]visibleError
		var segments, seen, positive int
		for _, phase := range []matrix.Float{1, 2, 4, 6, 7} {
			cut := phase / 32
			parts, faces, q := worldEmitter(cut, sealed)
			donors := make([]visibleDonor, len(faces))
			for _, id := range []int{2, 3} {
				donors[id].tint = matrix.Vec3One()
				for k := range 3 {
					donors[id].paint[k] = matrix.Vec3One()
				}
			}
			w := newAreaWorld(t, faces, donors)
			p := polygonRoots(t, w, parts)
			p.build(t, 32768, l.Position)
			work := w.relight(t, p.pool, l)
			original := slices.Clone(p.pool)
			ref, err := chartref.Evaluate(faces, []incident.Source{l}, w.rho, q, 16384, 0xc5be3741)
			if err != nil {
				t.Fatal(err)
			}
			ray, err := chartref.EvaluateEmissive(faces, nil, nil, p.outgoing, q, 16384, 0xc5be3741)
			if err != nil {
				t.Fatal(err)
			}
			for arm := range 2 {
				estimate := polygonCubeReplay(t, w, l, arm != 0, false, q, 16384, 0xc5be3741)
				for i, x := range q {
					if (estimate[i].RGB != (matrix.Vec3{})) != (!sealed || x.Position[0] < cut) {
						t.Fatal("cube receiver support", sealed, phase, i, arm)
					}
					cube[arm].add(ref[i], estimate[i], matrix.Vec3One(), 1)
				}
				// Also put the lamp across the wall, explicitly testing the
				// source-shadow comparison rather than only first-hit blocking.
				other := l
				other.Position[0] = -l.Position[0]
				blocked := polygonCubeReplay(t, w, other, arm != 0, false, q, 4096, 0xc5be3741)
				for i, x := range blocked {
					if (x.RGB == (matrix.Vec3{})) != sealed {
						t.Fatal("cube opposite lamp", sealed, phase, i, arm)
					}
				}
			}
			for i, x := range q {
				want := !sealed || x.Position[0] < cut
				if want {
					positive++
				}
				for j, a := range [2]chartref.Estimate{{RGB: p.gather(x, &work)}, ray[i]} {
					if (a.RGB[0] > 0) != want || (ref[i].RGB[0] > 0) != want || a.RGB[0] != a.RGB[1] || a.RGB[0] != a.RGB[2] {
						t.Fatalf("unsupported divider sample arm=%d sealed=%v phase=%v point=%v rgb=%v", j, sealed, phase, i, a.RGB)
					}
					errs[j].add(ref[i], a, matrix.Vec3One(), 1)
				}
			}
			segments += work.segments
			seen += work.seen
			off := l
			off.Radiance = matrix.Vec3{}
			work = w.relight(t, p.pool, off)
			for _, x := range q {
				if p.gather(x, &work) != (matrix.Vec3{}) {
					t.Fatal("blackout leak")
				}
			}
			moved := l
			moved.Position[2] += .125
			w.relight(t, p.pool, moved)
			if slices.Equal(original, p.pool) {
				t.Fatal("stale lamp")
			}
			w.relight(t, p.pool, l)
			if !slices.Equal(original, p.pool) {
				t.Fatal("failed to restore")
			}
			for i := range p.pool {
				p.pool[i].rho = matrix.Vec3{}
			}
			if w.relight(t, p.pool, l).lit != 0 {
				t.Fatal("black reflector")
			}
		}
		t.Logf("sealed=%v positive=%d/120 unshared segments=%d accepted=%d", sealed, positive, segments, seen)
		for j, e := range cube {
			t.Logf("D16 plane=%v divider error %.4f%% brightness %.4f%% opposite lamp support passed", j != 0, 100*e.absolute/e.truth, 100*e.estimate/e.truth)
			if !(e.truth > 0 && e.absolute/e.truth <= .15 && math.Abs(e.estimate/e.truth-1) <= .05) {
				t.Fatal("cube divider energy")
			}
		}
		for j, e := range errs {
			t.Logf("%s divider error %.4f%% brightness %.4f%%", []string{"polygon", "angular"}[j], 100*e.absolute/e.truth, 100*e.estimate/e.truth)
			if !(e.truth > 0 && e.absolute/e.truth <= .15 && math.Abs(e.estimate/e.truth-1) <= .05) {
				t.Fatal("divider energy")
			}
		}
	}
}
