// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"errors"
	"fmt"
	"math"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

// One graphics-queue resource per view and slot. Only the cube view may
// be sampled. Each framebuffer renders a single disjoint 2D layer.
type pointShadowCube struct {
	depth   TextureId
	buffers [cubeMapSides]gpu_types.FrameBuffer
	faces   [cubeMapSides]gpu_types.ImageView
	bytes   uint64 // dedicated image allocation, including driver alignment
	initial *CommandRecorder
}

// The pass must clear every face and store it in the sampler's layout.
// Global dependencies order previous-frame fragment reads before a rewrite
// and make the new depth visible to subsequent fragment reads. A by-region
// dependency cannot cover an arbitrary cube lookup from a screen pixel.
func pointShadowPass(r *RenderPassDataCompiled) bool {
	if len(r.AttachmentDescriptions) != 1 || len(r.SubpassDescriptions) != 1 ||
		len(r.ImageClears) != 1 || !r.ImageClears[0].IsDepth || r.ImageClears[0].Depth != 1 {
		return false
	}
	a := &r.AttachmentDescriptions[0]
	sub := &r.SubpassDescriptions[0]
	if a.Format != gpu_types.FormatD16Unorm || a.Samples != gpu_types.SampleCount1Bit ||
		a.LoadOp != gpu_types.AttachmentLoadOpClear || a.StoreOp != gpu_types.AttachmentStoreOpStore ||
		a.InitialLayout != gpu_types.ImageLayoutShaderReadOnlyOptimal || a.FinalLayout != a.InitialLayout ||
		len(sub.ColorAttachmentReferences) != 0 || len(sub.InputAttachmentReferences) != 0 ||
		len(sub.DepthStencilAttachment) != 1 || sub.DepthStencilAttachment[0].Attachment != 0 ||
		sub.DepthStencilAttachment[0].Layout != gpu_types.ImageLayoutDepthStencilAttachmentOptimal {
		return false
	}
	const tests = gpu_types.PipelineStageEarlyFragmentTestsBit | gpu_types.PipelineStageLateFragmentTestsBit
	const fragment = gpu_types.PipelineStageFragmentShaderBit
	const depth = gpu_types.AccessDepthStencilAttachmentReadBit | gpu_types.AccessDepthStencilAttachmentWriteBit
	const read = gpu_types.AccessShaderReadBit
	var in, out bool
	for _, d := range r.SubpassDependencies {
		if d.DependencyFlags != 0 {
			continue
		}
		if d.SrcSubpass == math.MaxUint32 && d.DstSubpass == 0 && d.SrcStageMask&fragment != 0 &&
			d.DstStageMask&tests == tests && d.SrcAccessMask&read != 0 && d.DstAccessMask&depth == depth {
			in = true
		}
		if d.SrcSubpass == 0 && d.DstSubpass == math.MaxUint32 && d.SrcStageMask&tests == tests &&
			d.DstStageMask&fragment != 0 && d.SrcAccessMask&gpu_types.AccessDepthStencilAttachmentWriteBit != 0 &&
			d.DstAccessMask&read != 0 {
			out = true
		}
	}
	return in && out
}

func pointShadowImage(size int, limits *GPUPhysicalDeviceLimits) (GPUImageCreateRequest, error) {
	limit := min(limits.MaxImageDimensionCube, limits.MaxImageDimension2D, limits.MaxFramebufferWidth,
		limits.MaxFramebufferHeight, limits.MaxViewportDimensions[0], limits.MaxViewportDimensions[1])
	if size <= 0 || size > math.MaxInt32 || uint32(size) > limit || limits.MaxImageArrayLayers < cubeMapSides {
		return GPUImageCreateRequest{}, errors.New("unsupported point shadow cube extent")
	}
	return GPUImageCreateRequest{
		Flags: gpu_types.ImageCreateCubeCompatibleBit, ImageType: gpu_types.ImageType2d,
		Extent:    matrix.Vec3i{int32(size), int32(size), 1},
		MipLevels: 1, ArrayLayers: cubeMapSides, Samples: gpu_types.SampleCount1Bit,
		Format: gpu_types.FormatD16Unorm, Tiling: gpu_types.ImageTilingOptimal,
		Usage: gpu_types.ImageUsageDepthStencilAttachmentBit | gpu_types.ImageUsageSampledBit,
	}, nil
}

