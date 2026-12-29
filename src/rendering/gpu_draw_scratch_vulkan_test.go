package rendering

import (
	"testing"
	"unsafe"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
	"kaijuengine.com/rendering/vulkan_const"
)

func TestStaticVertexBindings(t *testing.T) {
	var scratch vulkanDrawScratch
	var slot, resident geometryBlock
	slot.buffer.Handle = unsafe.Pointer(new(int))
	resident.buffer.Handle = unsafe.Pointer(new(int))
	vertices := vk.Buffer(unsafe.Pointer(new(int)))
	chunk := staticInstanceChunk{resident: &resident}
	chunk.template.GroupsY = 1
	chunk.template.Words = []uint32{0, 0, 0, 12, 1, 0, 20, 0, 100, 16}
	f := staticInstanceFrame{chunk: &chunk, block: &slot}
	check := func(split bool, stream vk.Buffer) {
		t.Helper()
		n := scratch.staticBindings(vertices, &f, split)
		if scratch.buffers[0] != vertices || scratch.offsets[0] != 0 ||
			scratch.buffers[1] != stream || scratch.offsets[1] != chunk.output.offset+400 {
			t.Fatal("batched bindings lost the mesh or model stream")
		}
		if split {
			if n != 3 || scratch.buffers[2] != vk.Buffer(slot.buffer.Handle) || scratch.offsets[2] != f.header.offset+(12+5+1)*4 {
				t.Fatal("split material must stay in the fenced slot")
			}
		} else if n != 2 {
			t.Fatal("interleaved models included a stale material binding")
		}
	}
	check(true, vk.Buffer(resident.buffer.Handle))
	check(false, vk.Buffer(resident.buffer.Handle))
	chunk.output.offset, f.header.offset = 4096, 1024
	check(true, vk.Buffer(resident.buffer.Handle))
	// A material sharing visibility binds another chunk's stream, but the
	// material payload must still point into its own fenced header.
	leader := staticInstanceChunk{resident: &resident}
	leader.template.Words = []uint32{0, 0, 0, 12, 1, 0, 20, 0, 128, 16}
	leader.output.offset = 8192
	f.leader = &staticInstanceFrame{chunk: &leader}
	chunk.resident = nil
	if scratch.staticBindings(vertices, &f, true) != 3 ||
		scratch.buffers[1] != vk.Buffer(resident.buffer.Handle) || scratch.offsets[1] != 8192+128*4 ||
		scratch.buffers[2] != vk.Buffer(slot.buffer.Handle) || scratch.offsets[2] != 1024+18*4 {
		t.Fatal("shared visibility mixed up model IDs and material offsets")
	}
	f.leader, chunk.resident = nil, &resident
	chunk.output.offset, f.header.offset = 0, 0
	f.key.direct = true
	check(true, vk.Buffer(slot.buffer.Handle))
	f.key.direct, chunk.resident = false, nil
	check(true, vk.Buffer(slot.buffer.Handle))
}

func TestPassShadowBindings(t *testing.T) {
	texture := func() TextureId {
		var id TextureId
		id.Image.Handle = unsafe.Pointer(new(int))
		id.View.Handle = unsafe.Pointer(new(int))
		id.Sampler.Handle = unsafe.Pointer(new(int))
		return id
	}
	fallback, cube, cascade := texture(), texture(), texture()
	shared := drawShadowBindings{shadows: []TextureId{{}, cascade}}
	shared.prepare(&fallback, &cube)
	for i := range MaxLocalLights {
		want := fallback
		if i == 1 {
			want = cascade
		}
		if shared.images[0][i] != imageInfoVk(vk.ImageView(want.View.Handle), vk.Sampler(want.Sampler.Handle)) ||
			shared.images[1][i] != imageInfoVk(vk.ImageView(cube.View.Handle), vk.Sampler(cube.Sampler.Handle)) {
			t.Fatalf("wrong shared shadow descriptors at light %d", i)
		}
	}
	var state DrawInstanceViewState
	sig := func() DescriptorWriteSignature {
		return descriptorSignatureForDrawGroup(nil, nil, &state, 0, 0, gpu_types.DescriptorSet{}, gpu_types.Buffer{}, nil, shared.signature)
	}
	initial := sig()
	if n := testing.AllocsPerRun(100, func() { shared.prepare(&fallback, &cube) }); n != 0 || !initial.Equal(sig()) {
		t.Fatalf("unchanged pass allocated %g times or changed signature", n)
	}
	for _, id := range []*TextureId{&fallback, &cube, &shared.shadows[1]} {
		prev := sig()
		id.View.Handle = unsafe.Pointer(new(int))
		shared.prepare(&fallback, &cube)
		if prev.Equal(sig()) {
			t.Fatal("replacement shadow map failed to invalidate receiver descriptors")
		}
	}
}

