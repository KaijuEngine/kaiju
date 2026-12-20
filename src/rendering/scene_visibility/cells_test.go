package scene_visibility

import (
	"os"
	"slices"
	"testing"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/offscreen"
)

func testDraw(p uint32) DrawGeometry {
	return DrawGeometry{IndexCount: 3 + p*3, FirstIndex: p * 6, VertexOffset: -int32(p)}
}

func TestSplitStaticTail(t *testing.T) {
	idx, err := Build(make([]Placement, 100))
	if err != nil {
		t.Fatal(err)
	}
	for _, stride := range []uint32{29, 32, 64} {
		batches, err := idx.DrawBatches([]geometry.Frustum{{}}, testDraw, stride)
		if err != nil {
			t.Fatal(err)
		}
		for b := range batches {
			b.PackSourceTail(stride - 16)
			end := b.InstanceOffset(1)
			ids := slices.Clone(b.PlacementIDs())
			b.SplitStaticTail()
			if !slices.Equal(ids, b.PlacementIDs()) || b.InstanceOffset(0)%16 != 0 {
				t.Fatal("corrupt placement remap or misaligned matrix stream")
			}
			if len(b.SharedTail()) != 0 || len(b.Records()) != 1600 || uint32(len(b.Words)) != b.InstanceOffset(1) ||
				b.InstanceOffset(1)-b.InstanceOffset(0) != 1600 || (stride-16)*100-(end-b.InstanceOffset(1)) > 15 {
				t.Fatal("expected only model matrices in source and compacted streams")
			}
			// Resident batches retain just this header in each fenced slot.
			b.Words = b.Words[:b.Words[1]]
			tail := []uint32{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13}
			reserved := b.Words[1] - 16
			b.Words[reserved] = 88
			b.Words[b.RejectionOffset(0)] = 99
			if allocs := testing.AllocsPerRun(100, func() { b.WriteStaticTail(tail) }); allocs != 0 {
				t.Fatalf("%g allocs updating static material", allocs)
			}
			if b.Words[b.RejectionOffset(0)] != 99 || b.Words[reserved] != 88 {
				t.Fatal("material overwrote counters or alternate planes")
			}
			b.Prepare(0, geometry.Frustum{})
			at := b.StaticTailOffset()
			if !slices.Equal(b.Words[at:at+13], tail) {
				t.Fatal("camera update corrupted the shared material")
			}
		}
	}
}

func TestPersistentInstanceHeader(t *testing.T) {
	for _, count := range []int{1, 4096} {
		idx, err := Build(make([]Placement, count))
		if err != nil {
			t.Fatal(err)
		}
		batches, err := idx.DrawBatches([]geometry.Frustum{{}}, testDraw, 24)
		if err != nil {
			t.Fatal(err)
		}
		for b := range batches {
			b.PackSourceTail(8)
			if b.Words[1] != headerWords+cameraWords+commandWords+1+24 {
				t.Fatalf("staging header grew with placement count: %d", b.Words[1])
			}
			b.Words = b.Words[:b.Words[1]]
			b.Words[b.CommandOffset(0)+1] = uint32(count)
			b.Words[b.RejectionOffset(0)] = 12
			b.SharedTail()[0] = 42
			b.Prepare(0, geometry.Frustum{})
			if b.Words[b.CommandOffset(0)] != 3 || b.Words[b.CommandOffset(0)+1] != 0 ||
				b.Words[b.RejectionOffset(0)] != 0 || b.SharedTail()[0] != 42 {
				t.Fatal("command or counter overlaps the camera or material")
			}
		}
	}
}

