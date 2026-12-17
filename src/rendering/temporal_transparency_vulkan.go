package rendering

import (
	"hash/maphash"
	"unsafe"

	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

// Stationary editor panes average complete display samples, including fog
// and outlines. Keep that window while stock glass is unchanged. Unknown
// vertex animation and particles must use per-pixel rejection instead.
type transparentMotion struct {
	current, previous DescriptorWriteSignature
	dynamic           bool
}

func (m *transparentMotion) reset() {
	m.current = NewDescriptorWriteSignature()
	m.dynamic = false
}

func (m *transparentMotion) still() bool {
	return !m.dynamic && m.current != NewDescriptorWriteSignature() && m.current == m.previous
}

func (m *transparentMotion) capture(group *DrawInstanceGroup, state *DrawInstanceViewState) {
	if m.dynamic {
		return
	}
	mat, mesh := group.MaterialInstance, group.Mesh
	s := &mat.Shader.data
	if !state.frameData.ready || len(state.frameData.raw) == 0 || group.static != nil || mesh == nil ||
		!((s.Vertex == "basic.vert.spv" && s.Fragment == "basic_transparent_basic.frag.spv") ||
			(s.Vertex == "pbr.vert.spv" && s.Fragment == "pbr_transparent.frag.spv") ||
			(s.Vertex == "unlit.vert.spv" && s.Fragment == "unlit_transparent_unlit.frag.spv")) {
		m.dynamic = true
		return
	}
	m.current.AddPointer(unsafe.Pointer(mesh))
	m.current.AddUint64(uint64(mesh.geometryRevision))
	m.current.AddUint64(maphash.Bytes(descriptorStringSeed, state.frameData.raw))
	m.current.AddPointer(unsafe.Pointer(mat))
	for _, tex := range mat.Textures {
		if tex != nil {
			m.current.AddHandle(tex.View.GpuHandle)
			m.current.AddUint64(tex.contentRevision)
		}
	}
}

// The weighted transparency pass already stores the fraction of background
// visible through all layers. Never sample another pane's revealage if this
// view skipped the pass or a project replaced its attachment layout.
func (t *gpuTemporal) captureReveal(pass *RenderPass) {
	for i, a := range pass.construction.AttachmentDescriptions {
		if a.Image.Name != "transparent.reveal" || i >= len(pass.textures) ||
			a.LoadOp != gpu_types.AttachmentLoadOpClear || i >= len(pass.construction.ImageClears) || pass.construction.ImageClears[i].R != 1 ||
			a.Image.Usage&gpu_types.ImageUsageSampledBit == 0 || a.Samples != gpu_types.SampleCount1Bit ||
			a.StoreOp != gpu_types.AttachmentStoreOpStore || a.InitialLayout != gpu_types.ImageLayoutColorAttachmentOptimal ||
			a.FinalLayout != a.InitialLayout {
			continue
		}
		r := &pass.textures[i]
		if r.Key == a.Image.Name && r.Width == t.width && r.Height == t.height && r.Format == gpu_types.FormatR16Sfloat {
			t.reveal = r
			return
		}
	}
}

// The final OIT subpass reads the reveal attachment as an input attachment.
// Return it to the expected layout before the next pane can clear it.
func (t *gpuTemporal) transitionReveal(cmd vk.CommandBuffer, sample bool) {
	b := &t.imageBarrier
	*b = vk.ImageMemoryBarrier{
		SType: vc.StructureTypeImageMemoryBarrier, Image: vk.Image(t.reveal.Image.Handle),
		SrcQueueFamilyIndex: vc.QueueFamilyIgnored, DstQueueFamilyIndex: vc.QueueFamilyIgnored,
		SubresourceRange: vk.ImageSubresourceRange{AspectMask: vk.ImageAspectFlags(vc.ImageAspectColorBit), LevelCount: 1, LayerCount: 1},
		OldLayout:        vc.ImageLayoutColorAttachmentOptimal, NewLayout: vc.ImageLayoutShaderReadOnlyOptimal,
		SrcAccessMask: vk.AccessFlags(vc.AccessColorAttachmentWriteBit | vc.AccessInputAttachmentReadBit),
		DstAccessMask: vk.AccessFlags(vc.AccessShaderReadBit),
	}
	src := vk.PipelineStageFlags(vc.PipelineStageColorAttachmentOutputBit | vc.PipelineStageFragmentShaderBit)
	dst := vk.PipelineStageFlags(vc.PipelineStageComputeShaderBit)
	if !sample {
		src, dst = dst, src
		b.OldLayout, b.NewLayout = b.NewLayout, b.OldLayout
		b.SrcAccessMask, b.DstAccessMask = b.DstAccessMask, b.SrcAccessMask
	}
	vk.CmdPipelineBarrier(cmd, src, dst, 0, 0, nil, 0, nil, 1, b)
}
