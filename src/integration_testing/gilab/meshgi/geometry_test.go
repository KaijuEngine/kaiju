package meshgi

import (
	"encoding/binary"
	"fmt"
	"math"
	"testing"

	"kaijuengine.com/matrix"
)

func TestGeometryMove(t *testing.T) {
	mesh := &Mesh{Positions: []matrix.Vec3{{0, 0, 0}, {1, 0, 0}, {0, 1, 0}}}
	other := matrix.Mat4Identity()
	other.Translate(matrix.Vec3{5, 0, 0})
	s, err := NewScene([]Instance{{mesh, other}, {mesh, matrix.Mat4Identity()}})
	if err != nil {
		t.Fatal(err)
	}
	blas, bytes := s.tree.InstanceAt(1).BLAS, s.Bytes
	initialTLAS, initialBLAS := s.tree.StorageBytes(), blas.StorageBytes()
	// Rotate by a quarter turn and translate. The new AABB must cover
	// the rotated corners even when the x basis is negative.
	moved := matrix.Mat4{0, 1, 0, 0, -1, 0, 0, 0, 0, 0, 1, 0, 3, 1, 2, 1}
	if err := s.SetTransform(1, moved); err != nil {
		t.Fatal(err)
	}
	if s.changedMin != (matrix.Vec3{2, 1, 2}) || s.changedMax != (matrix.Vec3{3, 2, 2}) ||
		s.Min != (matrix.Vec3{2, 0, 0}) || s.Max != (matrix.Vec3{6, 2, 2}) {
		t.Fatalf("wrong moved bounds %v %v or scene bounds %v %v", s.changedMin, s.changedMax, s.Min, s.Max)
	}
	if s.tree.InstanceAt(1).BLAS != blas || blas.StorageBytes() != initialBLAS || s.Bytes != bytes+s.tree.StorageBytes()-initialTLAS || s.Triangles != 2 {
		t.Fatal("unexpected storage change outside the TLAS reverse index")
	}
	d := matrix.Vec3{0, 0, -1}
	if s.Occluded(matrix.Vec3{.25, .25, 3}, d, 4) || !s.Occluded(matrix.Vec3{5.25, .25, 3}, d, 4) {
		t.Fatal("old location occupied or stationary instance missing")
	}
	if s.SetTransform(1, moved) != nil || s.SetTransform(0, matrix.Mat4{}) == nil ||
		s.SetTransform(-1, moved) == nil || s.SetTransform(2, moved) == nil || s.revision != 1 || s.changed != 1 {
		t.Fatal("failed or unchanged transforms must preserve revision and last change")
	}
	if h, ok := s.Trace(matrix.Vec3{2.75, 1.25, 3}, d, 4); !ok || h.Instance != 1 || h.T != 1 {
		t.Fatalf("refitted hit %+v", h)
	}
	after := s.Bytes
	if err := s.SetTransform(1, other); err != nil || s.Bytes != after {
		t.Fatal("subsequent refit changed storage", err)
	}
}