func TestRejectedShaderSkipsDrawDescriptors(t *testing.T) {
	mat := &Material{Shader: &Shader{}, renderPass: &RenderPass{}}
	mesh := &Mesh{MeshId: testReadyMeshID()}
	groups := []DrawInstanceGroup{{Mesh: mesh}, {Mesh: mesh}, {Mesh: mesh, spriteBatch: true}}
	for i := range 2 {
		groups[i].MaterialInstance = mat
		groups[i].AddInstance(newTestDrawInstance())
	}
	previous := groups[1].viewStateForView(nil)
	previous.visibleCount = 1

	g := &GPUDevice{}
	g.LogicalDevice.SwapChain.Images = make([]TextureId, 3)
	draw := func(mask RenderLayerMask) bool {
		return g.writeDrawingDescriptors(mat, groups, nil, LightsForRender{}, &drawShadowBindings{}, RenderViewFrame{}, mask, &opaqueSplit{}, 0)
	}
	if draw(RenderLayerUI) || g.passes.shadowFailed || previous.visibleCount != 1 || groups[2].destroyed {
		t.Fatal("unrelated layer affected by missing pipeline")
	}
	if draw(RenderLayerAll) || len(groups[0].viewStates) != 0 || previous.visibleCount != 0 {
		t.Fatal("missing pipeline prepared a new draw or exposed old instances")
	}
	if !g.passes.shadowFailed || !groups[2].destroyed {
		t.Fatal("missing caster cached or empty sprite batch retained")
	}
}

// CheckRejectedShaderReload exercises the private descriptor path on the
// Vulkan device created by the external windowing test.
func CheckRejectedShaderReload(t *testing.T, g *GPUDevice, db assets.Database, instance DrawInstance) {
	t.Helper()
	cache := NewShaderCache(g, db)
	defer cache.Destroy()
	g.Painter.caches = materialCacheFixture{shaders: &cache}
	data := MaterialData{
		Shader:         "shaders/editor_pick.shader",
		RenderPass:     "passes/editor_pick.renderpass",
		ShaderPipeline: "pipelines/editor_pick.shaderpipeline",
	}
	mat, err := data.Compile(db, g)
	if err != nil {
		t.Fatal(err)
	}
	// The reflected layout still describes editor_pick, but the binary
	// was replaced before the render thread processed the pending shader.
	db.Cache(mat.shaderInfo.Vertex, stockStage(t, "basic.vert"))
	db.Cache(mat.shaderInfo.Fragment, stockStage(t, "editor_pick.frag"))
	cache.CreatePending()
	if mat.Shader.RenderId.IsValid() {
		t.Fatal("stale vertex binary was accepted")
	}

	groups := []DrawInstanceGroup{NewDrawInstanceGroup(&Mesh{MeshId: testReadyMeshID()}, instance.Size(), nil)}
	group := &groups[0]
	group.MaterialInstance = mat.CreateInstance(nil)
	group.AddInstance(instance)
	defer g.LogicalDevice.DestroyGroup(group)
	draw := func() bool {
		g.passes.shadowFailed = false
		return g.writeDrawingDescriptors(mat, groups, nil, LightsForRender{}, &drawShadowBindings{}, RenderViewFrame{}, RenderLayerAll, &opaqueSplit{}, 0)
	}
	for range 2 {
		if draw() || !g.passes.shadowFailed || len(group.viewStates) != 0 {
			t.Fatal("rejected shader did not skip the draw cleanly")
		}
	}

	db.Cache(mat.shaderInfo.Vertex, stockStage(t, "editor_pick.vert"))
	if err := cache.ReloadShaders(mat.shaderInfo); err != nil {
		t.Fatal(err)
	}
	cache.CreatePending()
	if !mat.Shader.RenderId.IsValid() {
		t.Fatal("corrected shader did not create a graphics pipeline")
	}
	batch := &g.Painter.drawScratch.descriptors
	for i := range g.LogicalDevice.SwapChain.Images {
		g.Painter.currentFrame = i
		if !draw() || g.passes.shadowFailed {
			t.Fatalf("draw did not recover for frame slot %d", i)
		}
		state := group.viewStates[nil]
		if state == nil || state.visibleCount != 1 || state.descriptorLayout != mat.Shader.RenderId.descriptorSetLayout {
			t.Fatalf("missing instance or wrong descriptor layout for frame slot %d", i)
		}
		set := state.descriptorSets[i]
		if !set.IsValid() || len(batch.writes) == 0 || batch.writes[0].DstSet != vk.DescriptorSet(set.Handle) {
			t.Fatalf("missing descriptor write for frame slot %d", i)
		}
		batch.submit(vk.Device(g.LogicalDevice.Handle))
	}
}

