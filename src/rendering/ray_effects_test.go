package rendering

import (
	"os"
	"testing"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/spirv"
	vc "kaijuengine.com/rendering/vulkan_const"
)

func TestLocalRayHandoffAfterAtlasUpload(t *testing.T) {
	var state globalUniformBufferSet
	cam := gridTestCamera(false)
	lights := gridTestLights(512)
	grid := &state.localGrid
	subset := grid.Legacy(cam, lights)
	u := globalShaderDataForCamera(cam, nil, subset, 0, matrix.Vec2{16, 8})
	grid.Build(&u, cam, lights)
	for i := range grid.Sources {
		grid.Record(i)[27] = uint32(30000 + i)
	}
	words := append([]uint32(nil), grid.Words...)
	state.localUploads[0] = &geometryBlock{mapped: unsafe.Slice((*byte)(unsafe.Pointer(&words[0])), len(words)*4)}
	u.LightInfos[1].FarPlane = -21
	state.handoffLocalRays(0, &u)
	handedOff := 0
	for i, source := range grid.Sources {
		base := localLightHeaderWords + i*localLightRecordWords
		if grid.LegacySlots[source] == 1 {
			handedOff++
			if words[base+22] != floatWord(-21) || words[base+27] != grid.Record(i)[27] {
				t.Fatal("ray handoff lost the raster fallback outside ray range")
			}
		} else if words[base+22] != grid.Record(i)[22] || words[base+27] != grid.Record(i)[27] {
			t.Fatal("ray selection displaced an unrelated raster shadow")
		}
	}
	if handedOff != 1 {
		t.Fatalf("handed off %d lights", handedOff)
	}
}

func checkRayEffectsLayout(t *testing.T, code []byte) {
	t.Helper()
	m, err := spirv.Parse(code)
	if err != nil {
		t.Fatal(err)
	}
	stage, err := m.Reflect("main", spirv.Compute)
	if err != nil {
		t.Fatal(err)
	}
	for i, n := range [...]uint32{8, 8, 1} {
		if stage.LocalSize[i].Value != n {
			t.Fatalf("local size %v", stage.LocalSize)
		}
	}
	if len(stage.PushConstants) != 1 {
		t.Fatalf("push constants %v", stage.PushConstants)
	}
	block := stage.PushConstants[0].Block
	var p rayEffectPush
	offsets := [...]uintptr{packedOffset(p, unsafe.Offsetof(p.sunlight)), packedOffset(p, unsafe.Offsetof(p.ao)), packedOffset(p, unsafe.Offsetof(p.camera)), packedOffset(p, unsafe.Offsetof(p.shadows)), packedOffset(p, unsafe.Offsetof(p.filter))}
	if block == nil || block.Start != 0 || block.End != uint64(rayPushBytes) || len(block.Type.Members) != len(offsets) {
		t.Fatalf("unexpected push constant block %+v", block)
	}
	for i, offset := range offsets {
		if field := block.Type.Members[i]; field.Offset == nil || uintptr(*field.Offset) != offset {
			t.Errorf("push constant member %d must start at %d", i, offset)
		}
	}
	bindings := rayEffectBindings()
	if len(stage.Descriptors) != len(bindings) {
		t.Fatalf("got %d descriptors, expected %d", len(stage.Descriptors), len(bindings))
	}
	kinds := map[vc.DescriptorType]spirv.DescriptorKind{
		vc.DescriptorTypeCombinedImageSampler:     spirv.CombinedImageSampler,
		vc.DescriptorTypeAccelerationStructureKHR: spirv.AccelerationStructure,
		vc.DescriptorTypeStorageBuffer:            spirv.StorageBuffer,
		vc.DescriptorTypeUniformBuffer:            spirv.UniformBuffer,
	}
	for i, d := range stage.Descriptors {
		b := bindings[i]
		if d.Set != 0 || d.Binding != b.Binding || d.Kind != kinds[b.DescriptorType] || d.Count != b.DescriptorCount ||
			uint32(b.StageFlags) != uint32(vc.ShaderStageComputeBit) {
			t.Errorf("descriptor %d: driver %+v, shader %+v", i, b, d)
		}
	}
	for _, test := range []struct {
		index       int
		stride      uint64
		read, write bool
	}{{2, 8, false, true}, {3, 4, true, true}, {4, 8, true, false}, {5, 8, false, true}, {7, 4, true, false}} {
		d := stage.Descriptors[test.index]
		if d.Block == nil || d.Block.RuntimeStride != test.stride || d.NonReadable == test.read || d.NonWritable == test.write {
			t.Errorf("wrong storage layout/access at binding %d: %+v", test.index, d)
		}
	}
	lighting := stage.Descriptors[6].Block
	var data rayLighting
	if lighting == nil || lighting.End != uint64(packedSize(data)) || len(lighting.Type.Members) != 5 {
		t.Fatalf("wrong lighting block %+v", lighting)
	}
	for i, offset := range []uintptr{packedOffset(data, unsafe.Offsetof(data.previous)), packedOffset(data, unsafe.Offsetof(data.depth)), packedOffset(data, unsafe.Offsetof(data.lights)), packedOffset(data, unsafe.Offsetof(data.raster)), packedOffset(data, unsafe.Offsetof(data.jitter))} {
		if field := lighting.Type.Members[i]; field.Offset == nil || uintptr(*field.Offset) != offset {
			t.Fatalf("lighting member %d must start at %d", i, offset)
		}
	}
	array := lighting.Type.Members[2].Type
	var light rayLocalLight
	if array.Length.Value != MaxLocalLights || uintptr(array.ArrayStride) != packedSize(light) || len(array.Element.Members) != 4 {
		t.Fatalf("wrong local light stride or count %+v", array)
	}
	for i, offset := range []uintptr{packedOffset(light, unsafe.Offsetof(light.position)), packedOffset(light, unsafe.Offsetof(light.radiation)), packedOffset(light, unsafe.Offsetof(light.falloff)), packedOffset(light, unsafe.Offsetof(light.cone))} {
		if field := array.Element.Members[i]; field.Offset == nil || uintptr(*field.Offset) != offset {
			t.Fatalf("light member %d must start at %d", i, offset)
		}
	}
}

