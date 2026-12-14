package rendering

import (
	"testing"

	"kaijuengine.com/matrix"
)

// pageFixture puts a radius-five caster at each integer X from 1 to 96.
// Keep all three leaves inside the same orthographic shadow map.
func shadowLODFixture(t *testing.T, lower, upper matrix.Float) (*StaticInstances, *RenderPassGroup, staticShadowEntry) {
	t.Helper()
	s, err := pageFixture(t, 96).NewPagedBand(lower, upper)
	if err != nil {
		t.Fatal(err)
	}
	pass := &RenderPassGroup{draws: []ShaderDraw{{instanceGroups: []DrawInstanceGroup{{static: s, Layer: RenderLayerWorld}}}}}
	m := matrix.Mat4Identity()
	m[0], m[5], m[10], m[12], m[14] = 1.0/64, 1.0/64, 1.0/64, -.75, .5
	key := staticShadowKey{paged: true, layer: RenderLayerWorld, matrix: m, projection: geometryProjection{pixelScale: 8}}
	return s, pass, staticShadowEntry{frame: 10, key: key, fullCut: true, stable: maxFramesInFlight}
}

func TestShadowPlacementDetailCrossings(t *testing.T) {
	for _, tc := range []struct {
		name                             string
		minPixels, maxPixels, oldX, newX matrix.Float
		casterX                          int
	}{
		{"promote", 8, 0, .25, 1.25, 6},
		{"demote", 8, 0, 1.25, .25, 6},
		{"leave-coarse", 0, 8, .25, 1.25, 6},
		{"enter-coarse", 0, 8, 1.25, .25, 6},
		{"exact-threshold", 8, 0, 0, .25, 5},
		{"same-tier", 8, 0, .25, .75, 0},
		{"camera-only", 8, 0, 48.25, 49.25, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, pass, e := shadowLODFixture(t, tc.minPixels, tc.maxPixels)
			s.IncludePages(0, 32, true)
			s.IncludePages(32, 64, false)
			e.key.projection.eye[0] = tc.oldX
			key := e.key
			key.projection.eye[0] = tc.newX
			var want shadowUpdate
			if tc.casterX != 0 {
				_, want = shadowBoundsUpdate(key.matrix, s.shadowPlacementBounds(uint32(tc.casterX-1)))
				if want.w == 0 {
					t.Fatal("expected a local shadow footprint")
				}
			}
			check := func() {
				got, ok := e.placementUpdate(key, 11, pass, &shadowChanges{})
				if !ok || got != want {
					t.Fatalf("update %+v safe=%v, want %+v", got, ok, want)
				}
			}
			if n := testing.AllocsPerRun(100, check); n != 0 {
				t.Fatalf("%g allocations during detail update", n)
			}
		})
	}
}

func TestShadowIndependentDetailRepair(t *testing.T) {
	s, pass, e := shadowLODFixture(t, 8, 0)
	s.SetShadowDetailScale(8)
	s.IncludeShadowPages(0, 32)
	s.IncludePages(32, 64, false)
	ch := &s.pages.chunks[0]
	if ch.camera.count != 64 || ch.shadow.count != 32 || !s.shadowSelected(5) || s.shadowSelected(32) {
		t.Fatal("shadow-only leaves leaked into the camera selection or vice versa")
	}
	// The radius-five caster at X=6 changes bands at the shadow scale.
	// At double the camera resolution a camera-based repair would hit X=11.
	e.key.projection.eye[0] = .25
	_, want := shadowBoundsUpdate(e.key.matrix, s.shadowPlacementBounds(5))
	for _, scale := range []matrix.Float{0, 4, 8, 16, 24} {
		e.key.projection.pixelScale = scale
		key := e.key
		key.projection.eye[0] = 1.25
		if got, ok := e.placementUpdate(key, 11, pass, &shadowChanges{}); !ok || got != want || want.w == 0 {
			t.Fatalf("camera scale %g repaired %+v, want %+v", scale, got, want)
		}
	}
}

func TestShadowPlacementMembership(t *testing.T) {
	t.Run("camera-linked", func(t *testing.T) { checkShadowPlacementMembership(t, false) })
	t.Run("independent", func(t *testing.T) { checkShadowPlacementMembership(t, true) })
}

