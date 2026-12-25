// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"fmt"
	"math"
	"os"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func cacheFixture(t *testing.T, parts []Placement, l Layout) (CacheRegions, []CacheAxes, []int) {
	t.Helper()
	faces, err := contactGeometry(parts, l)
	if err != nil {
		t.Fatal(err)
	}
	axes := make([]CacheAxes, len(faces))
	base := make([]int, len(faces))
	size := 0
	for i, f := range faces {
		a := newPrimitiveAddress(f)
		base[i] = size
		size += a.cols * a.rows
		axes[i] = CacheAxes{a.o, a.u.Scale(4), a.v.Scale(4), a.cols, a.rows}
	}
	r, err := BuildCacheRegions(parts, l, axes)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Roots) != size || len(r.Nodes)%5 != 0 || len(r.Faces) != len(r.Anchors) {
		t.Fatal("invalid region stream")
	}
	t.Logf("%d roots %d nodes %d anchors %d logical bytes", size, len(r.Nodes)/5, len(r.Faces), 4*(size+len(r.Nodes)+4*len(r.Faces)))
	return r, axes, base
}

func (r CacheRegions) locate(t *testing.T, a CacheAxes, base int, p matrix.Vec3) uint32 {
	key, _ := r.locateDepth(t, a, base, p)
	return key
}

func (r CacheRegions) locateDepth(t *testing.T, a CacheAxes, base int, p matrix.Vec3) (uint32, int) {
	d := p.Subtract(a.Origin)
	u, v := d.Dot(a.U), d.Dot(a.V)
	return r.locateUV(t, a, base, u, v)
}

func (r CacheRegions) locateUV(t *testing.T, a CacheAxes, base int, u, v matrix.Float) (uint32, int) {
	x, y := max(0, min(a.Cols-1, int(u))), max(0, min(a.Rows-1, int(v)))
	key := r.Roots[base+y*a.Cols+x]
	depth := 0
	for ; key != cacheUnknown && key&cacheBranch != 0; depth++ {
		at := key &^ cacheBranch
		if depth == 16 || at%5 != 0 || int(at)+5 > len(r.Nodes) {
			t.Fatal("invalid region node", key, depth)
		}
		node := r.Nodes[at:]
		axis := func(i int) matrix.Float { return matrix.Float(math.Float32frombits(node[i])) }
		if u*axis(0)+v*axis(1)+axis(2) < 0 {
			key = node[3]
		} else {
			key = node[4]
		}
	}
	return key, depth
}

// Depth zero means the root itself contains a leaf or unknown sentinel.
// Each additional step reads a plane and the selected child. These are
// logical lookups, not estimates of cache misses or off-chip bandwidth.
type cacheDepthCounts [cacheMaxDepth + 1]int

func (h cacheDepthCounts) total() int {
	n := 0
	for _, count := range h {
		n += count
	}
	return n
}

func (h cacheDepthCounts) String() string {
	n, steps, p95, peak, cum := h.total(), 0, 0, 0, 0
	for depth, count := range h {
		if count == 0 {
			continue
		}
		if 100*cum < 95*n {
			p95 = depth
		}
		steps += count * depth
		peak = depth
		cum += count
	}
	return fmt.Sprintf("pixels %d root %d (%.3f%%) nodes %d (mean %.4f P95 %d max %d)", n, h[0], 100*float64(h[0])/float64(max(n, 1)), steps, float64(steps)/float64(max(n, 1)), p95, peak)
}

type cacheDemandCounts struct {
	requested, active, missing                       int
	low, lowUnknown, supported, unknown, unrequested cacheDepthCounts
}

func (s cacheDemandCounts) String() string {
	n, m, u := s.supported.total(), s.unrequested.total(), s.unknown.total()
	return fmt.Sprintf("320x180 %d requests %d unknown. 1280x720 unrequested addresses %d/%d, unrequested supported pixels %d/%d (%.4f%%), unknown %d/%d (%.4f%%). Supported %s. Unknown %s",
		s.requested, s.lowUnknown.total(), s.missing, s.active, m, n, 100*float64(m)/float64(max(n, 1)), u, n+u, 100*float64(u)/float64(max(n+u, 1)), s.supported, s.unknown)
}

