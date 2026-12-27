package rendering

import (
	"math"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"unsafe"

	"kaijuengine.com/materials"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_enums"
	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/offscreen"
	vk "kaijuengine.com/rendering/vulkan"
)

func TestRayMaterialLayout(t *testing.T) {
	v := gpuVertex{}
	if unsafe.Sizeof(v) != 27*4 || unsafe.Offsetof(v.Position) != 0 || unsafe.Offsetof(v.Normal) != 3*4 ||
		unsafe.Offsetof(v.UV0) != 10*4 || unsafe.Offsetof(v.Color) != 12*4 ||
		unsafe.Offsetof(v.JointIds) != 16*4 || unsafe.Offsetof(v.JointWeights) != 20*4 ||
		unsafe.Sizeof(gpuMat4{}) != 16*4 {
		t.Fatal("ray_material.glsl physical vertex or palette layout changed")
	}
	for _, usage := range []gpu_types.BufferUsageFlags{gpu_types.BufferUsageVertexBufferBit, gpu_types.BufferUsageIndexBufferBit} {
		if !rayMeshBuffer(usage|gpu_types.BufferUsageTransferSrcBit) || rayMeshBuffer(usage) {
			t.Fatal("mesh upload flags", usage)
		}
	}
	if rayMeshBuffer(gpu_types.BufferUsageTransferSrcBit | gpu_types.BufferUsageStorageBufferBit) {
		t.Fatal("non-mesh buffer requested address")
	}
}

func TestRayImageSamplingAndRefresh(t *testing.T) {
	if newRayImage(1, 2, []byte{0, 0, 0, 0}) != nil || newRayImage(-1, 0, nil) != nil {
		t.Fatal("invalid image")
	}
	w, h := rayTileSide*2, 3
	pix := make([]byte, w*h*4)
	for i := range w * h {
		pix[i*4], pix[i*4+1], pix[i*4+2], pix[i*4+3] = byte(i%w), byte(i/w), 0x55, 0xff
	}
	image := newRayImage(w, h, pix)
	if image.width != rayTileSide || image.height != 3 || len(image.pixels) != 3*rayTileSide ||
		image.pixels[0] != 0xff550001 || image.pixels[len(image.pixels)-1] != 0xff5502ff {
		t.Fatalf("incorrect tile dimensions or packed sample %+v", image)
	}
	clear(pix)
	update := []stagedImageWrite{{GPUImageWriteRequest: GPUImageWriteRequest{Region: matrix.Vec4i{1, 1, 3, 1}, Pixels: []byte{1, 1, 0x55, 255, 2, 1, 0x55, 255, 3, 1, 0x55, 255}}}}
	if image.updated(update) != image {
		t.Fatal("replaced identical image")
	}
	update[0].Pixels[8] = 42
	changed := image.updated(update)
	if changed == image || image.pixels[rayTileSide+1] != 0xff550103 || changed.pixels[rayTileSide+1] != 0xff55012a {
		t.Fatal("stale texture or mutation of in-flight tile")
	}
}

type testRayMaterialData struct {
	ShaderDataBase
	color   matrix.Color
	factors matrix.Vec4
}

func (d *testRayMaterialData) Size() int                                  { return int(ShaderBaseDataSize) + 32 }
func (d *testRayMaterialData) RayPBRFactors() (matrix.Color, matrix.Vec4) { return d.color, d.factors }

func rayMaterialFixture() (*Mesh, *Material, *testRayMaterialData) {
	mesh := &Mesh{rayData: &rayMeshData{vertices: 0x0203ffaabb334411, indices: 0xccdd112233445566}}
	mesh.MeshId.vertexBuffer.Handle = unsafe.Pointer(new(int))
	mesh.MeshId.indexBuffer.Handle = unsafe.Pointer(new(int))
	mesh.MeshId.vertexCount = 4
	mesh.MeshId.indexCount = 6
	tex := &Texture{rayImage: newRayImage(1, 1, []byte{0x11, 0x22, 0x33, 0x44})}
	mat := &Material{Textures: []*Texture{tex, nil, tex, tex}}
	data := &testRayMaterialData{color: matrix.Color{1, .5, 0, 1}, factors: matrix.Vec4{.25, .75, 9, 1}}
	return mesh, mat, data
}

