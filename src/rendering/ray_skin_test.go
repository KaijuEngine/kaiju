package rendering

import (
	"testing"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_enums"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

func TestRaySkinCapture(t *testing.T) {
	m := &Material{Shader: &Shader{pipelineInfo: &ShaderPipelineDataCompiled{}}}
	m.Shader.data.Vertex = "pbr_skinned.vert.spv"
	m.Shader.data.Fragment = "pbr.frag.spv"
	p := m.Shader.pipelineInfo
	p.InputAssembly.Topology = gpu_enums.PrimitiveTopologyTriangleList
	p.Rasterization.PolygonMode = gpu_enums.PolygonModeFill
	p.DepthStencil.DepthWriteEnable = true
	if !m.rayCaster() {
		t.Fatal("stock skinned PBR rejected")
	}
	var skin SkinnedShaderDataHeader
	base := &ShaderDataCombine{ShaderDataBase: NewShaderDataBase()}
	base.model[12], base.viewCulled = 7, true
	group := DrawInstanceGroup{Mesh: &Mesh{}, MaterialInstance: m, Instances: []DrawInstance{WithSkinning(base, &skin), base}}
	world := []matrix.Mat4{matrix.Mat4Identity()}
	world[0][13] = 3
	skin.SetSkinPalette(world)
	var scene rayScene
	var projection geometryProjection
	scene.add(&group, &projection, 10)
	if len(scene.moving) != 0 || scene.poses != nil {
		t.Fatal("animation disabled but pose captured")
	}
	scene.animated = true
	scene.add(&group, &projection, 10)
	scene.retirePoses()
	if len(scene.moving) != 1 || scene.moving[0].model != matrix.Mat4Identity() {
		t.Fatal("world-space skin requires one identity instance")
	}
	pose := scene.moving[0].pose
	if pose == nil || len(pose.world) != 1 || pose.world[0] != world[0] {
		t.Fatal("missing offscreen caster palette")
	}
	revision := pose.revision
	world[0][13]++
	skin.SetSkinPalette(world)
	if pose.world[0][13] != 3 {
		t.Fatal("pose aliased mutable animation")
	}
	if scene.capturePose(&skin) != pose || pose.revision != revision+1 || pose.world[0][13] != 4 {
		t.Fatal("changed palette did not invalidate")
	}
	if n := testing.AllocsPerRun(100, func() {
		scene.retirePoses()
		scene.capturePose(&skin)
	}); n != 0 || pose.revision != revision+1 {
		t.Fatalf("unchanged pose allocated %g or invalidated", n)
	}
	scene.retirePoses()
	scene.retirePoses()
	if len(scene.poses) != 0 {
		t.Fatal("retained removed skeleton")
	}
	group.Mesh.dynamic = true
	m.Shader.data.Vertex = "pbr.vert.spv"
	scene.moving = scene.moving[:0]
	scene.add(&group, &projection, 10)
	if len(scene.moving) != 1 || scene.moving[0].model[12] != 7 || scene.moving[0].pose != nil {
		t.Fatal("dynamic vertex capture lost model or used unrelated palette")
	}
}

func TestRaySkinLiveBones(t *testing.T) {
	var skin SkinnedShaderDataHeader
	skin.CreateBones([]int32{7})
	joint := skin.FindBone(7)
	joint.Transform.SetupRawTransform()
	joint.Transform.SetPosition(matrix.Vec3{2, 3, 4})
	joint.Skin = matrix.Mat4Identity()
	joint.Skin[12] = -1
	var scene rayScene
	pose := scene.capturePose(&skin)
	if len(pose.world) != 1 || pose.world[0][12] != 1 || pose.world[0][13] != 3 {
		t.Fatal("live bone was not composed with its inverse bind transform")
	}
	joint.Transform.SetPosition(matrix.Vec3{4, 5, 6})
	if scene.capturePose(&skin) != pose || pose.world[0][12] != 1 {
		t.Fatal("shared parts did not use one captured pose")
	}
	scene.retirePoses()
	if scene.capturePose(&skin) != pose || pose.world[0][12] != 3 || pose.revision != 2 {
		t.Fatal("live bone not updated on next capture")
	}
}

func TestRaySkinPacking(t *testing.T) {
	if unsafe.Sizeof(matrix.Float(0)) != 4 {
		t.Skip("ray query devices require 32-bit vertices")
	}
	if unsafe.Sizeof(raySkinPush{}) != 32 || unsafe.Offsetof(Vertex{}.Position) != 0 ||
		unsafe.Offsetof(Vertex{}.JointWeights) != unsafe.Offsetof(Vertex{}.JointIds)+16 ||
		unsafe.Sizeof(matrix.Mat4{}) != 64 || rayVertexSize%4 != 0 {
		t.Fatal("skin shader vertex or push layout changed")
	}
	pose1 := &rayPose{world: []matrix.Mat4{matrix.Mat4Identity(), {}}}
	pose2 := &rayPose{world: []matrix.Mat4{{3}}}
	b := rayBuild{mesh: MeshId{vertexCount: 65}, pose: pose1}
	s := rayAccel{skin: new(Shader), pending: []rayBuild{b, {}, b}}
	s.pending[2].pose = pose2
	g := &GPUDevice{}
	var f rayFrame
	if s.prepareSkin(g, &f) == nil {
		t.Fatal("accepted dispatch beyond Vulkan limits")
	}
	g.PhysicalDevice.Properties.Limits.MaxComputeWorkGroupCount[0] = 2
	var mapped [3]matrix.Mat4
	f.palette = rayBuffer{address: 4096, mapped: unsafe.Pointer(&mapped), size: 192}
	f.staging.address = 2048
	if err := s.prepareSkin(g, &f); err != nil {
		t.Fatal(err)
	}
	if mapped[0] != pose1.world[0] || mapped[1] != pose1.world[1] || mapped[2] != pose2.world[0] ||
		s.pending[0].push.palette != 4096 || s.pending[2].push.palette != 4096+128 ||
		s.pending[0].push.paletteSize != 2 || s.pending[2].push.paletteSize != 1 || s.pending[2].push.vertices != 2048 {
		t.Fatal("mixed skin palettes crossed instance boundaries")
	}
}

func TestRayBLASVariants(t *testing.T) {
	g, s, items := cachedRayScene(5)
	items[1].mask, items[2].mask = 1, 0xffffff
	items[3].pose, items[4].pose = new(rayPose), new(rayPose)
	if items[0].meshKey(1) != items[0].meshKey(0) || items[3].meshKey(1) == items[3].meshKey(0) ||
		items[1].meshKey(0) != items[2].meshKey(0) || items[0].meshKey(0) == items[1].meshKey(0) {
		t.Fatal("incorrect BLAS sharing")
	}
	for _, i := range []int{1, 3, 4} {
		s.cache[items[i].meshKey(0)] = &rayBLAS{built: true, address: uint64(i + 1), scratch: 4096}
	}
	items[4].pose.revision++
	s.beginSlot(0)
	_, scratch, err := s.collect(g, 0, items, g.LogicalDevice.RayTracingLimits())
	if err != nil || scratch != 4096 || len(s.pending) != 1 || s.pending[0].pose != items[4].pose ||
		s.stats.AnimatedInstances != 2 || s.stats.BLASCount != 4 || s.packed[2].InstanceCustomIndexAndMask != 0xffffffff ||
		s.packed[1].InstanceCustomIndexAndMask != 0xff000001 || s.packed[1].AccelerationStructureReference != s.packed[2].AccelerationStructureReference {
		t.Fatalf("wrong BLAS selection: %+v, %v", s.stats, err)
	}
	build := &s.pending[0]
	build.masked = true
	var geometry vk.AccelerationStructureGeometryKHR
	build.blas.structure.handle = vk.AccelerationStructureKHR(unsafe.Pointer(new(int)))
	info := build.info(0, &geometry)
	if geometry.Flags != 0 || info.Mode != vc.BuildAccelerationStructureModeUpdateKHR || info.SrcAccelerationStructure != build.blas.structure.handle ||
		info.Flags&vc.BuildAccelerationStructureAllowUpdateBitKHR == 0 {
		t.Fatal("masked refit did not preserve geometry flags or source BLAS")
	}
	items[0].mask = 1 << 24
	if _, _, err := s.collect(g, 0, items, g.LogicalDevice.RayTracingLimits()); err == nil {
		t.Fatal("invalid offset overwrote ray mask")
	}
}

func BenchmarkRayPoseCapture(b *testing.B) {
	for _, name := range []string{"stationary", "animated"} {
		b.Run(name, func(b *testing.B) {
			var scene rayScene
			var rigs [64]SkinnedShaderDataHeader
			for i := range rigs {
				rigs[i].SetSkinPalette(make([]matrix.Mat4, 96))
				scene.capturePose(&rigs[i])
			}
			b.ReportAllocs()
			for b.Loop() {
				scene.retirePoses()
				for i := range rigs {
					if name == "animated" {
						rigs[i].jointTransforms[0][12]++
					}
					scene.capturePose(&rigs[i])
				}
			}
		})
	}
}

func BenchmarkRayAnimatedBLASPlanning(b *testing.B) {
	g, s, items := cachedRayScene(256)
	limits := g.LogicalDevice.RayTracingLimits()
	for i := range items {
		items[i].pose = &rayPose{revision: 1}
		s.cache[items[i].meshKey(0)] = &rayBLAS{built: true, address: uint64(i + 1), scratch: 4096}
	}
	s.pending = make([]rayBuild, 0, len(items))
	b.ReportAllocs()
	for b.Loop() {
		s.beginSlot(0)
		if _, _, err := s.collect(g, 0, items, limits); err != nil || len(s.pending) != len(items) {
			b.Fatalf("queued %d refits, %v", len(s.pending), err)
		}
	}
}