// The low-resolution grid is a separate first-hit raster, not one of
// sixteen native samples. Compare current-pose sets without temporal reuse.
// Distinct keys count once per pose in the sums and once per scene in
// the union. Neither the low nor native measurements use GPU readback.
func TestCacheRegionsDemand(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || matrix.FloatBits != 32 {
		t.Skip("requires public FP32 chartcheck inputs")
	}
	for _, name := range []string{"gallery", "textured", "nocturne"} {
		t.Run(name, func(t *testing.T) {
			parts := visibleParts(t, dir, name)
			l, err := BuildCompact(parts, 512, 256, 4)
			if err != nil {
				t.Fatal(err)
			}
			r, axes, base := cacheFixture(t, parts, l)
			const (
				request = 1 << iota
				native
				absent
			)
			seen, union := make([]byte, len(r.Faces)), make([]byte, len(r.Faces))
			var sum cacheDemandCounts
			var first [3]cacheDemandCounts
			for i, tick := range visibleTourSparse {
				v := visibleTourView(name, tick)
				low := v
				low.width, low.height, low.focal = v.width/4, v.height/4, v.focal/4
				clear(seen)
				var s cacheDemandCounts
				probeDemand(t, parts, l, []demandView{low, v}, func(h demandHit) {
					p := matrix.NewVec3(h.Position[0], h.Position[1], h.Position[2])
					k, steps := r.locateDepth(t, axes[h.Face], base[h.Face], p)
					if k == cacheUnknown {
						if h.View == 0 {
							s.lowUnknown[steps]++
						} else {
							s.unknown[steps]++
						}
						return
					}
					if r.Faces[k] != h.Face {
						t.Fatal("wrong demand face", tick, h.Face, k)
					}
					if h.View == 0 {
						s.low[steps]++
						if seen[k]&request == 0 {
							s.requested++
						}
						seen[k] |= request
						return
					}
					s.supported[steps]++
					if seen[k]&native == 0 {
						s.active++
						if seen[k]&request == 0 {
							s.missing++
						}
					}
					seen[k] |= native
					if seen[k]&request == 0 {
						s.unrequested[steps]++
						seen[k] |= absent
					}
				})
				if s.active == 0 || s.requested == 0 || s.missing > s.active || s.active-s.missing > s.requested || s.low.total()+s.lowUnknown.total() > low.width*low.height || s.supported.total()+s.unknown.total() > v.width*v.height {
					t.Fatal("invalid raster counts", tick, s)
				}
				if i < len(first) {
					first[i] = s
				}
				if k := i + len(first) - len(visibleTourSparse); k >= 0 && first[k] != s {
					t.Fatal("return changed demand", tick)
				}
				for k, flags := range seen {
					union[k] |= flags
				}
				sum.requested += s.requested
				sum.active += s.active
				sum.missing += s.missing
				for j := range s.supported {
					sum.low[j] += s.low[j]
					sum.lowUnknown[j] += s.lowUnknown[j]
					sum.supported[j] += s.supported[j]
					sum.unknown[j] += s.unknown[j]
					sum.unrequested[j] += s.unrequested[j]
				}
				t.Logf("%s tick %d %s", name, tick, s)
			}
			active, absentOnce, never := 0, 0, 0
			for _, flags := range union {
				if flags&native != 0 {
					active++
					if flags&absent != 0 {
						absentOnce++
					}
					if flags&request == 0 {
						never++
					}
				}
			}
			t.Logf("%s sums %s", name, sum)
			t.Logf("%s union %d native addresses, %d missing on at least one pose, %d never requested. Native unrequested %s. Low supported %s. Low unknown %s.", name, active, absentOnce, never, sum.unrequested, sum.low, sum.lowUnknown)
		})
	}
}