func TestSurfaceResponseCache(t *testing.T) {
	mesh, mat, data := rayMaterialFixture()
	mat.Textures[0] = &Texture{rayImage: newRayImage(2, 1, []byte{255, 0, 0, 255, 0, 128, 255, 255})}
	mat.Textures[2] = &Texture{rayImage: newRayImage(1, 1, []byte{0, 0, 255, 255})}
	data.factors[2] = 0
	draws := []rayInstance{{mesh: mesh, material: raySource(mat, data)}}
	m := rayMaterials{diffuseOnly: true}
	m.pack(draws)
	if !slices.Equal(m.atlas, []uint32{0, 2, 1, 127 | 63<<26, 59<<7 | 127<<14 | 63<<26}) ||
		m.records[7] != 1 || m.records[8] != 0 || m.records[9] != 0 || m.records[16] != raySurfaceResponse {
		t.Fatalf("response %x records %x", m.atlas, m.records)
	}
	prev := slices.Clone(m.atlas)
	data.color = matrix.ColorGreen()
	draws[0].material = raySource(mat, data)
	m.pack(draws)
	if !slices.Equal(prev, m.atlas) || m.records[11] != 0xff00ff00 {
		t.Fatal("instance tint must change independently of response")
	}
	mat.Textures[0].rayImage = newRayImage(1, 1, []byte{0, 0, 0, 255})
	m.pack(draws)
	if m.records[7] != 5 || m.atlas[7] != 63<<26 || !slices.Equal(m.atlas[:5], prev) {
		t.Fatal("new texture revision overwrote an earlier slot", m.atlas)
	}
	if a := testing.AllocsPerRun(100, func() { m.pack(draws) }); a != 0 {
		t.Fatal("warm allocations", a)
	}
	m.resetAtlas()
	if len(m.responses) != 0 {
		t.Fatal("retained response snapshots after eviction")
	}
}

func TestRayBasicMaterial(t *testing.T) {
	mesh, mat, data := rayMaterialFixture()
	mat.Shader = &Shader{}
	mat.Shader.data.Fragment = "basic.frag.spv"
	mat.Textures = mat.Textures[:1]
	data.factors = matrix.Vec4{0, .5, 0, 1}
	var m rayMaterials
	m.pack([]rayInstance{{mesh: mesh, material: raySource(mat, data)}})
	rec := m.records[1:]
	if rec[6] == 0 || rec[7] != 0 || rec[8] != 0 || rec[9] != 0 ||
		rec[10] != 0xff0080ff || rec[11] != 0 || rec[12] != math.Float32bits(.5) || rec[15] != 1 {
		t.Fatalf("incorrect Basic texture, tint, surface or color space: %x", rec)
	}
}

