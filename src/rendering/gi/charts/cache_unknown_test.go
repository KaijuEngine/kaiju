// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"os"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

// Preserve the original packed segment tests. Compare a second,
// test-only guard in which the exact parallel-plane proof replaces
// the corresponding uncertain prism. Check the lift again per link.
func cacheLiftGuard(t *testing.T, g *guardProbe, s *visibleSupport) (*guardProbe, *visibleSupport, []int) {
	guard, ref := *g, *s
	guard.words = slices.Clone(g.words)
	ref.detail = &visibleDetail{rows: make([][]visiblePrism, len(g.faces))}
	axes := make([]int, len(g.faces))
	for i, f := range g.faces {
		axes[i] = -1
		row := g.words[1+i]
		if row == 0 {
			continue
		}
		cuts, count := g.words[row]&65535, g.words[row]>>16
		at := row + 1
		if cuts > 0 {
			at += 1 + 3*cuts
		}
		if cuts > 8 {
			at += 2 * ((cuts + 7) / 8)
		}
		if int(count) != len(s.detail.rows[i]) {
			t.Fatal("prism row mismatch")
		}
		n := uint32(0)
		for j := range count {
			id := (g.words[at+j/2] >> (16 * (j % 2))) & 65535
			// Independently check both sets of coordinates against the
			// reference receiver's dominant axis and actual FP32 lift.
			k := s.layout.Charts[s.layout.FaceChart[i]].axis % 3
			z := f.p[0][k]
			lift := s.normals[i].Scale(1e-5)
			parallel := lift[(k+1)%3] == 0 && lift[(k+2)%3] == 0 && z+lift[k] != z
			for j := range 3 {
				parallel = parallel && f.p[j][k] == z && g.faces[id].p[j][k] == z
			}
			if parallel {
				axes[i] = k
				continue
			}
			ref.detail.rows[i] = append(ref.detail.rows[i], makeVisiblePrism(g.faces[id]))
			if n%2 == 0 {
				guard.words[at+n/2] = id
			} else {
				guard.words[at+n/2] |= id << 16
			}
			n++
		}
		guard.words[row] = cuts | n<<16
	}
	return &guard, &ref, axes
}

// Keep the original guard result and the real lifted BVH check. For each
// disagreement test all other blocker planes and both lifted coordinates.
type cacheLiftAudit struct {
	p                            *patchOracle
	guard                        *guardProbe
	ref                          *visibleSupport
	axes                         []int
	certified, blocked, rejected int
	rayResidue                   int
	worstResidue                 matrix.Float
}

func (a *cacheLiftAudit) check(face uint32, x, q matrix.Vec3) {
	p := a.p
	before, blocked := p.d.unsafe, p.d.blocked
	p.audit(face, face, x, q)
	k := a.axes[face]
	if k >= 0 {
		z := p.r.faces[face].p[0][k]
		lift := p.s.normals[face].Scale(1e-5)
		// Independent FP64 ray/plane intersection can leave a tiny
		// residual around zero before conversion to FP32. Record it.
		// Require exact equality after the lift, both directly and
		// using the actual BVH origin + direction at parameter one.
		if x[k] != z {
			a.rayResidue++
			a.worstResidue = max(a.worstResidue, matrix.Abs(x[k]-z))
		}
		origin := q.Add(lift)
		if q[k] != z || x.Add(lift)[k] != origin[k] || origin[k] == z || origin.Add(x.Subtract(q))[k] != origin[k] {
			a.rejected++
			return
		}
	}
	if p.d.unsafe == before {
		return
	}
	switch {
	case p.d.blocked != blocked:
		a.blocked++
	case k < 0 || !a.guard.canShare(face, x, q) || anchorCrosses(a.ref, face, x, q):
		a.rejected++
	default:
		a.certified++
	}
}

func TestCacheUnknownAxis(t *testing.T) {
	if matrix.FloatBits != 32 {
		t.Skip("cache lift requires FP32")
	}
	a := contactFace{p: [3]matrix.Vec3{{0, 0, 0}, {1, 0, 0}, {0, 1, 0}}}
	b := a
	b.p[0], b.p[2] = b.p[2], b.p[0]
	if cacheLiftAxis(a, b) != 2 {
		t.Fatal("coincident planes not identified")
	}
	b.p[1][2] = 1e-8
	if cacheLiftAxis(a, b) != -1 {
		t.Fatal("nearby crossing plane classified as coincident")
	}
	for j := range b.p {
		b.p[j][2] = 1e-8
	}
	if cacheLiftAxis(a, b) != -1 {
		t.Fatal("parallel separate shell classified as coincident")
	}
	b = a
	b.p[1][2] = .25
	if cacheLiftAxis(b, b) != -1 {
		t.Fatal("oblique plane classified as axis aligned")
	}
	for j := range a.p {
		a.p[j][2] = 1e5
	}
	if cacheLiftAxis(a, a) != -1 {
		t.Fatal("collapsed lift accepted")
	}
}