func TestCacheRegionsDivider(t *testing.T) {
	if matrix.FloatBits != 32 {
		t.Skip("FP32 only")
	}
	parts := []Placement{
		{[]matrix.Vec3{{0, 0, 0}, {1, 0, 0}, {.5, .75, 0}}, []uint32{0, 1, 2}},
		{[]matrix.Vec3{{.375, -1, -1}, {.375, 1, -1}, {.375, 0, 2}}, []uint32{0, 1, 2}},
	}
	l, _ := contactFixture(t, parts)
	r, a, base := cacheFixture(t, parts, l)
	key := func(x matrix.Float) uint32 { return r.locate(t, a[0], base[0], matrix.Vec3{x, .13, 0}) }
	lo, hi := key(.35), key(.40)
	if lo == cacheUnknown || hi == cacheUnknown || lo == hi || r.Faces[lo] != 0 || r.Faces[hi] != 0 ||
		r.Anchors[lo][0] >= .375 || r.Anchors[hi][0] <= .375 || key(.375) != cacheUnknown ||
		key(.31) != lo || key(.43) != hi {
		t.Fatal("divider did not isolate opposite receivers", lo, hi)
	}
	a[0].Cols = math.MaxInt
	if _, err := BuildCacheRegions(parts, l, a); err == nil {
		t.Fatal("accepted oversized grid")
	}
	a[0].Cols = 4
	a[0].U = matrix.Vec3{}
	if _, err := BuildCacheRegions(parts, l, a); err == nil {
		t.Fatal("accepted collapsed U")
	}
}

func TestCacheRegionsCoplanar(t *testing.T) {
	if matrix.FloatBits != 32 {
		t.Skip("FP32 only")
	}
	parts := []Placement{
		{[]matrix.Vec3{{0, 0, 0}, {1, 0, 0}, {.5, .75, 0}}, []uint32{0, 1, 2}},
		{[]matrix.Vec3{{.3, .08, 0}, {.42, .08, 0}, {.36, .19, 0}}, []uint32{0, 1, 2}},
	}
	l, _ := contactFixture(t, parts)
	r, a, base := cacheFixture(t, parts, l)
	key := func(x matrix.Float) uint32 { return r.locate(t, a[0], base[0], matrix.Vec3{x, .13, 0}) }
	other := r.locate(t, a[1], base[1], matrix.Vec3{.36, .13, 0})
	if key(.36) == cacheUnknown || other == cacheUnknown || key(.36) == other || r.Faces[key(.36)] != 0 || r.Faces[other] != 1 {
		t.Fatal("lost ownership on an exact coplanar overlap")
	}
	for i := range parts[1].Positions {
		parts[1].Positions[i][2] = 1e-8
	}
	l, _ = contactFixture(t, parts)
	r, a, base = cacheFixture(t, parts, l)
	if key(.36) != cacheUnknown || key(.29) == cacheUnknown || key(.44) == cacheUnknown || key(.29) == key(.44) {
		t.Fatal("shared across an uncertain near-coplanar overlap")
	}
}

func TestCacheRegionsThinInstances(t *testing.T) {
	if matrix.FloatBits != 32 {
		t.Skip("FP32 only")
	}
	indices := []uint32{0, 1, 2}
	parts := []Placement{
		{[]matrix.Vec3{{0, 0, 0}, {1, 0, 0}, {.5, .75, 0}}, indices},
		{[]matrix.Vec3{{1, 0, .001}, {0, 0, .001}, {.5, .75, .001}}, indices},
		{[]matrix.Vec3{{0, 0, .002}, {1, 0, .002}, {.5, .75, .002}}, indices},
	}
	l, _ := contactFixture(t, parts)
	r, a, base := cacheFixture(t, parts, l)
	for i, z := range []matrix.Float{0, .001, .002} {
		key := r.locate(t, a[i], base[i], matrix.Vec3{.31, .16, z})
		if key == cacheUnknown || int(r.Faces[key]) != i || r.Anchors[key][2] != z {
			t.Fatal("receiver aliased another placement or side", i, key)
		}
	}
	other, err := BuildCacheRegions(parts, l, a)
	if err != nil || !slices.Equal(r.Roots, other.Roots) || !slices.Equal(r.Nodes, other.Nodes) ||
		!slices.Equal(r.Anchors, other.Anchors) || !slices.Equal(r.Faces, other.Faces) {
		t.Fatal("repeated build changed world addresses", err)
	}
}

