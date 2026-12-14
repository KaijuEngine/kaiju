package rendering

import (
	"slices"
	"testing"
	"unsafe"

	"kaijuengine.com/matrix"
)

func TestShadowMeshSharedBindings(t *testing.T) {
	t.Setenv("KAIJU_SHADOW_MDI", "1")
	var g GPUDevice
	g.PhysicalDevice.Features.MultiDrawIndirect = true
	g.PhysicalDevice.Features.DrawIndirectFirstInstance = true
	g.PhysicalDevice.Properties.Limits.MaxDrawIndirectCount = 16
	b := &geometryBlock{capacity: shadowBlockBytes, free: []geometrySpan{{shadowAlignment, shadowBlockBytes - shadowAlignment}}}
	p := shadowMeshPool{blocks: []*geometryBlock{b}}
	buf := make([]byte, b.capacity)
	// First a wide cut. Then check narrow indices referencing vertices
	// beyond 65535 in the block, for both welded and camera-indexed cuts.
	var layouts []shadowLayout
	for n, count := range []int{65537, 65536, 3} {
		ids := []uint32{uint32(count - 1), 0, 1}
		s := shadowStream{vertices: make([]shadowVertex, count)}
		if n != 2 {
			s.indices = slices.Clone(ids)
		}
		for i, id := range ids {
			s.vertices[id] = shadowVertex{position: matrix.Vec3{matrix.Float(n + 1), matrix.Float(i), 7}, alpha: .5, uv: matrix.Vec2{.25, .75}}
		}
		staged, l := p.reserve(&g, s, ids, count)
		if l.block != b || !l.active() || l.narrow != (n != 0) || l.offset%uintptr(shadowAlignment) != 0 {
			t.Fatalf("bad shared binding %d: %+v", n, l)
		}
		layouts = append(layouts, l)
		src := staged.layout(count)
		tmp := make([]byte, src.offset+src.bytes)
		staged.write(unsafe.Pointer(&tmp[0]), src)
		copy(buf[l.offset:l.offset+l.bytes], tmp[src.offset:])
	}
	for n, l := range layouts {
		for i := range 3 {
			index := uintptr(l.firstIndex()) + uintptr(i)
			var vertex uint32
			if l.narrow {
				vertex = uint32(*(*uint16)(unsafe.Pointer(&buf[index*2])))
			} else {
				vertex = *(*uint32)(unsafe.Pointer(&buf[index*4]))
			}
			at := (int(l.vertexOffset()) + int(vertex)) * shadowStride
			v := *(*shadowVertex)(unsafe.Pointer(&buf[at]))
			if v.position != (matrix.Vec3{matrix.Float(n + 1), matrix.Float(i), 7}) || v.alpha != .5 || v.uv != (matrix.Vec2{.25, .75}) {
				t.Fatalf("wrong shared vertex %d/%d: %+v", n, i, v)
			}
		}
	}
	// Vertex updates disable the cut, but its immutable allocation still
	// belongs to the mesh until retirement. Only then may it be reused.
	old := layouts[1]
	old.invalid = true
	if old.active() {
		t.Fatal("stale compact mesh still active")
	}
	p.release(&g, old)
	l := (shadowStream{vertices: make([]shadowVertex, 65536), indices: []uint32{0, 1, 2}}).layout(65536)
	if !p.allocate(&g, &l) || l.offset != old.offset || l.index != old.index {
		t.Fatal("range was not reclaimed intact")
	}
}

func TestShadowMeshFallback(t *testing.T) {
	t.Setenv("KAIJU_SHADOW_MDI", "1")
	var g GPUDevice
	s := shadowStream{vertices: make([]shadowVertex, 3)}
	check := func(indices []uint32) {
		t.Helper()
		out, l := g.shadowMeshes.reserve(&g, s, indices, len(s.vertices))
		if l != s.layout(3) || out.indices != nil || l.block != nil {
			t.Fatal("camera-indexed fallback changed")
		}
	}
	idx := []uint32{0, 1, 2}
	g.PhysicalDevice.Properties.Limits.MaxDrawIndirectCount = 16
	check(idx)
	g.PhysicalDevice.Features.MultiDrawIndirect = true
	check(idx)
	g.PhysicalDevice.Features.DrawIndirectFirstInstance = true
	check([]uint32{0, 1, 65536})
	t.Setenv("KAIJU_SHADOW_MDI", "0")
	check(idx)
	t.Setenv("KAIJU_SHADOW_MDI", "")
	check(idx)
}
