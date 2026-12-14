package rendering

import (
	"slices"
	"testing"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/scene_visibility"
	vk "kaijuengine.com/rendering/vulkan"
)

func TestStaticRangeCompaction(t *testing.T) {
	// Two placements with the left half outside, plus an entirely
	// clipped placement. The original section counts remain comparable.
	indices := make([]uint32, 4096*3)
	for i := len(indices) / 2; i < len(indices); i++ {
		indices[i] = 1
	}
	mesh := NewMesh("rigid", []Vertex{{Position: matrix.Vec3{-4, 0, 0}}, {Position: matrix.Vec3{4, 0, 0}}}, indices)
	models := []matrix.Mat4{matrix.Mat4Identity(), matrix.Mat4Identity(), matrix.Mat4Identity()}
	models[1][12], models[2][12] = 1, -6
	src, err := NewStaticInstanceLOD(mesh, models, geometry.AABB{Extent: matrix.Vec3{10, 10, 10}}, 0, 0)
	if err != nil || !src.EnableRangeCulling() {
		t.Fatalf("range creation: %v", err)
	}
	var device GPUPhysicalDevice
	device.Features.MultiDrawIndirect = true
	device.Properties.Limits.MaxDrawIndirectCount = 4
	if src.rangeCapacity(&device) != 0 {
		t.Fatal("missing firstInstance support")
	}
	device.Features.DrawIndirectFirstInstance = true
	if src.rangeCapacity(&device) != 3 {
		t.Fatal("expected one command per placement")
	}
	var key staticInstanceKey
	key.frustum.Planes[0].Normal[0] = 1
	key.ranged, key.direct, key.indexCount, key.detail.PixelScale = true, true, uint32(len(indices)), 720
	view := src.index.NewView()
	for _, split := range []bool{false, true} {
		batches, err := src.index.DrawBatches([]geometry.Frustum{key.frustum}, func(uint32) scene_visibility.DrawGeometry {
			return scene_visibility.DrawGeometry{IndexCount: key.indexCount}
		}, 32)
		if err != nil {
			t.Fatal(err)
		}
		for b := range batches {
			b.PackSourceTail(16)
			if split {
				b.SplitStaticTail()
			}
			ch := staticInstanceChunk{scratch: make([]vk.DrawIndexedIndirectCommand, 3)}
			f := staticInstanceFrame{chunk: &ch, batch: b, draws: make([]vk.DrawIndexedIndirectCommand, 0, 3)}
			f.update(key, nil)
			allocs := testing.AllocsPerRun(100, func() {
				f.compactCPU(src, view.Cull(key.frustum), scene_visibility.Result{}, 0, int(b.Words[9]))
			})
			if allocs != 0 || len(f.draws) != 2 || f.clipped != 8192 || b.Words[b.CommandOffset(0)+1] != 3 {
				t.Fatalf("split %v: %g allocations, %d skipped, draws %+v", split, allocs, f.clipped, f.draws)
			}
			for _, cmd := range f.draws {
				at := b.InstanceOffset(0) + cmd.FirstInstance*b.Words[9]
				if b.Words[at+12] == floatWord(-6) || cmd.FirstIndex != 6144 || cmd.IndexCount != 6144 || cmd.InstanceCount != 1 {
					t.Fatalf("wrong compacted draw %+v", cmd)
				}
			}
		}
	}
}

