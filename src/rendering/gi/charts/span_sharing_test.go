// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"cmp"
	"math"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

// This is a projected allocation diagnostic. The kernel is a necessary
// visibility check before using a common lighting value. It does not prove
// that a lifted segment in world space is clear, or that the light is smooth.
const (
	maxShareRegions = 1024
	maxShareLinks   = 4096
	maxShareWork    = 1 << 28
)

type spanSharingStats struct {
	wideComponents, contactBand                                                        int
	work, components, groups, links, certifiedLinks, merges, maxSize                   int
	uncertainCells, uncertainRegions, withoutAnchor, areaFailures                      int
	hits, fullHits, uncertainHits, noAnchorHits, missing, ties, near, crossings, clear int
}

func (s *spanSharingStats) charge(t *testing.T, n int) {
	s.work += n
	if s.work > maxShareWork {
		t.Fatal("one-sided sharing work limit")
	}
}

// Adjacent spans can only join across vertical events in sweep coordinates.
// Sloped sides are already true boundaries or interior contact segments.
type spanLink struct {
	left, right int
	low, high   float64
	certified   bool
}

func spanLinks(t *testing.T, regions []spanRegion, barriers []spanLine, s *spanSharingStats) []spanLink {
	// Sorted vertical barriers allow subtraction of overlapping intervals.
	var vertical []spanLine
	for _, e := range barriers {
		if e.a[0] != e.b[0] {
			continue
		}
		if e.a[1] > e.b[1] {
			e.a, e.b = e.b, e.a
		}
		vertical = append(vertical, e)
	}
	slices.SortFunc(vertical, func(a, b spanLine) int { return cmp.Compare(a.a[1], b.a[1]) })
	var links []spanLink
	s.charge(t, len(regions)*len(regions))
	for i, a := range regions {
		for j, b := range regions {
			x := a.x1
			if b.x0 != x {
				continue
			}
			lo, hi := max(a.lo.at(x), b.lo.at(x)), min(a.hi.at(x), b.hi.at(x))
			if hi <= lo {
				continue
			} // point contact
			cursor, gap, slit := lo, 0., false
			s.charge(t, len(vertical))
			for _, e := range vertical {
				if e.a[0] != x || e.a[1] >= hi || e.b[1] <= lo {
					continue
				}
				slit = true
				gap = max(gap, e.a[1]-cursor)
				cursor = max(cursor, e.b[1])
			}
			if max(gap, hi-cursor) <= 0 {
				continue
			}
			// A partial slit still permits connectivity but no sightline
			// certificate between the entire adjoining spans. Keep it exposed.
			ok := !slit && hi-lo > 2*spanEpsilon
			if len(links) >= maxShareLinks {
				t.Fatal("too many adjacent spans")
			}
			links = append(links, spanLink{i, j, lo, hi, ok})
			s.links++
			if ok {
				s.certifiedLinks++
			}
		}
	}
	return links
}

type spanGroups []int

func (g spanGroups) root(i int) int {
	for g[i] != i {
		g[i] = g[g[i]]
		i = g[i]
	}
	return i
}

func (g spanGroups) unite(i, j int) bool {
	a, b := g.root(i), g.root(j)
	if a == b {
		return false
	}
	g[max(a, b)] = min(a, b)
	return true
}

func spanSingletons(n int) spanGroups {
	g := make(spanGroups, n)
	for i := range g {
		g[i] = i
	}
	return g
}

type spanPlane struct {
	n patchPoint
	d float64
}

type spanUnion struct {
	regions []spanRegion
	offset  patchPoint
	sides   [][2][]spanLink
}

func newSpanUnion(c Cell, axis int, regions []spanRegion, links []spanLink) spanUnion {
	u := spanUnion{regions: regions, offset: spanProject(patchPoint{float64(c.X) + .5, float64(c.Y) + .5}, axis), sides: make([][2][]spanLink, len(regions))}
	for _, e := range links {
		if !e.certified {
			continue
		}
		u.sides[e.left][1] = append(u.sides[e.left][1], e)
		u.sides[e.right][0] = append(u.sides[e.right][0], e)
	}
	for _, sides := range u.sides {
		for _, a := range sides {
			slices.SortFunc(a, func(a, b spanLink) int { return cmp.Compare(a.low, b.low) })
		}
	}
	return u
}