func checkShadowPlacementMembership(t *testing.T, independent bool) {
	// The old eye sees only the removed leaf, the new eye only the added
	// one. Using the new eye for both would leave stale depth behind.
	s, pass, e := shadowLODFixture(t, 8, 0)
	if independent {
		s.SetShadowDetailScale(8)
		e.key.projection.pixelScale = 16
		s.IncludeShadowPages(0, 32)
	} else {
		s.IncludePages(0, 32, true)
	}
	first, _, _, _ := s.shadowMembership(0, 10)
	e.key.membership.AddUint64(first)
	e.key.projection.eye[0] = 8.25
	s.ResetPages()
	s.IncludePages(64, 32, true)
	current, prior, b, changed := s.shadowMembership(0, 11)
	if !changed || prior != first {
		t.Fatal("missing membership transition")
	}
	var c shadowChanges
	c.fromMembership.AddUint64(prior)
	c.include(b)
	key := e.key
	key.membership = DescriptorWriteSignature{}
	key.membership.AddUint64(current)
	key.projection.eye[0] = 72.25
	var want shadowUpdate
	for _, x := range []uint32{4, 13, 68, 77} {
		if !want.includeShadowBox(key.matrix, s.shadowPlacementBounds(x-1)) {
			t.Fatal("invalid fixture footprint")
		}
	}
	check := func() {
		got, ok := e.placementUpdate(key, 11, pass, &c)
		if !ok || got != want {
			t.Fatalf("removed and added footprint %+v safe=%v, want %+v", got, ok, want)
		}
	}
	if n := testing.AllocsPerRun(100, check); n != 0 {
		t.Fatalf("%g allocations during membership update", n)
	}
	c.fromMembership.AddUint64(42)
	if _, ok := e.placementUpdate(key, 11, pass, &c); ok {
		t.Fatal("unverified membership predecessor accepted")
	}
}

func TestShadowPlacementSharedBands(t *testing.T) {
	s, pass, e := shadowLODFixture(t, 8, 0)
	s.IncludePages(0, 96, true)
	e.key.projection.eye[0] = .25
	key := e.key
	key.projection.eye[0] = 1.25
	// Three sections share one placement query. Only the last section
	// protrudes beyond the prototype, so it needs a larger repair.
	large := &Mesh{bounds: s.bounds}
	large.bounds.Extent[0] += 8
	proxy := PrepareStaticSection(large, false).Place(s)
	section := func(field *StaticInstances) DrawInstanceGroup {
		return DrawInstanceGroup{static: field, Layer: RenderLayerWorld}
	}
	_, small := shadowBoundsUpdate(key.matrix, s.shadowPlacementBounds(5))
	_, want := shadowBoundsUpdate(key.matrix, proxy.shadowPlacementBounds(5))
	if small == want {
		t.Fatal("proxy must cover a different footprint")
	}
	pass.draws[0].instanceGroups = []DrawInstanceGroup{section(s), section(s), section(proxy)}
	check := func() {
		if got, ok := e.placementUpdate(key, 11, pass, &shadowChanges{}); !ok || got != want {
			t.Fatalf("shared repair %+v safe=%v, want %+v", got, ok, want)
		}
	}
	if n := testing.AllocsPerRun(100, check); n != 0 {
		t.Fatalf("shared damage query allocated %g", n)
	}
	// Preserve the old per-section budget even on cache hits.
	groups := make([]DrawInstanceGroup, 12001)
	for i := range groups {
		groups[i] = section(s)
	}
	pass.draws[0].instanceGroups = groups
	if _, ok := e.placementUpdate(key, 11, pass, &shadowChanges{}); ok {
		t.Fatal("shared visits bypassed the full-redraw threshold")
	}
}

func TestShadowPlacementScrollAndFallbacks(t *testing.T) {
	s, pass, e := shadowLODFixture(t, 8, 0)
	s.IncludePages(0, 96, true)
	e.key.projection.eye[0] = .25
	key := e.key
	key.projection.eye[0] = 1.25
	const step = matrix.Float(2*shadowPageSize) / lightDepthMapWidth
	key.matrix[12] += step
	u, ok := e.placementUpdate(key, 11, pass, &shadowChanges{})
	_, caster := shadowBoundsUpdate(key.matrix, s.shadowPlacementBounds(5))
	if !ok || u.dx != shadowPageSize || u.x != 0 || u.y != 0 || u.h != lightDepthMapHeight || u.w != caster.x+caster.w {
		t.Fatalf("update %+v safe=%v must cover exposed strip and caster %+v", u, ok, caster)
	}
	for _, name := range []string{"gap", "partial-selection", "nonpaged", "depth", "basis", "diagonal", "off-grid", "pixel-scale", "revision", "untracked-membership", "eviction", "upload", "overflow", "nonaffine"} {
		t.Run(name, func(t *testing.T) {
			prev, next := e, key
			var c shadowChanges
			switch name {
			case "gap":
				prev.frame--
			case "partial-selection":
				prev.fullCut = false
			case "nonpaged":
				next.paged = false
			case "depth":
				next.matrix[14] += .125
			case "basis":
				next.matrix[0] *= 2
			case "diagonal":
				next.matrix[13] += step
			case "off-grid":
				next.matrix[12] += step / 2
			case "pixel-scale":
				next.projection.pixelScale++
			case "revision":
				next.revision++
			case "untracked-membership":
				next.membership.AddUint64(42)
			case "eviction":
				next.evictions++
			case "upload":
				c.residency.uploaded = true
			case "overflow":
				c.overflow = true
			case "nonaffine":
				s.affine = false
				defer func() { s.affine = true }()
			}
			if area, safe := prev.placementUpdate(next, 11, pass, &c); safe || area != (shadowUpdate{}) {
				t.Fatalf("unsafe reuse: %+v safe=%v", area, safe)
			}
		})
	}
}