func TestCompactPlacementValidation(t *testing.T) {
	placements := []Placement{{Prototype: 7}, {Prototype: 3}, {Disabled: true}, {Prototype: 7}, {Prototype: 3}}
	idx, err := Build(placements)
	if err != nil {
		t.Fatal(err)
	}
	poses := []geometry.Frustum{{}, {}}
	if _, err := idx.DrawBatches(poses, nil, 0); err == nil {
		t.Fatal("missing geometry callback accepted")
	}
	if _, err := idx.DrawBatches(poses, testDraw, ^uint32(0)); err == nil {
		t.Fatal("invalid stride accepted")
	}
	batches, err := idx.DrawBatches(poses, testDraw, 0)
	if err != nil {
		t.Fatal(err)
	}
	view := idx.NewView()
	ref := view.Cull(poses[0])
	scratch := make([]uint32, len(placements))
	for b := range batches {
		if b.DrawCount() != 2 || !slices.Equal(b.PlacementIDs(), []uint32{1, 4, 0, 3}) {
			t.Fatal("incorrect draw reservation")
		}
		at := b.CommandOffset(0)
		output := b.Words[b.InstanceOffset(0):b.InstanceOffset(1)]
		copy(output, []uint32{4, 1, 3, 0})
		copy(b.Masks(0), []uint32{3, 3})
		b.Words[at+1], b.Words[at+6] = 2, 2
		if n, d, err := b.CompareIDs(0, ref, idx.PlacementIDs(), scratch); err != nil || n != 4 || d != 2 {
			t.Fatalf("unordered survivors: %d %d %v", n, d, err)
		}
		reject := func() {
			t.Helper()
			clear(scratch)
			if _, _, err := b.CompareIDs(0, ref, idx.PlacementIDs(), scratch); err == nil {
				t.Fatal("accepted invalid indirect draw")
			}
		}
		output[0], output[2] = output[2], output[0]
		reject() // Wrong prototype.
		output[0], output[2] = 1, 3
		reject() // Duplicate.
		output[0] = 4
		b.Words[at+1] = 3
		reject() // Exceeds reserved capacity.
		b.Words[at+1] = 1
		reject() // Missing placement.
		b.Words[b.CommandOffset(1)+1] = 2
		if n := testing.AllocsPerRun(100, func() { b.Prepare(0, poses[0]) }); n != 0 {
			t.Fatalf("%g allocs/prepare", n)
		}
		if b.Words[at+1] != 0 || b.Words[at+6] != 0 || b.Words[b.CommandOffset(1)+1] != 2 {
			t.Fatal("prepare reset wrong commands")
		}
	}
}

func TestSplitMatricesVulkan(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") != "1" {
		t.Skip("set KAIJU_TEST_VULKAN=1 for a live compute test")
	}
	shader, err := os.ReadFile("../../editor/editor_embedded_content/editor_content/renderer/spv/scene_cells.comp.spv")
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []int{1, 32, 257} {
		src := make([]Placement, n)
		for i := range src {
			src[i].Center[0] = matrix.Float(i)
		}
		idx, err := Build(src)
		if err != nil {
			t.Fatal(err)
		}
		batches, err := idx.DrawBatches([]geometry.Frustum{{}}, testDraw, 32)
		if err != nil {
			t.Fatal(err)
		}
		for b := range batches {
			b.PackSourceTail(16)
			b.SplitStaticTail()
			b.WriteStaticTail([]uint32{777})
			for i, id := range b.PlacementIDs() {
				for j := range 16 {
					b.Records()[16*i+j] = 16*id + uint32(j)
				}
			}
			for _, cut := range []int{0, n / 2, n - 1, n} {
				var f geometry.Frustum
				f.Planes[0].Normal[0], f.Planes[0].Dot = 1, -matrix.Float(cut)
				b.Prepare(0, f)
				if err := offscreen.Run(shader, b.Words, b.GroupsX, b.GroupsY); err != nil {
					t.Fatal(err)
				}
				if b.Words[b.StaticTailOffset()] != 777 || int(b.Words[b.CommandOffset(0)+1]) != n-cut {
					t.Fatal("incorrect material or visible count")
				}
				seen := make([]bool, n)
				for i := range n - cut {
					at := b.InstanceOffset(0) + uint32(16*i)
					id := b.Words[at] / 16
					if int(id) < cut || int(id) >= n || seen[id] {
						t.Fatalf("invalid placement %d", id)
					}
					seen[id] = true
					for j := range uint32(16) {
						if b.Words[at+j] != id*16+j {
							t.Fatalf("matrix %d corrupted at %d", id, j)
						}
					}
				}
			}
		}
	}
}

