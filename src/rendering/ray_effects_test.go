package rendering

import (
	"testing"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/spirv"
	vc "kaijuengine.com/rendering/vulkan_const"
)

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
	offsets := [...]uintptr{unsafe.Offsetof(p.sunlight), unsafe.Offsetof(p.ao), unsafe.Offsetof(p.camera)}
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
	}
	for i, d := range stage.Descriptors {
		b := bindings[i]
		if d.Set != 0 || d.Binding != b.Binding || d.Kind != kinds[b.DescriptorType] || d.Count != b.DescriptorCount ||
			uint32(b.StageFlags) != uint32(vc.ShaderStageComputeBit) {
			t.Errorf("descriptor %d: driver %+v, shader %+v", i, b, d)
		}
	}
	output := stage.Descriptors[2]
	if !output.NonReadable || output.Block == nil || output.Block.RuntimeStride != 8 {
		t.Errorf("expected write-only RGBA16F output, got %+v", output)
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