func TestRayMaterialInstanceIDAndPalette(t *testing.T) {
	mesh, mat, data := rayMaterialFixture()
	a := rayInstance{mesh: mesh, material: raySource(mat, data)}
	data.color = matrix.ColorBlue()
	data.factors[2] = 0
	pose := matrix.Mat4Identity()
	pose[12] = 7
	b := rayInstance{mesh: mesh, material: raySource(mat, data), pose: &rayPose{world: []matrix.Mat4{pose}}}
	instances := []rayInstance{{}, a, {mesh: &Mesh{}}, a, b}
	var m rayMaterials
	n := m.pack(instances)
	if n != 3 || m.count != 2 || len(m.records) != len(instances)+2*rayMaterialWords+16 || m.bytes != uint64(len(m.records)+4)*4 {
		t.Fatalf("instance packing n=%d records=%v bytes=%d", n, m.records, m.bytes)
	}
	const second = 5 + rayMaterialWords
	const palette = second + rayMaterialWords
	if !slices.Equal(m.records[:3], []uint32{5, 5, second}) || !slices.Equal(m.atlas, []uint32{0, 1, 1, 0x44332211}) {
		t.Fatal("packing or dedup", m.records, m.atlas)
	}
	rec := m.records[5:second]
	want := []uint32{0xbb334411, 0x0203ffaa, 0x33445566, 0xccdd1122, 4, 2, 1, 0, 1, 1, 0xff0080ff, math.Float32bits(.25), math.Float32bits(.75), math.Float32bits(9), 0, 0}
	if !slices.Equal(rec, want) {
		t.Fatalf("material record %x, want %x", rec, want)
	}
	if m.records[second+9] != 0 || m.records[second+10] != 0xffff0000 || m.records[second+14] != 1 || math.Float32frombits(m.records[palette+12]) != 7 {
		t.Fatal("animated instance or stale factors", m.records)
	}
	pose[12] = -3
	b.pose.world[0] = pose
	m.pack(instances)
	if math.Float32frombits(m.records[palette+12]) != -3 {
		t.Fatal("stale pose")
	}
	if n := testing.AllocsPerRun(100, func() { m.pack(instances) }); n != 0 {
		t.Fatal("steady-state allocations", n)
	}
	mat.Textures[0].rayImage = newRayImage(1, 1, []byte{1, 2, 3, 4})
	m.pack(instances)
	if m.records[5+6] != 4 || m.atlas[6] != 0x04030201 {
		t.Fatal("stale image after texture replacement")
	}
	m.slots[1].written = 7
	m.resetAtlas()
	if m.slots[1].written != 0 || len(m.tiles) != 0 || len(m.atlas) != 1 {
		t.Fatal("stale atlas offset")
	}
}

func TestRayMaterialFallback(t *testing.T) {
	mesh, _, _ := rayMaterialFixture()
	mesh.rayData = nil
	var m rayMaterials
	if m.pack([]rayInstance{{mesh: mesh}}) != 1 || m.count != 0 || m.records[0] != 0 {
		t.Fatal("missing address was referenced")
	}
	if s := raySource(nil, nil); s.tint != 0xffffffff || s.metallic != math.Float32bits(1) || s.emissive != 0 {
		t.Fatal("unexpected fallback", s)
	}
}

func TestRayMaterialReflected(t *testing.T) {
	const start = int(ShaderBaseDataSize / 4)
	d := &PropertyDrawInstance{source: &propertySource{}, record: make([]uint32, start+8)}
	d.record[start] = math.Float32bits(1)
	d.record[start+3] = math.Float32bits(1)
	d.record[start+4] = math.Float32bits(.25)
	d.record[start+5] = math.Float32bits(.75)
	d.record[start+6] = math.Float32bits(7)
	got := raySource(nil, d)
	if got.tint != 0xff0000ff || got.metallic != math.Float32bits(.25) || got.roughness != math.Float32bits(.75) || got.emissive != math.Float32bits(7) {
		t.Fatal(got)
	}
}