func pointShadowFace(id *TextureId, layer int) vk.ImageViewCreateInfo {
	return vk.ImageViewCreateInfo{
		SType: vc.StructureTypeImageViewCreateInfo, Image: vk.Image(id.Image.Handle),
		Format: id.Format.ToVulkan(), ViewType: vc.ImageViewType2d,
		SubresourceRange: vk.ImageSubresourceRange{
			AspectMask: vk.ImageAspectFlags(vc.ImageAspectDepthBit), LevelCount: 1,
			BaseArrayLayer: uint32(layer), LayerCount: 1,
		},
	}
}

// prepare is render-thread only. To resize, prepare a fresh owner and
// retire the previous one after its last in-flight use. Never overwrite
// descriptors for already recorded draws.
func (c *pointShadowCube) prepare(g *GPUDevice, pass *RenderPass, size int) error {
	if g == nil || g.LogicalDevice.backend != nil || !g.LogicalDevice.IsValid() ||
		g.PhysicalDevice.handle == nil || g.LogicalDevice.graphicsQueue == nil || g.Painter.cleanupClosed {
		return errors.New("point shadows require an active Vulkan graphics queue")
	}
	if pass == nil || pass.Handle == nil || !pointShadowPass(&pass.construction) {
		return errors.New("incompatible point shadow depth pass")
	}
	req, err := pointShadowImage(size, &g.PhysicalDevice.Properties.Limits)
	if err != nil {
		return err
	}
	ld := &g.LogicalDevice
	device := vk.Device(ld.Handle)
	if c.depth.IsValid() {
		if c.depth.Width != size || c.depth.Height != size {
			return errors.New("cannot resize a live point shadow cube")
		}
		if cmd := c.initial; cmd != nil {
			switch res := vk.GetFenceStatus(device, cmd.fence); res {
			case vc.Success:
				cmd.Destroy(g)
				c.initial = nil
			case vc.NotReady:
			default:
				return fmt.Errorf("point shadow initialization fence: %d", res)
			}
		}
		return nil
	}
	var props vk.ImageFormatProperties
	res := vk.GetPhysicalDeviceImageFormatProperties(vk.PhysicalDevice(g.PhysicalDevice.handle), req.Format.ToVulkan(),
		req.ImageType.ToVulkan(), req.Tiling.ToVulkan(), req.Usage.ToVulkan(), req.Flags.ToVulkan(), &props)
	if res != vc.Success || props.MaxArrayLayers < cubeMapSides || props.SampleCounts&vk.SampleCountFlags(vc.SampleCount1Bit) == 0 ||
		uint32(size) > min(props.MaxExtent.Width, props.MaxExtent.Height) || uint64(size) > uint64(props.MaxResourceSize)/uint64(size)/(2*cubeMapSides) {
		return fmt.Errorf("D16 point shadow cube unsupported at %d: %d", size, res)
	}
	var next pointShadowCube
	if err = g.CreateImage(&next.depth, gpu_types.MemoryPropertyDeviceLocalBit, req); err != nil {
		return err
	}
	defer func() {
		if next.depth.IsValid() {
			next.destroy(g)
		}
	}()
	// CreateImage initializes the metadata to one layer, even for arrays.
	next.depth.LayerCount = cubeMapSides
	next.bytes = uint64(ld.ImageMemoryRequirements(next.depth.Image).Size)
	if surfacePeakEnabled {
		surfacePeakShared(g, next.depth.Memory, next.bytes, "cube")
	}
	if err = ld.CreateImageView(&next.depth, gpu_types.ImageAspectDepthBit, gpu_types.ImageViewTypeCube); err != nil {
		return err
	}
	// samplerCube reads raw depth. Compare individual taps in the shader.
	if next.depth.Sampler, err = g.CreateTextureSampler(1, gpu_types.FilterNearest); err != nil {
		return err
	}
	for i := range next.faces {
		info := pointShadowFace(&next.depth, i)
		var view vk.ImageView
		if res := vk.CreateImageView(device, &info, nil, &view); res != vc.Success {
			return fmt.Errorf("point shadow face %d view: %d", i, res)
		}
		next.faces[i].Handle = unsafe.Pointer(view)
		ld.dbg.track(next.faces[i].Handle)
		if next.buffers[i], err = g.CreateFrameBuffer(pass, next.faces[i:i+1], int32(size), int32(size)); err != nil {
			return err
		}
	}
	if err = next.initialize(g); err != nil {
		return err
	}
	*c, next = next, pointShadowCube{}
	return nil
}

