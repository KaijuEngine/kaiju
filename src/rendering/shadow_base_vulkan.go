// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"os"
	"unsafe"

	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

// The ordinary cascade cache already handles a completely static scene.
// If only part moves, save the depth of the unchanged opaque casters once,
// then start each redraw from that depth and draw the moving subset over it.
// No previous dynamic depth is retained, including beneath a moving caster.
type shadowBaseKey struct {
	staticShadowKey
	area shadowUpdate
}

type shadowBase struct {
	key                  shadowBaseKey
	block                *geometryBlock
	viewport             vk.Viewport
	scissor              vk.Rect2D
	valid, reuse, failed bool
}

type shadowSubset uint8

const (
	allCasters shadowSubset = iota
	baseCasters
	liveCasters
)

type casterHistory struct {
	revision   uint64
	seen, base bool
}

func (h *casterHistory) classify(revision uint64, rigid bool) bool {
	h.base = rigid && h.seen && h.revision == revision
	h.seen, h.revision = true, revision
	return h.base
}

func (s *gpuShadowScroll) baseFor(cascade int, offscreen bool) *shadowBase {
	if offscreen {
		if cascade != 0 {
			return nil
		}
		return &s.bases[MaxCascades]
	}
	return &s.bases[cascade]
}

func (g *GPUDevice) selectShadowBase(view RenderViewFrame, pass *RenderPassGroup, cascade int, key staticShadowKey) *shadowBase {
	s, r := &g.passes, pass.renderPass
	u := s.shadowUpdate
	if !key.paged || key.refining || g.LogicalDevice.backend != nil ||
		u.dx != 0 || u.dy != 0 || s.shadowPatches.count > 1 || s.shadowCache[cascade].origin != (shadowOrigin{}) ||
		r.atlasLoad == vk.NullRenderPass || !r.canRetainShadow() ||
		r.construction.AttachmentDescriptions[0].Image.Usage&shadowTransferUsage != shadowTransferUsage ||
		os.Getenv("KAIJU_SHADOW_BASE") == "0" {
		return nil
	}
	if u.w == 0 {
		u = shadowUpdate{w: lightDepthMapWidth, h: lightDepthMapHeight}
	}
	// An offscreen view shares the pass attachment with the main view.
	// Keep one independent base for its nearest cascade. The key includes
	// the view and light transform, so multiple targets only lose reuse.
	base := g.shadowScroll.baseFor(cascade, view.Target() != nil)
	if base == nil || base.failed {
		return nil
	}
	key.instances = NewDescriptorWriteSignature()
	var indices int
	for i := range pass.draws {
		for j := range pass.draws[i].instanceGroups {
			group := &pass.draws[i].instanceGroups[j]
			if !group.MatchesLayer(key.layer) || group.destroyed {
				continue
			}
			if group.static != nil || !group.MaterialInstance.Shader.clipsShadowDepth() {
				return nil
			}
			state := group.viewStates[key.view]
			m := group.Mesh
			rigid := !m.dynamic && m.geometryRevision == 0 && (m.virtual == nil || m.virtual.rootsOnly) && group.MaterialInstance.Shader.positionOnlyShadow()
			if state.geometry.caster.classify(state.frameData.revision, rigid) {
				key.instances.AddPointer(unsafe.Pointer(state))
				key.instances.AddUint64(state.frameData.revision)
				indices += int(m.MeshId.indexCount) * state.frameData.visibleCount
			}
		}
	}
	if indices < 300000 {
		return nil
	}
	// The render area still matters for a partial repair. For a full update,
	// cache the whole light-space cut. A receiver scissor can move by a page
	// every frame even when the light matrix and the rigid mesh cut agree.
	// Receiver-dependent static instance fields are excluded above.
	next := shadowBaseKey{key, u}
	if base.key != next {
		base.key = next
		base.valid = false
		return nil // avoid copy and allocation on transient camera cuts
	}
	size := u.w * u.h * 2
	if base.block == nil {
		base.block = allocateGeometryBlock(g, size, gpu_types.BufferUsageTransferSrcBit|gpu_types.BufferUsageTransferDstBit, gpu_types.MemoryPropertyDeviceLocalBit)
		if base.block == nil {
			base.failed = true
			return nil
		}
	}
	if size > base.block.capacity {
		return nil
	}
	// Always populate the complete base. Once valid, restore only the
	// current receiver footprint. A partial repair already specifies its
	// own area and never has a receiver scissor.
	base.reuse = base.valid
	if !base.reuse {
		s.shadowCoverage = shadowUpdate{}
	}
	return base
}