func TestRayShadowVariantsKeepRasterInterface(t *testing.T) {
	load := func(path string) *spirv.Interface {
		t.Helper()
		code, err := os.ReadFile("../editor/editor_embedded_content/editor_content/renderer/spv/" + path)
		if err != nil {
			t.Fatal(err)
		}
		m, err := spirv.Parse(code)
		if err != nil {
			t.Fatal(err)
		}
		stage, err := m.Reflect("main", spirv.Fragment)
		if err != nil {
			t.Fatal(err)
		}
		return stage
	}
	for _, name := range []string{"pbr.frag.spv", "pbr_opaque.frag.spv", "pbr_masked.frag.spv"} {
		stock, ray := load(name), load(rayShadowVariant(name))
		if len(stock.Inputs) != len(ray.Inputs) || len(stock.Outputs) != len(ray.Outputs) || len(stock.Descriptors) != len(ray.Descriptors) || len(ray.PushConstants) != 0 {
			t.Fatalf("%s changed the raster interface", name)
		}
		for i, d := range stock.Descriptors {
			r := ray.Descriptors[i]
			if d.Binding != r.Binding || d.Set != r.Set || d.Kind != r.Kind || d.Count != r.Count || (d.Block == nil) != (r.Block == nil) || d.Block != nil && (d.Block.End != r.Block.End || d.Block.RuntimeStride != r.Block.RuntimeStride) {
				t.Fatalf("%s descriptor %d changed: %+v vs %+v", name, i, d, r)
			}
		}
	}
	for _, name := range []string{"pbr_transparent.frag.spv", "basic.frag.spv", "custom.frag.spv", ""} {
		if got := rayShadowVariant(name); got != "" {
			t.Errorf("replaced %q with %q", name, got)
		}
	}
}

