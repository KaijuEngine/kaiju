//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"math"
	"slices"
	"testing"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/internal/d3d12"
	"kaijuengine.com/rendering/textures"
)

func directRayFixture() *Mesh {
	m := &Mesh{}
	m.MeshId = MeshId{native: &directMesh{Mesh: new(d3d12.Mesh)}, vertexCount: 4, indexCount: 6}
	return m
}

func TestDirectRayMaterials(t *testing.T) {
	v := d3d12.Vertex{}
	if unsafe.Sizeof(v) != 27*4 || unsafe.Offsetof(v.Position) != 0 || unsafe.Offsetof(v.UV) != 3*4 ||
		unsafe.Offsetof(v.Color) != 5*4 || unsafe.Offsetof(v.Normal) != 9*4 ||
		unsafe.Offsetof(v.JointIds) != 16*4 || unsafe.Offsetof(v.JointWeights) != 20*4 {
		t.Fatal("DXR vertex stream no longer matches ray_material.glsl")
	}
	_, material, factors := rayMaterialFixture()
	a := rayInstance{mesh: directRayFixture(), material: raySource(material, factors)}
	b := rayInstance{mesh: directRayFixture(), material: a.material, pose: &rayPose{world: []matrix.Mat4{matrix.Mat4Identity()}}}
	b.mesh.dynamic = true
	instances := []rayInstance{a, {}, a, b}
	var h directRayHits
	count, keep, texels := h.pack(instances)
	m := &h.materials
	if count != 3 || m.count != 2 || len(h.updates) != 2 || keep != 0 || texels != 0 ||
		!slices.Equal(m.records[:4], []uint32{4, 4, 20, 0}) || m.records[4] != 0 || m.records[6] != 108 ||
		m.records[20] != 114 || m.records[22] != 222 || m.records[34] != 1 || len(m.records) != 52 || len(m.atlas) != 4 {
		t.Fatalf("wrong instance or mesh offsets: %v", m.records)
	}
	if allocs := testing.AllocsPerRun(100, func() { h.pack(instances) }); allocs != 0 || len(h.updates) != 0 {
		t.Fatalf("settled frame: %v allocations, %d mesh copies", allocs, len(h.updates))
	}
	b.mesh.geometryRevision++
	b.pose.world[0][12] = 7
	_, keep, texels = h.pack(instances)
	if keep != 228 || texels != 4 || len(h.updates) != 1 || h.updates[0].WordOffset != 114 ||
		math.Float32frombits(m.records[48]) != 7 || h.words != 228 {
		t.Fatalf("wrong dynamic refresh: %v updates %v", m.records, h.updates)
	}
}

func TestDirectRayIdentityAndLayout(t *testing.T) {
	var s directRayScene
	a := rayInstance{mesh: directRayFixture()}
	key := directRayMeshKey(&a, 0)
	if directRayMeshKey(&a, 1) != key || unsafe.Sizeof(directRayInstance{}) != 64 {
		t.Fatal("static BLAS not shared across slots or invalid instance size")
	}
	a.mask = 1
	if directRayMeshKey(&a, 0) == key {
		t.Fatal("masked BLAS aliases opaque")
	}
	a.mask = 0
	a.mesh.geometryRevision++
	if directRayMeshKey(&a, 0) == key {
		t.Fatal("modified static mesh reused stale bounds")
	}
	a.mesh.dynamic = true
	key = directRayMeshKey(&a, 0)
	a.mesh.geometryRevision++
	if directRayMeshKey(&a, 0) != key || directRayMeshKey(&a, 1) == key {
		t.Fatal("dynamic BLAS not slot-local")
	}
	a.pose = &rayPose{}
	if directRayMeshKey(&a, 0) == key || s.skin(a.pose) == nil || s.skin(nil) != nil {
		t.Fatal("empty pose confused with rigid geometry")
	}
	a.pose.world = []matrix.Mat4{matrix.Mat4Identity()}
	if p := s.skin(a.pose); len(p) != 64 || [4]byte(p[:4]) != [4]byte{0, 0, 128, 63} {
		t.Fatal("invalid packed skin palette", p)
	}
}

func TestDirectRayWarmRetirement(t *testing.T) {
	a, c := &directBottom{key: directRayKey{revision: 1}}, &directBottom{key: directRayKey{revision: 3}}
	b := &directBottom{key: directRayKey{revision: 2}}
	s := directRayScene{frame: 1, cache: map[directRayKey]*directBottom{a.key: a, b.key: b, c.key: c}}
	s.retire(0, 1, &RayTracingStats{})
	if len(s.warm) != 3 {
		t.Fatal("expected three warm entries")
	}
	s.frame++
	// Reactivate a middle entry and preserve the order of the others.
	x, y, z := s.warm[0], s.warm[1], s.warm[2]
	y.idleSince, y.slots = 0, 1
	s.retire(1, 1, &RayTracingStats{})
	if !slices.Equal(s.warm, []*directBottom{x, z}) {
		t.Fatal("incorrect warm ordering")
	}
	y.slots = 0
	s.frame = 1 + rayWarmLifetime
	s.retire(0, 1, &RayTracingStats{})
	if len(s.warm) != 1 || len(s.cache) != 1 || s.warm[0] != y {
		t.Fatal("stale warm entry")
	}
}

func TestDirectRayTextureRefresh(t *testing.T) {
	g := &GPUDevice{rays: &rayRenderer{advanced: true, foliage: true}}
	tex := &Texture{TextureId: TextureId{Width: 2, Height: 1, native: new(d3d12.Texture)}}
	g.captureRayTexture(tex, &textures.TextureData{Mem: make([]byte, 8), InternalFormat: textures.TextureInputTypeRgba8}, 2, 1)
	image, mask := tex.rayImage, tex.rayMask
	var b direct3D
	p := GPUImageWriteRequest{Region: matrix.Vec4i{1, 0, 1, 1}, Pixels: []byte{1, 2, 3, 128}}
	if err := b.writeTexture(tex, []GPUImageWriteRequest{p, {}}); err == nil || tex.rayImage != image || tex.rayMask != mask || len(b.writes.queued) != 0 {
		t.Fatal("invalid batch altered hit data")
	}
	if err := b.writeTexture(tex, []GPUImageWriteRequest{p}); err != nil {
		t.Fatal(err)
	}
	if image.pixels[1] != 0 || mask.bits[0] != 0 || tex.rayImage.pixels[1] != 0x80030201 || tex.rayMask.bits[0] != 2 {
		t.Fatal("incorrect update or replaced previous snapshot")
	}
}