func TestCompactDrawsVulkan(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") != "1" {
		t.Skip("set KAIJU_TEST_VULKAN=1 for a live compute test")
	}
	shader, err := os.ReadFile("../../editor/editor_embedded_content/editor_content/renderer/spv/scene_cells.comp.spv")
	if err != nil {
		t.Fatal(err)
	}
	src, idx, poses := fixture(t)
	poses[0] = geometry.Frustum{} // Include fully visible leaves.
	poses[1].Planes[0].Normal = matrix.Vec3{}
	poses[1].Planes[0].Dot = -1 // All hidden.
	view := idx.NewView()
	scratch := make([]uint32, len(src))
	for _, stride := range []uint32{0, 4, 16, 32} {
		batches, err := idx.DrawBatches(poses, testDraw, stride)
		if err != nil {
			t.Fatal(err)
		}
		for b := range batches {
			if stride != 0 {
				inputStride := stride
				if stride == 32 {
					b.PackSourceTail(stride - 2)
					inputStride = 2
				} else if stride != 16 {
					b.SetSharedTail(2)
				}
				for i, id := range b.PlacementIDs() {
					record := b.Records()[uint32(i)*inputStride:]
					for j := range inputStride {
						record[j] = id + j*7
					}
				}
			}
			for pass := range 2 {
				if stride != 0 {
					copy(b.SharedTail(), []uint32{1000 + uint32(pass), 2000})
				}
				for i := range poses {
					b.Prepare(i, poses[(i+pass)%len(poses)])
				}
				x := b.GroupsX
				if pass == 1 && stride > 0 {
					x = uint32((len(b.Cells) + 63) / 64)
				}
				if err := offscreen.Run(shader, b.Words, x, b.GroupsY); err != nil {
					t.Fatal(err)
				}
				for i := range poses {
					ref := view.Cull(poses[(i+pass)%len(poses)])
					if stride == 0 {
						if _, _, err := b.CompareIDs(i, ref, idx.PlacementIDs(), scratch); err != nil {
							t.Fatal(err)
						}
						continue
					}
					want, err := b.Compare(i, ref)
					if err != nil {
						t.Fatal(err)
					}
					for _, r := range ref.Ranges {
						for _, id := range idx.PlacementIDs()[r.First : r.First+r.Count] {
							scratch[id] = 1
						}
					}
					for j, draw := range b.Draws {
						cmd := b.Words[b.CommandOffset(i)+commandWords*uint32(j):]
						if cmd[1] > draw.Capacity || cmd[4] != draw.FirstInstance {
							t.Fatal("invalid command")
						}
						first := b.InstanceOffset(i) + cmd[4]*stride
						for k := range cmd[1] {
							record := b.Words[first+k*stride : first+(k+1)*stride]
							id := record[0]
							// Split matrices copy all 16 words, including across
							// sparse leaves and nonzero per-pose draw offsets.
							body := stride - uint32(len(b.SharedTail()))
							if int(id) >= len(src) || src[id].Prototype != draw.Prototype || scratch[id] != 1 || !slices.Equal(record[body:], b.SharedTail()) {
								t.Fatalf("unexpected instance %v in draw %v", record, draw)
							}
							for j := range body {
								if record[j] != id+j*7 {
									t.Fatalf("stride %d instance %d corrupted at word %d", stride, id, j)
								}
							}
							scratch[id] = 0
							want--
						}
					}
					if want != 0 {
						t.Fatalf("missing %d records", want)
					}
				}
			}
		}
	}
}

func TestCellMasks(t *testing.T) {
	// A 32-bit full cell and a partial cell touch a single range.
	idx, err := Build(make([]Placement, 63))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = idx.CellBatches(nil); err == nil {
		t.Fatal("accepted empty camera list")
	}
	batches, err := idx.CellBatches([]geometry.Frustum{{}, {}})
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for b := range batches {
		if b.GroupsX != 1 || b.GroupsY != 2 || len(b.Cells) != 2 {
			t.Fatal("unexpected dispatch size")
		}
		for i, c := range b.Cells {
			if c.First != uint32(n) || c.Count > leafSize || c.Count == 0 {
				t.Fatalf("invalid cell %v", c)
			}
			b.Masks(0)[i] = ^uint32(0) >> (32 - c.Count)
			n += int(c.Count)
		}
		ref := idx.NewView().Cull(geometry.Frustum{})
		if visible, err := b.Compare(0, ref); err != nil || visible != 63 {
			t.Fatalf("all visible: %d, %v", visible, err)
		}
		if visible, err := b.Compare(1, Result{}); err != nil || visible != 0 {
			t.Fatal("camera output masks overlapped")
		}
		b.Masks(0)[0] ^= 1
		if _, err := b.Compare(0, ref); err == nil {
			t.Fatal("did not detect incorrect membership")
		}
	}
	if n != 63 {
		t.Fatalf("packed %d of 63 placements", n)
	}
}

func TestCellDispatchVulkan(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") != "1" {
		t.Skip("set KAIJU_TEST_VULKAN=1 for a live compute test")
	}
	shader, err := os.ReadFile("../../editor/editor_embedded_content/editor_content/renderer/spv/scene_cells.comp.spv")
	if err != nil {
		t.Fatal(err)
	}
	_, idx, poses := fixture(t)
	batches, err := idx.CellBatches(poses)
	if err != nil {
		t.Fatal(err)
	}
	v := idx.NewView()
	for b := range batches {
		if err := offscreen.Run(shader, b.Words, b.GroupsX, b.GroupsY); err != nil {
			t.Fatal(err)
		}
		for i, f := range poses {
			if _, err := b.Compare(i, v.Cull(f)); err != nil {
				t.Fatal(err)
			}
		}
	}
}
