// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"math"
	"os"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

// Mirror firsthit_guards.glsl from the actual packed words. Use independent
// FP64 segment and prism checks below to catch unsafe FP32 decisions.
type guardXY = matrix.Vec2T[float32]
type guardXYZ = matrix.Vec3T[float32]
type guardIterations struct{ blocks, cuts, prisms int }
type guardProbe struct {
	words        []uint32
	faces        []contactFace
	calls        int
	total, worst guardIterations
}

func makeGuardProbe(t *testing.T, objects []Placement, l Layout) *guardProbe {
	t.Helper()
	w, err := PackGuards(objects, l)
	if err != nil {
		t.Fatal(err)
	}
	f, err := contactGeometry(objects, l)
	if err != nil {
		t.Fatal(err)
	}
	if int(w[0]) != len(f) || len(w) > 1<<20 {
		t.Fatal("invalid guard section")
	}
	var cuts, prisms int
	for id := range f {
		if row := w[id+1]; row != 0 {
			cuts = max(cuts, int(w[row]&65535))
			prisms = max(prisms, int(w[row]>>16))
		}
	}
	t.Logf("%d faces %d B, max row %d cuts, %d prisms", len(f), 4*len(w), cuts, prisms)
	return &guardProbe{words: w, faces: f}
}

func guardVector(p matrix.Vec3) guardXYZ {
	return guardXYZ{float32(p[0]), float32(p[1]), float32(p[2])}
}
func prismClear(f contactFace, a, b guardXYZ) bool {
	p, q, r := guardVector(f.p[0]), guardVector(f.p[1]), guardVector(f.p[2])
	var lo, hi guardXYZ
	scale := float32(0)
	for k := range 3 {
		lo[k], hi[k] = min(p[k], q[k], r[k]), max(p[k], q[k], r[k])
		scale = max(scale, -lo[k], hi[k], matrix.Abs(a[k]), matrix.Abs(b[k]))
	}
	pad := 1e-5 + 2e-6*scale
	for k := range 3 {
		if max(a[k], b[k]) < lo[k]-pad || min(a[k], b[k]) > hi[k]+pad {
			return true
		}
	}
	u, v := q.Subtract(p), r.Subtract(p)
	n := u.Cross(v)
	area, product := n.Length(), u.Length()*v.Length()
	if !(area > 4e-6*product) {
		return false
	}
	pad += 4e-6 * hi.Subtract(lo).Length() * max(1, product/area)
	n = n.Shrink(area)
	low, high := float32(0), float32(1)
	miss := func(x, y float32) bool {
		if x > 0 && y > 0 {
			return true
		}
		if x > 0 {
			low = max(low, x/(x-y))
		}
		if y > 0 {
			high = min(high, x/(x-y))
		}
		return low > high+1e-6
	}
	x, y := a.Subtract(p).Dot(n), b.Subtract(p).Dot(n)
	if miss(x-pad, y-pad) || miss(-x-pad, -y-pad) {
		return true
	}
	for range 3 {
		m := q.Subtract(p).Cross(n).Normal()
		if miss(a.Subtract(p).Dot(m)-pad, b.Subtract(p).Dot(m)-pad) {
			return true
		}
		p, q, r = q, r, p
	}
	return false
}

func guardSeparated(a, b, c, d guardXY, pad float32) bool {
	v, u, w := b.Subtract(a), c.Subtract(a), d.Subtract(a)
	n := guardXY{-v[1], v[0]}
	margin := float32(0)
	for k := range 2 {
		margin += matrix.Abs(n[k]) * (pad + 1e-6*max(matrix.Abs(u[k]), matrix.Abs(w[k])))
	}
	x, y := n[0]*u[0]+n[1]*u[1], n[0]*w[0]+n[1]*w[1]
	return min(x, y) > margin || max(x, y) < -margin
}

