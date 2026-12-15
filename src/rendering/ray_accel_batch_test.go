package rendering

import (
	"testing"
	"unsafe"

	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

func rayBatchFixture(n int) []rayBuild {
	builds := make([]rayBuild, n)
	for i := range builds {
		p := &builds[i]
		p.blas = &rayBLAS{scratch: vk.DeviceSize(i*63 + 13)}
		p.blas.structure.handle = vk.AccelerationStructureKHR(unsafe.Pointer(new(int)))
		p.mesh = MeshId{vertexCount: uint32(i + 3), indexCount: uint32(i+1) * 3}
		p.masked = i%2 == 0
	}
	return builds
}

func TestRayBLASBatchAddresses(t *testing.T) {
	builds := rayBatchFixture(rayBLASBatchLimit + 1)
	var b rayBLASBatch
	const input = 1 << 34
	for align := uint32(1); align <= 4096; align *= 2 {
		scratch := rayScratch((1<<33)+17, align)
		n, inputSize, scratchSize := b.layout(builds, align, rayBLASBatchBytes, rayBLASBatchBytes)
		if n != rayBLASBatchLimit {
			t.Fatal("unexpected batch length", n)
		}
		var inputEnd, scratchEnd uint64 = input, scratch
		for i := range n {
			p := &builds[i]
			b.describe(i, p, input, scratch)
			info := &b.infos[i]
			if info.PGeometries != &b.geometry[i] || info.DstAccelerationStructure != p.blas.structure.handle ||
				b.pointers[i] != &b.ranges[i] || b.pointers[i].PrimitiveCount != p.mesh.indexCount/3 ||
				info.Flags != vc.BuildAccelerationStructurePreferFastTraceBitKHR ||
				(info.PGeometries.Flags&vc.GeometryOpaqueBitKHR != 0) == p.masked {
				t.Fatalf("bad descriptors for build %d", i)
			}
			v := &info.PGeometries.Geometry.Triangles
			s := info.ScratchData.DeviceAddress
			if v.VertexData.DeviceAddress != inputEnd || v.VertexData.DeviceAddress%4 != 0 ||
				v.IndexData.DeviceAddress != inputEnd+uint64(p.vertexBytes()) ||
				s%uint64(align) != 0 || s < scratchEnd || s-scratchEnd >= uint64(align) {
				t.Fatalf("misaligned or overlapping ranges for build %d, alignment %d", i, align)
			}
			inputEnd = v.IndexData.DeviceAddress + uint64(p.mesh.indexCount)*4
			scratchEnd = s + uint64(p.blas.scratch)
		}
		if inputEnd-input != uint64(inputSize) || scratchEnd-scratch != uint64(scratchSize) {
			t.Fatal("reserved bytes differ from actual build ranges")
		}
	}
}

func TestRayBLASBatchBoundaries(t *testing.T) {
	var b rayBLASBatch
	p := rayBatchFixture(5)
	_, input, scratch := b.layout(p[:2], 256, rayBLASBatchBytes, rayBLASBatchBytes)
	for _, tc := range []struct {
		input, scratch vk.DeviceSize
		count          int
	}{
		{input, scratch, 2},
		{input - 1, scratch, 1},
		{input, scratch - 1, 1},
		{rayBLASBatchBytes, rayBLASBatchBytes, len(p)},
	} {
		if n, _, _ := b.layout(p, 256, tc.input, tc.scratch); n != tc.count {
			t.Fatal(tc, n)
		}
	}
	p[2].mutable, p[2].pose, p[2].blas.built = true, new(rayPose), true
	p[3].mesh.vertexCount = uint32(rayBLASBatchBytes/rayVertexSize) + 1
	p[3].blas.scratch = rayBLASBatchBytes + 1
	for _, count := range []int{2, 1, 1, 1} {
		n, a, s := b.layout(p, 256, rayBLASBatchBytes, rayBLASBatchBytes)
		if n != count || b.input[0] != 0 || b.scratch[0] != 0 ||
			a < p[0].inputBytes() || s < p[0].blas.scratch {
			t.Fatalf("invalid split: %d, %d/%d bytes", n, a, s)
		}
		if p[0].mutable {
			b.describe(0, &p[0], 128, 256)
			if b.infos[0].Mode != vc.BuildAccelerationStructureModeUpdateKHR ||
				b.infos[0].SrcAccelerationStructure != b.infos[0].DstAccelerationStructure {
				t.Fatal("mutable refit changed")
			}
		}
		p = p[n:]
	}
	if len(p) != 0 {
		t.Fatal("deferred geometry")
	}
}

// Exercise a cold 158-mesh plan including the native command descriptors.
// The live driver test separately executes a multi-batch submission.
func planRayBatches(b *rayBLASBatch, builds []rayBuild) int {
	count := 0
	for len(builds) != 0 {
		n, _, _ := b.layout(builds, 256, rayBLASBatchBytes, rayBLASBatchBytes)
		for i := range n {
			b.describe(i, &builds[i], 1<<34, 1<<33)
		}
		builds = builds[n:]
		count++
	}
	return count
}

func TestRayBLASBatchAllocations(t *testing.T) {
	builds := rayBatchFixture(158)
	var b rayBLASBatch
	if a := testing.AllocsPerRun(50, func() {
		if n := planRayBatches(&b, builds); n != (len(builds)+rayBLASBatchLimit-1)/rayBLASBatchLimit {
			t.Fatal("unexpected number of batches", n)
		}
	}); a != 0 {
		t.Fatal("batching allocated", a)
	}
}

func BenchmarkRayBLASBatchPlanning(b *testing.B) {
	builds := rayBatchFixture(158)
	var batch rayBLASBatch
	b.ReportAllocs()
	for b.Loop() {
		planRayBatches(&batch, builds)
	}
}