func TestRayMaterialStudioCapture(t *testing.T) {
	mesh, mat, _ := rayMaterialFixture()
	for i := range mat.Textures {
		mat.Textures[i] = &Texture{rayImage: newRayImage(1, 1, []byte{byte(i + 1), 0, 0, 255})}
	}
	d := parameterShader(t)
	surface := &materials.RaySurface{
		Base:      materials.RayValue{Factor: matrix.Vec3One(), Tint: 3, Texture: 4, Vertex: true},
		Emission:  materials.RayValue{Factor: matrix.Vec3{1, 2, 3}, Texture: 2, Scale: 1},
		Occlusion: materials.RayValue{Factor: matrix.Vec3{.25}, Texture: 3},
		Roughness: materials.RayValue{Factor: matrix.Vec3One(), Scale: 2, Texture: 3},
		Metallic:  materials.RayValue{Factor: matrix.Vec3{.125}},
		NormalMap: 1,
	}
	d.modules = &materialModules{ray: surface}
	mat.Shader = NewShader(d.Compile())
	pipeline := &ShaderPipelineDataCompiled{}
	pipeline.InputAssembly.Topology = gpu_enums.PrimitiveTopologyTriangleList
	pipeline.Rasterization.PolygonMode = gpu_enums.PolygonModeFill
	pipeline.DepthStencil.DepthWriteEnable = true
	mat.Shader.pipelineInfo = pipeline
	if !mat.rayCaster() {
		t.Fatal("compiled Studio material rejected")
	}
	root := mat.Shader.NewPropertyDrawInstance()
	child := root.NewChild()
	for _, err := range []error{
		root.SetColor("glow.tint", matrix.Color{2, .5, .25, 1}),
		root.SetFloat("charge", 4),
		child.SetFloat("frost", .75),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	group := DrawInstanceGroup{Mesh: mesh, MaterialInstance: mat, Instances: []DrawInstance{child}}
	scene := rayScene{shadeHits: true}
	scene.add(&group, &geometryProjection{}, 10)
	if len(scene.moving) != 1 {
		t.Fatal("missing Studio mesh")
	}
	if err := root.SetFloat("charge", 0); err != nil {
		t.Fatal(err)
	}
	var m rayMaterials
	m.pack(scene.moving)
	rec := m.records[1:]
	if len(rec) != rayMaterialWords+5 || rec[15] != rayStudio|rayScalarMetallic {
		t.Fatalf("wrong surface flags or size %x", rec)
	}
	for i, want := range []uint32{4, 1, 3, 2} {
		tile := rec[6+i]
		if tile == 0 || m.atlas[tile+2]&255 != want {
			t.Fatalf("wrong texture binding %d: %x", i, rec)
		}
	}
	for index, want := range map[int]float32{10: 2, 11: .125, 12: .75, 13: 4, 16: .5, 17: .25, 18: 8, 19: 12, 20: .25} {
		if got := math.Float32frombits(rec[index]); got != want {
			t.Fatalf("word %d = %v, want %v", index, got, want)
		}
	}
	scene.moving[0].material = raySource(mat, child)
	m.pack(scene.moving)
	if m.records[1+9] != 0 || m.records[1+13] != 0 {
		t.Fatal("disabled emission retained a tile or old inherited scale")
	}
	if n := testing.AllocsPerRun(100, func() {
		scene.moving[0].material = raySource(mat, child)
		m.pack(scene.moving)
	}); n != 0 {
		t.Fatal("steady-state Studio capture allocated", n)
	}
}

func TestRayMaterialStudioVulkan(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") != "1" {
		t.Skip("set KAIJU_TEST_VULKAN=1 for Studio hit evaluation on a real driver")
	}
	compiler, err := exec.LookPath("glslc")
	if err != nil {
		t.Skip("glslc unavailable")
	}
	const shader = `#version 450
#define KAIJU_SOFTWARE_GI
layout(local_size_x=1) in;
layout(std430,binding=0) buffer Probe { vec4 result[]; };
layout(std430,binding=1) readonly buffer Mesh { uint words[]; } softTree;
#include "ray_material.glsl"
void main() {
    uint i = gl_GlobalInvocationID.x;
    RayMaterial m = rayMaterial(i, 0, vec2(.25), mat4x3(1.0), vec3(0,0,-1));
    result[i*3] = vec4(m.albedo, m.ao);
    result[i*3+1] = vec4(m.emission, m.metallic);
    result[i*3+2] = vec4(m.normal, m.roughness);
}`
	cmd := exec.Command(compiler, "-I", "../editor/editor_embedded_content/editor_content/renderer/src", "-fshader-stage=compute", "-O", "-", "-o", "-")
	cmd.Stdin, cmd.Stderr = strings.NewReader(shader), os.Stderr
	spv, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	tile := func(r, g, b byte) *Texture {
		return &Texture{rayImage: newRayImage(1, 1, []byte{r, g, b, 255})}
	}
	mat := &Material{Textures: []*Texture{tile(255, 128, 0), tile(255, 0, 255), tile(0, 255, 255)}}
	r := materials.RaySurface{
		Base:      materials.RayValue{Factor: matrix.Vec3{.25, .5, 2}, Texture: 1},
		Emission:  materials.RayValue{Factor: matrix.Vec3{2, 3, 4}, Texture: 2},
		Metallic:  materials.RayValue{Factor: matrix.Vec3{.75}, Texture: 3},
		Roughness: materials.RayValue{Factor: matrix.Vec3{.5}, Texture: 3},
		Occlusion: materials.RayValue{Factor: matrix.Vec3{.625}},
	}
	other := r
	other.Base.Vertex, other.Base.Linear = true, true
	other.Emission.Texture = 0
	a := softwareTestInstance()
	b := a
	a.material = studioRaySource(mat, nil, &r)
	b.material = studioRaySource(mat, nil, &other)
	items := []rayInstance{a, b}
	var tree softwareRayTree
	words, err := tree.build(items)
	if err != nil {
		t.Fatal(err)
	}
	record := func(hits *rayMaterials, item *rayInstance) uint32 {
		v, i := tree.meshOffsets(item)
		return hits.appendHit(item, v, i)
	}
	// The fixture has green vertices. Only the second surface uses them.
	want := []float32{
		.25, .10793025, 0, .625, 2, 0, 4, .75, 0, 0, 1, .5,
		0, 64.0 / 255, 0, .625, 2, 3, 4, .75, 0, 0, 1, .5,
	}
	for _, diffuse := range []bool{false, true} {
		hits := rayMaterials{diffuseOnly: diffuse}
		hits.packWith(items, func(item *rayInstance) uint32 { return record(&hits, item) })
		if diffuse {
			// Quantized linear response to the same green input, with
			// and without the authored sRGB transfer curve.
			want[1] = .5 * (59.0 / 127) * (59.0 / 127)
			want[13] = .5 * (90.0 / 127) * (90.0 / 127)
		}
		out := make([]uint32, len(want))
		bindings := [][]uint32{out, words, {0}, {0}, {0}, {0}, {0}, {0}, hits.records, hits.atlas}
		if err := offscreen.RunBindings(spv, bindings, 2, 1); err != nil {
			t.Fatal(err)
		}
		for i, v := range want {
			if got := math.Float32frombits(out[i]); !(matrix.Abs(got-v) < 1e-5) {
				t.Errorf("Studio diffuse-only %t hit %d field %d = %g, want %g", diffuse, i/12, i%12, got, v)
			}
		}
	}
}