func (g *guardProbe) canShare(face uint32, a, b matrix.Vec3) bool {
	var work guardIterations
	defer func() {
		g.calls++
		g.total.blocks += work.blocks
		g.total.cuts += work.cuts
		g.total.prisms += work.prisms
		g.worst.blocks = max(g.worst.blocks, work.blocks)
		g.worst.cuts = max(g.worst.cuts, work.cuts)
		g.worst.prisms = max(g.worst.prisms, work.prisms)
	}()
	w := g.words
	x, y := guardVector(a), guardVector(b)
	if face >= w[0] || !(x.Subtract(y).LengthSquared() <= .06249997) {
		return false
	}
	at := w[1+face]
	if at == 0 {
		return true
	}
	cuts, prisms := w[at]&65535, w[at]>>16
	at++
	if cuts+prisms > guardRowLimit {
		return false
	}
	if cuts != 0 {
		c := w[at]
		at++
		key := w[c]
		uv := func(p guardXYZ) guardXY {
			var q guardXY
			for k := range 2 {
				origin, scale := math.Float32frombits(w[c+1+uint32(k)]), math.Float32frombits(w[c+3+uint32(k)])
				offset := float32((key>>(10*k))&1023) + .5
				q[k] = offset + float32((p[(int(key>>20)+k+1)%3]-origin)*scale)
			}
			return q
		}
		p, q := uv(x), uv(y)
		pad := .0001220703125 + 2.5e-7*max(p[0], p[1], q[0], q[1])
		outside := func(l, h guardXY) bool {
			for k := range 2 {
				if h[k] < min(p[k], q[k])-pad || l[k] > max(p[k], q[k])+pad {
					return true
				}
			}
			return false
		}
		for i := uint32(0); i < cuts; i += 8 {
			size := min(8, cuts-i)
			if cuts > 8 {
				work.blocks++
				box := func(bits uint32) guardXY { return guardXY{float32(bits&65535) / 128, float32(bits>>16) / 128} }
				l, h := box(w[at]), box(w[at+1])
				at += 2
				if outside(l, h) {
					at += 3 * size
					continue
				}
			}
			for range size {
				work.cuts++
				s, v, z := w[at], w[at+1], w[at+2]
				at += 3
				u := guardXY{float32(s&0xffffff) / 32768, float32((s>>24)|((v&65535)<<8)) / 32768}
				t := guardXY{float32((v>>16)|((z&255)<<16)) / 32768, float32(z>>8) / 32768}
				if outside(guardXY{min(u[0], t[0]), min(u[1], t[1])}, guardXY{max(u[0], t[0]), max(u[1], t[1])}) {
					continue
				}
				if !guardSeparated(p, q, u, t, pad) && !guardSeparated(u, t, p, q, pad) {
					return false
				}
			}
		}
	}
	for j := range prisms {
		work.prisms++
		id := (w[at+j/2] >> (16 * (j & 1))) & 65535
		if !prismClear(g.faces[id], x, y) {
			return false
		}
	}
	return true
}

