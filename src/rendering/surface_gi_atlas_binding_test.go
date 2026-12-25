// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"slices"
	"testing"
	"unsafe"

	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/spirv"
	vc "kaijuengine.com/rendering/vulkan_const"
)

// Keep the instance and buffer records identical so a change to just the
// sampler contract must be enough to reject a reload.
func atlasShaderPair(t *testing.T) (ShaderData, ShaderData) {
	t.Helper()
	d := ShaderData{Name: "pbr_opaque", DrawInstanceData: "pbr"}
	if err := ReflectShader(&d, map[string][]byte{
		"Vertex": stockStage(t, "pbr.vert"), "Fragment": stockStage(t, "pbr_opaque.frag"),
	}); err != nil {
		t.Fatal(err)
	}
	fragment := &d.LayoutGroups[1]
	i := slices.IndexFunc(fragment.Layouts, func(l ShaderLayout) bool { return l.isSurfaceGIAtlas() })
	if i < 0 {
		t.Fatal("missing PBR atlas sampler")
	}
	sampler := fragment.Layouts[i]
	fragment.Layouts = slices.Delete(fragment.Layouts, i, i+1)
	with := d
	with.LayoutGroups = slices.Clone(d.LayoutGroups)
	with.LayoutGroups[1].Layouts = append(slices.Clone(fragment.Layouts), sampler)
	return d, with
}

