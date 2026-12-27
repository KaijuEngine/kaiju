package rendering

import (
	"math"
	"testing"

	"kaijuengine.com/materials"
	"kaijuengine.com/matrix"
)

func TestRayAlphaMask(t *testing.T) {
	pixels := make([]byte, 4*35)
	for i := range 35 {
		pixels[4*i] = 255
		pixels[4*i+3] = 127
	}
	for _, index := range []int{0, 5, 31, 32, 34} {
		pixels[4*index+3] = 128
	}
	m := rayAlphaMask(7, 5, pixels)
	if m.width != 7 || m.height != 5 || len(m.bits) != 2 || m.bits[0] != 0x80000021 || m.bits[1] != 5 {
		t.Fatal(m)
	}
	if rayAlphaMask(7, 5, pixels[:139]) != nil || rayAlphaMask(0, 1, pixels) != nil || rayAlphaMask(1, -1, pixels) != nil {
		t.Fatal("invalid image accepted")
	}
	clear(pixels)
	if m.bits[0] != 0x80000021 {
		t.Fatal("retained mutable source pixels")
	}
}

func TestRayCoverageUpdates(t *testing.T) {
	m := rayAlphaMask(8, 6, make([]byte, 8*6*4))
	r := []stagedImageWrite{{GPUImageWriteRequest: GPUImageWriteRequest{
		Region: matrix.Vec4i{6, 3, 2, 2}, Pixels: make([]byte, 16),
	}}}
	if m.updated(r) != m {
		t.Fatal("unchanged alpha caused a repack")
	}
	r[0].Pixels[7], r[0].Pixels[11] = 128, 255
	changed := m.updated(r)
	if changed == m || m.bits[0] != 0 || m.bits[1] != 0 || changed.bits[0] != 1<<31 || changed.bits[1] != 1<<6 {
		t.Fatal("coverage update crossed a word incorrectly")
	}
	clear(r[0].Pixels)
	if next := changed.updated(r); next.bits[0] != 0 || next.bits[1] != 0 {
		t.Fatal("stale cutout")
	}
}

func TestRayStudioMaskCapture(t *testing.T) {
	d := parameterShader(t)
	d.modules = &materialModules{ray: &materials.RaySurface{
		Mask: &materials.RayValue{Texture: 2, Scale: 1, Vertex: true, Factor: matrix.Vec3One()},
	}}
	coverage := &rayCoverage{1, 1, []uint32{1}}
	mat := &Material{Shader: NewShader(d.Compile()), Textures: []*Texture{nil, {rayMask: coverage}}}
	root := mat.Shader.NewPropertyDrawInstance()
	mesh := &Mesh{}
	vertices, indices := MeshQuadData()
	for i := range vertices {
		vertices[i].Color = matrix.ColorWhite()
	}
	mesh.MeshId.indexCount = uint32(len(indices))
	mesh.setVisibilityGeometry(vertices, indices)
	mesh.sky.captureUV(vertices)
	group := DrawInstanceGroup{Mesh: mesh, MaterialInstance: mat, Instances: []DrawInstance{root.NewChild()}}
	var masks rayMasks
	masks.add(&group, true)
	if len(masks.groups) != 0 {
		t.Fatal("zero instance opacity still cast a shadow")
	}
	if err := root.SetFloat("charge", 1); err != nil {
		t.Fatal(err)
	}
	masks.add(&group, true)
	if len(masks.groups) != 1 || masks.groups[0].key.coverage != coverage {
		t.Fatal("wrong coverage slot or stale inherited opacity")
	}
	vertices[0].Color[3] = .5
	mesh.sky.captureUV(vertices)
	masks.add(&group, true)
	if len(masks.groups) != 1 {
		t.Fatal("vertex opacity cannot be represented by the texture-only mask")
	}
}

func TestRayMaskShaderLayout(t *testing.T) {
	vertices, indices := MeshQuadData()
	vertices[1].UV0 = matrix.Vec2{-.25, 2}
	var mesh Mesh
	mesh.setVisibilityGeometry(vertices, indices)
	mesh.sky.captureUV(vertices)
	a := rayMaskKey{mesh.sky, &rayCoverage{4, 2, []uint32{0x90}}}
	b := rayMaskKey{mesh.sky, &rayCoverage{8, 5, []uint32{0x50, 1}}}
	c := rayMaskKey{&skySurface{indices: indices[:3], rayUV: mesh.sky.rayUV}, a.coverage}
	m := rayMasks{groups: []rayMaskGroup{{key: a}, {key: a}, {key: b}, {key: c}}}
	m.reserve()
	if len(m.words) != 16 {
		t.Fatalf("duplicate or premature upload: %v", m.words)
	}
	i := m.pack(a)
	if i != 1 || m.words[i] != 16 || m.words[i+1] != 2 || m.words[i+2] != 28 || m.words[i+3] != 4 || m.words[i+4] != 2 || m.words[m.words[i+2]] != 0x90 {
		t.Fatal(m.words)
	}
	for j, k := range indices {
		for d := range 2 {
			if v := math.Float32frombits(m.words[16+2*j+d]); v != float32(vertices[k].UV0[d]) {
				t.Fatalf("vertex %d component %d = %g", k, d, v)
			}
		}
	}
	j, k := m.pack(b), m.pack(c)
	if m.words[i] != m.words[j] || m.words[i+2] != m.words[k+2] || len(m.words) != 37 {
		t.Fatal("shared UV or alpha data duplicated", m.words)
	}
	for slot := range m.dirty {
		if !m.dirty[slot] {
			t.Fatal("slot missed revision")
		}
	}
	m.dirty = [maxFramesInFlight]bool{}
	if testing.AllocsPerRun(100, func() { m.pack(a) }) != 0 || m.dirty[0] {
		t.Fatal("stable masks must not re-encode")
	}
	m.groups = m.groups[2:3]
	m.reserve()
	if m.pack(b) != 1 || m.words[m.words[3]] != 0x50 {
		t.Fatal("atlas did not refresh")
	}
}

func TestRayMaskedPlacementValidation(t *testing.T) {
	mesh := &Mesh{}
	dst := appendMaskedRay(nil, mesh, matrix.Mat4Identity(), 11)
	dst = appendMaskedRay(dst, mesh, matrix.Mat4{}, 33)
	if len(dst) != 1 || dst[0].mask != 11 {
		t.Fatal("degenerate placement damaged previous instance")
	}
}

func BenchmarkRayAlphaCoverage(b *testing.B) {
	pix := make([]byte, 4*1024*1024)
	b.ReportAllocs()
	b.SetBytes(int64(len(pix)))
	for b.Loop() {
		rayAlphaMask(1024, 1024, pix)
	}
}

func BenchmarkRayMaskCached(b *testing.B) {
	key := rayMaskKey{&skySurface{indices: []uint32{0, 1, 2}, rayUV: make([]matrix.Vec2, 3)}, &rayCoverage{1, 1, []uint32{1}}}
	m := rayMasks{groups: []rayMaskGroup{{key: key}}}
	m.reserve()
	m.pack(key)
	b.ReportAllocs()
	for b.Loop() {
		m.pack(key)
	}
}