func TestCacheRegionsLiftedDivider(t *testing.T) {
	if matrix.FloatBits != 32 {
		t.Skip("FP32 only")
	}
	parts := []Placement{
		{[]matrix.Vec3{{0, 0, 2}, {1, 0, 2}, {.5, .75, 2}}, []uint32{0, 1, 2}},
		{[]matrix.Vec3{{.3, .08, 2}, {.45, .08, 2}, {.375, .27, 2}}, []uint32{0, 1, 2}},
		{[]matrix.Vec3{{.375, -1, 1}, {.375, 1, 1}, {.375, 0, 4}}, []uint32{0, 1, 2}},
	}
	l, _ := contactFixture(t, parts)
	r, a, base := cacheFixture(t, parts, l)
	c := newVisibleSupport(t, parts, l)
	for _, f := range []uint32{0, 1} {
		x, y := matrix.Vec3{.35, .13, 2}, matrix.Vec3{.40, .13, 2}
		left, right := r.locate(t, a[f], base[f], x), r.locate(t, a[f], base[f], y)
		if left == cacheUnknown || right == cacheUnknown || left == right || r.Faces[left] != f || r.Faces[right] != f ||
			secondaryBlocked(c, f, x, r.Anchors[left]) || secondaryBlocked(c, f, y, r.Anchors[right]) ||
			!secondaryBlocked(c, f, x, r.Anchors[right]) || !secondaryBlocked(c, f, y, r.Anchors[left]) {
			t.Fatal("divider lost on overlapping faces", f, left, right)
		}
	}
}

func TestCacheRegionsLiftedGap(t *testing.T) {
	if matrix.FloatBits != 32 {
		t.Skip("FP32 only")
	}
	parts := []Placement{
		{[]matrix.Vec3{{0, 0, 0}, {1, 0, 0}, {.5, .75, 0}}, []uint32{0, 1, 2}},
		{[]matrix.Vec3{{.4, -1, 5e-6}, {.4, 1, 5e-6}, {.4, 0, 1}}, []uint32{0, 1, 2}},
	}
	l, contacts := contactFixture(t, parts)
	if len(contacts.Segments)+len(contacts.Coplanar)+len(contacts.Ambiguous) != 0 {
		t.Fatal("expected no surface contact")
	}
	r, a, base := cacheFixture(t, parts, l)
	s := newVisibleSupport(t, parts, l)
	x, y := matrix.Vec3{.375, .125, 0}, matrix.Vec3{.43, .13, 0}
	if !secondaryBlocked(s, 0, y, x) {
		t.Fatal("expected lifted path to cross blocker")
	}
	old, err := buildCacheRegions(parts, l, a, cacheAxisOnly)
	if err != nil {
		t.Fatal(err)
	}
	k := old.locate(t, a[0], base[0], y)
	if k == cacheUnknown || !secondaryBlocked(s, 0, y, old.Anchors[k]) {
		t.Fatal("original gap failure no longer reproduced")
	}
	t.Logf("surface-only key %d lifted segment crosses at gap, anchor %v receiver %v", k, old.Anchors[k], y)
	left, right := r.locate(t, a[0], base[0], x), r.locate(t, a[0], base[0], y)
	if left == cacheUnknown || right == cacheUnknown || left == right ||
		secondaryBlocked(s, 0, x, r.Anchors[left]) || secondaryBlocked(s, 0, y, r.Anchors[right]) {
		t.Fatal("unreported lifted blocker", left, right)
	}
	// Move the same blocker above the lifted plane. A shared address
	// should now be possible again on the very same front face.
	parts[1].Positions[0][2], parts[1].Positions[1][2] = .001, .001
	l, _ = contactFixture(t, parts)
	r, a, base = cacheFixture(t, parts, l)
	left, right = r.locate(t, a[0], base[0], x), r.locate(t, a[0], base[0], y)
	if left == cacheUnknown || left != right || secondaryBlocked(newVisibleSupport(t, parts, l), 0, y, r.Anchors[right]) {
		t.Fatal("reopened gap not recovered")
	}
}

