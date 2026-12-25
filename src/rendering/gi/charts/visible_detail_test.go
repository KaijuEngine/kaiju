// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"math"
	"os"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

// Enclose the actual opposite triangle, including its edges, in a prism.
// Never use the projected AABB alone to certify a segment entering it.
// A 10 micrometre shell covers the existing lifted visibility check.
type visiblePrism struct {
	lo, hi contactPoint
	n      [5]contactPoint
	b      [5]float64
}

func makeVisiblePrism(f contactFace) visiblePrism {
	p := exteriorFace(f)
	n := p[1].Subtract(p[0]).Cross(p[2].Subtract(p[0])).Normal()
	var prism visiblePrism
	scale := 0.
	for k := range 3 {
		prism.lo[k] = min(p[0][k], p[1][k], p[2][k])
		prism.hi[k] = max(p[0][k], p[1][k], p[2][k])
		scale = max(scale, math.Abs(prism.lo[k]), math.Abs(prism.hi[k]))
	}
	padding := 1e-5 + 4*float64(matrix.FloatEpsilon)*scale
	for k := range 3 {
		prism.lo[k] -= padding
		prism.hi[k] += padding
		prism.n[k] = p[(k+1)%3].Subtract(p[k]).Cross(n).Normal()
		prism.b[k] = prism.n[k].Dot(p[k]) + padding
	}
	prism.n[3], prism.n[4] = n, n.Negative()
	prism.b[3], prism.b[4] = n.Dot(p[0])+padding, -n.Dot(p[0])+padding
	return prism
}

func (q *visiblePrism) intersects(a, b contactPoint) bool {
	lo, hi := 0., 1.
	for k, n := range q.n {
		x, y := a.Dot(n)-q.b[k], b.Dot(n)-q.b[k]
		switch {
		case x > 0 && y > 0:
			return false
		case x > 0:
			lo = max(lo, x/(x-y))
		case y > 0:
			hi = min(hi, x/(x-y))
		}
	}
	return lo <= hi
}

type visibleDetail struct {
	rows                                                           [][]visiblePrism
	active                                                         [256]*visiblePrism
	count, isolated, radius, blocked, tests, rowsChecked, maxCount int
}

func newVisibleDetail(t *testing.T, parts []Placement, l Layout) *visibleDetail {
	c, err := FindContacts(parts, l)
	if err != nil {
		t.Fatal(err)
	}
	faces, err := contactGeometry(parts, l)
	if err != nil {
		t.Fatal(err)
	}
	d := &visibleDetail{rows: make([][]visiblePrism, len(faces))}
	for _, pairs := range [][][2]uint32{c.Ambiguous, c.Coplanar} {
		for _, pair := range pairs {
			for k, id := range pair {
				d.rows[id] = append(d.rows[id], makeVisiblePrism(faces[pair[1-k]]))
			}
		}
	}
	return d
}

func visibleWorld(p matrix.Vec3) contactPoint {
	return contactPoint{float64(p[0]), float64(p[1]), float64(p[2])}
}

func (d *visibleDetail) prepare(t *testing.T, face uint32, points []matrix.Vec3, left, assignment []int) []int {
	d.count = 0
	row := d.rows[face]
	if len(row) == 0 {
		return left
	}
	lo, hi := visibleWorld(points[0]), visibleWorld(points[0])
	for _, p := range points[1:] {
		for k := range 3 {
			lo[k], hi[k] = min(lo[k], float64(p[k])), max(hi[k], float64(p[k]))
		}
	}
	d.rowsChecked += len(row)
	if d.rowsChecked > 1<<26 {
		t.Fatal("detail row limit")
	}
nextPrism:
	for i := range row {
		q := &row[i]
		for k := range 3 {
			if q.lo[k] > hi[k] || q.hi[k] < lo[k] {
				continue nextPrism
			}
		}
		if d.count == len(d.active) {
			t.Fatal("detail per-tile limit")
		}
		d.active[d.count] = q
		d.count++
	}
	d.maxCount = max(d.maxCount, d.count)
	if d.count == 0 {
		return left
	}
	out := left[:0]
nextPoint:
	for _, i := range left {
		p := visibleWorld(points[i])
		for _, q := range d.active[:d.count] {
			d.tests++
			if d.tests > 1<<27 {
				t.Fatal("detail test limit")
			}
			if q.intersects(p, p) {
				d.isolated++
				assignment[i] = i
				continue nextPoint
			}
		}
		out = append(out, i)
	}
	return out
}

func (d *visibleDetail) reject(t *testing.T, a, b matrix.Vec3) bool {
	x, y := visibleWorld(a), visibleWorld(b)
	if x.Subtract(y).LengthSquared() > .25*.25 {
		d.radius++
		return true
	}
	for _, q := range d.active[:d.count] {
		d.tests++
		if d.tests > 1<<27 {
			t.Fatal("detail test limit")
		}
		if q.intersects(x, y) {
			d.blocked++
			return true
		}
	}
	return false
}

func TestVisibleDetailProof(t *testing.T) {
	checkVisibleEmitter(t, true, false)
	checkVisibleThinAndConcave(t, true, false, false)
}

