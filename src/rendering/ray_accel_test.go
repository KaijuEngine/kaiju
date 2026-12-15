/******************************************************************************
 * MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)
 ******************************************************************************/

package rendering

import (
	"testing"
	"unsafe"

	"kaijuengine.com/matrix"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

func TestRayPlacementAffine(t *testing.T) {
	m := matrix.Mat4{0, 2, 0, 0, -1, 0, 0, 0, 0, 0, 3, 0, 4, -5, 6, 1}
	p := rayPlacement(m, 0x1234567800000000)
	if got, want := p.Transform, ([3][4]float32{{0, -1, 0, 4}, {2, 0, 0, -5}, {0, 0, 3, 6}}); got != want {
		t.Fatalf("affine matrix = %v want %v", got, want)
	}
	if p.AccelerationStructureReference != 0x1234567800000000 ||
		p.InstanceCustomIndexAndMask != 0xff000000 ||
		p.InstanceShaderBindingTableRecordOffsetAndFlags != vc.GeometryInstanceTriangleFacingCullDisableBitKHR<<24 ||
		rayInstanceSize != 64 {
		t.Fatalf("invalid packed instance %+v, size %d", p, rayInstanceSize)
	}
}

func TestRayScratchAlignedInBounds(t *testing.T) {
	for alignment := uint32(1); alignment <= 4096; alignment *= 2 {
		for offset := uint64(0); offset < uint64(alignment); offset++ {
			base := uint64(1<<48) + offset
			start := rayScratch(base, alignment)
			if start < base || start-base >= uint64(alignment) || start%uint64(alignment) != 0 {
				t.Fatalf("address %#x alignment %d -> %#x", base, alignment, start)
			}
		}
	}
}

func TestRayTriangleGeometry(t *testing.T) {
	b := rayBuild{mesh: MeshId{vertexCount: 8, indexCount: 36}}
	info := b.info(0x100000000)
	tri := info.PGeometries.Geometry.Triangles
	if info.Type != vc.AccelerationStructureTypeBottomLevelKHR || info.GeometryCount != 1 ||
		info.PGeometries.GeometryType != vc.GeometryTypeTrianglesKHR || info.PGeometries.Flags != vc.GeometryOpaqueBitKHR ||
		tri.VertexStride != vk.DeviceSize(unsafe.Sizeof(Vertex{})) || tri.VertexFormat != vc.FormatR32g32b32Sfloat ||
		tri.VertexData.DeviceAddress != 0x100000000 || tri.MaxVertex != 7 || tri.IndexType != vc.IndexTypeUint32 ||
		tri.IndexData.DeviceAddress != 0x100000000+8*uint64(tri.VertexStride) || b.inputBytes() != 8*tri.VertexStride+36*4 {
		t.Fatalf("incorrect BLAS inputs %+v, %d bytes", tri, b.inputBytes())
	}
}

// Preseed a fence-cleared slot with an unchanged scene. Its dummy handles
// must never be dereferenced: reuse must not issue a single Vulkan command.
func cachedRayScene(n int) (*GPUDevice, *rayAccel, []rayInstance) {
	g := &GPUDevice{}
	g.LogicalDevice.rayLimits = &rayQueryLimits{MaxInstanceCount: 1 << 20, MaxPrimitiveCount: 1 << 20, MinAccelerationStructureScratchOffsetAlignment: 256}
	m := &Mesh{MeshId: MeshId{vertexCount: 3, indexCount: 3}}
	m.MeshId.vertexBuffer.Handle = unsafe.Pointer(new(int))
	m.MeshId.indexBuffer.Handle = unsafe.Pointer(new(int))
	const address = 0x100000000
	key := rayMeshKey{m, vk.Buffer(m.MeshId.vertexBuffer.Handle), vk.Buffer(m.MeshId.indexBuffer.Handle), m.rayRevision()}
	s := &rayAccel{cache: map[rayMeshKey]*rayBLAS{key: {address: address, built: true, slots: 1}}, packed: make([]vk.AccelerationStructureInstanceKHR, 0, n)}
	s.frames[0].top.handle = vk.AccelerationStructureKHR(unsafe.Pointer(new(int)))
	items := make([]rayInstance, n)
	for i := range items {
		model := matrix.Mat4Identity()
		model[12] = matrix.Float(i)
		items[i] = rayInstance{mesh: m, model: model}
		s.frames[0].previous = append(s.frames[0].previous, rayPlacement(model, address))
	}
	return g, s, items
}

func TestRayAccelerationCachedFrame(t *testing.T) {
	g, s, instances := cachedRayScene(64)
	if got := testing.AllocsPerRun(100, func() {
		handle, err := s.build(g, nil, 0, instances)
		if err != nil || handle == nil || handle != s.frames[0].top.handle {
			t.Fatalf("reuse failed %p, %v", handle, err)
		}
	}); got != 0 {
		t.Fatalf("cached allocations %f", got)
	}
	if s.stats != (rayAccelStats{Instances: 64, BLASCount: 1}) {
		t.Fatalf("cached frame stats %+v", s.stats)
	}
}

func TestRayAccelerationSlotRetirement(t *testing.T) {
	g, s, items := cachedRayScene(3)
	s.beginSlot(maxFramesInFlight - 1)
	if _, _, err := s.collect(g, maxFramesInFlight-1, items, g.LogicalDevice.RayTracingLimits()); err != nil {
		t.Fatal(err)
	}
	if len(s.pending) != 0 || s.stats.BLASCount != 1 {
		t.Fatal("second slot failed to reuse mesh")
	}
	s.beginSlot(0)
	s.retire(nil)
	if len(s.cache) != 1 {
		t.Fatal("freed mesh before final fence")
	}
	s.beginSlot(maxFramesInFlight - 1)
	s.retire(nil)
	if len(s.cache) != 0 {
		t.Fatal("retained mesh after final fence")
	}
}

func TestRayAccelerationChanges(t *testing.T) {
	g, s, items := cachedRayScene(5)
	items[1].model[13] = 3
	s.beginSlot(0)
	if _, _, err := s.collect(g, 0, items, g.LogicalDevice.RayTracingLimits()); err != nil {
		t.Fatal(err)
	}
	if len(s.pending) != 0 || s.packed[1].Transform[1][3] != 3 || s.packed[1] == s.frames[0].previous[1] {
		t.Fatal("moving instance did not change independently of BLAS")
	}
	f := &s.frames[0]
	f.input.size = vk.DeviceSize(len(items)) * rayInstanceSize
	top, err := f.prepareTop(g, s.packed, 256)
	if err != nil || top.Mode != vc.BuildAccelerationStructureModeUpdateKHR || top.SrcAccelerationStructure != f.top.handle {
		t.Fatalf("expected refit %+v, %v", top, err)
	}
	if f.canRefit(s.packed[:len(s.packed)-1]) {
		t.Fatal("refit with changed count")
	}
	s.packed[1].AccelerationStructureReference++
	if f.canRefit(s.packed) {
		t.Fatal("refit with a retired BLAS reference")
	}
}

func TestRayAccelerationLimitsAndInvalidInput(t *testing.T) {
	g, s, items := cachedRayScene(4)
	g.LogicalDevice.rayLimits.MaxInstanceCount = 3
	if handle, err := s.build(g, nil, 0, items); err == nil || handle != nil {
		t.Fatal("missing instance overflow fallback")
	}
	if len(s.frames[0].previous) != 0 {
		t.Fatal("failed slot left stale cached instances")
	}
	g.LogicalDevice.rayLimits.MaxPrimitiveCount = 0
	if handle, err := s.build(g, nil, 0, items[:1]); err == nil || handle != nil {
		t.Fatal("missing primitive overflow fallback")
	}
	items[0].mesh.dynamic = true
	items[1].mesh = nil
	items[2].mesh = &Mesh{}
	if handle, err := s.build(g, nil, 0, items[:3]); err != nil || handle != nil || s.stats.Instances != 0 {
		t.Fatal("invalid geometry accepted")
	}
}

func BenchmarkRayAccelerationCached(b *testing.B) {
	g, s, items := cachedRayScene(10000)
	b.ReportAllocs()
	for b.Loop() {
		if handle, err := s.build(g, nil, 0, items); err != nil || handle == nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkRayAccelerationRigidMotion(b *testing.B) {
	g, s, items := cachedRayScene(10000)
	limits := g.LogicalDevice.RayTracingLimits()
	b.ReportAllocs()
	for b.Loop() {
		items[0].model[12]++
		s.beginSlot(0)
		if _, _, err := s.collect(g, 0, items, limits); err != nil {
			b.Fatal(err)
		}
	}
}
