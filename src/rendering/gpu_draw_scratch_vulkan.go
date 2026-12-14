package rendering

import (
	"runtime"
	"slices"

	"kaijuengine.com/platform/profiler/tracing"
	vk "kaijuengine.com/rendering/vulkan"
	"kaijuengine.com/rendering/vulkan_const"
)

// Only the recording thread uses these buffers. Vulkan consumes the host
// arguments during the call, so consecutive passes and views can reuse them.
// They never contain mapped per-frame GPU data.
type vulkanDrawScratch struct {
	active      []bool
	materials   []*Material
	clears      []vk.ClearValue
	descriptors descriptorBatch
	specs       []combinedTargetSpec
	signature   []byte
	set         vk.DescriptorSet
	buffer      vk.Buffer
	offset      vk.DeviceSize
	blit        vk.ImageBlit
	scissor     vk.Rect2D
	cascade     int
	uiConstants uiPaintConstants // what the ordered UI pass last pushed
}

func (s *vulkanDrawScratch) begin(draws, clears int) {
	s.active = slices.Grow(s.active[:0], draws)[:draws]
	s.materials = slices.Grow(s.materials[:0], draws)[:draws]
	s.clears = slices.Grow(s.clears[:0], clears)[:clears]
	clear(s.clears)
}

func (s *vulkanDrawScratch) bindSet(cmd vk.CommandBuffer, layout vk.PipelineLayout, set vk.DescriptorSet) {
	s.set = set
	vk.CmdBindDescriptorSets(cmd, vulkan_const.PipelineBindPointGraphics, layout, 0, 1, &s.set, 0, nil)
}

func (s *vulkanDrawScratch) bindVertex(cmd vk.CommandBuffer, binding uint32, buffer vk.Buffer, offset vk.DeviceSize) {
	s.buffer, s.offset = buffer, offset
	vk.CmdBindVertexBuffers(cmd, binding, 1, &s.buffer, &s.offset)
}

// Append descriptor payloads only on cache misses. The growable arrays may
// relocate while assembling a pass. Link pointers only once sizes are final.
type descriptorBatch struct {
	writes  []vk.WriteDescriptorSet
	buffers []vk.DescriptorBufferInfo
	images  []vk.DescriptorImageInfo
}

func (b *descriptorBatch) addBuffer(set vk.DescriptorSet, binding uint32, kind vulkan_const.DescriptorType, info vk.DescriptorBufferInfo) {
	b.buffers = append(b.buffers, info)
	b.writes = append(b.writes, vk.WriteDescriptorSet{
		SType: vulkan_const.StructureTypeWriteDescriptorSet, DstSet: set, DstBinding: binding,
		DescriptorType: kind, DescriptorCount: 1,
	})
}

func (b *descriptorBatch) addImages(set vk.DescriptorSet, binding uint32, kind vulkan_const.DescriptorType, count int) []vk.DescriptorImageInfo {
	first := len(b.images)
	b.images = slices.Grow(b.images, count)[:first+count]
	b.writes = append(b.writes, vk.WriteDescriptorSet{
		SType: vulkan_const.StructureTypeWriteDescriptorSet, DstSet: set, DstBinding: binding,
		DescriptorType: kind, DescriptorCount: uint32(count),
	})
	return b.images[first:]
}

func (b *descriptorBatch) link() {
	var buf, img int
	for i := range b.writes {
		w := &b.writes[i]
		switch w.DescriptorType {
		case vulkan_const.DescriptorTypeUniformBuffer, vulkan_const.DescriptorTypeStorageBuffer:
			w.PBufferInfo = &b.buffers[buf]
			buf++
		case vulkan_const.DescriptorTypeInputAttachment, vulkan_const.DescriptorTypeCombinedImageSampler:
			w.PImageInfo = &b.images[img]
			img += int(w.DescriptorCount)
		default:
			panic("unsupported draw descriptor type")
		}
	}
}

func (b *descriptorBatch) submit(device vk.Device) {
	if len(b.writes) == 0 {
		return
	}
	defer tracing.NewRegion("Vulkan.Draw.UpdateDescriptorSets").End()
	b.link()
	// The native call copies the payloads synchronously. Keep the typed
	// backing arrays reachable through the uintptr-based dispatch.
	vk.UpdateDescriptorSets(device, uint32(len(b.writes)), &b.writes[0], 0, nil)
	runtime.KeepAlive(b)
	b.reset()
}

func (b *descriptorBatch) reset() {
	clear(b.writes)
	b.writes = b.writes[:0]
	b.buffers = b.buffers[:0]
	b.images = b.images[:0]
}
