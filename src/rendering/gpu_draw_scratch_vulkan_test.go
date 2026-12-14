package rendering

import (
	"testing"
	"unsafe"

	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
	"kaijuengine.com/rendering/vulkan_const"
)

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
		return descriptorSignatureForDrawGroup(nil, nil, &state, 0, 0, gpu_types.DescriptorSet{}, gpu_types.Buffer{}, state.boundBuffers, nil, nil)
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