// Establish the render pass's initial layout once, on the same graphics
// queue that records all six clears and subsequent shading. The image has
// no valid contents until all six face passes have completed in queue order.
func (c *pointShadowCube) initialize(g *GPUDevice) error {
	cmd, err := NewCommandRecorder(g)
	if err != nil {
		return err
	}
	defer func() {
		if c.initial == nil {
			cmd.Destroy(g)
		}
	}()
	if res := vk.BeginCommandBuffer(cmd.buffer, &primaryBeginInfo); res != vc.Success {
		return fmt.Errorf("begin point shadow transition: %d", res)
	}
	barrier := vk.ImageMemoryBarrier{
		SType: vc.StructureTypeImageMemoryBarrier, Image: vk.Image(c.depth.Image.Handle),
		OldLayout: vc.ImageLayoutUndefined, NewLayout: vc.ImageLayoutShaderReadOnlyOptimal,
		SrcQueueFamilyIndex: vc.QueueFamilyIgnored, DstQueueFamilyIndex: vc.QueueFamilyIgnored,
		DstAccessMask: vk.AccessFlags(vc.AccessShaderReadBit),
		SubresourceRange: vk.ImageSubresourceRange{
			AspectMask: vk.ImageAspectFlags(vc.ImageAspectDepthBit), LevelCount: 1, LayerCount: cubeMapSides,
		},
	}
	vk.CmdPipelineBarrier(cmd.buffer, vk.PipelineStageFlags(vc.PipelineStageTopOfPipeBit),
		vk.PipelineStageFlags(vc.PipelineStageFragmentShaderBit), 0, 0, nil, 0, nil, 1, &barrier)
	if res := vk.EndCommandBuffer(cmd.buffer); res != vc.Success {
		return fmt.Errorf("end point shadow transition: %d", res)
	}
	submit := vk.SubmitInfo{SType: vc.StructureTypeSubmitInfo, CommandBufferCount: 1, PCommandBuffers: &cmd.buffer}
	if res := vk.QueueSubmit(vk.Queue(g.LogicalDevice.graphicsQueue), 1, &submit, cmd.fence); res != vc.Success {
		return fmt.Errorf("submit point shadow transition: %d", res)
	}
	c.initial = &cmd
	c.depth.Layout, c.depth.Access = gpu_types.ImageLayoutShaderReadOnlyOptimal, gpu_types.AccessShaderReadBit
	return nil
}

// The owner must have drained every frame that references this cube.
// Initialization can still be pending if the first frame was abandoned.
func (c *pointShadowCube) destroy(g *GPUDevice) {
	if !c.depth.IsValid() {
		return
	}
	ld := &g.LogicalDevice
	device := vk.Device(ld.Handle)
	if cmd := c.initial; cmd != nil {
		if vk.WaitForFences(device, 1, &cmd.fence, vc.True, math.MaxUint64) != vc.Success {
			ld.WaitIdle()
		}
		cmd.Destroy(g)
	}
	for i := range c.buffers {
		if b := c.buffers[i]; b.IsValid() {
			g.DestroyFrameBuffer(b)
			ld.dbg.remove(b.Handle)
		}
		if face := c.faces[i]; face.IsValid() {
			vk.DestroyImageView(device, vk.ImageView(face.Handle), nil)
			ld.dbg.remove(face.Handle)
		}
	}
	// Handles can be recycled for a new view or slot. Descriptors that
	// referenced a retired view must be rewritten even if the bits match.
	// A failed, unpublished prepare never reached this layout.
	if c.depth.Layout == gpu_types.ImageLayoutShaderReadOnlyOptimal {
		g.invalidateDescriptorCache()
	}
	ld.freeTextureImpl(&c.depth)
	*c = pointShadowCube{}
}
