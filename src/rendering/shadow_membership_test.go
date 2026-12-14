package rendering

import (
	"math/bits"
	"testing"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
)

func TestShadowMembershipRestage(t *testing.T) {
	band, err := pageFixture(t, 131).NewPagedBand(0, 12)
	if err != nil {
		t.Fatal(err)
	}
	band.mesh.bounds = band.bounds
	section := PrepareStaticSection(band.mesh, false).Place(band)
	band.ResetPages()
	band.IncludePages(32, 64, true)
	first, _, _, _ := band.shadowMembership(0, 1)
	band.ResetPages()
	band.IncludePages(0, 32, false)
	band.IncludePages(32, 32, true)
	band.IncludePages(64, 32, true)
	band.PrepareShadowPages()
	if now, old, _, changed := section.shadowMembership(0, 2); now != first || old != first || changed {
		t.Fatal("identical caster list after a camera-only change or different segmentation")
	}
	// Two restages in one interval must compare against the last observed list.
	band.ResetPages()
	band.IncludePages(0, 131, true)
	band.PrepareShadowPages()
	band.ResetPages()
	band.IncludePages(64, 32, true)
	band.PrepareShadowPages()
	band.IncludePages(128, 3, true)
	for _, consumer := range []*StaticInstances{band, section, band} {
		now, old, b, changed := consumer.shadowMembership(0, 3)
		if !changed || old != first || now != old+1 || b.Min()[0] != 30 || b.Max()[0] != 134 {
			t.Fatalf("missing changed leaves across sections/cascades %d %d %+v", old, now, b)
		}
	}
	if now, old, _, changed := band.shadowMembership(0, 4); now != first+1 || old != now || changed {
		t.Fatal("replayed stale damage")
	}
}

func TestShadowMembershipLeafDelta(t *testing.T) {
	// Check all transitions, including holes, removals, empty lists, and
	// coincident starts/ends. Place the last leaf short of the usual 32.
	const count = 5*placementsPerLeaf + 3
	band, err := pageFixture(t, count).NewPagedBand(0, 10)
	if err != nil {
		t.Fatal(err)
	}
	band.mesh.bounds = band.bounds
	var frame uint64
	selectMask := func(mask int) (uint64, uint64, geometry.AABB, bool) {
		frame++
		band.ResetPages()
		for i := range 6 {
			if mask&(1<<i) != 0 {
				start := i * placementsPerLeaf
				band.IncludePages(start, min(placementsPerLeaf, count-start), true)
			}
		}
		return band.shadowMembership(0, frame)
	}
	for from := range 64 {
		for to := range 64 {
			previous, _, _, _ := selectMask(from)
			now, old, box, changed := selectMask(to)
			if old != previous || changed != (from != to) || changed != (now != old) {
				t.Fatalf("%06b to %06b: versions %d -> %d, expected old %d", from, to, old, now, previous)
			}
			if d := uint(from ^ to); d != 0 {
				start := bits.TrailingZeros(d)*placementsPerLeaf + 1
				end := min(bits.Len(d)*placementsPerLeaf, count)
				if box.Min()[0] != matrix.Float(start-3) || box.Max()[0] != matrix.Float(end+3) {
					t.Fatalf("%06b to %06b: unexpected leaf union %+v", from, to, box)
				}
			}
		}
	}
	if n := testing.AllocsPerRun(100, func() {
		selectMask(0b101010)
		selectMask(0b010101)
		selectMask(0b010101)
		band.shadowMembership(0, frame+1)
	}); n != 0 {
		t.Fatalf("warmed restaging and idle allocated %g", n)
	}
}

func TestShadowMembershipProxy(t *testing.T) {
	m := matrix.Mat4Identity()
	m[0], m[4], m[8], m[12] = -4, 2, 1, 20
	source := geometry.AABBFromWidth(matrix.Vec3Zero(), 1)
	proxy := geometry.AABBFromWidth(matrix.Vec3{2, -2, -2}, 1)
	base, err := NewSpatiallyOrderedLOD(&Mesh{bounds: source}, []matrix.Mat4{m}, source, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	band, err := base.NewPagedBand(0, 5)
	if err != nil {
		t.Fatal(err)
	}
	section := PrepareStaticSection(&Mesh{bounds: proxy}, false).Place(band)
	band.IncludePages(0, 1, true)
	band.shadowMembership(0, 1)
	band.ResetPages()
	band.shadowMembership(0, 2)
	_, _, box, changed := section.shadowMembership(0, 2)
	placement := section.shadowPlacementBounds(0)
	if !changed || !box.ContainsAABB(proxy.Transform(m)) || !placement.ContainsAABB(proxy.Transform(m)) {
		t.Fatalf("removed proxy under negative scale and shear escaped damage %+v %+v", box, placement)
	}
}