// The kernel equals the intersection of the inward half-planes on the
// exterior boundary. An uncovered part of a vertical side contributes
// its whole half-plane. Two opposing sides of a slit therefore cannot
// share an anchor, even if a path goes around the end of the slit.
func (u spanUnion) kernel(t *testing.T, s *spanSharingStats, g spanGroups, a, b int) (patchPoint, bool) {
	member := func(i int) bool {
		id := g.root(i)
		return id == a || id == b
	}
	s.charge(t, len(g))
	domain := patch{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	var planes []spanPlane
	clip := func(n patchPoint, origin patchPoint) bool {
		d := origin[0]*n[0] + origin[1]*n[1]
		planes = append(planes, spanPlane{n, d})
		s.charge(t, len(domain))
		domain = domain.clip(n, d+spanEpsilon)
		return len(domain) >= 3
	}
	for i, r := range u.regions {
		if !member(i) {
			continue
		}
		for j, l := range [2]spanLine{r.lo, r.hi} {
			d := l.b.Subtract(l.a)
			n := patchPoint{-d[1], d[0]}.Scale(float64(1-2*j) / math.Hypot(d[0], d[1]))
			if !clip(n, l.a) {
				return patchPoint{}, false
			}
		}
		for j, x := range [2]float64{r.x0, r.x1} {
			y, end := r.lo.at(x), r.hi.at(x)
			s.charge(t, len(u.sides[i][j]))
			for _, e := range u.sides[i][j] {
				if e.low > y {
					break
				}
				if member(e.left) && member(e.right) {
					y = max(y, e.high)
				}
			}
			if y < end && !clip(patchPoint{float64(1 - 2*j), 0}, patchPoint{x, 0}) {
				return patchPoint{}, false
			}
		}
	}
	var p patchPoint
	for _, v := range domain {
		p = p.Add(v)
	}
	for k := range 2 {
		p[k] = float64(float32(u.offset[k]+p[k]/float64(len(domain)))) - u.offset[k]
	}
	for _, h := range planes {
		if !(p[0]*h.n[0]+p[1]*h.n[1] > h.d+spanEpsilon) {
			return patchPoint{}, false
		}
	}
	return p, true
}

func spanDistance(p patchPoint, e spanLine) float64 {
	d := e.b.Subtract(e.a)
	if d == (patchPoint{}) {
		return p.Subtract(e.a).Length()
	}
	v := p.Subtract(e.a)
	u := min(1., max(0., (v[0]*d[0]+v[1]*d[1])/(d[0]*d[0]+d[1]*d[1])))
	return p.Subtract(e.a.Add(d.Scale(u))).Length()
}

func spanBarrier(a, b patchPoint, c spanLine) (cross, near bool) {
	if orientPatch(a, b, c.a)*orientPatch(a, b, c.b) < 0 && orientPatch(c.a, c.b, a)*orientPatch(c.a, c.b, b) < 0 {
		return true, false
	}
	path := spanLine{a, b}
	return false, min(spanDistance(a, c), spanDistance(b, c), spanDistance(c.a, path), spanDistance(c.b, path)) <= spanEpsilon
}

func (s *spanSharingStats) measure(t *testing.T, c Cell, table spanTable, axis int, cuts []Cut, samples patch, area float64) {
	s.hits += len(samples)
	if spanFull(table, cuts) {
		s.fullHits += len(samples)
		return
	}
	n := len(table.regions)
	if n > maxShareRegions || len(cuts) > 4096 {
		t.Fatal("sharing scratch cap")
	}
	barriers := make([]spanLine, len(cuts))
	for j, cut := range cuts {
		barriers[j] = spanLine{patchPoint{float64(cut.A[axis]), float64(cut.A[1-axis])}, patchPoint{float64(cut.B[axis]), float64(cut.B[1-axis])}}
	}
	links := spanLinks(t, table.regions, barriers, s)
	g := spanSingletons(n)
	s.components += n
	for _, e := range links {
		if g.unite(e.left, e.right) {
			s.components--
		}
	}
	// Remove point, slit and narrow connections even in cells with
	// uncertain coordinates. This is still optimistic before the kernel.
	g = spanSingletons(n)
	s.wideComponents += n
	for _, e := range links {
		if e.certified && g.unite(e.left, e.right) {
			s.wideComponents--
		}
	}
	s.charge(t, len(samples)*len(barriers))
	for _, sample := range samples {
		p := spanProject(sample, axis)
		for _, e := range barriers {
			if spanDistance(p, e) <= spanEpsilon {
				s.contactBand++
				break
			}
		}
	}
	uncertain := table.uncertain != 0 || n == 0
	for _, r := range table.regions {
		area -= r.area()
		if r.lo.at(r.x0) > r.hi.at(r.x0) || r.lo.at(r.x1) > r.hi.at(r.x1) {
			uncertain = true
		}
	}
	if math.Abs(area) > 1e-10 {
		uncertain = true
		s.areaFailures++
	}
	if uncertain {
		s.uncertainCells++
		s.uncertainRegions += n
		s.uncertainHits += len(samples)
		s.groups += n // Charge all unresolved spans, never collapse or drop them.
		return
	}
	// Try whole connected components first, then greedily grow the rest
	// in decreasing shared-width order. This is not a minimum partition.
	u := newSpanUnion(c, axis, table.regions, links)
	parts := spanSingletons(n)
	size := make([]int, n)
	for i := range g {
		size[g.root(i)]++
	}
	for i, k := range size {
		if k < 2 {
			continue
		}
		if _, ok := u.kernel(t, s, g, i, i); ok {
			for j := range g {
				if g.root(j) == i {
					parts[j] = i
				}
			}
		}
	}
	slices.SortFunc(links, func(a, b spanLink) int { return cmp.Compare(b.high-b.low, a.high-a.low) })
	for _, e := range links {
		if !e.certified {
			continue
		}
		i, j := parts.root(e.left), parts.root(e.right)
		if i != j {
			if _, ok := u.kernel(t, s, parts, i, j); ok {
				parts.unite(i, j)
			}
		}
	}
	clear(size)
	for i := range parts {
		size[parts.root(i)]++
	}
	anchors, valid := make([]patchPoint, n), make([]bool, n)
	for i, k := range size {
		if k == 0 {
			continue
		}
		s.groups++
		s.merges += k - 1
		s.maxSize = max(s.maxSize, k)
		anchors[i], valid[i] = u.kernel(t, s, parts, i, i)
		if !valid[i] {
			if k > 1 {
				t.Fatal("lost shared anchor")
			}
			s.withoutAnchor++
		}
	}
	for _, sample := range samples {
		p := spanProject(sample, axis)
		id, ok := table.locate(p, 0)
		if id < 0 {
			s.missing++
			continue
		}
		if !ok {
			s.ties++
			continue
		}
		i := parts.root(id)
		if !valid[i] {
			s.noAnchorHits++
			continue
		}
		s.charge(t, len(barriers))
		near := table.regions[id].margin(p) <= spanEpsilon
		cross := false
		for _, b := range barriers {
			hit, close := spanBarrier(anchors[i], p, b)
			if hit {
				cross = true
				break
			}
			near = near || close
		}
		if cross {
			s.crossings++
		} else if near {
			s.near++
		} else {
			s.clear++
		}
	}
}

func (s spanSharingStats) report(t *testing.T, r spanStats) {
	if s.components > s.wideComponents || s.wideComponents > s.groups {
		t.Fatal("inconsistent sharing bounds", s)
	}
	if s.groups+s.merges != r.private || s.hits != r.hits || s.hits != s.fullHits+s.uncertainHits+s.noAnchorHits+s.missing+s.ties+s.near+s.crossings+s.clear {
		t.Fatal("incomplete span accounting", s)
	}
	t.Logf("one-sided: grid %d + connected %d = %d optimistic, + kernel and reserved %d = %d vs %d original. %d links (%d open above margin), %d merges (max group %d), %d uncertain cells with %d reserved private spans, %d empty singleton kernels, %d area failures, %d work", len(r.grid), s.components, len(r.grid)+s.components, s.groups, len(r.grid)+s.groups, len(r.grid)+r.private, s.links, s.certifiedLinks, s.merges, s.maxSize, s.uncertainCells, s.uncertainRegions, s.withoutAnchor, s.areaFailures, s.work)
	t.Logf("one-sided: %d probes = %d full + %d uncertain + %d unanchored + %d missing + %d ties + %d near + %d crossed + %d clear exceptions", s.hits, s.fullHits, s.uncertainHits, s.noAnchorHits, s.missing, s.ties, s.near, s.crossings, s.clear)
	t.Logf("one-sided: unslit overlap >2 epsilon gives %d + grid = %d before kernel. %d probes near a finite segment, %d near a span side overall", s.wideComponents, s.wideComponents+len(r.grid), s.contactBand, r.near)
}

func TestSpanSharingThinPositive(t *testing.T) {
	// This positive corridor is real but thinner than two uncertainty
	// intervals. It must remain counted as unavailable.
	cuts := []Cut{{matrix.Vec2{.5, 0}, matrix.Vec2{.5, 1}}, {matrix.Vec2{.50001, 0}, matrix.Vec2{.50001, 1}}}
	budget := 1 << 16
	table, err := spanSweep([]patch{{{0, 0}, {1, 0}, {1, 1}, {0, 1}}}, cuts, 0, &budget)
	if err != nil {
		t.Fatal(err)
	}
	var s spanSharingStats
	s.measure(t, Cell{}, table, 0, cuts, patch{{.500005, .3}}, 1)
	if s.components != 3 || s.groups != 3 || s.withoutAnchor != 1 || s.noAnchorHits != 1 || s.contactBand != 1 {
		t.Fatalf("thin positive lost %+v", s)
	}
}

func TestSpanSharing(t *testing.T) {
	full := patch{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for _, tc := range []struct {
		name               string
		polys              []patch
		cuts               []Cut
		samples            patch
		area               float64
		components, groups int
	}{
		{"corridor", []patch{full}, []Cut{{matrix.Vec2{.45, 0}, matrix.Vec2{.45, 1}}, {matrix.Vec2{.55, 0}, matrix.Vec2{.55, 1}}}, patch{{.2, .5}, {.5, .5}, {.8, .5}}, 1, 3, 3},
		{"corner", []patch{{{0, 0}, {1, 0}, {1, .5}, {.5, .5}, {.5, 1}, {0, 1}}}, nil, patch{{.25, .75}, {.75, .25}}, .75, 1, 1},
		{"slit", []patch{full}, []Cut{{matrix.Vec2{.5, .25}, matrix.Vec2{.5, .75}}}, patch{{.3, .5}, {.7, .5}}, 1, 1, 2},
		{"point", []patch{{{0, 0}, {.5, 0}, {.5, .5}}, {{.5, .5}, {1, 1}, {.5, 1}}}, nil, patch{{.25, .1}, {.75, .9}}, .25, 2, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			budget := 1 << 16
			table, err := spanSweep(tc.polys, tc.cuts, 0, &budget)
			if err != nil {
				t.Fatal(err)
			}
			var s spanSharingStats
			s.measure(t, Cell{X: 510, Y: 254}, table, 0, tc.cuts, tc.samples, tc.area)
			if s.components != tc.components || s.groups != tc.groups || s.clear != len(tc.samples) || s.uncertainCells != 0 {
				t.Fatalf("bad ownership %+v", s)
			}
		})
	}
}