func TestGuards(t *testing.T) {
	if matrix.FloatBits != 32 {
		t.Skip("GPU guards require FP32")
	}
	for _, sealed := range []bool{true, false} {
		parts, _, _ := worldEmitter(.125, sealed)
		l, _ := contactFixture(t, parts)
		g := makeGuardProbe(t, parts, l)
		w, err := PackGuards(parts, l)
		if err != nil || !slices.Equal(g.words, w) {
			t.Fatal("nondeterministic guards")
		}
		a, b := matrix.Vec3{.1, 0, .5}, matrix.Vec3{.16, 0, .5}
		if g.canShare(0, a, b) == sealed || g.canShare(0, b, a) == sealed {
			t.Fatal("thin divider", sealed)
		}
		if !g.canShare(0, a, matrix.Vec3{0, 0, .5}) || g.canShare(0, a, matrix.Vec3{-.16, 0, .5}) || g.canShare(w[0], a, b) {
			t.Fatal("invalid radius or ID")
		}
		l.FaceChart = nil
		if w, err := PackGuards(parts, l); err == nil || w != nil {
			t.Fatal("invalid layout accepted")
		}
	}
	// Both points are outside the prism, but their segment crosses it.
	for _, dy := range []matrix.Float{0, 5e-7} {
		parts, _, _ := worldEmitter(.125, false)
		f := Placement{Positions: []matrix.Vec3{{.1, 0, .5}, {.12, 0, .5}, {.1, dy, .55}}, Indices: []uint32{0, 1, 2}}
		parts = append(parts, f)
		l, _ := contactFixture(t, parts)
		g := makeGuardProbe(t, parts, l)
		if g.canShare(0, matrix.Vec3{.05, 0, .51}, matrix.Vec3{.15, 0, .51}) || !g.canShare(0, matrix.Vec3{.05, 0, .59}, matrix.Vec3{.15, 0, .59}) {
			t.Fatal("prism clip")
		}
	}
}

func TestGuardsBlocks(t *testing.T) {
	if matrix.FloatBits != 32 {
		t.Skip("GPU guards require FP32")
	}
	tri := func(a, b, c matrix.Vec3) Placement {
		return Placement{Positions: []matrix.Vec3{a, b, c}, Indices: []uint32{0, 1, 2}}
	}
	floor := tri(matrix.Vec3{}, matrix.Vec3{0, 0, 1}, matrix.Vec3{1, 0, 0})
	for _, n := range []int{17, guardRowLimit + 1} {
		objects := []Placement{floor}
		for i := range n {
			x := matrix.Float(i+1) / matrix.Float(2*n)
			objects = append(objects, tri(matrix.Vec3{x, -.125, .1}, matrix.Vec3{x, .125, .1}, matrix.Vec3{x, .125, .4}))
		}
		layout, report := contactFixture(t, objects)
		if len(report.Segments) != 2*n {
			t.Fatal("unexpected floor cuts", len(report.Segments))
		}
		if n > guardRowLimit {
			if out, err := PackGuards(objects, layout); err == nil || out != nil {
				t.Fatal("oversize row accepted")
			}
			continue
		}
		g := makeGuardProbe(t, objects, layout)
		g.boundaries(t, report)
		if !g.canShare(0, matrix.Vec3{.01, 0, .32}, matrix.Vec3{.21, 0, .32}) {
			t.Fatal("extended a finite segment through open space")
		}
		if g.canShare(0, matrix.Vec3{.49, 0, .17}, matrix.Vec3{.51, 0, .17}) {
			t.Fatal("missed last partial block")
		}
		layout.Charts[layout.FaceChart[0]].X = guardSide
		if out, err := PackGuards(objects, layout); err == nil || out != nil {
			t.Fatal("out of bounds chart accepted")
		}
	}
}

func (g *guardProbe) boundaries(t *testing.T, r ContactReport) {
	// Probe both exact endpoints of every quantized barrier. Also cross
	// the middle with a short segment perpendicular to the projected edge.
	for _, s := range r.Segments {
		p, q := intersectFaces(g.faces[s.Face], g.faces[s.Other])
		if !clipContact(&p, &q) {
			t.Fatal("cut no longer exists")
		}
		world := func(v contactPoint) matrix.Vec3 { return matrix.NewVec3(v[0], v[1], v[2]) }
		for _, point := range p.points {
			if g.canShare(s.Face, world(point), world(point)) {
				t.Fatal("allowed cut endpoint", s)
			}
		}
		f := exteriorFace(g.faces[s.Face])
		n := f[1].Subtract(f[0]).Cross(f[2].Subtract(f[0]))
		offset := n.Cross(p.points[1].Subtract(p.points[0])).Normal().Scale(.001)
		center := p.points[0].Add(p.points[1]).Scale(.5)
		if g.canShare(s.Face, world(center.Add(offset)), world(center.Subtract(offset))) {
			t.Fatal("allowed crossing", s)
		}
	}
	for _, pairs := range [][][2]uint32{r.Ambiguous, r.Coplanar} {
		for _, pair := range pairs {
			for k, id := range pair {
				q := g.faces[pair[1-k]].p
				center := q[0].Add(q[1]).Add(q[2]).Scale(1. / 3)
				if g.canShare(id, center, center) {
					t.Fatal("allowed prism center", pair)
				}
			}
		}
	}
	t.Logf("%d boundary probes, max work %+v", g.calls, g.worst)
}

