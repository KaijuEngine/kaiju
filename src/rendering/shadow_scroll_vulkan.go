package rendering

import (
	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

const shadowTransferUsage = gpu_types.ImageUsageTransferSrcBit | gpu_types.ImageUsageTransferDstBit

func (u shadowUpdate) rect() vk.Rect2D {
	return vk.Rect2D{
		Offset: vk.Offset2D{X: int32(u.x), Y: int32(u.y)},
		Extent: vk.Extent2D{Width: uint32(u.w), Height: uint32(u.h)},
	}
}

// The attachment's load op clears exactly one rectangle. Finish the preceding
// pass, order the two layout transitions, then replay the already selected
// draws inline on the same primary. Neither the secondary command buffer
// nor any per-slot compute output may be rewritten before its fence.
func (r *RenderPass) beginNextShadowPatch(patch shadowPatch, clears []vk.ClearValue) vk.CommandBuffer {
	primary := r.activePrimaryCommand()
	cmd := primary.buffer
	vk.CmdEndRenderPass(cmd)
	const tests = vk.PipelineStageFlags(vc.PipelineStageEarlyFragmentTestsBit | vc.PipelineStageLateFragmentTestsBit)
	const write = vk.AccessFlags(vc.AccessDepthStencilAttachmentWriteBit)
	barrier := &primary.imageBarrier
	*barrier = vk.ImageMemoryBarrier{
		SType: vc.StructureTypeImageMemoryBarrier, Image: vk.Image(r.textures[0].Image.Handle),
		SrcQueueFamilyIndex: vc.QueueFamilyIgnored, DstQueueFamilyIndex: vc.QueueFamilyIgnored,
		SubresourceRange: vk.ImageSubresourceRange{AspectMask: vk.ImageAspectFlags(vc.ImageAspectDepthBit), LevelCount: 1, LayerCount: 1},
		OldLayout:        vc.ImageLayoutShaderReadOnlyOptimal, NewLayout: vc.ImageLayoutShaderReadOnlyOptimal,
		SrcAccessMask: write, DstAccessMask: write | vk.AccessFlags(vc.AccessDepthStencilAttachmentReadBit),
	}
	vk.CmdPipelineBarrier(cmd, tests, tests, 0, 0, nil, 0, nil, 1, barrier)
	r.beginInfo.RenderArea = patch.area.rect()
	r.beginInfo.PClearValues = &clears[0]
	vk.CmdBeginRenderPass(cmd, &r.beginInfo, vc.SubpassContentsInline)
	r.beginInfo.PClearValues = nil
	viewport := &r.activeSecondaryCommand().viewport
	viewport.X, viewport.Y = float32(patch.vx), float32(patch.vy)
	vk.CmdSetViewport(cmd, 0, 1, viewport)
	vk.CmdSetScissor(cmd, 0, 1, &r.beginInfo.RenderArea)
	return cmd
}

// All three D16 cascades use the same scratch buffer in graphics queue order.
// Persistent depth stays in the pass attachments. Copying via scratch permits
// overlapping source and destination rectangles without overlapping image copies.
type gpuShadowScroll struct {
	bases        [MaxCascades + 1]shadowBase
	tried        bool
	block        *geometryBlock
	copy         vk.BufferImageCopy
	imageBarrier vk.ImageMemoryBarrier
	barrier      vk.MemoryBarrier
}

func (s *gpuShadowScroll) destroy(g *GPUDevice) {
	for i := range s.bases {
		if b := s.bases[i].block; b != nil {
			b.destroy(g)
		}
	}
	if s.block != nil {
		s.block.destroy(g)
	}
	*s = gpuShadowScroll{}
}

// A project may override the built-in pass. Its depth layout, dimensions,
// sampling and storage must match the persistent pages before we reuse them.
func (p *RenderPass) canRetainShadow() bool {
	if p == nil || !p.Buffer.IsValid() || len(p.textures) != 1 {
		return false
	}
	r := &p.construction
	if _, ok := shadowCascadeIndex(r.Name); !ok || r.Width != lightDepthMapWidth || r.Height != lightDepthMapHeight ||
		len(r.AttachmentDescriptions) != 1 || len(r.SubpassDescriptions) != 1 || len(r.ImageClears) != 1 || !r.ImageClears[0].IsDepth {
		return false
	}
	a := &r.AttachmentDescriptions[0]
	tex := &p.textures[0].TextureId
	return a.Format == gpu_types.FormatD16Unorm && a.Samples == gpu_types.SampleCount1Bit &&
		a.InitialLayout == gpu_types.ImageLayoutShaderReadOnlyOptimal && a.FinalLayout == a.InitialLayout &&
		a.LoadOp == gpu_types.AttachmentLoadOpClear && a.StoreOp == gpu_types.AttachmentStoreOpStore &&
		a.Image.Aspect == gpu_types.ImageAspectDepthBit && a.Image.MipLevels == 1 && a.Image.LayerCount == 1 &&
		a.Image.Tiling == gpu_types.ImageTilingOptimal &&
		tex.IsValid() && tex.Width == r.Width && tex.Height == r.Height && tex.Format == a.Format && tex.Layout == a.InitialLayout
}

func (g *GPUDevice) ensureShadowScroll(pass *RenderPass) bool {
	if !pass.canRetainShadow() || pass.construction.AttachmentDescriptions[0].Image.Usage&shadowTransferUsage != shadowTransferUsage {
		return false
	}
	s := &g.shadowScroll
	if !s.tried {
		s.tried = true
		const bytes = lightDepthMapWidth * lightDepthMapHeight * 2
		s.block = allocateGeometryBlock(g, bytes, gpu_types.BufferUsageTransferSrcBit|gpu_types.BufferUsageTransferDstBit, gpu_types.MemoryPropertyDeviceLocalBit)
	}
	return s.block != nil
}

// The signed displacement describes texel motion in framebuffer coordinates.
// A positive displacement exposes the low edge and discards the high edge.
func shadowCopyRegion(dx, dy int) (src vk.BufferImageCopy, dst vk.Offset3D) {
	src.ImageSubresource = vk.ImageSubresourceLayers{AspectMask: vk.ImageAspectFlags(vc.ImageAspectDepthBit), LayerCount: 1}
	src.ImageOffset = vk.Offset3D{X: int32(max(-dx, 0)), Y: int32(max(-dy, 0))}
	dst = vk.Offset3D{X: int32(max(dx, 0)), Y: int32(max(dy, 0))}
	src.ImageExtent = vk.Extent3D{
		Width:  uint32(lightDepthMapWidth - max(dx, -dx)),
		Height: uint32(lightDepthMapHeight - max(dy, -dy)),
		Depth:  1,
	}
	return src, dst
}

func (s *gpuShadowScroll) record(cmd vk.CommandBuffer, image vk.Image, dx, dy int) {
	const tests = vk.PipelineStageFlags(vc.PipelineStageEarlyFragmentTestsBit | vc.PipelineStageLateFragmentTestsBit)
	const fragment = vk.PipelineStageFlags(vc.PipelineStageFragmentShaderBit)
	const transfer = vk.PipelineStageFlags(vc.PipelineStageTransferBit)
	const read = vk.AccessFlags(vc.AccessTransferReadBit)
	const write = vk.AccessFlags(vc.AccessTransferWriteBit)
	const depthWrite = vk.AccessFlags(vc.AccessDepthStencilAttachmentWriteBit)
	const sample = vk.AccessFlags(vc.AccessShaderReadBit)
	buffer := vk.Buffer(s.block.buffer.Handle)
	var dst vk.Offset3D
	s.copy, dst = shadowCopyRegion(dx, dy)

	// Wait for the preceding depth pass, sampled reads and previous scratch
	// copy-out. A retained texel may itself have last been written by a copy.
	ib := &s.imageBarrier
	*ib = vk.ImageMemoryBarrier{
		SType: vc.StructureTypeImageMemoryBarrier, Image: image,
		SrcQueueFamilyIndex: vc.QueueFamilyIgnored, DstQueueFamilyIndex: vc.QueueFamilyIgnored,
		SubresourceRange: vk.ImageSubresourceRange{AspectMask: vk.ImageAspectFlags(vc.ImageAspectDepthBit), LevelCount: 1, LayerCount: 1},
		OldLayout:        vc.ImageLayoutShaderReadOnlyOptimal, NewLayout: vc.ImageLayoutTransferSrcOptimal,
		SrcAccessMask: sample | depthWrite | write, DstAccessMask: read,
	}
	vk.CmdPipelineBarrier(cmd, tests|fragment|transfer, transfer, 0, 0, nil, 0, nil, 1, ib)
	vk.CmdCopyImageToBuffer(cmd, image, ib.NewLayout, buffer, 1, &s.copy)

	// Finish all source reads before overwriting any part of the same image.
	ib.OldLayout, ib.NewLayout = ib.NewLayout, vc.ImageLayoutTransferDstOptimal
	ib.SrcAccessMask, ib.DstAccessMask = read, write
	s.barrier = vk.MemoryBarrier{SType: vc.StructureTypeMemoryBarrier, SrcAccessMask: write, DstAccessMask: read}
	vk.CmdPipelineBarrier(cmd, transfer, transfer, 0, 1, &s.barrier, 0, nil, 1, ib)
	s.copy.ImageOffset = dst
	vk.CmdCopyBufferToImage(cmd, buffer, image, ib.NewLayout, 1, &s.copy)

	// Restore the attachment's initial layout. The pass clears and writes
	// only its render area. All retained texels must be visible to sampling.
	ib.OldLayout, ib.NewLayout = ib.NewLayout, vc.ImageLayoutShaderReadOnlyOptimal
	ib.SrcAccessMask, ib.DstAccessMask = write, sample|depthWrite|vk.AccessFlags(vc.AccessDepthStencilAttachmentReadBit)
	vk.CmdPipelineBarrier(cmd, transfer, tests|fragment, 0, 0, nil, 0, nil, 1, ib)
}
