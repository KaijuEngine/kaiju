package rendering

import (
	"testing"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
)

func TestVisitShadowMembership(t *testing.T) {
	base := pageFixture(t, 85)
	base.mesh.bounds = base.bounds
	band, err := base.NewPagedBand(1, 0)
	if err != nil {
		t.Fatal(err)
	}
	band.IncludePages(0, 64, true)
	band.shadowMembership(0, 1)
	band.ResetPages()
	band.IncludePages(32, 53, true)
	var f geometry.Frustum
	budget, count := 2, 0
	oldEye := matrix.Vec3{1, 0, 0}
	eye := matrix.Vec3{85, 0, 0}
	visit := func(b geometry.AABB) bool {
		count++
		x := b.Center[0]
		if x > 6 && x < 80 {
			t.Fatalf("unexpected caster at %g", x)
		}
		return true
	}
	query := func(frame uint64) bool {
		return band.visitShadowMembership(frame, f, oldEye, eye, 1, &budget, visit)
	}
	if query(2) {
		t.Fatal("accepted stale membership before revision capture")
	}
	band.shadowMembership(0, 2)
	if !query(2) || budget != 0 || count != 12 {
		t.Fatalf("expected six removals and six additions, got %d with budget %d", count, budget)
	}
	budget = 1
	if query(2) {
		t.Fatal("insufficient budget accepted")
	}
	budget = 2
	if band.visitShadowMembership(2, f, oldEye, eye, 1, &budget, func(geometry.AABB) bool { return false }) {
		t.Fatal("ignored visitor stop")
	}
	f.Planes[0].Normal = matrix.Vec3{1, 0, 0}
	f.Planes[0].Dot = -86 // x + 3 >= 86
	if n := testing.AllocsPerRun(100, func() {
		budget, count = 2, 0
		if !query(2) || count != 3 || budget != 0 {
			t.Fatalf("expected three additions in the light frustum, got %d", count)
		}
		if !query(3) || count != 3 || budget != 0 {
			t.Fatal("replayed delta after the frame ended")
		}
	}); n != 0 {
		t.Fatalf("membership queries allocated %g", n)
	}
}

func TestVisitShadowMembershipBandTolerance(t *testing.T) {
	base := pageFixture(t, 5)
	for _, side := range []struct{ low, high matrix.Float }{{1.000001, 0}, {0, .999999}} {
		band, err := base.NewPagedBand(side.low, side.high)
		if err != nil {
			t.Fatal(err)
		}
		band.IncludePages(0, 5, true)
		band.shadowMembership(0, 1)
		band.ResetPages()
		band.shadowMembership(0, 2)
		// At x=5 the radius and distance are equal. Tiny shifts around
		// either threshold must be considered potentially contributing.
		budget, found := 1, false
		ok := band.visitShadowMembership(2, geometry.Frustum{}, matrix.Vec3{}, matrix.Vec3{100, 0, 0}, 1, &budget, func(b geometry.AABB) bool {
			found = found || b.Center[0] == 5
			return true
		})
		if !ok || !found {
			t.Fatalf("missed ambiguous threshold for removed leaf: %+v", side)
		}
	}
}