func TestGuardsSaved(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || matrix.FloatBits != 32 {
		t.Skip("set KAIJU_GI_CHART_INPUT with FP32")
	}
	for _, name := range []string{"gallery", "textured", "nocturne"} {
		t.Run(name, func(t *testing.T) {
			parts := visibleParts(t, dir, name)
			l, contacts := contactFixture(t, parts)
			probe := makeGuardProbe(t, parts, l)
			probe.boundaries(t, contacts)
			r := newVisibleRaster(t, parts, l)
			base, detail := newVisibleSupport(t, parts, l), newVisibleDetail(t, parts, l)
			peak := map[string]int{"gallery": 11, "textured": 357, "nocturne": 16}[name]
			for _, tick := range []int{12, peak} {
				v := visibleTourView(name, tick)
				r.project(t, v)
				r.hits = r.measure(tick).hits
				s, d, g := *base, *detail, *probe
				s.detail, s.ramp = &d, &visibleRamp{}
				g.calls, g.total, g.worst = 0, guardIterations{}, guardIterations{}
				extra, rejections, denied := 0, 0, 0
				// Compare each previously accepted assignment. Price each
				// conservative rejection as one full extra pixel sample.
				r.count(t, 16, func(face uint32, pixels []int) int {
					var p [256]matrix.Vec3
					var assignment [256]int
					for i, j := range pixels {
						point := v.origin.Add(v.ray(j%v.width, j/v.width).Scale(r.depth[j]))
						p[i] = matrix.NewVec3(point[0], point[1], point[2])
					}
					n := s.group(t, face, p[:len(pixels)], assignment[:len(pixels)])
					for i, b := range s.ramp.blend[:len(pixels)] {
						failed := false
						for k, id := range [3]int{assignment[i], b.a, b.b} {
							if id == i || k == 1 && id == assignment[i] || k == 2 && (id == b.a || id == assignment[i]) {
								continue
							}
							if !g.canShare(face, p[i], p[id]) {
								rejections++
								failed = true
							}
						}
						if failed {
							extra++
						}
					}
					// Also compare one adversarial member pair per group to
					// the original FP64 guards, including rejected candidates.
					a, b := p[0], p[len(pixels)-1]
					blocked := d.reject(t, a, b)
					if !blocked {
						c := l.Charts[l.FaceChart[face]]
						point := func(v matrix.Vec2) patchPoint { return patchPoint{float64(v[0]), float64(v[1])} }
						x, y := point(c.Texel(a)), point(c.Texel(b))
						for _, cut := range s.cuts[face] {
							if cross, near := spanBarrier(x, y, cut); cross || near {
								blocked = true
								break
							}
						}
					}
					if blocked {
						denied++
						if g.canShare(face, a, b) || g.canShare(face, b, a) {
							t.Fatal("packed guard admitted blocked assignment", tick, face, a, b)
						}
					}
					return n
				})
				t.Logf("tick %d: %d accepted baseline sites + <=%d conservative extras (%d rejected links), denied all %d forbidden probes, %d calls total %+v max %+v", tick, s.ramp.sites, extra, rejections, denied, g.calls, g.total, g.worst)
				if s.validationBlocked != 0 || s.assigned != r.hits || s.ramp.sites+extra > visibleSiteLimit {
					t.Fatal("guard replay failure")
				}
			}
		})
	}
}