func TestVisibleDetailPrism(t *testing.T) {
	q := makeVisiblePrism(contactFace{p: [3]matrix.Vec3{{0, 0, 0}, {.1, 0, 0}, {0, .1, 0}}})
	d := visibleDetail{rows: [][]visiblePrism{{q}}}
	// The first point lies inside the expanded triangle. The second lies
	// inside its AABB but outside the actual triangular uncertainty region.
	points := []matrix.Vec3{{.03, .03, 9e-6}, {.09, .09, 0}, {-.02, .02, 0}, {.12, .02, 0}}
	assigned := []int{-1, -1, -1, -1}
	left := d.prepare(t, 0, points, []int{0, 1, 2, 3}, assigned)
	if !slices.Equal(left, []int{1, 2, 3}) || assigned[0] != 0 || d.isolated != 1 {
		t.Fatal("incorrect local isolation", left, assigned)
	}
	// Two exterior points can still straddle a contact in either direction.
	if !d.reject(t, points[2], points[3]) || !d.reject(t, points[3], points[2]) || d.reject(t, points[1], points[3]) {
		t.Fatal("incorrect segment clipping")
	}
	x := matrix.Vec3{0, 0, 1}
	if d.reject(t, x, matrix.Vec3{.25, 0, 1}) || !d.reject(t, x, matrix.Vec3{.25001, 0, 1}) {
		t.Fatal("incorrect radius limit")
	}
}

// Include all five additional full-route extrema in each scene: peak raw
// sites, tile occupancy, group diameter, long groups and singletons.
func visibleDetailTicks(name string) []int {
	more := map[string][]int{"gallery": {129, 307, 291, 17, 145}, "textured": {62, 36, 291, 357, 302}, "nocturne": {342, 159, 12, 280, 16}}
	ticks := append(slices.Clone(visibleTourSparse[:]), more[name]...)
	slices.Sort(ticks)
	return slices.Compact(ticks)
}

func TestVisibleDetail(t *testing.T) {
	checkVisibleDetail(t, false)
}

func checkVisibleDetail(t *testing.T, ramp bool) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || matrix.FloatBits != 32 {
		t.Skip("set KAIJU_GI_CHART_INPUT with FP32")
	}
	for _, name := range []string{"gallery", "textured", "nocturne"} {
		t.Run(name, func(t *testing.T) {
			parts := visibleParts(t, dir, name)
			l, err := BuildCompact(parts, 512, 256, 4)
			if err != nil {
				t.Fatal(err)
			}
			r := newVisibleRaster(t, parts, l)
			base := newVisibleSupport(t, parts, l)
			detail := newVisibleDetail(t, parts, l)
			var peak, peakTick, isolated, pressure, checks, blocked, farthest, tile, rays, covered int
			var radius float64
			var extra, maxExtra, audits, guards, blended, fallback, groups int
			ticks := visibleDetailTicks(name)
			for _, tick := range ticks {
				v := visibleTourView(name, tick)
				r.project(t, v)
				raw := r.measure(tick)
				r.hits = raw.hits
				s, d := *base, *detail
				s.detail = &d
				if ramp {
					s.ramp = &visibleRamp{}
				}
				stats := r.count(t, 16, func(face uint32, pixels []int) int {
					var p [256]matrix.Vec3
					var owners [256]int
					for i, j := range pixels {
						a := v.origin.Add(v.ray(j%v.width, j/v.width).Scale(r.depth[j]))
						p[i] = matrix.NewVec3(a[0], a[1], a[2])
					}
					before := 0
					if ramp {
						before = s.ramp.sites
					}
					n := s.group(t, face, p[:len(pixels)], owners[:len(pixels)])
					if ramp {
						n = s.ramp.sites - before
					}
					for i, j := range owners[:len(pixels)] {
						dist := visibleWorld(p[i]).Subtract(visibleWorld(p[j])).LengthSquared()
						if dist > radius {
							radius, farthest = dist, tick
						}
					}
					return n
				})
				sites := s.sites
				if ramp {
					sites = s.ramp.sites
				}
				if s.validationBlocked > 0 || s.validationRays+s.sites != raw.hits || stats.sites != sites || s.assigned != raw.hits || raw.sites != s.groups || radius > .25*.25 {
					t.Fatalf("tick %d failed coverage %d/%d, blocked %d, radius %.6g", tick, s.assigned, raw.hits, s.validationBlocked, math.Sqrt(radius))
				}
				if sites > peak {
					peak, peakTick = sites, tick
				}
				isolated = max(isolated, d.isolated)
				pressure = max(pressure, d.maxCount)
				checks = max(checks, d.tests)
				blocked += d.blocked
				tile = max(tile, stats.peak)
				rays += s.validationRays
				covered += s.assigned
				if ramp {
					a := s.ramp
					extra += a.sites - s.sites
					maxExtra = max(maxExtra, a.sites-s.sites)
					groups += a.groups
					blended += a.interpolated
					fallback += a.fallback
					guards += a.guards
					audits += a.audit
				}
				if s.sites > visibleSiteLimit {
					t.Fatalf("rejected at tick %d: %d groups -> %d sites, isolated %d, max tile %d, radius rejected %d, blocked %d, max extent list %d", tick, s.groups, s.sites, d.isolated, stats.peak, d.radius, d.blocked, d.maxCount)
				}
			}
			if ramp {
				t.Logf("original sites %d ramps %d, extra sites %d max %d/frame, blended %d fallback %d, extra finite tests %d rays %d", covered-rays, groups, extra, maxExtra, blended, fallback, guards, audits)
			}
			t.Logf("%d ticks: %d covered, %d accepted lifted rays, peak %d@%d, max tile %d, max isolated %d, max %.6f m@%d, max extent list %d tests %d, blocked %d", len(ticks), covered, rays, peak, peakTick, tile, isolated, math.Sqrt(radius), farthest, pressure, checks, blocked)
		})
	}
}