// Depth rows retain the pitch of the saved D16 rectangle even when the
// receiving view reads a smaller rectangle at a nonzero page offset.
func (b *shadowBase) copyRegion(rect vk.Rect2D) vk.BufferImageCopy {
	saved := b.key.area
	offset := (int(rect.Offset.Y)-saved.y)*saved.w + int(rect.Offset.X) - saved.x
	return vk.BufferImageCopy{
		BufferOffset:     vk.DeviceSize(offset * 2),
		BufferRowLength:  uint32(saved.w),
		ImageSubresource: vk.ImageSubresourceLayers{AspectMask: vk.ImageAspectFlags(vc.ImageAspectDepthBit), LayerCount: 1},
		ImageOffset:      vk.Offset3D{X: rect.Offset.X, Y: rect.Offset.Y},
		ImageExtent:      vk.Extent3D{Width: rect.Extent.Width, Height: rect.Extent.Height, Depth: 1},
	}
}

func (b *shadowBase) transfer(r *RenderPass, cmd vk.CommandBuffer) {
	const transfer = vk.PipelineStageFlags(vc.PipelineStageTransferBit)
	const all = vk.PipelineStageFlags(vc.PipelineStageAllCommandsBit)
	const read = vk.AccessFlags(vc.AccessTransferReadBit)
	const write = vk.AccessFlags(vc.AccessTransferWriteBit)
	const access = vk.AccessFlags(vc.AccessMemoryReadBit | vc.AccessMemoryWriteBit)
	image := vk.Image(r.textures[0].Image.Handle)
	buffer := vk.Buffer(b.block.buffer.Handle)
	ib := vk.ImageMemoryBarrier{
		SType: vc.StructureTypeImageMemoryBarrier, Image: image,
		SrcQueueFamilyIndex: vc.QueueFamilyIgnored, DstQueueFamilyIndex: vc.QueueFamilyIgnored,
		SubresourceRange: vk.ImageSubresourceRange{AspectMask: vk.ImageAspectFlags(vc.ImageAspectDepthBit), LevelCount: 1, LayerCount: 1},
		OldLayout:        vc.ImageLayoutShaderReadOnlyOptimal, NewLayout: vc.ImageLayoutTransferSrcOptimal,
		SrcAccessMask: access, DstAccessMask: read,
	}
	if b.reuse {
		ib.NewLayout, ib.DstAccessMask = vc.ImageLayoutTransferDstOptimal, write
	}
	// The buffer is shared by frame slots on the same graphics queue.
	mb := vk.MemoryBarrier{SType: vc.StructureTypeMemoryBarrier, SrcAccessMask: read | write, DstAccessMask: read | write}
	vk.CmdPipelineBarrier(cmd, all, transfer, 0, 1, &mb, 0, nil, 1, &ib)
	region := b.copyRegion(r.beginInfo.RenderArea)
	if b.reuse {
		vk.CmdCopyBufferToImage(cmd, buffer, image, ib.NewLayout, 1, &region)
	} else {
		vk.CmdCopyImageToBuffer(cmd, image, ib.NewLayout, buffer, 1, &region)
	}
	ib.OldLayout, ib.NewLayout = ib.NewLayout, ib.OldLayout
	ib.SrcAccessMask, ib.DstAccessMask = ib.DstAccessMask, access
	vk.CmdPipelineBarrier(cmd, transfer, all, 0, 0, nil, 0, nil, 1, &ib)
	r.beginInfo.RenderPass = r.atlasLoad
	r.beginInfo.PClearValues = nil
	r.beginInfo.ClearValueCount = 0
}

func (b *shadowBase) beginInline(r *RenderPass, cmd vk.CommandBuffer) {
	vk.CmdBeginRenderPass(cmd, &r.beginInfo, vc.SubpassContentsInline)
	vk.CmdSetViewport(cmd, 0, 1, &b.viewport)
	vk.CmdSetScissor(cmd, 0, 1, &b.scissor)
}

func (b *shadowBase) beginLive(r *RenderPass) vk.CommandBuffer {
	cmd := r.activePrimaryCommand().buffer
	vk.CmdEndRenderPass(cmd)
	b.transfer(r, cmd)
	b.beginInline(r, cmd)
	b.valid = true
	return cmd
}