// Reconstruct only the unsupported samples. Probe a fixed point on the
// owning face in its original cell and up to four nearby existing keys.
// This estimates coverage and counts, never runtime or light quality.
func TestCacheUnknownNocturne(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || matrix.FloatBits != 32 {
		t.Skip("requires public FP32 chartcheck inputs")
	}
	parts := visibleParts(t, dir, "nocturne")
	l, err := BuildCompact(parts, 512, 256, 4)
	if err != nil {
		t.Fatal(err)
	}
	current, axes, base := cacheFixture(t, parts, l)
	regions, err := buildCacheRegions(parts, l, axes, cacheSurfaceOnly)
	if err != nil {
		t.Fatal(err)
	}
	p := &patchOracle{r: newVisibleRaster(t, parts, l), s: newVisibleSupport(t, parts, l), g: makeGuardProbe(t, parts, l)}
	p.s.detail = newVisibleDetail(t, parts, l)
	guard, ref, lifts := cacheLiftGuard(t, p.g, p.s)
	type counts struct {
		unknown, prism, cut, clear                        int
		selfPrism, exactAxis, residualPrism               int
		centre, neighbour, remaining, blocked             int
		certified, lost, noCentre, centreSelf, centrePath int
	}
	var sum counts
	peakKeys, peakMiss := 0, 0
	accepted := make(map[int]bool)
	union := make(map[int]bool)
	tested := make(map[int]bool)
	misses := make(map[int]bool)
	for _, tick := range visibleTourSparse {
		p.r.project(t, visibleTourView("nocturne", tick))
		clear(accepted)
		previous := sum
		for j, id := range p.r.owner {
			if id == 0 {
				continue
			}
			f, x := id-1, p.point(j)
			a := axes[f]
			valid := current.locate(t, a, base[f], x) != cacheUnknown
			if regions.locate(t, a, base[f], x) != cacheUnknown {
				if !valid {
					sum.lost++
				}
				continue
			}
			if valid {
				sum.certified++
			}
			sum.unknown++
			switch secondaryReason(p.g, f, x, x) {
			case secondaryClear:
				sum.clear++
			case secondaryPrism:
				sum.prism++
			case secondaryCut:
				sum.cut++
			default:
				t.Fatal("unexpected radius failure")
			}
			inside := func(s *visibleSupport) bool {
				for _, prism := range s.detail.rows[f] {
					if prism.intersects(visibleWorld(x), visibleWorld(x)) {
						return true
					}
				}
				return false
			}
			if inside(p.s) {
				sum.selfPrism++
				if inside(ref) {
					sum.residualPrism++
				} else {
					sum.exactAxis++
				}
			}
			d := x.Subtract(a.Origin)
			u, v := d.Dot(a.U), d.Dot(a.V)
			c, r := max(0, min(a.Cols-1, int(u))), max(0, min(a.Rows-1, int(v)))
			cell := base[f] + r*a.Cols + c
			tested[cell] = true
			frame, e := makeCacheFrame(a, p.r.faces[f])
			if e != nil {
				t.Fatal(e)
			}
			poly := frame.triangle.clip(cacheLine{0, 1, -float32(r)}, false)
			poly = poly.clip(cacheLine{0, 1, -float32(r + 1)}, true)
			poly = poly.clip(cacheLine{1, 0, -float32(c)}, false)
			poly = poly.clip(cacheLine{1, 0, -float32(c + 1)}, true)
			centre, ok := frame.anchor(&poly, cacheUV{float64(c) + .5, float64(r) + .5})
			safe := func(q matrix.Vec3) bool {
				if k := lifts[f]; k >= 0 {
					z := p.r.faces[f].p[0][k]
					if x[k] != z || q[k] != z || q.Add(p.s.normals[f].Scale(1e-5))[k] == z {
						return false
					}
				}
				if !guard.canShare(f, x, q) || anchorCrosses(ref, f, x, q) {
					return false
				}
				if secondaryBlocked(p.s, f, x, q) {
					sum.blocked++
					return false
				}
				return true
			}
			if ok && safe(centre) {
				sum.centre++
				accepted[cell] = true
				union[cell] = true
				continue
			}
			switch {
			case !ok:
				sum.noCentre++
			case !guard.canShare(f, x, x) || anchorCrosses(ref, f, x, x):
				sum.centreSelf++
			default:
				sum.centrePath++
			}
			recovered := false
			for _, offset := range [4]matrix.Vec2{{.004, 0}, {-.004, 0}, {0, .004}, {0, -.004}} {
				key, _ := regions.locateUV(t, a, base[f], u+offset[0], v+offset[1])
				if key != cacheUnknown && regions.Faces[key] == f && safe(regions.Anchors[key]) {
					recovered = true
					break
				}
			}
			if recovered {
				sum.neighbour++
			} else {
				sum.remaining++
				misses[cell] = true
			}
		}
		peakKeys = max(peakKeys, len(accepted))
		peakMiss = max(peakMiss, sum.remaining-previous.remaining)
		t.Logf("tick %d unknown %d self prism %d exact plane %d centre keys %d recovered centre %d nearby %d residual %d", tick, sum.unknown-previous.unknown, sum.selfPrism-previous.selfPrism, sum.exactAxis-previous.exactAxis, len(accepted), sum.centre-previous.centre, sum.neighbour-previous.neighbour, sum.remaining-previous.remaining)
	}
	t.Logf("total %+v, peak centre keys %d residual pixels %d, distinct cells tested %d centre %d residual %d", sum, peakKeys, peakMiss, len(tested), len(union), len(misses))
	if sum.unknown == 0 || sum.blocked != 0 || sum.lost != 0 || sum.certified == 0 ||
		sum.centre+sum.neighbour+sum.remaining != sum.unknown ||
		sum.centre+sum.noCentre+sum.centreSelf+sum.centrePath != sum.unknown {
		t.Fatal("invalid contact recovery")
	}
}
