package rendering

import (
	"kaijuengine.com/rendering/gpu_enums"
	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

// A project may override the opaque pass. Only split a single, full-size
// graphics subpass that stores every attachment in its original layout.
func (r *RenderPassDataCompiled) canContinueOpaque() bool {
	if r.Name != "opaque" || r.Width != 0 || r.Height != 0 || len(r.SubpassDescriptions) != 1 ||
		len(r.AttachmentDescriptions) != len(r.ImageClears) {
		return false
	}
	s := &r.SubpassDescriptions[0]
	colors := len(s.ColorAttachmentReferences)
	if s.PipelineBindPoint != gpu_enums.PipelineBindPointGraphics || colors == 0 ||
		len(s.InputAttachmentReferences)+len(s.ResolveAttachments)+len(s.PreserveAttachments) != 0 ||
		len(s.DepthStencilAttachment) != 1 || len(r.AttachmentDescriptions) != colors+1 {
		return false
	}
	for i := range r.AttachmentDescriptions {
		a := &r.AttachmentDescriptions[i]
		if a.Samples != gpu_types.SampleCount1Bit || a.LoadOp != gpu_types.AttachmentLoadOpClear ||
			a.StoreOp != gpu_types.AttachmentStoreOpStore || a.FinalLayout != a.InitialLayout ||
			a.Image.IsInvalid() || a.Image.ExistingImage != "" || a.Image.Usage&gpu_types.ImageUsageTransientAttachmentBit != 0 {
			return false
		}
		if i == colors {
			ref := s.DepthStencilAttachment[0]
			return ref.Attachment == uint32(i) && ref.Layout == a.InitialLayout &&
				a.InitialLayout == gpu_types.ImageLayoutDepthStencilAttachmentOptimal &&
				a.StencilLoadOp == gpu_types.AttachmentLoadOpDontCare && a.StencilStoreOp == gpu_types.AttachmentStoreOpDontCare &&
				a.Image.Name == "opaque.depth" && a.Image.Aspect == gpu_types.ImageAspectDepthBit &&
				a.Image.Usage&gpu_types.ImageUsageSampledBit != 0 && r.ImageClears[i].IsDepth && r.ImageClears[i].Depth == cameraClearDepth(r.reversedZ)
		}
		ref := s.ColorAttachmentReferences[i]
		if ref.Attachment != uint32(i) || ref.Layout != a.InitialLayout ||
			a.InitialLayout != gpu_types.ImageLayoutColorAttachmentOptimal || a.Image.Aspect != gpu_types.ImageAspectColorBit {
			return false
		}
	}
	return false
}

// The depth reduction restores the depth attachment layout. Order all
// attachment stores (including the untouched color targets) before the
// continuation loads them. This input is constant across command buffers.
var opaqueContinuationBarrier = vk.MemoryBarrier{
	SType:         vc.StructureTypeMemoryBarrier,
	SrcAccessMask: vk.AccessFlags(vc.AccessColorAttachmentWriteBit | vc.AccessDepthStencilAttachmentWriteBit),
	DstAccessMask: vk.AccessFlags(vc.AccessColorAttachmentReadBit | vc.AccessColorAttachmentWriteBit |
		vc.AccessDepthStencilAttachmentReadBit | vc.AccessDepthStencilAttachmentWriteBit),
}

// The caller has ended the original pass, reduced its depth and dispatched
// culling on this primary. Resume inline without rerecording the secondary.
func (r *RenderPass) beginContinuation() vk.CommandBuffer {
	cmd := r.activePrimaryCommand().buffer
	const stages = vk.PipelineStageFlags(vc.PipelineStageColorAttachmentOutputBit |
		vc.PipelineStageEarlyFragmentTestsBit | vc.PipelineStageLateFragmentTestsBit)
	vk.CmdPipelineBarrier(cmd, stages, stages, 0, 1, &opaqueContinuationBarrier, 0, nil, 0, nil)
	r.beginInfo.RenderPass = r.continuation
	r.beginInfo.ClearValueCount = 0
	r.beginInfo.PClearValues = nil
	vk.CmdBeginRenderPass(cmd, &r.beginInfo, vc.SubpassContentsInline)
	secondary := r.activeSecondaryCommand()
	vk.CmdSetViewport(cmd, 0, 1, &secondary.viewport)
	vk.CmdSetScissor(cmd, 0, 1, &secondary.scissor)
	return cmd
}
