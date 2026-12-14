package scene_visibility

import (
	"math/bits"
	"os"
	"testing"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/offscreen"
)

// At distance 5 and 10 the projected radii are exactly 8 and 4 pixels.
// Include the camera center and both sides of each boundary in one leaf.
func detailFixture(t *testing.T) (*Index, []DetailBand, []uint32) {
	t.Helper()
	eye := matrix.Vec3{7, 11, -23}
	placements := make([]Placement, 7)
	for i, d := range []matrix.Float{0, 4, 5, 6, 9, 10, 11} {
		placements[i] = Placement{Center: eye.Add(matrix.Vec3{0, 0, d}), Extent: matrix.Vec3{3, 4, 0}}
	}
	idx, err := Build(placements)
	if err != nil {
		t.Fatal(err)
	}
	bands := []DetailBand{
		{Eye: eye, PixelScale: 8, MinPixels: 8},
		{Eye: eye, PixelScale: 8, MinPixels: 4, MaxPixels: 8},
		{Eye: eye, PixelScale: 8, MaxPixels: 4},
	}
	return idx, bands, []uint32{0b0000111, 0b0111000, 0b1000000}
}

func TestDetailBandBoundaries(t *testing.T) {
	idx, bands, want := detailFixture(t)
	for j, id := range idx.PlacementIDs() {
		hits := 0
		for i, d := range bands {
			selected := idx.InBand(uint32(j), d)
			if selected != (want[i]&(1<<id) != 0) {
				t.Fatalf("placement %d in band %d = %t", id, i, selected)
			}
			if selected {
				hits++
			}
		}
		if hits != 1 || !idx.InBand(uint32(j), DetailBand{}) {
			t.Fatalf("placement %d covered by %d bands", id, hits)
		}
	}
	batches, err := idx.DrawBatches(make([]geometry.Frustum, len(bands)), testDraw, 0)
	if err != nil {
		t.Fatal(err)
	}
	for b := range batches {
		if n := testing.AllocsPerRun(100, func() {
			for i, d := range bands {
				b.PrepareDetail(i, geometry.Frustum{}, d)
			}
		}); n != 0 {
			t.Fatalf("%g allocations preparing detail bands", n)
		}
	}
}

func TestDetailBandsVulkan(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") != "1" {
		t.Skip("set KAIJU_TEST_VULKAN=1 for a live compute test")
	}
	shader, err := os.ReadFile("../../editor/editor_embedded_content/editor_content/renderer/spv/scene_cells.comp.spv")
	if err != nil {
		t.Fatal(err)
	}
	idx, bands, want := detailFixture(t)
	poses := make([]geometry.Frustum, len(bands))
	batches, err := idx.DrawBatches(poses, testDraw, 0)
	if err != nil {
		t.Fatal(err)
	}
	for b := range batches {
		// Reuse the same dispatch slots with a clipping plane, then fall back to
		// unfiltered visibility to catch stale bands and command counters.
		for pass := range 3 {
			for i, d := range bands {
				if pass == 1 {
					poses[i].Planes[0].Normal = matrix.Vec3{0, 0, 1}
					poses[i].Planes[0].Dot = -(d.Eye[2] + 6)
					b.PrepareDetail(i, poses[i], d)
				} else if pass == 2 {
					b.Prepare(i, geometry.Frustum{})
				} else {
					b.PrepareDetail(i, poses[i], d)
				}
			}
			if err := offscreen.Run(shader, b.Words, b.GroupsX, b.GroupsY); err != nil {
				t.Fatal(err)
			}
			var union uint32
			all := uint32(1<<len(idx.PlacementIDs())) - 1
			if pass == 1 {
				all &^= 0b111
			}
			for i, expected := range want {
				expected &= all
				if pass == 2 {
					expected = all
				}
				mask := b.Masks(i)[0]
				n := b.Words[b.CommandOffset(i)+1]
				if mask != expected || int(n) != bits.OnesCount32(expected) || (pass != 2 && union&mask != 0) {
					t.Fatalf("pass %d band %d: mask %07b count %d, expected %07b", pass, i, mask, n, expected)
				}
				union |= mask
				start := b.InstanceOffset(i)
				var ids uint32
				for _, id := range b.Words[start : start+n] {
					ids |= 1 << id
				}
				if ids != expected {
					t.Fatalf("pass %d band %d: compacted %07b, expected %07b", pass, i, ids, expected)
				}
			}
			if union != all {
				t.Fatalf("pass %d coverage %07b, expected %07b", pass, union, all)
			}
		}
	}
}