func TestRayEffectSettings(t *testing.T) {
	u := GlobalShaderData{CameraPosition: matrix.Vec4{1, 2, 3, 1}, SceneSunRadiance: matrix.Vec4{0, 0, 0, 2},
		SceneSky: matrix.Vec4{0, 0, 0, 1}, SceneIndirect: matrix.Vec4{2, 0.7, 0, 0.4}}
	u.LightInfos[1].Direction = matrix.Vec3{0, -2, 0}
	s := DefaultRayTracingSettings()
	p := rayPush(&u, s, 6)
	if p.sunlight != (matrix.Vec4{0, 1, 0, s.ContactDistance}) || p.camera != (matrix.Vec4{1, 2, 3, s.MaxDistance}) ||
		p.ao != (matrix.Vec4{s.AORadius, s.AOStrength, 6, 0}) {
		t.Fatalf("unexpected ray constants %+v", p)
	}
	s.AmbientOcclusion = false
	p = rayPush(&u, s, 0)
	if p.ao[0] != 0 || p.ao[3] != 1 || p.sunlight[3] == 0 {
		t.Fatalf("contact-only request lost raster AO/indirect material %+v", p)
	}
	s.AmbientOcclusion, s.ContactShadows = true, false
	u.SkyParams[0] = 1
	u.SceneIndirect[2] = 0.1
	p = rayPush(&u, s, 0)
	if p.ao[0] == 0 || p.ao[3] != 2 || p.sunlight[3] != 0 {
		t.Fatalf("AO-only request lost skylight/bounce %+v", p)
	}
	s.ContactShadows = true
	for _, sun := range []matrix.Float{0, -1, MaxLocalLights + 1} {
		u.SceneSunRadiance[3] = sun
		p = rayPush(&u, s, 0)
		if p.sunlight[3] != 0 || p.ao[0] == 0 {
			t.Fatalf("invalid sun index %f affected AO or traced contact shadows %+v", sun, p)
		}
	}
	u.SceneIndirect[3] = -1
	if rayPush(&u, s, 1) != (rayEffectPush{}) {
		t.Fatal("ray queries changed the cascade debug view")
	}
	u.SceneIndirect[3] = 0
	u.SkyTint[3] = 1
	if rayPush(&u, s, 1) != (rayEffectPush{}) {
		t.Fatal("ray queries changed the skylight debug view")
	}
}

func TestRayEffectAttachments(t *testing.T) {
	desc := make([]RenderPassAttachmentDescriptionCompiled, 3)
	pass := &RenderPass{construction: RenderPassDataCompiled{AttachmentDescriptions: desc}}
	textures := []*Texture{{Key: "opaque.color"}, {Key: "opaque.position"}, {Key: "opaque.normal"}}
	for i, tex := range textures {
		tex.Width, tex.Height = 1279, 719
		tex.Format = gpu_types.FormatR16g16b16a16Sfloat
		desc[i].Samples = gpu_types.SampleCount1Bit
		desc[i].Image.Usage = gpu_types.ImageUsageSampledBit
	}
	textures[1].Format = gpu_types.FormatR32g32b32a32Sfloat
	if rayEffectsCompatible(pass, textures) {
		t.Fatal("accepted nontransferable opaque color")
	}
	desc[0].Image.Usage |= gpu_types.ImageUsageTransferDstBit
	if !rayEffectsCompatible(pass, textures) || rayEffectsCompatible(nil, textures) || rayEffectsCompatible(pass, textures[:2]) {
		t.Fatal("unexpected opaque attachment selection")
	}
	for i, tex := range textures {
		desc[i].Samples = gpu_types.SampleCount2Bit
		if rayEffectsCompatible(pass, textures) {
			t.Fatalf("accepted multisampled attachment %d", i)
		}
		desc[i].Samples = gpu_types.SampleCount1Bit
		tex.Height++
		if rayEffectsCompatible(pass, textures) {
			t.Fatalf("accepted unequal extents on attachment %d", i)
		}
		tex.Height--
	}
}

func BenchmarkRayEffectPush(b *testing.B) {
	u := GlobalShaderData{SceneSunRadiance: matrix.Vec4{0, 0, 0, 1}}
	u.LightInfos[0].Direction = matrix.Vec3{1, -2, 1}
	s := DefaultRayTracingSettings()
	b.ReportAllocs()
	for b.Loop() {
		rayPush(&u, s, 1)
	}
}