// Move one instance every iteration in a grid of shared meshes. This
// measures placement refit and bounds maintenance, excluding GI updates.
func BenchmarkGeometryRefit(b *testing.B) {
	move := movePlacement()
	mesh := &Mesh{Positions: []matrix.Vec3{{0, 0, 0}, {1, 0, 0}, {0, 1, 0}}}
	for _, n := range []int{1, 16, 256, 1024} {
		b.Run(fmt.Sprintf("%d", n), func(b *testing.B) {
			instances := make([]Instance, n)
			for i := range instances {
				m := matrix.Mat4Identity()
				m.Translate(matrix.Vec3{matrix.Float(2 * (i % 32)), matrix.Float(2 * (i / 32)), 0})
				instances[i] = Instance{mesh, m}
			}
			s, err := NewScene(instances)
			if err != nil {
				b.Fatal(err)
			}
			m := matrix.Mat4Identity()
			b.ReportAllocs()
			for b.Loop() {
				m[14] = 1 - m[14]
				if err := move(s, 0, m); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func TestGeometryInstances(t *testing.T) {
	mesh := &Mesh{
		Positions: []matrix.Vec3{{1, 0, 1}, {0, 1, 0}, {0, 0, 0}},
		Indices:   []uint32{2, 0, 1},
		Colors:    []matrix.Vec3{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}},
	}
	// Quarter turn around z, nonuniform scale, reflection and translation.
	xf := matrix.Mat4{0, -2, 0, 0, -3, 0, 0, 0, 0, 0, 4, 0, 10, 4, 2, 1}
	instances := []Instance{{mesh, matrix.Mat4Identity()}, {mesh, xf}}
	s, err := NewScene(instances)
	if err != nil {
		t.Fatal(err)
	}
	instances[1].Transform = matrix.Mat4Identity()
	a, b, c := s.Triangle(1, 0)
	if a != (matrix.Vec3{10, 4, 2}) || b != (matrix.Vec3{10, 2, 6}) || c != (matrix.Vec3{7, 4, 2}) {
		t.Fatalf("wrong mirrored triangle %v %v %v", a, b, c)
	}
	if s.Triangles != 2 || s.tree.InstanceAt(0).BLAS != s.tree.InstanceAt(1).BLAS {
		t.Fatal("different placements should share geometry")
	}
	target := a.Scale(.25).Add(b.Scale(.25)).Add(c.Scale(.5))
	front := b.Subtract(a).Cross(c.Subtract(a)).Normal()
	for _, side := range []int{1, -1} {
		n := front.Scale(matrix.Float(side))
		o := target.Add(n.Scale(3))
		d := n.Scale(-2)
		h, ok := s.Trace(o, d, 2)
		if !ok || h.Instance != 1 || h.Triangle != 0 || h.Side != side || matrix.Abs(h.T-1.5) > 1e-5 ||
			h.Position.Distance(target) > 1e-5 || h.Normal.Distance(n) > 1e-5 || matrix.Abs(h.U-.25) > 1e-5 || matrix.Abs(h.V-.5) > 1e-5 ||
			h.Albedo.Distance(matrix.Vec3{.25, .5, .25}) > 1e-5 || !s.Occluded(o, d, 2) || s.Occluded(o, d, 1) {
			t.Fatalf("unexpected hit at side %d: %+v", side, h)
		}
	}
}

func TestGeometrySegment(t *testing.T) {
	m := &Mesh{Positions: []matrix.Vec3{{-1, -1, 0}, {1, -1, 0}, {0, 1, 0}}, Albedo: matrix.Vec3{.4, .5, .6}}
	s, err := NewScene([]Instance{{m, matrix.Mat4Identity()}})
	if err != nil {
		t.Fatal(err)
	}
	a, d := matrix.Vec3{0, 0, 2}, matrix.Vec3{0, 0, -2}
	if s.Occluded(a, d, 1) {
		t.Fatal("segment endpoint included")
	}
	h, ok := s.Trace(a, d, 1.01)
	if !ok || h.Albedo != m.Albedo || h.Side != 1 || h.Normal != (matrix.Vec3{0, 0, 1}) {
		t.Fatalf("soup hit %+v", h)
	}
	if n := testing.AllocsPerRun(20, func() { s.Trace(a, d, 2); s.Occluded(a, d, 2) }); n != 0 {
		t.Fatalf("queries allocate %g times", n)
	}
}

func TestGeometryGLB(t *testing.T) {
	for _, tc := range []struct {
		path              string
		meshes, triangles int
	}{
		{"../../../../docs/examples/velvet/Content/models/Nocturne.glb", 15, 34264},
		{"../../../editor/editor_embedded_content/editor_content/meshes/monkey.glb", 1, 967},
	} {
		instances, err := LoadGLB(tc.path)
		if err != nil {
			t.Fatal(err)
		}
		s, err := NewScene(instances)
		if err != nil {
			t.Fatal(err)
		}
		if len(instances) != tc.meshes || s.Triangles != tc.triangles || s.Bytes == 0 {
			t.Fatalf("%s: %d meshes, %d triangles, %d bytes", tc.path, len(instances), s.Triangles, s.Bytes)
		}
		if tc.meshes == 15 {
			g := instances[2].Mesh
			if g.Name != "Gallery" || len(g.Colors) != len(g.Positions) || g.Albedo == (matrix.Vec3{}) || s.Min[0] > -10 || s.Max[0] < 10 {
				t.Fatalf("incorrect gallery import %s, %v", g.Name, g.Albedo)
			}
		}
		t.Logf("%s: %d triangles, %d tracked bytes, bounds %v to %v", tc.path, s.Triangles, s.Bytes, s.Min, s.Max)
	}
}

func TestGeometryGLBTransforms(t *testing.T) {
	// Two placements of the same interleaved triangle. The first inherits
	// a translation and quarter turn. The second uses an explicit matrix.
	json := `{"asset":{"version":"2.0"},"scenes":[{"nodes":[0,2]}],"nodes":[
		{"translation":[1,2,3],"rotation":[0,0,0.70710678,0.70710678],"children":[1]},
		{"mesh":0,"translation":[2,0,0],"scale":[2,1,1]},
		{"mesh":0,"matrix":[1,0,0,0,0,1,0,0,0,0,1,0,5,0,0,1]}],
		"meshes":[{"primitives":[{"attributes":{"POSITION":0,"COLOR_0":1},"material":0}]}],
		"materials":[{"pbrMetallicRoughness":{"baseColorFactor":[0.5,1,1,1]}}],
		"buffers":[{"byteLength":48}],"bufferViews":[{"buffer":0,"byteLength":48,"byteStride":16}],
		"accessors":[{"bufferView":0,"componentType":5126,"type":"VEC3","count":3},
		{"bufferView":0,"byteOffset":12,"componentType":5121,"type":"VEC4","count":3,"normalized":true}]}`
	for len(json)%4 != 0 {
		json += " "
	}
	data := make([]byte, 28+len(json)+48)
	copy(data, "glTF")
	put := binary.LittleEndian.PutUint32
	put(data[4:], 2)
	put(data[8:], uint32(len(data)))
	put(data[12:], uint32(len(json)))
	copy(data[16:], "JSON"+json)
	tail := data[20+len(json):]
	put(tail, 48)
	copy(tail[4:], "BIN\x00")
	p := tail[8:]
	put(p[16:], math.Float32bits(1))
	put(p[36:], math.Float32bits(1))
	for i := range 3 {
		p[16*i+12] = 255
	}
	v, err := parseGLB(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(v) != 2 || v[0].Mesh != v[1].Mesh || v[0].Mesh.Albedo != (matrix.Vec3{.5, 0, 0}) {
		t.Fatal("material or instance sharing lost")
	}
	s, err := NewScene(v)
	if err != nil {
		t.Fatal(err)
	}
	a, b, c := s.Triangle(0, 0)
	d, _, _ := s.Triangle(1, 0)
	if a.Distance(matrix.Vec3{1, 4, 3}) > 1e-5 || b.Distance(matrix.Vec3{1, 6, 3}) > 1e-5 || c.Distance(matrix.Vec3{0, 4, 3}) > 1e-5 || d != (matrix.Vec3{5, 0, 0}) {
		t.Fatalf("incorrect node transforms %v %v %v %v", a, b, c, d)
	}
	put(tail, 64)
	if _, err := parseGLB(data); err == nil {
		t.Fatal("truncated GLB accepted")
	}
}