func TestRayMaterialUploadSlots(t *testing.T) {
	// Preallocate mapped test buffers. A scene fitting these slots must
	// neither call Vulkan nor write into the other in-flight slot.
	g := &GPUDevice{rays: &rayRenderer{}}
	g.PhysicalDevice.Properties.Limits.MaxStorageBufferRange = 2048
	g.rays.accel.stats.Instances = 1
	m := &g.rays.materials
	block := func() *geometryBlock { return &geometryBlock{capacity: 2048, mapped: make([]byte, 2048)} }
	for i := range 2 {
		m.slots[i].atlas = block()
		m.slots[i].records = block()
	}
	mesh, mat, data := rayMaterialFixture()
	instances := []rayInstance{{mesh: mesh, material: raySource(mat, data)}}
	if err := m.upload(g, 0, instances); err != nil {
		t.Fatal(err)
	}
	original := slices.Clone(m.slots[0].atlas.mapped)
	mat.Textures[0].rayImage = newRayImage(1, 1, []byte{5, 6, 7, 8})
	if err := m.upload(g, 1, instances); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(original, m.slots[0].atlas.mapped) || m.slots[1].written != 7 || m.slots[0].written != 4 {
		t.Fatal("clobbered in-flight atlas")
	}
	if err := m.upload(g, 0, instances); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(m.slots[0].atlas.mapped, m.slots[1].atlas.mapped) {
		t.Fatal("stale atlas suffix")
	}
	if got := testing.AllocsPerRun(100, func() {
		if err := m.upload(g, 0, instances); err != nil {
			t.Fatal(err)
		}
	}); got != 0 {
		t.Fatal("cached upload allocated", got)
	}
	g.rays.accel.stats.Instances = 2
	if err := m.upload(g, 0, instances); err == nil {
		t.Fatal("incomplete TLAS mapping accepted")
	}
	g.rays.accel.stats.Instances = 1
	g.PhysicalDevice.Properties.Limits.MaxStorageBufferRange = 8
	if err := m.upload(g, 0, instances); err == nil {
		t.Fatal("descriptor exceeds device limits")
	}
}

