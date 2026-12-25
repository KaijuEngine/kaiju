//go:build surfacegi

// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"bytes"
	"slices"
	"testing"
	"unsafe"
)

func TestCacheSuffixStaging(t *testing.T) {
	g := new(GPUDevice)
	g.EnableSurfaceCacheSuffix()
	verts := make([]Vertex, 4)
	verts[0].JointIds[1], verts[2].MorphTarget[2], verts[3].Color[3] = -5, .125, .9
	indices := []uint32{2, 1, 0, 0, 2, 3, 2, 3, 1, 0, 3, 1}
	m := NewMesh("suffix", verts, indices)
	suffix, ok := g.cacheVertexSuffix(m, verts, indices)
	if !ok || !slices.Equal(suffix, []uint32{2, 0}) || !slices.Equal(indices, m.sky.indices) {
		t.Fatal("unexpected duplicate sources or changed original indices", suffix)
	}
	shadow := shadowStream{vertices: []shadowVertex{{alpha: 1}, {alpha: .25}}, indices: []uint32{1, 0, 1}}
	for _, stream := range []shadowStream{{}, {vertices: shadow.vertices}, shadow} {
		base, extra := len(verts)*geometryStride, len(suffix)*geometryStride
		control, layout := stream.layout(len(verts)), stream.layout(len(verts)+len(suffix))
		n := base + int(control.bytes)
		before := make([]byte, n)
		after := make([]byte, n+extra+8)
		a := meshUploadBatch{staging: &geometryBlock{mapped: before}}
		b := meshUploadBatch{staging: &geometryBlock{mapped: after}}
		a.stage(nil, verts, nil, stream, control)
		neighbor := []byte{1, 2, 3, 4}
		b.stage(neighbor, nil, nil, shadowStream{}, shadowLayout{})
		region := b.stage(nil, verts, suffix, stream, layout)
		b.stage(neighbor, nil, nil, shadowStream{}, shadowLayout{})
		data := after[4 : len(after)-4]
		if region.SrcOffset != 4 || int(region.Size) != len(data) || b.used != len(after) ||
			!bytes.Equal(after[:4], neighbor) || !bytes.Equal(after[len(after)-4:], neighbor) ||
			!bytes.Equal(data[:base], before[:base]) || !bytes.Equal(data[base+extra:], before[base:]) {
			t.Fatal("suffix corrupted adjacent staged records, original vertices or shadow stream")
		}
		if control.offset != 0 && layout.offset != control.offset+uintptr(extra) ||
			control.index != 0 && layout.index != control.index+uintptr(extra) {
			t.Fatal("wrong shadow offsets", control, layout)
		}
		for i, src := range suffix {
			at, orig := base+i*geometryStride, int(src)*geometryStride
			if !bytes.Equal(data[at:at+geometryStride], before[orig:orig+geometryStride]) {
				t.Fatal("duplicate does not match original GPU bytes", i)
			}
		}
	}
}

func TestCacheSuffixLifetime(t *testing.T) {
	g := new(GPUDevice)
	g.EnableSurfaceChartInputs()
	verts := make([]Vertex, 4)
	indices := []uint32{0, 1, 2, 0, 2, 3}
	m := NewMesh("edit", verts, indices)
	if suffix, ok := g.cacheVertexSuffix(m, verts, indices); ok || suffix != nil {
		t.Fatal("chart capture implicitly enabled suffix storage")
	}
	g.EnableSurfaceCacheSuffix()
	suffix, ok := g.cacheVertexSuffix(m, verts, indices)
	if !ok || len(suffix) != 1 || m.sky.cacheSuffixEpoch != 0 || g.cacheSuffixBytes.Load() != 0 {
		t.Fatal("suffix published before upload")
	}
	m.MeshId = testReadyMeshID()
	m.MeshId.vertexCount, m.MeshId.indexCount = uint32(len(verts)), uint32(len(indices))
	m.MeshId.shadow = shadowLayout{offset: uintptr(len(verts)+1) * unsafe.Sizeof(gpuVertex{})}
	g.publishCacheSuffix(m, suffix, ok)
	old := m.MeshId
	if old.cacheSuffixEpoch == 0 || old.cacheSuffixID != m.sky.cacheSuffixID ||
		old.cacheSuffixBytes != geometryStride || g.cacheSuffixBytes.Load() != int64(geometryStride) ||
		old.VertexCount() != 4 || old.IndexCount() != 6 {
		t.Fatal("missing upload identity, wrong bytes or changed draw counts")
	}
	verts[0].Color[0] = 1
	g.vertexUploadComplete(m, verts)
	if m.sky.cacheSuffixEpoch != 0 || m.MeshId.cacheSuffixEpoch != 0 || m.MeshId.shadow.offset != 0 ||
		m.sky.cacheSuffixBytes != geometryStride || g.cacheSuffixBytes.Load() != int64(geometryStride) {
		t.Fatal("attribute-only edit retained stale draw or lost resident byte accounting")
	}
	m.setVisibilityGeometry(verts, indices[:3])
	suffix, ok = g.cacheVertexSuffix(m, verts, indices[:3])
	g.publishCacheSuffix(m, suffix, ok)
	if !ok || len(suffix) != 0 || m.sky.cacheSuffixEpoch == 0 || m.sky.cacheSuffixEpoch == old.cacheSuffixEpoch ||
		m.sky.cacheSuffixBytes != 0 || g.cacheSuffixBytes.Load() != int64(geometryStride) {
		t.Fatal("valid conflict-free replacement or pending retirement misreported")
	}
	g.releaseCacheSuffix(old)
	if g.cacheSuffixBytes.Load() != 0 {
		t.Fatal("retired bytes still charged")
	}
}