func TestRayShadowLightSelection(t *testing.T) {
	s := DefaultRayTracingSettings()
	s.DirectionalShadows, s.LocalShadows = true, true
	s.SunRadius, s.LocalRadius, s.Samples, s.MaxLights = .008, .06, 4, 2
	u := GlobalShaderData{SceneSunRadiance: matrix.Vec4{1, 1, 1, 1}}
	u.ClusterParams[0] = 2
	lights := viewLights{count: 7}
	for i := range lights.count {
		lights.values[i].castsShadows = true
		u.LightInfos[i] = GPULightInfo{
			Type: int32(LightTypePoint), Position: matrix.Vec3{matrix.Float(i), 0, 2},
			Intensity: 3, Diffuse: matrix.Vec3{.5, .25, 1}, Constant: 1, Linear: .1, Quadratic: .02,
			FarPlane: 50, ShadowIndex: -1, ClusterRange: 14,
		}
	}
	u.LightInfos[0].Type = int32(LightTypeDirectional)
	u.LightInfos[0].Direction = matrix.Vec3{0, -2, 0}
	u.LightInfos[0].ShadowIndex = 0
	lights.values[1].castsShadows = false
	u.LightInfos[2].Intensity = 0
	u.LightInfos[3].ShadowIndex = 1 // local raster map must not be replaced
	u.LightInfos[5].Type = int32(LightTypeSpot)
	u.LightInfos[5].Direction = matrix.Vec3{0, 0, -2}
	u.LightInfos[5].Cutoff, u.LightInfos[5].OuterCutoff = .9, .8
	before := u
	var data rayLighting
	e := rayEffects{push: rayPush(&u, s, 0)}
	e.prepareLights(&u, &lights, s, &data)
	if !e.directional || !e.local || e.lightCount != 2 || e.push.filter[0] != 2 ||
		e.push.shadows != (matrix.Vec4{s.ShadowDistance, .008, .06, 4}) || e.push.sunlight != (matrix.Vec4{0, 1, 0, 0}) {
		t.Fatalf("wrong direct shadow settings or duplicated contact %+v", e.push)
	}
	for i := range lights.count {
		want := before.LightInfos[i]
		if i == 0 || i == 4 || i == 5 {
			want.FarPlane = -float32(s.MaxDistance)
		}
		if got := u.LightInfos[i]; got != want {
			t.Errorf("light %d: got %+v, want %+v", i, got, want)
		}
	}
	point, spot := data.lights[0], data.lights[1]
	if point.position != (matrix.Vec4{4, 0, 2, 14}) || point.cone != (matrix.Vec4{}) || point.radiation != (matrix.Vec4{1.5, .75, 3, 1}) ||
		spot.position != (matrix.Vec4{5, 0, 2, 14}) || spot.cone != (matrix.Vec4{0, 0, -1, 1}) || spot.falloff != (matrix.Vec4FromArray([4]float32{.1, .02, .9, .8})) {
		t.Fatalf("incorrect local light packing: %+v %+v", point, spot)
	}
	u = before
	u.ClusterParams[0] = 0
	u.SceneSunRadiance[3] = 0
	e.push = rayPush(&u, s, 0)
	e.prepareLights(&u, &lights, s, &data)
	if e.directional || !e.local || data.lights[0].position[3] != 0 || u.LightInfos[0] != before.LightInfos[0] {
		t.Fatal("legacy lamp range or missing sun changed local-only lighting")
	}
	u = before
	s.DirectionalShadows, s.LocalShadows = false, false
	e.push = rayPush(&u, s, 0)
	e.prepareLights(&u, &lights, s, &data)
	if e.directional || e.local || e.lightCount != 0 || e.push.sunlight[3] != s.ContactDistance || u != before {
		t.Fatal("short-range effects altered raster lighting")
	}
}

func TestRayHistoryWithSpatialUpscaling(t *testing.T) {
	var h rayHistory
	u := GlobalShaderData{Projection: matrix.Mat4Identity()}
	taa := gpuTemporal{active: true}
	taa.key.spatial = true
	taa.push.raster = 672 | 946<<16
	for i := range 9 {
		if h.samplePhase(&u, &taa, true) != i%8 || h.ready != (i > 0) {
			t.Fatal("spatial upscaling reset independent GI filtering", i)
		}
		h.recorded = true
		h.submitted()
	}
	taa.push.raster++
	if h.samplePhase(&u, &taa, true) != 0 || h.ready {
		t.Fatal("spatial raster size change kept stale history")
	}
	h.recorded = true
	h.submitted()
	taa.key.spatial, taa.push.valid = false, 2
	if h.samplePhase(&u, &taa, true) != 0 || h.ready {
		t.Fatal("switch to jittered rendering retained unjittered history")
	}
}