func TestRayMaterialDynamicVertexSlots(t *testing.T) {
	g := &GPUDevice{rays: &rayRenderer{}}
	g.PhysicalDevice.Properties.Limits.MaxStorageBufferRange = 2048
	g.rays.accel.stats.Instances = 4
	m := &g.rays.materials
	var streams [2][8]gpuVertex
	for i := range streams {
		f := &m.slots[i]
		f.records = &geometryBlock{capacity: 2048, mapped: make([]byte, 2048)}
		f.atlas = &geometryBlock{capacity: 2048, mapped: make([]byte, 2048)}
		f.vertices = rayBuffer{address: vk.DeviceAddress(i+1)<<32 | 0xffffff00, mapped: unsafe.Pointer(&streams[i][0]), size: 8 * rayVertexSize}
	}
	a, _, _ := rayMaterialFixture()
	b, _, _ := rayMaterialFixture()
	static, _, _ := rayMaterialFixture()
	a.dynamic, b.dynamic = true, true
	instances := []rayInstance{{mesh: a}, {mesh: static}, {mesh: b}, {mesh: a}}
	var verts [4]Vertex
	verts[0].Normal[0] = -1
	b.rayData.captureDynamic(verts[:])
	for i := range streams {
		verts[0].Normal[0] = matrix.Float(i + 1)
		a.rayData.captureDynamic(verts[:])
		verts[0].Normal[0] = 0
		if err := m.upload(g, i, instances); err != nil {
			t.Fatal(err)
		}
		if m.vertexCount != 8 || m.bytes != uint64(len(m.records)+len(m.atlas))*4+8*uint64(rayVertexSize) {
			t.Fatal("dynamic mesh duplicated or missing", m.vertexCount, m.bytes)
		}
	}
	for i := range streams {
		f := &m.slots[i]
		if streams[i][0].Normal[0] != float32(i+1) || streams[i][4].Normal[0] != -1 {
			t.Fatal("overwrote in-flight vertices", i)
		}
		records := unsafe.Slice((*uint32)(unsafe.Pointer(&f.records.mapped[0])), len(m.records))
		for n, want := range []vk.DeviceAddress{f.vertices.address, static.rayData.vertices, f.vertices.address + vk.DeviceAddress(4*rayVertexSize), f.vertices.address} {
			r := records[records[n]:]
			if vk.DeviceAddress(r[0])|vk.DeviceAddress(r[1])<<32 != want || vk.DeviceAddress(r[2])|vk.DeviceAddress(r[3])<<32 != instances[n].mesh.rayData.indices {
				t.Fatalf("slot %d, instance %d stale device addresses %x", i, n, r[:4])
			}
		}
	}
	if n := testing.AllocsPerRun(100, func() {
		a.rayData.captureDynamic(verts[:])
		if err := m.upload(g, 0, instances); err != nil {
			t.Fatal(err)
		}
	}); n != 0 {
		t.Fatal("steady-state dynamic upload allocated", n)
	}
	a.rayData.dynamic = nil
	m.pack(instances[:2])
	if m.records[0] != 0 || len(m.patches) != 0 || len(m.dynamic) != 0 || m.vertexCount != 0 {
		t.Fatal("used mutable or stale vertices after missing snapshot")
	}
}

func BenchmarkRayMaterialPlacements(b *testing.B) {
	mesh, mat, data := rayMaterialFixture()
	source := raySource(mat, data)
	instances := make([]rayInstance, 82204)
	for i := range instances {
		instances[i] = rayInstance{mesh: mesh, material: source}
		instances[i].material.tint = uint32(i / 500)
	}
	var m rayMaterials
	m.pack(instances)
	b.ReportAllocs()
	for b.Loop() {
		m.pack(instances)
	}
}

func BenchmarkRayMaterialTile(b *testing.B) {
	pixels := make([]byte, 4*1024*1024)
	b.ReportAllocs()
	for b.Loop() {
		newRayImage(1024, 1024, pixels)
	}
}
