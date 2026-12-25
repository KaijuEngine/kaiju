package rendering

import (
	"runtime"
	"slices"

	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
	"kaijuengine.com/rendering/vulkan_const"
)

// Only the recording thread uses these buffers. Vulkan consumes the host
// arguments during the call, so consecutive passes and views can reuse them.
// They never contain mapped per-frame GPU data.
type vulkanDrawScratch struct {
	replaced          bool
	depthPhase        int
	selectionFreePass *RenderPass
	active            []bool
	materials         []*Material
	clears            []vk.ClearValue
	descriptors       descriptorBatch
	specs             []combinedTargetSpec
	signature         []byte
	set               vk.DescriptorSet
	pagedSets         [2]vk.DescriptorSet
	buffers           [3]vk.Buffer
	offsets           [3]vk.DeviceSize
	blit              vk.ImageBlit
	scissor           vk.Rect2D
	cascade           int
	uiConstants       uiPaintConstants // what the ordered UI pass last pushed
}

// A compact depth shader uses a view-global uniform and optionally one
// opacity texture in set zero. The per-section opacity and light index
// arrive through the vertex bindings. Keep the last equivalent set zero
// bound across contiguous sections of the same shader and view.
type shadowDrawBindings struct {
	source vk.DescriptorSet
	image  gpu_types.DescriptorImageInfo
	masked bool
}

// Return the first descriptor set that needs binding. Set one points at
// the placement source and is independent of the mesh or material tail.
func (b *shadowDrawBindings) first(source vk.DescriptorSet, state *DrawInstanceViewState, receives bool) uint32 {
	if receives || len(state.boundBuffers) != 0 || len(state.imageInfos) > 1 {
		b.source = nil
		return 0
	}
	next := shadowDrawBindings{source: source, masked: len(state.imageInfos) == 1}
	if next.masked {
		next.image = state.imageInfos[0]
	}
	prev := *b
	*b = next
	if prev.source == nil || prev.masked != next.masked || prev.image != next.image {
		return 0
	}
	if prev.source != source {
		return 1
	}
	return 2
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
	s.buffers[0], s.offsets[0] = buffer, offset
	vk.CmdBindVertexBuffers(cmd, binding, 1, &s.buffers[0], &s.offsets[0])
}

// Mesh and instance data always occupy bindings 0 and 1. A split static
// pipeline adds the zero-stride material header at 2. Bind all three in
// one call, even when the model stream lives in device-local memory.
func (s *vulkanDrawScratch) staticBindings(vertices vk.Buffer, f *staticInstanceFrame, split bool) uint32 {
	header := vk.Buffer(f.block.buffer.Handle)
	stream := f.chunk
	if f.leader != nil {
		stream = f.leader.chunk
	}
	models := header
	if !f.key.direct && stream.resident != nil {
		models = vk.Buffer(stream.resident.buffer.Handle)
	}
	// Read immutable offsets from the CPU template, not the GPU mapping.
	b := &f.chunk.template
	s.buffers[0], s.offsets[0] = vertices, 0
	s.buffers[1], s.offsets[1] = models, stream.output.offset+vk.DeviceSize(stream.template.InstanceOffset(0))*4
	if split {
		s.buffers[2], s.offsets[2] = header, f.header.offset+vk.DeviceSize(b.StaticTailOffset())*4
		return 3
	}
	return 2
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
