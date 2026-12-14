package scene_visibility

import (
	"testing"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
)

func TestDetailChangesAgainstBruteForce(t *testing.T) {
	src, unordered, fs := fixture(t)
	ordered, err := BuildSpatiallyOrdered(len(src), func(i int) Placement {
		p := src[i]
		p.Disabled, p.Prototype = false, 0
		return p
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, idx := range []*Index{ordered, unordered} {
		seen := make([]bool, len(idx.ids))
		for i, f := range fs {
			old := DetailBand{Eye: matrix.Vec3{matrix.Float(i) - 16, 2, -6}, PixelScale: 640}
			if i%3 != 0 {
				old.MinPixels = 20
			}
			if i%3 != 1 {
				old.MaxPixels = 80
			}
			next := old
			next.Eye = old.Eye.Add(matrix.Vec3{2, -4, 8})
			clear(seen)
			budget := len(idx.nodes)
			if !idx.VisitDetailChanges(f, next, old.Eye, &budget, func(j uint32) bool {
				box := idx.PlacementBounds(j)
				if seen[j] || !box.IntersectsFrustum(f) {
					t.Fatalf("duplicate or clipped placement %d in pose %d", j, i)
				}
				seen[j] = true
				return true
			}) {
				t.Fatal("a complete traversal exhausted its budget")
			}
			for j := range idx.ids {
				id := uint32(j)
				box := idx.PlacementBounds(id)
				if idx.InBand(id, old) != idx.InBand(id, next) && box.IntersectsFrustum(f) && !seen[j] {
					t.Fatalf("missed changed placement %d in pose %d", id, i)
				}
			}
		}
	}
}

func TestDetailChangesBoundsAndBudget(t *testing.T) {
	idx, err := BuildSpatiallyOrdered(1025, func(i int) Placement {
		return Placement{Center: matrix.Vec3{matrix.Float(i), 0, 0}, Extent: matrix.Vec3{3, 4, 0}}
	})
	if err != nil {
		t.Fatal(err)
	}
	band := DetailBand{Eye: matrix.Vec3{1, 0, 0}, PixelScale: 8, MinPixels: 8}
	var f geometry.Frustum
	var visited int
	visit := func(id uint32) bool {
		if id != 5 && id != 6 {
			t.Fatalf("unexpected placement %d", id)
		}
		visited++
		return true
	}
	budget := 1
	if idx.VisitDetailChanges(f, band, matrix.Vec3Zero(), &budget, visit) || budget != 0 || visited != 0 {
		t.Fatal("incorrect node budget")
	}
	budget = len(idx.nodes)
	if idx.VisitDetailChanges(f, band, matrix.Vec3Zero(), &budget, func(uint32) bool { return false }) {
		t.Fatal("ignored visitor stop")
	}
	if n := testing.AllocsPerRun(100, func() {
		budget, visited = len(idx.nodes), 0
		if !idx.VisitDetailChanges(f, band, matrix.Vec3Zero(), &budget, visit) || budget <= 0 || visited != 2 {
			t.Fatal("failed to prune distant nodes or include ambiguous thresholds")
		}
	}); n != 0 {
		t.Fatalf("%g allocations per detail query", n)
	}
	budget, visited = 1, 0
	band.Eye[0] = -100
	if !idx.VisitDetailChanges(f, band, matrix.Vec3{-101, 0, 0}, &budget, visit) || budget != 0 || visited != 0 {
		t.Fatal("root should be entirely out of band")
	}
}