func TestCacheSuffixIneligible(t *testing.T) {
	g := new(GPUDevice)
	g.EnableSurfaceCacheSuffix()
	verts := make([]Vertex, 4)
	indices := []uint32{0, 1, 2, 0, 2, 3}
	m := NewMesh("stale", verts, indices)
	check := func() {
		t.Helper()
		if suffix, ok := g.cacheVertexSuffix(m, verts, indices); ok || suffix != nil {
			t.Fatal("ineligible mesh marked available")
		}
	}
	m.dynamic = true
	check()
	m.dynamic, m.virtual = false, &virtualMesh{}
	check()
	m.virtual = nil
	verts[0].Position[0] = 1
	check()
	verts[0].Position[0] = 0
	indices[1] = 2
	check()
	indices[1], m.sky.indices[1] = 4, 4
	check()
	m.sky = nil
	check()
}

func TestCacheSuffixBinding(t *testing.T) {
	g := new(GPUDevice)
	g.EnableSurfaceCacheSuffix()
	verts := make([]Vertex, 4)
	indices := []uint32{0, 1, 2, 0, 2, 3}
	source := NewMesh("original", verts, indices)
	source.MeshId = testReadyMeshID()
	source.MeshId.vertexCount, source.MeshId.indexCount = 4, 6
	suffix, ok := g.cacheVertexSuffix(source, verts, indices)
	g.publishCacheSuffix(source, suffix, ok)
	state := &DrawInstanceViewState{}
	d := &chartDraw{mesh: source.sky, count: 6, cacheSuffixEpoch: source.sky.cacheSuffixEpoch,
		replacement: &geometryBlock{buffer: testBufferHandle(0), capacity: 24}}
	v := surfaceVisible{cache: &cacheDirectory{draws: map[*DrawInstanceViewState]*chartDraw{state: d}}}
	proxy := NewMesh("root", verts, indices)
	proxy.MeshId = source.MeshId
	if v.validCacheSuffix(state, state.originalMesh(proxy)) {
		t.Fatal("foreign surface accepted despite identical handles")
	}
	state.geometry.original = source
	if !v.validCacheSuffix(state, state.originalMesh(proxy)) {
		t.Fatal("original source allocation rejected")
	}
	source.MeshId.cacheSuffixEpoch++
	if v.validCacheSuffix(state, source) {
		t.Fatal("replaced VBO accepted")
	}
	source.MeshId.cacheSuffixEpoch--
	d.replacement.capacity--
	if v.validCacheSuffix(state, source) {
		t.Fatal("truncated remapped index buffer accepted")
	}
	d.replacement.capacity++
	d.first = 1
	if v.validCacheSuffix(state, source) {
		t.Fatal("shifted remapped index stream accepted")
	}
	d.first = 0
	g.vertexUploadComplete(source, verts)
	if v.validCacheSuffix(state, source) {
		t.Fatal("stale upload accepted after edit")
	}
	d.cacheSuffixEpoch = 0
	if v.validCacheSuffix(state, source) {
		t.Fatal("index-only replacement interpreted as combined vertex and index buffer")
	}
	d.first = uint32(5 * geometryStride / 4)
	d.replacement.capacity += 5 * geometryStride
	if !v.validCacheSuffix(state, source) {
		t.Fatal("combined replacement rejected")
	}
}
