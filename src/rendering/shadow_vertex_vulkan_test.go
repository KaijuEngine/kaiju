package rendering

import (
	"math"
	"slices"
	"testing"
	"unsafe"

	"kaijuengine.com/matrix"
)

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
			f[j] = shadowVertex{p.Position, matrix.Float(p.Color[3]), p.UV0}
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
		!slices.Equal(unsafe.Slice((*uint32)(unsafe.Add(ptr, l.index)), len(idx)), s.indices) {
		t.Fatal("staged stream mismatch")
	}
	for _, b := range buf[:l.offset] {
		if b != 0 {
			t.Fatal("overwrote camera vertices")
		}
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
		if len(s.vertices) != n || len(s.indices) != 0 || l.index != 0 || l.offset != uintptr(n)*unsafe.Sizeof(Vertex{}) {
			t.Fatal(l)
		}
		for i, p := range s.vertices {
			if p.position != v[i].Position {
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