func TestRayHistorySubmissionAndViewport(t *testing.T) {
	var h rayHistory
	u := GlobalShaderData{Projection: matrix.Mat4Identity()}
	taa := gpuTemporal{active: true, phase: 6}
	for i := range 17 {
		if got := h.samplePhase(&u, nil, true); got != i%8 || h.dst != i%2 || h.ready != (i > 0) {
			t.Fatalf("editor history at frame %d: phase=%d dst=%d ready=%t", i, got, h.dst, h.ready)
		}
		h.next[0], h.recorded = matrix.Float(i+1), true
		h.submitted()
		if h.previous[0] != matrix.Float(i+1) || h.recorded {
			t.Fatalf("history not committed at %d", i)
		}
	}
	u.Projection[0] *= 2
	if h.samplePhase(&u, nil, true) != 0 || h.ready {
		t.Fatal("pane resize kept stale history")
	}
	h.recorded = true
	h.submitted()
	h.submitted() // skipped ray dispatch
	if h != (rayHistory{}) {
		t.Fatal("missed frame did not invalidate history")
	}
	h.ready = true
	if h.samplePhase(&u, &taa, true) != taa.phase || h.ready {
		t.Fatal("TAA cut did not invalidate ray history")
	}
	taa.push.valid = 2
	h.ready = true
	if h.samplePhase(&u, &taa, true) != taa.phase || !h.ready {
		t.Fatal("TAA jitter broke reprojection")
	}
	taa.push.raster = 640 | 360<<16
	if h.samplePhase(&u, &taa, true) != taa.phase || h.ready {
		t.Fatal("scaled dispatch reused a different history stride")
	}
	h.recorded = true
	h.submitted()
	if h.samplePhase(&u, &taa, true) != taa.phase || !h.ready {
		t.Fatal("scaled dispatch did not retain compatible history")
	}
	taa.active = false
	if h.samplePhase(&u, &taa, false) != 0 {
		t.Fatal("unfiltered rays should stay stable")
	}
}

func TestRayDenoiserReceiverMotion(t *testing.T) {
	var data rayLighting
	var pos, motion Texture
	motion.Width, motion.Height = 1280, 720
	taa := gpuTemporal{active: true, width: 1280, height: 720, rigidTexture: &motion}
	taa.push = temporalPush{valid: 3 | 16, jitter: matrix.Vec4{.25, -.3, .125, -.2}, raster: 640 | 360<<16}
	size := taa.rasterExtent()
	if got := data.setRaster(size.Width, size.Height, &pos, &taa, true); got != &motion ||
		data.raster != [4]uint32{640, 360, 3, 1} || data.jitter != taa.push.jitter {
		t.Fatalf("wrong receiver or sample grid: %v %v", data.raster, data.jitter)
	}
	taa.rigidTexture = nil
	if data.setRaster(640, 360, &pos, &taa, true) != &pos || data.raster != [4]uint32{640, 360, 3, 0} {
		t.Fatal("pure departure should still use strict background rejection")
	}
	taa.rigidTexture = &motion
	if data.setRaster(640, 360, &pos, &taa, false) != &pos || data.raster != [4]uint32{640, 360} {
		t.Fatal("unfiltered pass lost active extent or enabled motion")
	}
	taa.push.valid = 0
	if data.setRaster(640, 360, &pos, &taa, true) != &pos || data.raster != [4]uint32{640, 360} || data.jitter != (matrix.Vec4{}) {
		t.Fatal("a camera cut retained stale motion")
	}
	if data.setRaster(1280, 720, &pos, nil, true) != &pos || data.raster != [4]uint32{1280, 720} {
		t.Fatal("native camera-only dispatch failed")
	}
}

func BenchmarkRayProductionLights(b *testing.B) {
	var lights viewLights
	var u GlobalShaderData
	var data rayLighting
	var e rayEffects
	lights.count = MaxLocalLights
	for i := range lights.count {
		lights.values[i].castsShadows = i%2 == 0
		u.LightInfos[i] = GPULightInfo{ShadowIndex: -1, Type: int32(LightTypeSpot), Direction: matrix.Vec3{0, -1, 1}, Intensity: 1}
	}
	s := DefaultRayTracingSettings()
	s.LocalShadows, s.MaxLights = true, 8
	b.ReportAllocs()
	for b.Loop() {
		e.push = rayPush(&u, s, 0)
		e.prepareLights(&u, &lights, s, &data)
	}
}