func TestSurfaceGIAtlasLayout(t *testing.T) {
	d, next := atlasShaderPair(t)
	old, active := d.Compile(), next.Compile()
	for _, sd := range []*ShaderDataCompiled{&old, &active} {
		if err := sd.validateInterface(); err != nil {
			t.Fatal(err)
		}
	}
	if old.surfaceGIAtlas || !active.surfaceGIAtlas || !active.surfaceGI || !active.surfaceGIVertex ||
		active.DescriptorCount(surfaceGIAtlasBinding, vc.DescriptorTypeCombinedImageSampler) != 1 ||
		active.DescriptorCount(1, vc.DescriptorTypeCombinedImageSampler) != old.DescriptorCount(1, vc.DescriptorTypeCombinedImageSampler) ||
		!sameBufferRecords(active.DrawBuffers(), old.DrawBuffers()) || len(active.drawInputs) != 0 || active.samplesScene {
		t.Fatal("atlas changed material resources or was omitted from the view")
	}
	// The sample must still count against hardware limits even though
	// it consumes no material slots.
	limits := GPUPhysicalDeviceLimits{MaxPerStageDescriptorSamplers: 1024, MaxPerStageDescriptorSampledImages: 1024}
	for _, entry := range old.ToDescriptorSetLayoutStructure().Types {
		if entry.Type == vc.DescriptorTypeCombinedImageSampler {
			limits.MaxDescriptorSetSamplers += entry.Count
		}
	}
	limits.MaxDescriptorSetSampledImages = limits.MaxDescriptorSetSamplers
	if old.ToDescriptorSetLayoutStructure().validateSamplerLimits(&limits) != nil ||
		active.ToDescriptorSetLayoutStructure().validateSamplerLimits(&limits) == nil {
		t.Fatal("atlas sampler escaped device limits")
	}
	for _, pair := range [][2]ShaderDataCompiled{{old, active}, {active, old}} {
		cache := NewShaderCache(nil, nil)
		live, _ := cache.Shader(pair[0])
		if cache.ValidateReload(pair[1]) == nil || cache.ReloadShaders(pair[1]) == nil ||
			len(cache.reloads) != 0 || live.data.surfaceGIAtlas != pair[0].surfaceGIAtlas {
			t.Fatal("reload changed live atlas ownership")
		}
		if err := cache.ValidateReload(pair[0]); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSurfaceGIAtlasInvalidLayout(t *testing.T) {
	for name, corrupt := range map[string]func(*ShaderLayout){
		"set":           func(l *ShaderLayout) { l.Set = 1 },
		"implicit":      func(l *ShaderLayout) { l.Set = -1 },
		"count":         func(l *ShaderLayout) { l.Count = 2 },
		"array":         func(l *ShaderLayout) { l.Dimensions = []uint32{1} },
		"legacy":        func(l *ShaderLayout) { l.Kind = "" },
		"cube":          func(l *ShaderLayout) { l.Image.Dim = "Cube" },
		"msaa":          func(l *ShaderLayout) { l.Image.Multisampled = true },
		"layered":       func(l *ShaderLayout) { l.Image.Arrayed = true },
		"shadow":        func(l *ShaderLayout) { l.Image.Depth = 1 },
		"integer":       func(l *ShaderLayout) { l.Image.Scalar = &spirv.Type{Kind: spirv.Uint, Width: 32} },
		"separate":      func(l *ShaderLayout) { l.Kind = spirv.SampledTexture },
		"missing image": func(l *ShaderLayout) { l.Image = nil },
		"attachment":    func(l *ShaderLayout) { l.Kind, l.InputAttachment = spirv.InputAttachment, 0 },
	} {
		t.Run(name, func(t *testing.T) {
			_, d := atlasShaderPair(t)
			ls := d.LayoutGroups[1].Layouts
			corrupt(&ls[len(ls)-1])
			sd := d.Compile()
			if sd.validateInterface() == nil {
				t.Fatal("accepted invalid atlas")
			}
		})
	}
	for _, stage := range []string{"Vertex", "Fragment"} {
		_, d := atlasShaderPair(t)
		for i := range d.LayoutGroups {
			g := &d.LayoutGroups[i]
			if g.Type == stage {
				g.Layouts = slices.DeleteFunc(g.Layouts, func(l ShaderLayout) bool { return l.isSurfaceGI() })
			}
		}
		if err := validateStages(d.LayoutGroups, "pbr"); err == nil {
			t.Fatal("missing view buffer accepted in", stage)
		}
	}
	d, with := atlasShaderPair(t)
	ls := with.LayoutGroups[1].Layouts
	d.LayoutGroups[0].Layouts = append(d.LayoutGroups[0].Layouts, ls[len(ls)-1])
	if validateStages(d.LayoutGroups, "pbr") == nil {
		t.Fatal("accepted vertex sampler")
	}
}

func TestSurfaceGIAtlasFallback(t *testing.T) {
	texture := func() *TextureId {
		id := &TextureId{LayerCount: 1, Samples: gpu_types.SampleCount1Bit, Layout: gpu_types.ImageLayoutShaderReadOnlyOptimal}
		id.Image.Handle = unsafe.Pointer(new(int))
		id.View.Handle = unsafe.Pointer(new(int))
		id.Sampler.Handle = unsafe.Pointer(new(int))
		return id
	}
	fallback := &Texture{TextureId: *texture()}
	active := &surfaceGPU{ready: true, chartTexture: texture(), settings: SurfaceGISettings{Mode: SurfaceGILive}}
	check := func(s *surfaceGPU) {
		t.Helper()
		if surfaceGIAtlasTexture(s, fallback) != &fallback.TextureId || surfaceGIAtlasTexture(s, nil) != nil {
			t.Fatal("unprepared view published an atlas")
		}
	}
	check(nil)
	check(&surfaceGPU{ready: true, chartTexture: active.chartTexture})
	check(&surfaceGPU{settings: active.settings, chartTexture: active.chartTexture})
	check(&surfaceGPU{settings: active.settings, ready: true})
	for _, corrupt := range []func(*TextureId){
		func(id *TextureId) { id.Image.Handle = nil },
		func(id *TextureId) { id.Sampler.Handle = nil },
		func(id *TextureId) { id.View.Handle = nil },
		func(id *TextureId) { id.LayerCount = 6 },
		func(id *TextureId) { id.Samples = gpu_types.SampleCount2Bit },
		func(id *TextureId) { id.Layout = gpu_types.ImageLayoutTransferDstOptimal },
	} {
		id := texture()
		corrupt(id)
		check(&surfaceGPU{settings: active.settings, ready: true, chartTexture: id})
		if surfaceGIAtlasTexture(nil, &Texture{TextureId: *id}) != nil {
			t.Fatal("accepted malformed fallback")
		}
	}
	if surfaceGIAtlasTexture(active, fallback) != active.chartTexture || surfaceGIAtlasTexture(active, nil) != active.chartTexture {
		t.Fatal("missed active atlas")
	}
	sig := func() DescriptorWriteSignature {
		seed := NewDescriptorWriteSignature()
		addTextureIdToDescriptorSignature(&seed, surfaceGIAtlasTexture(active, fallback))
		return seed
	}
	var cache DescriptorWriteCache
	if !cache.ShouldWrite(0, sig()) || cache.ShouldWrite(0, sig()) {
		t.Fatal("unchanged atlas invalidated descriptors")
	}
	active.chartTexture.View.Handle = unsafe.Pointer(new(int))
	if !cache.ShouldWrite(0, sig()) {
		t.Fatal("replacement view left stale descriptor")
	}
	active.chartTexture.Sampler.Handle = unsafe.Pointer(new(int))
	if !cache.ShouldWrite(0, sig()) {
		t.Fatal("replacement sampler left stale descriptor")
	}
	active.ready = false
	if !cache.ShouldWrite(0, sig()) {
		t.Fatal("fallback retained last live descriptor")
	}
}