func TestStaticRangesOrderedCommands(t *testing.T) {
	// Six full leaves and a final single triangle, with two gaps.
	positions := []matrix.Float{1, 2, -1, 3, 4, -2, 5}
	verts := make([]Vertex, len(positions))
	indices := make([]uint32, 6*staticRangeIndices+3)
	for i, x := range positions {
		verts[i].Position[0] = x
	}
	for i := range indices {
		indices[i] = uint32(i / staticRangeIndices)
	}
	r := newStaticRanges(verts, indices)
	if r == nil || r.maxCommands() != 4 {
		t.Fatal("invalid tree or command bound")
	}
	clear(verts)
	clear(indices)
	model := matrix.Mat4Identity()
	var f geometry.Frustum
	f.Planes[0].Normal[0] = 1
	dst := make([]vk.DrawIndexedIndirectCommand, 1, 1+r.maxCommands())
	dst[0] = vk.DrawIndexedIndirectCommand{IndexCount: 3, InstanceCount: 1}
	want := []vk.DrawIndexedIndirectCommand{
		dst[0],
		{FirstIndex: 0, IndexCount: 2 * staticRangeIndices, FirstInstance: 7, InstanceCount: 1},
		{FirstIndex: 3 * staticRangeIndices, IndexCount: 2 * staticRangeIndices, FirstInstance: 7, InstanceCount: 1},
		{FirstIndex: 6 * staticRangeIndices, IndexCount: 3, FirstInstance: 7, InstanceCount: 1},
	}
	got := r.appendVisible(dst, model, f, 7, 0)
	if !slices.Equal(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	if n := testing.AllocsPerRun(100, func() {
		got = r.appendVisible(dst, model, f, 7, 0)
	}); n != 0 {
		t.Fatalf("allocated %g times per placement", n)
	}
	// With only two slots for the placement the final gap is drawn.
	got = r.appendVisible(dst[:1:3], model, f, 7, 0)
	want[2].IndexCount = 3*staticRangeIndices + 3
	if !slices.Equal(got, want[:3]) {
		t.Fatalf("bad bounded output %+v", got)
	}
	got = r.appendVisible(dst, model, geometry.Frustum{}, 8, 0)
	if len(got) != 2 || got[1].FirstInstance != 8 || got[1].IndexCount != uint32(len(indices)) {
		t.Fatalf("expected one full draw, got %+v", got)
	}
	model[12] = -10
	if got = r.appendVisible(dst, model, f, 8, 0); len(got) != 1 {
		t.Fatalf("drew fully clipped placement %+v", got)
	}
}

func TestStaticRangesWorldGuard(t *testing.T) {
	verts := []Vertex{{Position: matrix.Vec3{2, 1, 0}}, {Position: matrix.Vec3{2, 2, 0}}, {Position: matrix.Vec3{3, 1, 0}}}
	r := newStaticRanges(verts, []uint32{0, 1, 2})
	var f geometry.Frustum
	// Non-unit world plane y >= 10. The reflected and sheared model maps
	// y' = -2x - y + 14.875, placing the nearest vertex at y = 9.875.
	f.Planes[2] = geometry.Plane{Normal: matrix.Vec3{0, 4, 0}, Dot: -40}
	model := matrix.Mat4{0, -2, 0, 0, -1, -1, 0, 0, 0, 0, 3, 0, 0, 14.875, 0, 1}
	dst := make([]vk.DrawIndexedIndirectCommand, 0, 1)
	if len(r.appendVisible(dst, model, f, 0, .1)) != 0 {
		t.Fatal("outside triangle survived small guard")
	}
	if len(r.appendVisible(dst, model, f, 0, .125)) != 1 {
		t.Fatal("removed triangle touching expanded plane")
	}
	model[13] = 15
	if len(r.appendVisible(dst, model, f, 0, 0)) != 1 {
		t.Fatal("removed triangle touching frustum")
	}
	model[13], model[3] = 0, 1
	if len(r.appendVisible(dst, model, f, 0, 0)) != 1 {
		t.Fatal("applied affine culling to a projective model")
	}
}

// Compare against a direct world-space test for every triangle, independent
// of the hierarchy and plane transformation. Include triangles straddling
// opposite planes with no vertex inside the viewing volume.
func TestStaticRangesConservative(t *testing.T) {
	const leaves = 31
	verts := make([]Vertex, 3*leaves)
	indices := make([]uint32, staticRangeIndices*leaves)
	for i := range leaves {
		x, y := matrix.Float(i*7%leaves)-15, matrix.Float(i*3%11)-5
		verts[i*3].Position = matrix.Vec3{x - 2, y, -1}
		verts[i*3+1].Position = matrix.Vec3{x + 2, y, 1}
		verts[i*3+2].Position = matrix.Vec3{x, y + 2, 0}
	}
	for i := range indices {
		indices[i] = uint32(3*(i/staticRangeIndices) + i%3)
	}
	r := newStaticRanges(verts, indices)
	dst := make([]vk.DrawIndexedIndirectCommand, 0, r.maxCommands())
	var f geometry.Frustum
	f.ExtractPlanes(matrix.Mat4Identity())
	model := matrix.Mat4{1, -.25, 0, 0, -.4, .5, -.3, 0, 0, .25, 2, 0, 0, 0, 0, 1}
	visited := 0
	for i := range 41 {
		model[12] = matrix.Float(i) - 20
		for _, capacity := range []int{1, r.maxCommands()} {
			got := r.appendVisible(dst[:0:capacity], model, f, 12, 0)
			for j := range leaves {
				var points [3]matrix.Vec3
				for k := range points {
					points[k] = model.TransformPoint(verts[3*j+k].Position)
				}
				visible := true
				for _, p := range f.Planes {
					if max(p.Normal.Dot(points[0]), p.Normal.Dot(points[1]), p.Normal.Dot(points[2]))+p.Dot < 0 {
						visible = false
						break
					}
				}
				if !visible {
					continue
				}
				visited++
				first := uint32(j * staticRangeIndices)
				if !slices.ContainsFunc(got, func(c vk.DrawIndexedIndirectCommand) bool {
					return c.FirstIndex <= first && c.FirstIndex+c.IndexCount >= first+staticRangeIndices
				}) {
					t.Fatalf("pose %d removed potentially visible leaf %d with %d slots", i, j, capacity)
				}
			}
		}
	}
	if visited == 0 {
		t.Fatal("test did not exercise visible leaves")
	}
}

func TestStaticRangesInvalidSource(t *testing.T) {
	verts := []Vertex{{}, {Position: matrix.Vec3{matrix.NaN(), 0, 0}}}
	for _, indices := range [][]uint32{nil, {0, 0}, {0, 1, 0}, {0, 0, 2}} {
		if newStaticRanges(verts, indices) != nil {
			t.Fatalf("accepted invalid source %v", indices)
		}
	}
}