func TestDrawScratchDescriptorGrowthAndReuse(t *testing.T) {
	var s vulkanDrawScratch
	b := &s.descriptors
	record := func() {
		s.begin(19, 4)
		for i := range 32 {
			b.addBuffer(nil, 0, vulkan_const.DescriptorTypeUniformBuffer, vk.DescriptorBufferInfo{Range: vk.DeviceSize(i + 1)})
			imgs := b.addImages(nil, 1, vulkan_const.DescriptorTypeCombinedImageSampler, MaxLocalLights)
			for j := range imgs {
				imgs[j] = vk.DescriptorImageInfo{ImageLayout: vulkan_const.ImageLayout(i*MaxLocalLights + j)}
			}
			b.addBuffer(nil, 2, vulkan_const.DescriptorTypeStorageBuffer, vk.DescriptorBufferInfo{Range: vk.DeviceSize(i + 100)})
			b.addImages(nil, 3, vulkan_const.DescriptorTypeInputAttachment, 1)[0] = vk.DescriptorImageInfo{}
		}
		b.link()
	}
	record()
	for i := range 32 {
		writes := b.writes[i*4 : i*4+4]
		if writes[0].PBufferInfo != &b.buffers[i*2] || writes[2].PBufferInfo != &b.buffers[i*2+1] || writes[2].PBufferInfo.Range != vk.DeviceSize(i+100) {
			t.Fatalf("buffer pointers changed while growing descriptor batch %d", i)
		}
		offset := i * (MaxLocalLights + 1)
		if writes[1].PImageInfo != &b.images[offset] || writes[1].DescriptorCount != MaxLocalLights ||
			writes[3].PImageInfo != &b.images[offset+MaxLocalLights] || writes[3].PImageInfo.ImageLayout != 0 {
			t.Fatalf("image pointers changed while growing descriptor batch %d", i)
		}
	}
	b.reset()
	if n := testing.AllocsPerRun(100, func() { record(); b.reset() }); n != 0 {
		t.Fatalf("descriptor preparation allocated %g times per pass", n)
	}
}

func TestDrawScratchCombinedTargetReuse(t *testing.T) {
	meshCache := NewMeshCache(nil, nil)
	d := &GPUDevice{}
	d.Painter.caches = combinedTargetTestCaches{meshCache: &meshCache}
	mat := &Material{Id: "combine", Instances: make(map[MaterialInstanceKey]*Material), renderPass: &RenderPass{}}
	specs := []combinedTargetSpec{{color: &Texture{Key: "color"}, position: &Texture{Key: "position"}, normal: &Texture{Key: "normal"}}}
	cache := &d.Painter.combinedTargets
	var key []byte
	prepare := func() *combinedTargetDrawEntry {
		key = appendCombinedTargetSignature(key[:0], specs)
		entry, err := cache.prepareBytes(d, key, specs, mat, &d.Painter.combinedDrawingCuller)
		if err != nil {
			t.Fatal(err)
		}
		return entry
	}
	a := prepare()
	specs[0].premultiplied = true
	b := prepare()
	if a == b {
		t.Fatal("premultiplied alpha mode must have its own combine entry")
	}
	if n := testing.AllocsPerRun(100, func() {
		cache.frame++
		specs[0].premultiplied = false
		if prepare() != a || a.lastUsed != cache.frame {
			t.Fatal("scratch key overwrote the original cache entry")
		}
		specs[0].premultiplied = true
		if prepare() != b || b.lastUsed != cache.frame {
			t.Fatal("second cache entry was not reused")
		}
	}); n != 0 {
		t.Fatalf("alternating warmed combine keys allocated %g times", n)
	}
}

func TestDrawScratchStorageBufferInvalidation(t *testing.T) {
	var state DrawInstanceViewState
	sig := func() DescriptorWriteSignature {
		return descriptorSignatureForDrawGroup(nil, nil, &state, 0, 0, gpu_types.DescriptorSet{}, gpu_types.Buffer{}, state.boundBuffers, NewDescriptorWriteSignature())
	}
	initial := sig()
	state.boundBuffers = []ShaderBuffer{{bindingId: 7}}
	if !initial.Equal(sig()) {
		t.Fatal("zero size storage binding changed the signature")
	}
	state.boundBuffers[0].size = 16
	changed := sig()
	if initial.Equal(changed) {
		t.Fatal("new storage binding did not invalidate the cache")
	}
	state.boundBuffers[0].buffers[0].Handle = unsafe.Pointer(new(int))
	if changed.Equal(sig()) {
		t.Fatal("replaced storage buffer did not invalidate the cache")
	}
}