func TestCacheRegionsPublic(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || matrix.FloatBits != 32 {
		t.Skip("requires public FP32 chartcheck inputs")
	}
	for _, name := range []string{"gallery", "textured", "nocturne"} {
		t.Run(name, func(t *testing.T) {
			parts := visibleParts(t, dir, name)
			l, err := BuildCompact(parts, 512, 256, 4)
			if err != nil {
				t.Fatal(err)
			}
			r, axes, base := cacheFixture(t, parts, l)
			p := &patchOracle{r: newVisibleRaster(t, parts, l), s: newVisibleSupport(t, parts, l), g: makeGuardProbe(t, parts, l)}
			p.s.detail = newVisibleDetail(t, parts, l)
			guard, ref, lifts := cacheLiftGuard(t, p.g, p.s)
			audit := cacheLiftAudit{p: p, guard: guard, ref: ref, axes: lifts}
			prior, err := buildCacheRegions(parts, l, axes, cacheAxisOnly)
			if err != nil {
				t.Fatal(err)
			}
			var additional, recovered, previouslyBlocked int
			missed, hit, peak, anchorMiss := 0, 0, 0, 0
			var shifted, lost, gained int
			for i, q := range r.Anchors {
				face := r.Faces[i]
				if r.locate(t, axes[face], base[face], q) != uint32(i) {
					anchorMiss++
				}
			}
			if anchorMiss != 0 {
				t.Fatal("anchor roundtrip misses", anchorMiss)
			}
			used := make([]bool, len(r.Faces))
			for _, tick := range visibleTourSparse {
				var uncut, cuts, prism int
				startMiss, startHit := missed, hit
				p.r.project(t, visibleTourView(name, tick))
				clear(used)
				n := 0
				for j, id := range p.r.owner {
					if id == 0 {
						continue
					}
					face, x := id-1, p.point(j)
					key := r.locate(t, axes[face], base[face], x)
					before := prior.locate(t, axes[face], base[face], x)
					if before != cacheUnknown && key == cacheUnknown {
						additional++
						if secondaryBlocked(p.s, face, x, prior.Anchors[before]) {
							previouslyBlocked++
						}
					}
					if before == cacheUnknown && key != cacheUnknown {
						recovered++
					}
					// The material evaluates two flat affine projections.
					// Audit any rounding changes against the original guards.
					a := axes[face]
					flat, _ := r.locateUV(t, a, base[face], x.Dot(a.U)-a.Origin.Dot(a.U), x.Dot(a.V)-a.Origin.Dot(a.V))
					if flat != key {
						shifted++
						if flat == cacheUnknown {
							lost++
						} else {
							if r.Faces[flat] != face {
								t.Fatal("flat projection crossed placement")
							}
							if key == cacheUnknown {
								gained++
							}
							audit.check(face, x, r.Anchors[flat])
						}
					}
					if key == cacheUnknown {
						switch secondaryReason(p.g, face, x, x) {
						case secondaryClear:
							uncut++
						case secondaryCut:
							cuts++
						case secondaryPrism:
							prism++
						}
						missed++
						continue
					}
					if r.Faces[key] != face {
						t.Fatal("placement/face crossed")
					}
					if !used[key] {
						used[key] = true
						n++
					}
					hit++
					audit.check(face, x, r.Anchors[key])
				}
				peak = max(peak, n)
				t.Logf("tick %d addresses %d hits %d unknown %d (clear %d, cut %d, prism %d)", tick, n, hit-startHit, missed-startMiss, uncut, cuts, prism)
			}
			t.Logf("supported %d unknown %d peak addresses %d anchor roundtrip misses %d links %d original guard disagreements %d blocked %d far %d", hit, missed, peak, anchorMiss, p.d.links, p.d.unsafe, p.d.blocked, p.d.far)
			t.Logf("lifted disagreements certified %d blocked %d rejected %d", audit.certified, audit.blocked, audit.rejected)
			t.Logf("lifted gap comparison additional unknown %d (previously blocked %d) recovered %d", additional, previouslyBlocked, recovered)
			t.Logf("pre-lift independent ray coordinate residuals %d peak %g m", audit.rayResidue, audit.worstResidue)
			t.Logf("affine projection changed %d keys, lost %d gained %d", shifted, lost, gained)
			if hit == 0 || p.d.blocked+p.d.far+audit.rejected != 0 || audit.certified != p.d.unsafe {
				t.Fatal("invalid reconstruction")
			}
		})
	}
}
