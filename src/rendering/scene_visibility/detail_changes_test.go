package scene_visibility

import (
	"slices"
	"testing"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
)

func TestOrderedDetailLeafMatchesPlacementTests(t *testing.T) {
	// The final leaf is partial and the subtrees have unequal sizes.
	idx, err := BuildSpatiallyOrdered(1025, func(i int) Placement {
		return Placement{Center: matrix.Vec3{matrix.Float(i), 0, 0}, Extent: matrix.Vec3{matrix.Float(1 + i%3), 1, 0}}
	})
	if err != nil {
		t.Fatal(err)
	}
	var f geometry.Frustum
	batches, err := idx.DrawBatches([]geometry.Frustum{f}, testDraw, 32)
	if err != nil {
		t.Fatal(err)
	}
	ref := *idx
	ref.radii = nil
	var offset uint32
	for batch := range batches {
		for leaf := range batch.Cells {
			for _, band := range []DetailBand{
				{Eye: matrix.Vec3{100, 0, 0}, PixelScale: 640, MinPixels: 4},
				{Eye: matrix.Vec3{400, 0, 0}, PixelScale: 640, MaxPixels: 10},
				{Eye: matrix.Vec3{960, 0, 0}, PixelScale: 640, MinPixels: 1, MaxPixels: 6},
			} {
				var got, want []uint32
				idx.VisitDetailLeaf(batch, offset, uint32(leaf), f, band, func(id uint32) bool { got = append(got, id); return true })
				ref.VisitDetailLeaf(batch, offset, uint32(leaf), f, band, func(id uint32) bool { want = append(want, id); return true })
				if !slices.Equal(got, want) {
					t.Fatalf("leaf %d band %+v got %v, want %v", leaf, band, got, want)
				}
			}
		}
		offset += batch.PlacementCount()
	}
	if offset != 1025 {
		t.Fatalf("covered %d placements", offset)
	}
}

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
