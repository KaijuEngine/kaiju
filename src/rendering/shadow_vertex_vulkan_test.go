package rendering

import (
	"math"
	"slices"
	"testing"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/vulkan_const"
)

func TestRootDepthIndices(t *testing.T) {
	v := make([]Vertex, 300)
	idx := make([]uint32, len(v))
	for i := range v {
		v[i].Position[0] = matrix.Float(i % 9)
		v[i].Normal[0] = matrix.Float(i)
		idx[i] = uint32(len(v) - 1 - i)
	}
	v[0].Position[0] = matrix.Float(math.Copysign(0, -1))
	depth := rootDepthIndices(v, idx)
	if len(depth) != len(idx) || slices.Equal(depth, idx) {
		t.Fatal("expected welded indices without changing any ranges")
	}
	for i, id := range depth {
		if softwareWord(v[id].Position[0]) != softwareWord(v[idx[i]].Position[0]) {
			t.Fatalf("changed position at index %d", i)
		}
	}
	idx[0] = uint32(len(v))
	if rootDepthIndices(v, idx) != nil {
		t.Fatal("invalid mesh got a shadow index stream")
	}
}

func TestShadowTriangleInputs(t *testing.T) {
	v := make([]Vertex, 300)
	for i := range v {
		v[i].Position[0] = matrix.Float(i % 6)
		v[i].Normal[1] = matrix.Float(i)
		v[i].Color = matrix.Color{1, 0, 0, 1}
	}
	v[6].UV0[1] = .75
	v[12].Color[3] = .495
	v[18].Position[0] = matrix.Float(math.Float32frombits(1 << 31))
	// Interleave separate islands, UV/opacity seams, reversed and
	// repeated faces and a zero-area triangle.
	idx := []uint32{0, 1, 2, 3, 4, 5, 7, 8, 6, 0, 2, 1, 12, 1, 2, 18, 2, 2, 6, 7, 8, 0, 1, 2}
	before := slices.Clone(idx)
	s := buildShadowStream(v, idx)
	if len(s.vertices) != 9 || len(s.indices) != len(idx) || !slices.Equal(idx, before) {
		t.Fatalf("lost a seam or mutated the camera cut: %d vertices, %v", len(s.vertices), s.indices)
	}
	type face [3]shadowVertex
	want := map[face]int{}
	for i := 0; i < len(idx); i += 3 {
		var f face
		for j := range f {
			p := v[idx[i+j]]
			f[j] = shadowVertex{[3]float32{float32(p.Position[0]), float32(p.Position[1]), float32(p.Position[2])}, p.Color[3], [2]float32{float32(p.UV0[0]), float32(p.UV0[1])}}
		}
		want[f]++
	}
	for i := 0; i < len(idx); i += 3 {
		var f face
		for j := range f {
			f[j] = s.vertices[s.indices[i+j]]
		}
		want[f]--
		if want[f] < 0 {
			t.Fatalf("unexpected triangle or changed winding %v", f)
		}
	}
	if s.vertices[s.indices[3]].position[0] == 3 {
		t.Fatal("disconnected triangle still separates neighboring faces")
	}
	l := s.layout(len(v))
	if l.index != l.offset+uintptr(len(s.vertices))*unsafe.Sizeof(shadowVertex{}) || l.bytes >= uintptr(len(v))*unsafe.Sizeof(shadowVertex{}) {
		t.Fatal(l)
	}
	buf := make([]byte, l.offset+l.bytes)
	ptr := unsafe.Pointer(&buf[0])
	s.write(ptr, l)
	if !slices.Equal(unsafe.Slice((*shadowVertex)(unsafe.Add(ptr, l.offset)), len(s.vertices)), s.vertices) ||
		l.indexType() != vulkan_const.IndexTypeUint16 ||
		!slices.EqualFunc(unsafe.Slice((*uint16)(unsafe.Add(ptr, l.index)), len(idx)), s.indices, func(a uint16, b uint32) bool { return uint32(a) == b }) {
		t.Fatal("staged stream mismatch")
	}
	for _, b := range buf[:l.offset] {
		if b != 0 {
			t.Fatal("overwrote camera vertices")
		}
	}
}

func TestShadowIndexWidth(t *testing.T) {
	for _, count := range []int{65536, 65537} {
		s := shadowStream{make([]shadowVertex, count), []uint32{0, 1, uint32(count - 1)}}
		l := s.layout(count)
		end := l.offset + l.bytes
		buf := make([]byte, end+1)
		buf[end-1], buf[end] = 123, 123
		ptr := unsafe.Pointer(&buf[0])
		s.write(ptr, l)
		if end%4 != 0 || buf[end] != 123 {
			t.Fatal("unaligned or overflowing staging copy")
		}
		at := unsafe.Add(ptr, l.index)
		if count == 65536 {
			if l.indexType() != vulkan_const.IndexTypeUint16 || end-l.index != 8 ||
				!slices.Equal(unsafe.Slice((*uint16)(at), 4), []uint16{0, 1, 65535, 0}) {
				t.Fatal("16-bit index or alignment padding corrupted")
			}
		} else if l.indexType() != vulkan_const.IndexTypeUint32 || end-l.index != 12 ||
			!slices.Equal(unsafe.Slice((*uint32)(at), 3), s.indices) {
			t.Fatal("32-bit shadow index truncated")
		}
	}
}

func TestSmallShadowWeld(t *testing.T) {
	// A single shared corner saves 24 bytes. Six wide indices cost
	// exactly that much, while six narrow ones leave a net saving.
	v := make([]Vertex, 6)
	for i := range v {
		v[i].Position[0] = matrix.Float(i % 5)
		v[i].Normal[1] = matrix.Float(i)
	}
	s := buildShadowStream(v, []uint32{0, 1, 2, 3, 4, 5})
	if len(s.vertices) != 5 || len(s.indices) != 6 || s.layout(len(v)).bytes != 5*24+12 {
		t.Fatal("missed a compact shadow cut")
	}
}

func TestShadowStreamFallbacks(t *testing.T) {
	v := make([]Vertex, 300)
	idx := make([]uint32, len(v))
	for i := range v {
		v[i].Position[0] = matrix.Float(i)
		idx[i] = uint32(i)
	}
	for _, n := range []int{3, len(v)} {
		s := buildShadowStream(v[:n], idx[:n])
		l := s.layout(n)
		if len(s.vertices) != n || len(s.indices) != 0 || l.index != 0 || l.offset != uintptr(n)*unsafe.Sizeof(gpuVertex{}) {
			t.Fatal(l)
		}
		for i, p := range s.vertices {
			if matrix.Vec3FromArray(p.position) != v[i].Position {
				t.Fatal("camera index mismatch")
			}
		}
	}
	idx[0] = 9999
	if l := buildShadowStream(v, idx).layout(len(v)); l != (shadowLayout{}) {
		t.Fatal("invalid remap enabled")
	}
	t.Setenv("KAIJU_SHADOW_STREAM", "0")
	if useShadowStream() {
		t.Fatal("control unexpectedly packed")
	}
}
