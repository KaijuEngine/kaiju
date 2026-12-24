package rendering

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/rendering/spirv"
	vc "kaijuengine.com/rendering/vulkan_const"
)

func stockStage(t *testing.T, file string) []byte {
	t.Helper()
	b, err := os.ReadFile("../editor/editor_embedded_content/editor_content/renderer/spv/" + file + ".spv")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestReflectionPublishesOnlyACompleteInterface(t *testing.T) {
	d := ShaderData{Name: "example", DrawInstanceData: "pbr", VertexSpv: "vert", FragmentSpv: "frag", SamplerLabels: []string{"Base Color"}}
	vertex, fragment := stockStage(t, "pbr.vert"), stockStage(t, "pbr.frag")
	if err := ReflectShader(&d, map[string][]byte{"Fragment": fragment, "Vertex": vertex}); err != nil {
		t.Fatal(err)
	}
	saved, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []map[string][]byte{
		{"Vertex": vertex},
		{"Vertex": vertex, "Fragment": vertex},
		{"Vertex": vertex, "Fragment": fragment[:12]},
		{"Vertex": vertex, "Fragment": stockStage(t, "ui_nine.frag")},
		{"Vertex": stockStage(t, "pbr_paged.vert"), "Fragment": fragment},
		{"Vertex": vertex, "Compute": stockStage(t, "temporal.comp")},
		{"Vertex": vertex, "Invalid": fragment},
	} {
		if err := ReflectShader(&d, bad); err == nil {
			t.Fatal("accepted invalid stage combination")
		}
		if b, _ := json.Marshal(d); string(b) != string(saved) {
			t.Fatal("failed build changed last good metadata")
		}
	}
	var reloaded ShaderData
	if err := json.Unmarshal(saved, &reloaded); err != nil {
		t.Fatal(err)
	}
	sd := reloaded.Compile()
	if sd.LayoutVersion != ShaderLayoutVersion || sd.DrawInstanceDataName() != "pbr" || sd.SamplerLabels[0] != "Base Color" ||
		sd.DescriptorCount(1, vc.DescriptorTypeCombinedImageSampler) != 4 || sd.Stride() != 116 {
		t.Fatal("incomplete serialized interface")
	}
	db := assets.NewMockDB(map[string][]byte{"vert": vertex, "frag": fragment})
	if _, err := sd.readStage(db, "Vertex", "vert"); err != nil {
		t.Fatal(err)
	}
	db.AddFile("vert", stockStage(t, "basic.vert"))
	if _, err := sd.readStage(db, "Vertex", "vert"); err == nil {
		t.Fatal("accepted stale SPIR-V")
	}
	cache := NewShaderCache(nil, db)
	old, _ := cache.Shader(sd)
	if err := cache.ValidateReload(sd); err != nil {
		t.Fatal(err)
	}
	other := sd
	other.DrawInstanceData = "basic"
	if cache.ValidateReload(other) == nil || old.data.DrawInstanceData != "pbr" {
		t.Fatal("changed live draw type")
	}
	// Simulate a replaced SPIR-V file between validation and the render
	// thread consuming the queue. This must fail before a Vulkan call.
	cache.pendingShaders = nil
	old.RenderId.graphicsPipeline.Handle = testReadyMeshID().vertexBuffer.Handle
	previous := old.RenderId
	next := sd
	next.SamplerLabels = []string{"replacement"}
	cache.ReloadShader(next)
	cache.CreatePending()
	if old.RenderId != previous || old.data.SamplerLabels[0] != "Base Color" || len(cache.reloads) != 0 {
		t.Fatal("a failed pipeline replacement discarded the working shader")
	}
}

func TestSkinnedPBRSeparatesSkyFromJointStorage(t *testing.T) {
	d := ShaderData{Name: "pbr_skinned"}
	if err := ReflectShader(&d, map[string][]byte{
		"Vertex": stockStage(t, "pbr_skinned.vert"), "Fragment": stockStage(t, "pbr.frag"),
	}); err != nil {
		t.Fatal(err)
	}
	sd := d.Compile()
	if !sd.skyField || sd.DescriptorCount(skyProbeBinding, vc.DescriptorTypeStorageBuffer) != 1 {
		t.Fatal("missing view-owned sky probe binding")
	}
	if buffers := sd.DrawBuffers(); len(buffers) != 1 || buffers[0].Binding != jointBinding {
		t.Fatal("only the joint block belongs to each instance")
	}
	for _, l := range sd.SelectLayout("Fragment").Layouts {
		if l.Binding == skyProbeBinding {
			l.Block.RuntimeStride = 8
			if sd.validateInterface() == nil {
				t.Fatal("accepted an incompatible sky probe stride")
			}
		}
	}
}

func TestCombineReflectsViewPostBuffer(t *testing.T) {
	for _, name := range []string{"combine", "combine_distortion"} {
		t.Run(name, func(t *testing.T) {
			d := ShaderData{Name: name}
			if err := ReflectShader(&d, map[string][]byte{
				"Vertex": stockStage(t, "combine.vert"), "Fragment": stockStage(t, name+".frag"),
			}); err != nil {
				t.Fatal(err)
			}
			sd := d.Compile()
			if !sd.postField || sd.DescriptorCount(postDataBinding, vc.DescriptorTypeStorageBuffer) != 1 || len(sd.DrawBuffers()) != 0 {
				t.Fatal("expected one view-owned post buffer and no per-instance buffers")
			}
			layouts := sd.SelectLayout("Fragment").Layouts
			for i := range layouts {
				l := &layouts[i]
				if l.Binding == postDataBinding {
					l.NonWritable = false
					if sd.validateInterface() == nil {
						t.Fatal("accepted writable post storage")
					}
				}
			}
		})
	}
}

func TestOversizedDescriptorArrayRejected(t *testing.T) {
	tex := ShaderLayout{Kind: spirv.CombinedImageSampler, Type: "sampler2D", Binding: 1, Count: 1 << 30, Image: &spirv.Image{Dim: "2D"}}
	if err := validateStages([]ShaderLayoutGroup{{Type: "Fragment", Layouts: []ShaderLayout{tex}}}, "custom"); err == nil {
		t.Fatal("accepted a material that cannot fit in an empty descriptor pool")
	}
	tex.Count = MaxMaterialTextures
	shadow := tex
	shadow.Count, shadow.Binding = 1, 2
	if err := validateStages([]ShaderLayoutGroup{{Type: "Fragment", Layouts: []ShaderLayout{tex, shadow}}}, "custom"); err == nil {
		t.Fatal("material and shadows must fit in the same pool")
	}
}

func TestSharedSamplerLimits(t *testing.T) {
	layout := DescriptorSetLayoutStructure{Types: []DescriptorSetLayoutStructureType{
		{Type: vc.DescriptorTypeCombinedImageSampler, Binding: 1, Count: 3, Flags: vc.ShaderStageVertexBit | vc.ShaderStageFragmentBit},
		{Type: vc.DescriptorTypeCombinedImageSampler, Binding: 2, Count: 2, Flags: vc.ShaderStageFragmentBit},
		{Type: vc.DescriptorTypeCombinedImageSampler, Binding: 3, Count: 2, Flags: vc.ShaderStageVertexBit},
	}}
	limits := GPUPhysicalDeviceLimits{
		MaxDescriptorSetSamplers: 7, MaxDescriptorSetSampledImages: 8,
		MaxPerStageDescriptorSamplers: 6, MaxPerStageDescriptorSampledImages: 5,
	}
	if uab, err := layout.validateSamplerLimits(&limits, false); err != nil || uab {
		t.Fatalf("expected ordinary pass: uab=%v err=%v", uab, err)
	}
	limits.MaxDescriptorSetSamplers--
	if _, err := layout.validateSamplerLimits(&limits, false); err == nil {
		t.Fatal("exceeded layout sampler limit")
	}
	limits.MaxDescriptorSetSamplers++
	limits.MaxPerStageDescriptorSampledImages--
	if _, err := layout.validateSamplerLimits(&limits, false); err == nil {
		t.Fatal("exceeded per-stage sampled image limit")
	}

	// MoltenVK-like limits: ordinary per-stage samplers capped at 16 while
	// update-after-bind limits are much larger.
	pbr := DescriptorSetLayoutStructure{Types: []DescriptorSetLayoutStructureType{
		{Type: vc.DescriptorTypeCombinedImageSampler, Binding: 1, Count: 4, Flags: vc.ShaderStageFragmentBit},
		{Type: vc.DescriptorTypeCombinedImageSampler, Binding: 2, Count: 20, Flags: vc.ShaderStageFragmentBit},
		{Type: vc.DescriptorTypeCombinedImageSampler, Binding: 3, Count: 20, Flags: vc.ShaderStageFragmentBit},
	}}
	molten := GPUPhysicalDeviceLimits{
		MaxDescriptorSetSamplers: 80, MaxDescriptorSetSampledImages: 1280,
		MaxPerStageDescriptorSamplers: 16, MaxPerStageDescriptorSampledImages: 256,
		MaxDescriptorSetUpdateAfterBindSamplers:         500000,
		MaxDescriptorSetUpdateAfterBindSampledImages:    1000000,
		MaxPerStageDescriptorUpdateAfterBindSamplers:    500000,
		MaxPerStageDescriptorUpdateAfterBindSampledImages: 1000000,
	}
	if _, err := pbr.validateSamplerLimits(&molten, false); err == nil {
		t.Fatal("expected failure when update-after-bind is disabled")
	}
	if uab, err := pbr.validateSamplerLimits(&molten, true); err != nil || !uab {
		t.Fatalf("expected update-after-bind fallback: uab=%v err=%v", uab, err)
	}
	molten.MaxPerStageDescriptorUpdateAfterBindSamplers = 43
	if _, err := pbr.validateSamplerLimits(&molten, true); err == nil {
		t.Fatal("exceeded update-after-bind per-stage sampler limit")
	}
	molten.MaxPerStageDescriptorUpdateAfterBindSamplers = 500000
	molten.MaxDescriptorSetUpdateAfterBindSampledImages = 43
	if _, err := pbr.validateSamplerLimits(&molten, true); err == nil {
		t.Fatal("exceeded update-after-bind layout sampled image limit")
	}
	molten.MaxDescriptorSetUpdateAfterBindSampledImages = 1000000
	molten.MaxPerStageDescriptorUpdateAfterBindSamplers = 0
	if _, err := pbr.validateSamplerLimits(&molten, true); err == nil {
		t.Fatal("accepted zero update-after-bind sampler limit")
	}
	molten.MaxPerStageDescriptorUpdateAfterBindSamplers = 500000
	withDynamic := DescriptorSetLayoutStructure{Types: append(
		append([]DescriptorSetLayoutStructureType(nil), pbr.Types...),
		DescriptorSetLayoutStructureType{Type: vc.DescriptorTypeUniformBufferDynamic, Binding: 4, Count: 1, Flags: vc.ShaderStageFragmentBit},
	)}
	if _, err := withDynamic.validateSamplerLimits(&molten, true); err == nil {
		t.Fatal("accepted dynamic buffer with update-after-bind fallback")
	}
}

func TestDescriptorAllocationFailureLeavesDrawRetryable(t *testing.T) {
	mat := &Material{Shader: &Shader{}}
	group := DrawInstanceGroup{MaterialInstance: mat}
	var state DrawInstanceViewState
	if err := group.generateInstanceDriverData(&GPUDevice{}, mat, &state); err == nil || state.generatedSets {
		t.Fatal("missing layout marked an unallocated draw ready")
	}
}

func TestDescriptorMergeValidatesSlots(t *testing.T) {
	a := ShaderLayout{Kind: spirv.StorageBuffer, Source: "buffer", Type: "StorageBuffer", Binding: 2, Count: 1}
	b := ShaderLayout{Kind: spirv.CombinedImageSampler, Type: "sampler2D", Source: "uniform", Binding: 2, Count: 20}
	groups := []ShaderLayoutGroup{{Type: "Vertex", Layouts: []ShaderLayout{a}}, {Type: "Fragment", Layouts: []ShaderLayout{b}}}
	if _, err := mergeDescriptorLayouts(groups); err == nil || !strings.Contains(err.Error(), "set 0 binding 2") {
		t.Fatalf("conflicting skin and shadow declarations: %v", err)
	}
	groups[0].Layouts[0].Set = 1
	merged, err := mergeDescriptorLayouts(groups)
	if err != nil || len(merged.Types) != 2 || merged.Types[0].Set != 0 || merged.Types[1].Set != 1 {
		t.Fatalf("cross-set merge: %+v %v", merged, err)
	}
	groups[0].Layouts[0] = b
	groups[0].Layouts[0].Count = 1
	if _, err := mergeDescriptorLayouts(groups); err == nil {
		t.Fatal("accepted conflicting descriptor counts")
	}
	groups[0].Layouts[0] = b
	merged, err = mergeDescriptorLayouts(groups)
	if err != nil || len(merged.Types) != 1 || merged.Types[0].Flags != vc.ShaderStageVertexBit|vc.ShaderStageFragmentBit {
		t.Fatalf("visibility merge: %+v %v", merged, err)
	}
	groups[0].Layouts[0].Image = &spirv.Image{Dim: "2D"}
	groups[1].Layouts[0].Image = &spirv.Image{Dim: "Cube"}
	if _, err := mergeDescriptorLayouts(groups); err == nil {
		t.Fatal("accepted conflicting image dimensions")
	}
	groups[0].Layouts[0] = ShaderLayout{Set: -1, Type: "sampler2D", Binding: 2, Source: "uniform", Count: 20}
	groups[1].Layouts[0] = groups[0].Layouts[0]
	groups[1].Layouts[0].Set = 0
	legacy := ShaderData{LayoutGroups: groups}
	compiled := legacy.Compile()
	if compiled.DescriptorCount(2, vc.DescriptorTypeCombinedImageSampler) != 20 || len(compiled.ToDescriptorSetLayoutStructure().Types) != 1 {
		t.Fatal("legacy set normalization failed")
	}
}

func TestBlockCompatibilityUsesOffsetsAndStrides(t *testing.T) {
	block := func() *spirv.Type {
		return &spirv.Type{Kind: spirv.Struct, Members: []spirv.Member{{Offset: new(uint32(0)), Type: &spirv.Type{Kind: spirv.Array, ArrayStride: 16, Length: spirv.Dimension{Value: 4}, Element: &spirv.Type{Kind: spirv.Float, Width: 32}}}}}
	}
	a, b := block(), block()
	b.Members[0].Name = "renamed"
	b.Members[0].Type.ID = 123
	b.Members = append(b.Members, spirv.Member{Offset: new(uint32(64)), Type: &spirv.Type{Kind: spirv.Float, Width: 32}})
	if !compatibleType(a, b, true) || compatibleType(a, b, false) {
		t.Fatal("global prefix comparison")
	}
	global := func(stage string, typ *spirv.Type) ShaderLayoutGroup {
		return ShaderLayoutGroup{Type: stage, Layouts: []ShaderLayout{{
			Kind: spirv.UniformBuffer, Count: 1, Block: &spirv.Block{Type: typ},
		}}}
	}
	c := block()
	c.Members = append(c.Members, spirv.Member{Offset: new(uint32(80)), Type: b.Members[1].Type})
	if _, err := mergeDescriptorLayouts([]ShaderLayoutGroup{
		global("Vertex", a), global("Geometry", b), global("Fragment", c),
	}); err == nil {
		t.Fatal("short vertex prefix hid conflicting geometry and fragment offsets")
	}
	*b.Members[0].Offset = 16
	if compatibleType(a, b, true) {
		t.Fatal("ignored offset")
	}
	*b.Members[0].Offset = 0
	b.Members[0].Type.ArrayStride = 4
	if compatibleType(a, b, true) {
		t.Fatal("ignored stride")
	}
}

func TestReflectionChecksPassAndPushRange(t *testing.T) {
	data := ShaderData{Name: "vfx_transparent", VertexSpv: "v", FragmentSpv: "f"}
	if err := ReflectShader(&data, map[string][]byte{"Vertex": stockStage(t, "vfx.vert"), "Fragment": stockStage(t, "vfx.frag")}); err != nil {
		t.Fatal(err)
	}
	sd := data.Compile()
	formats := []string{"R16g16b16a16Sfloat", "R16Sfloat"}
	if !reflect.DeepEqual(sd.drawInputs, []shaderDrawInput{{index: 0, binding: 2}}) || sd.validateAttachments(formats, 1) != nil {
		t.Fatal("incorrect depth input")
	}
	if sd.validateAttachments(formats, 0) == nil || sd.validateAttachments(formats[:1], 1) == nil || sd.validateAttachments([]string{"R32Uint", "R16Sfloat"}, 1) == nil {
		t.Fatal("invalid attachments accepted")
	}
	d := ShaderData{Name: "temporal", ComputeSpv: "compute"}
	if err := ReflectShader(&d, map[string][]byte{"Compute": stockStage(t, "temporal.comp")}); err != nil {
		t.Fatal(err)
	}
	c := d.Compile()
	compute := uint32(vc.ShaderStageComputeBit)
	if c.validatePush(temporalPushBytes, compute) != nil || c.validatePush(temporalPushBytes-4, compute) == nil || c.validatePush(temporalPushBytes, uint32(vc.ShaderStageVertexBit)) == nil {
		t.Fatal("incorrect push coverage")
	}
	if len(c.DrawBuffers()) != 0 || c.DescriptorCount(0, vc.DescriptorTypeCombinedImageSampler) != 5 || c.WorkGroups() != [3]uint32{8, 8, 1} {
		t.Fatal("compute layout misclassified")
	}
}
