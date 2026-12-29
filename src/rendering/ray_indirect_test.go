package rendering

import (
	"os"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/spirv"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

func TestRayIndirectModules(t *testing.T) {
	const dir = "../editor/editor_embedded_content/editor_content/renderer/spv/"
	for _, tc := range []struct {
		ext          string
		model        spirv.ExecutionModel
		first, count int
	}{
		{"comp", spirv.Compute, 0, 8},
		{"rgen", spirv.RayGeneration, 0, 6},
		{"rchit", spirv.ClosestHit, 8, 2},
		{"rahit", spirv.AnyHit, 7, 1},
		{"rmiss", spirv.Miss, 0, 0},
	} {
		t.Run(tc.ext, func(t *testing.T) {
			code, err := os.ReadFile(dir + "ray_indirect." + tc.ext + ".spv")
			if err != nil {
				t.Fatal(err)
			}
			checkRayIndirectLayout(t, code, tc.model, tc.first, tc.count, false)
		})
	}
}

func checkRayIndirectLayout(t *testing.T, code []byte, model spirv.ExecutionModel, first, count int, software bool) {
	t.Helper()
	const compute = vk.ShaderStageFlags(vc.ShaderStageComputeBit)
	m, err := spirv.Parse(code)
	if err != nil {
		t.Fatal(err)
	}
	stage, err := m.Reflect("main", model)
	if err != nil {
		t.Fatal(err)
	}
	if model == spirv.Compute && (stage.LocalSize[0].Value != 8 || stage.LocalSize[1].Value != 8 || stage.LocalSize[2].Value != 1) {
		t.Fatal(stage.LocalSize)
	}
	stages := compute
	if model != spirv.Compute {
		stages |= rayPipelineStages
	}
	bindings := rayIndirectBindings(stages)
	if software {
		bindings[1].DescriptorType = vc.DescriptorTypeStorageBuffer
	}
	if len(stage.Descriptors) != count {
		t.Fatalf("%d descriptors", len(stage.Descriptors))
	}
	for i, d := range stage.Descriptors {
		index := first + i
		if model == spirv.Compute && count == 6 && i > 0 {
			index++ // resolve has no traversal binding
		} else if software && i >= 4 {
			index++ // binding 5 is scratch for pending cells, binding 4 is never read
		} else if (model == spirv.RayGeneration || model == spirv.Compute && count == 8) && i >= 4 {
			index += 2 // hardware trace skips both display history buffers
		}
		b := bindings[index]
		want := spirv.StorageBuffer
		switch b.DescriptorType {
		case vc.DescriptorTypeAccelerationStructureKHR:
			want = spirv.AccelerationStructure
		case vc.DescriptorTypeUniformBuffer:
			want = spirv.UniformBuffer
		case vc.DescriptorTypeCombinedImageSampler:
			want = spirv.CombinedImageSampler
		}
		if d.Set != 0 || d.Binding != b.Binding || d.Count != b.DescriptorCount || d.Kind != want || b.StageFlags != stages {
			t.Fatalf("descriptor %d mismatched: %+v %+v", i, d, b)
		}
		if d.Binding == 6 && (d.Block == nil || d.Block.End != uint64(packedSize(rayLighting{}))) {
			t.Fatal("incorrect lighting block")
		}
		if software && d.Binding == 5 && (d.Block == nil || d.Block.RuntimeStride != 8 || d.NonReadable || d.NonWritable) {
			t.Fatal("software trace needs a read-write uvec2 work list")
		}
		if (d.Binding >= 7 || software && d.Binding == 1) && (d.Block == nil || d.Block.RuntimeStride != 4 || !d.NonWritable || d.NonReadable) {
			t.Fatalf("binding %d must be a readonly word buffer", d.Binding)
		}
	}
	if model == spirv.Compute || model == spirv.RayGeneration {
		if len(stage.PushConstants) != 1 || stage.PushConstants[0].Block.End != uint64(rayPushBytes) {
			t.Fatal("missing push constants")
		}
		for i, field := range stage.PushConstants[0].Block.Type.Members {
			if field.Offset == nil || *field.Offset != uint32(i*16) {
				t.Fatalf("field %d offset", i)
			}
		}
	} else if len(stage.PushConstants) != 0 {
		t.Fatal("unexpected payload layout")
	}
}

func TestRayIndirectReplacesScreenBounceOnlyWithGI(t *testing.T) {
	for _, gi := range []bool{true, false} {
		u := GlobalShaderData{ShadowOrigins: 0x3fffffff, SceneIndirect: matrix.Vec4{1.2, .9, .4, .2}}
		want := u.SceneIndirect
		var flags uint32 = 0xbfffffff
		if gi {
			want[2] = 0
			flags |= rayIndirectAmbientBit
		}
		prepareIndirectReceiver(&u, RayTracingSettings{Reflections: true, GlobalIllumination: gi})
		if u.ShadowOrigins != flags || u.SceneIndirect != want {
			t.Fatal("unexpected receiver flags or lost screen lighting", gi, u.ShadowOrigins, u.SceneIndirect)
		}
	}
	u := GlobalShaderData{SceneSky: matrix.Vec4{0, 0, 0, 1}, SceneIndirect: matrix.Vec4{1, .9, .4, 0}}
	s := DefaultRayTracingSettings()
	s.GlobalIllumination = true
	for _, bounce := range []matrix.Float{.4, 0} {
		u.ShadowOrigins = 0
		u.SceneIndirect[1], u.SceneIndirect[2] = .9, bounce
		p := rayPush(&u, s, 0)
		u.SceneIndirect[1] = 0
		prepareIndirectReceiver(&u, s)
		if (p.ao[3] != 0) != (u.ShadowOrigins&rayIndirectAmbientBit != 0) || u.SceneIndirect[2] != 0 {
			t.Fatal("AO encoding must match receiver after replacing raster bounce", bounce)
		}
	}
}

func TestRayIndirectReceiverEncoding(t *testing.T) {
	// Exhaust all 512 quantized receiver combinations on signed FP16 normals.
	// No sign or exponent bits or ambient material payload may be overwritten.
	if rayIndirectReceiverBit&((1<<30)-1) != 0 {
		t.Fatal("receiver metadata overlaps cascade origins")
	}
	const normalXY = uint32(0xb4383930)
	const normalZ = uint32(0x35ac)
	for q := uint32(0); q < 512; q++ {
		xy := normalXY&0xfff8fff8 | (q & 7) | ((q & 56) << 13)
		z := normalZ&0xfff8 | (q >> 6)
		unpacked := (xy & 7) | ((xy >> 13) & 56) | ((z & 7) << 6)
		if q != unpacked || xy&0xfff8fff8 != normalXY&0xfff8fff8 || z&0xfff8 != normalZ&0xfff8 {
			t.Fatalf("encoding %d as %d", q, unpacked)
		}
	}
}

func TestSurfaceDispatch(t *testing.T) {
	for name, pitch := range map[string]uint32{"": 16, "low": 20, "medium": 16, "high": 4, "ultra": 1, "custom": 2} {
		s := RayTracingSettings{GlobalIllumination: true, GIQuality: name, Denoise: true, GIDistance: 6, ShadowDistance: 9, MaxDistance: 10}
		w, h := s.surfaceExtent(1279, 721)
		if s.gridFilter() != (name == "" || name == "medium") {
			t.Fatalf("incorrect display grid path for %q", name)
		}
		p := indirectPush(new(GlobalShaderData), new(viewLights), s, new(rayLighting), 0)
		if w != (1278/pitch)+1 || h != (720/pitch)+1 || p.ao[2] != matrix.Float(pitch) {
			t.Fatalf("%q dispatch %d x %d, push %v", name, w, h, p.ao)
		}
		want := matrix.Float(31)
		if name == "low" {
			want = 25
		}
		if s.captureReach() != want {
			t.Errorf("%q reach %v, want %v", name, s.captureReach(), want)
		}
		s.Reflections = true
		if s.surfacePitch() != 1 || s.gridFilter() {
			t.Fatal("downsampled reflections")
		}
		s.Reflections, s.Denoise = false, false
		if s.surfacePitch() != 1 {
			t.Fatal("downsampled unfiltered capture")
		}
	}
}

func TestSurfaceSequenceSubmission(t *testing.T) {
	var e rayEffects
	var state globalUniformBufferSet
	var data rayLighting
	u := GlobalShaderData{Projection: matrix.Mat4Identity()}
	s := RayTracingSettings{GlobalIllumination: true, Denoise: true, Reflections: true}
	next := func() int {
		phase := e.samplePhase(&u, state.temporal, s.Denoise)
		e.prepareReceiver(&u, &state, s, &data, phase, true)
		e.prepareFilter(&u, s, &data)
		return int(e.push.shadows[2])
	}
	// Cross the wrap and start another cycle before switching modes.
	for i := range 8192 + 9 {
		if got := next(); got != i%8192 {
			t.Fatalf("submission %d, GI phase %d", i, got)
		}
		e.submitted()
	}
	s.GlobalIllumination = false
	if got := next(); got != 1 {
		t.Fatalf("reflection-only phase %d", got)
	}
	s.GlobalIllumination, s.Denoise = true, false
	if got := next(); got != 0 {
		t.Fatalf("raw phase %d", got)
	}
	s.Denoise = true
	taa := &gpuTemporal{active: true}
	state.temporal = taa
	for i := range 17 {
		taa.phase = (i + 3) % 8
		if got := next(); got != (i&^7)+taa.phase {
			t.Fatalf("TAA frame %d, phase %d", i, got)
		}
		e.submitted()
		taa.push.valid = 2
	}
	taa.push.valid, taa.phase = 0, 0
	if got := next(); got != 0 {
		t.Fatalf("cut retained phase %d", got)
	}
}

func TestRayIndirectLighting(t *testing.T) {
	s := RayTracingSettings{Reflections: true, MaxDistance: 32, ReflectionDistance: 11, ReflectionStrength: .8, MaxRoughness: .6, IndirectSamples: 8, MaxLights: 1, ShadowDistance: 12}
	u := GlobalShaderData{CameraPosition: matrix.Vec4{1, 2, 3, 0}, SceneSky: matrix.Vec4{1, .5, 0, 1}, SceneHorizon: matrix.Vec4{0, 0, 0, 2}}
	lights := viewLights{count: 5}
	lights.values[0].castsShadows = true
	u.LightInfos[0] = GPULightInfo{Type: int32(LightTypeSpot), Position: matrix.Vec3{2, 3, 4}, Intensity: 2, Diffuse: matrix.Vec3{.5, 1, .25}, Direction: matrix.Vec3{0, 0, -3}, Cutoff: .9, OuterCutoff: .7, Constant: 1, Linear: .2, Quadratic: .1, ClusterRange: 7}
	u.LightInfos[1] = GPULightInfo{Type: int32(LightTypePoint), Intensity: 1}
	u.LightInfos[2] = GPULightInfo{Type: int32(LightTypeDirectional), Intensity: 2, Ambient: matrix.Vec3{0, 0, .25}, Direction: matrix.Vec3{0, -2, 0}}
	u.LightInfos[3] = GPULightInfo{Type: int32(LightTypeDirectional), Intensity: 2}
	u.ClusterParams[0] = 1
	before := u
	var data rayLighting
	p := indirectPush(&u, &lights, s, &data, 3)
	if u != before || p.camera != (matrix.Vec4{1, 2, 3, 32}) || p.filter[0] != 2 || p.sunlight != (matrix.Vec4{1, .5, .5, 12}) || p.ao != (matrix.Vec4{11, .8, .6, 4}) || p.shadows != (matrix.Vec4{0, 0, 3, 0}) {
		t.Fatalf("reflection-only push %+v", p)
	}
	if data.lights[0] != (rayLocalLight{matrix.Vec4{2, 3, 4, 7}, matrix.Vec4{1, 2, .5, 1}, matrix.Vec4FromArray([4]float32{.2, .1, .9, .7}), matrix.Vec4{0, 0, -1, 1}}) || data.lights[1].position != (matrix.Vec4{0, 1, 0, -1}) {
		t.Fatal(data)
	}
	s.Reflections, s.GlobalIllumination = false, true
	s.GIDistance, s.GIStrength, s.IndirectSamples = 5, .4, 0
	u.ClusterParams[0] = 0
	p = indirectPush(&u, &lights, s, &data, 0)
	if p.ao != (matrix.Vec4{0, 0, 0, 1}) || p.shadows != (matrix.Vec4{5, .4, 0, 0}) || data.lights[0].position[3] != 0 {
		t.Fatalf("GI-only push %+v", p)
	}
	if n := testing.AllocsPerRun(100, func() { indirectPush(&u, &lights, s, &data, 4) }); n != 0 {
		t.Fatalf("allocated %v times", n)
	}
}

func TestRayIndirectLightBudget(t *testing.T) {
	lights := viewLights{count: MaxLocalLights}
	u := GlobalShaderData{}
	for i := range lights.count {
		u.LightInfos[i] = GPULightInfo{Type: int32(LightTypePoint), Position: matrix.Vec3{matrix.Float(i), 0, 0}, Intensity: 1}
	}
	// A full local budget must not suppress a subsequent directional light.
	u.LightInfos[lights.count-1] = GPULightInfo{Type: int32(LightTypeDirectional), Direction: matrix.Vec3{0, -1, 0}, Intensity: 1}
	for budget := 0; budget <= lights.count; budget++ {
		var data rayLighting
		p := indirectPush(&u, &lights, RayTracingSettings{MaxLights: budget}, &data, 0)
		locals := min(lights.count-1, budget)
		if p.filter[0] != matrix.Float(locals+1) || data.lights[locals].position != (matrix.Vec4{0, 1, 0, -1}) {
			t.Fatalf("lost directional light with budget %d", budget)
		}
		for i := range locals {
			if data.lights[i].position[0] != matrix.Float(i) {
				t.Fatalf("local light %d out of order with budget %d", i, budget)
			}
		}
	}
}

func BenchmarkRayIndirectLighting(b *testing.B) {
	s := RayTracingSettings{Reflections: true, GlobalIllumination: true, MaxLights: 8, IndirectSamples: 2}
	u := GlobalShaderData{}
	lights := viewLights{count: MaxLocalLights}
	for i := range lights.count {
		u.LightInfos[i] = GPULightInfo{Type: int32(LightTypeSpot), Intensity: 2, Direction: matrix.Vec3{1, 0, -1}, Diffuse: matrix.Vec3One()}
	}
	var data rayLighting
	b.ReportAllocs()
	for b.Loop() {
		indirectPush(&u, &lights, s, &data, 0)
	}
}
