//go:build surfacegi

// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"errors"
	"fmt"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/spirv"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

const surfaceRequestStores = true

// The request pass owns its depth/stencil target, pipelines and immutable
// geometry. Its single descriptor borrows the coordinator's data buffer.
// Recreate for any change to the buffer, geometry, extent or depth precision.
type surfaceRequests struct {
	surfaceOwnership
	write     vk.Pipeline
	setLayout gpu_types.DescriptorSetLayout
	pool      gpu_types.DescriptorPool
	sets      [maxFramesInFlight]gpu_types.DescriptorSet
}

func requestFragmentModule(code []byte) bool {
	if len(code) == 0 || len(code) > 64<<10 || len(code)%4 != 0 || uintptr(unsafe.Pointer(&code[0]))%4 != 0 {
		return false
	}
	m, err := spirv.Parse(code)
	if err != nil {
		return false
	}
	s, err := m.Reflect("main", spirv.Fragment)
	return err == nil && requestFragmentInterface(s)
}

func requestFragmentInterface(s *spirv.Interface) bool {
	if s == nil || len(s.Inputs) != 2 || len(s.Outputs) != 0 || len(s.Descriptors) != 1 || len(s.PushConstants) != 0 || len(s.SpecializationConstants) != 0 {
		return false
	}
	const originUpperLeft, earlyFragmentTests = 7, 9
	var upper, early bool
	for _, mode := range s.ExecutionModes {
		if mode.IDs || len(mode.Operands) != 0 {
			return false
		}
		switch mode.Mode {
		case originUpperLeft:
			upper = true
		case earlyFragmentTests:
			early = true
		default:
			return false
		}
	}
	face, coord := s.Inputs[0], s.Inputs[1]
	if !upper || !early || face.Location == nil || *face.Location != 0 || !face.Flat || face.Component != 0 || face.Index != 0 ||
		face.Type.Kind != spirv.Uint || face.Type.Width != 32 || coord.BuiltIn == nil || *coord.BuiltIn != 15 ||
		coord.Type.Kind != spirv.Vector || coord.Type.Length.Value != 4 || coord.Type.Element.Kind != spirv.Float || coord.Type.Element.Width != 32 {
		return false
	}
	d := s.Descriptors[0]
	b := d.Block
	if d.Set != 0 || d.Binding != 0 || d.Kind != spirv.StorageBuffer || d.Count != 1 || len(d.Dimensions) != 0 ||
		d.NonReadable || d.NonWritable || b == nil || b.Unresolved || b.RuntimeOffset != 0 || b.RuntimeStride != 4 ||
		b.Type == nil || len(b.Type.Members) != 1 {
		return false
	}
	member := b.Type.Members[0]
	a := member.Type
	return !member.NonWritable && !member.NonReadable && member.Offset != nil && *member.Offset == 0 &&
		a != nil && a.Kind == spirv.Array && a.Length.Runtime && a.ArrayStride == 4 && a.Element != nil && a.Element.Kind == spirv.Uint && a.Element.Width == 32
}

func requestResources(g *GPUDevice, depth gpu_types.Format, data *geometryBlock) (gpu_types.Format, error) {
	if !g.PhysicalDevice.Features.FragmentStoresAndAtomics {
		return depth, errors.New("surface requests require fragmentStoresAndAtomics")
	}
	limits := &g.PhysicalDevice.Properties.Limits
	if data == nil || !data.buffer.IsValid() || data.capacity <= 0 || data.capacity%4 != 0 || uint64(data.capacity) > uint64(limits.MaxStorageBufferRange) ||
		limits.MaxPerStageDescriptorStorageBuffers < 1 || limits.MaxDescriptorSetStorageBuffers < 1 || limits.MaxFragmentCombinedOutputResources < 1 {
		return depth, errors.New("invalid or unsupported surface request storage buffer")
	}
	f := opaqueStencilFormat(depth)
	if !formatHasStencil(f) {
		return depth, fmt.Errorf("surface requests require a stencil attachment matching depth format %v", depth)
	}
	return f, nil
}

func requestExtent(width, height int, depth gpu_types.Format, limits *GPUPhysicalDeviceLimits) (vk.Extent2D, error) {
	// The fragment atomically selects a 12-bit score and a 20-bit pixel.
	if width < 1 || height < 1 || width > (1<<20)/height {
		return vk.Extent2D{}, errors.New("surface request image exceeds the 20-bit pixel index")
	}
	return ownershipExtent(width, height, depth, limits)
}

func (o *surfaceRequests) prepare(g *GPUDevice, width, height int, depth gpu_types.Format, corners []matrix.Vec3, ordered []ownershipPlacement, vert, frag []byte, data *geometryBlock) error {
	if o == nil || o.input != nil || g == nil || g.LogicalDevice.backend != nil || !g.LogicalDevice.IsValid() ||
		g.PhysicalDevice.handle == nil || g.LogicalDevice.graphicsQueue == nil || g.Painter.cleanupClosed || !g.PhysicalDevice.FindGraphicsFamiliy().IsCompute {
		return errors.New("surface requests require a fresh pass and a live graphics/compute queue")
	}
	f, err := requestResources(g, depth, data)
	if err != nil {
		return err
	}
	extent, err := requestExtent(width, height, f, &g.PhysicalDevice.Properties.Limits)
	if err != nil {
		return err
	}
	offset, err := ownershipInput(corners, ordered)
	if err != nil {
		return err
	}
	if !ownershipModule(vert, spirv.Vertex) || !requestFragmentModule(frag) {
		return errors.New("invalid surface request shader interface or missing early fragment tests")
	}
	var next surfaceRequests
	next.extent, next.modelOffset = extent, vk.DeviceSize(offset)
	next.input = newGeometryBlock(g, offset+64*len(ordered), gpu_types.BufferUsageVertexBufferBit)
	if next.input == nil {
		return errors.New("surface request vertex buffer allocation failed")
	}
	defer func() {
		if next.input != nil {
			next.destroy(g)
		}
	}()
	next.pack(corners, ordered)
	var req vk.MemoryRequirements
	vk.GetBufferMemoryRequirements(vk.Device(g.LogicalDevice.Handle), vk.Buffer(next.input.buffer.Handle), &req)
	next.bytes = uint64(req.Size)
	if err = next.attachment(g, f); err != nil {
		return err
	}
	if err = next.pipelines(g, vert, frag, data); err != nil {
		return err
	}
	*o, next = next, surfaceRequests{}
	return nil
}

func requestPassInfo(f gpu_types.Format) vk.RenderPassCreateInfo {
	depth := vk.AttachmentDescription{Format: f.ToVulkan(), Samples: vc.SampleCount1Bit,
		LoadOp: vc.AttachmentLoadOpClear, StoreOp: vc.AttachmentStoreOpDontCare,
		StencilLoadOp: vc.AttachmentLoadOpClear, StencilStoreOp: vc.AttachmentStoreOpDontCare, FinalLayout: vc.ImageLayoutDepthStencilAttachmentOptimal}
	sub := vk.SubpassDescription{PipelineBindPoint: vc.PipelineBindPointGraphics,
		PDepthStencilAttachment: &vk.AttachmentReference{Attachment: 0, Layout: vc.ImageLayoutDepthStencilAttachmentOptimal}}
	// Keep both draws in a single subpass under ordinary depth/stencil
	// rasterization order. Order the next clear after previous submissions.
	const tests = vk.PipelineStageFlags(vc.PipelineStageEarlyFragmentTestsBit | vc.PipelineStageLateFragmentTestsBit)
	const access = vk.AccessFlags(vc.AccessDepthStencilAttachmentReadBit | vc.AccessDepthStencilAttachmentWriteBit)
	dep := vk.SubpassDependency{SrcSubpass: vc.SubpassExternal, DstSubpass: 0, SrcStageMask: tests, DstStageMask: tests, SrcAccessMask: access, DstAccessMask: access}
	return vk.RenderPassCreateInfo{SType: vc.StructureTypeRenderPassCreateInfo, AttachmentCount: 1, PAttachments: &depth,
		SubpassCount: 1, PSubpasses: &sub, DependencyCount: 1, PDependencies: &dep}
}

func (o *surfaceRequests) attachment(g *GPUDevice, f gpu_types.Format) error {
	ld := &g.LogicalDevice
	w, h := o.extent.Width, o.extent.Height
	req := GPUImageCreateRequest{
		ImageType: gpu_types.ImageType2d, Extent: matrix.Vec3i{int32(w), int32(h), 1}, MipLevels: 1, ArrayLayers: 1,
		Samples: gpu_types.SampleCount1Bit, Tiling: gpu_types.ImageTilingOptimal, Format: f, Usage: gpu_types.ImageUsageDepthStencilAttachmentBit,
	}
	var props vk.ImageFormatProperties
	res := vk.GetPhysicalDeviceImageFormatProperties(vk.PhysicalDevice(g.PhysicalDevice.handle), f.ToVulkan(), req.ImageType.ToVulkan(),
		req.Tiling.ToVulkan(), req.Usage.ToVulkan(), req.Flags.ToVulkan(), &props)
	if res != vc.Success || props.MaxExtent.Width < w || props.MaxExtent.Height < h || props.SampleCounts&vk.SampleCountFlags(vc.SampleCount1Bit) == 0 {
		return fmt.Errorf("surface requests lack matching depth/stencil format %v at %dx%d: %d", f, w, h, res)
	}
	if err := g.CreateImage(&o.depth, gpu_types.MemoryPropertyDeviceLocalBit, req); err != nil {
		return err
	}
	o.bytes += uint64(ld.ImageMemoryRequirements(o.depth.Image).Size)
	if err := ld.CreateImageView(&o.depth, gpu_types.ImageAspectDepthBit|gpu_types.ImageAspectStencilBit, gpu_types.ImageViewType2d); err != nil {
		return err
	}
	info := requestPassInfo(f)
	var pass vk.RenderPass
	if res := vk.CreateRenderPass(vk.Device(ld.Handle), &info, nil, &pass); res != vc.Success {
		return fmt.Errorf("surface request render pass: %d", res)
	}
	ld.dbg.track(unsafe.Pointer(pass))
	o.pass = pass
	var err error
	o.framebuffer, err = g.CreateFrameBuffer(&RenderPass{Handle: pass}, []gpu_types.ImageView{o.depth.View}, int32(w), int32(h))
	return err
}

func requestPipelineInfo(extent vk.Extent2D, pass vk.RenderPass, layout vk.PipelineLayout, vert, frag vk.ShaderModule) [2]vk.GraphicsPipelineCreateInfo {
	info := ownershipPipelineInfo(extent, pass, layout, vert, frag)
	info.PColorBlendState.AttachmentCount = 0
	info.PColorBlendState.PAttachments = nil
	write, mark := opaqueDepthStates(*info.PDepthStencilState)
	both := [2]vk.GraphicsPipelineCreateInfo{info, info}
	both[0].StageCount = 1
	both[0].PDepthStencilState = &write
	both[1].PDepthStencilState = &mark
	return both
}

func (o *surfaceRequests) pipelines(g *GPUDevice, vert, frag []byte, data *geometryBlock) error {
	ld := &g.LogicalDevice
	dev := vk.Device(ld.Handle)
	layout, err := g.createDescriptorSetLayout(DescriptorSetLayoutStructure{Types: []DescriptorSetLayoutStructureType{
		{Count: 1, Type: vc.DescriptorTypeStorageBuffer, Flags: vc.ShaderStageFragmentBit},
	}})
	if err != nil {
		return err
	}
	o.setLayout = layout
	o.sets, o.pool, err = g.createDescriptorSet(layout, 0)
	if err != nil {
		return err
	}
	buf := [1]vk.DescriptorBufferInfo{bufferInfo(vk.Buffer(data.buffer.Handle), vk.DeviceSize(data.capacity))}
	update := prepareSetWriteBuffer(vk.DescriptorSet(o.sets[0].Handle), buf[:], 0, vc.DescriptorTypeStorageBuffer)
	vk.UpdateDescriptorSets(dev, 1, &update, 0, nil)
	var modules [2]vk.ShaderModule
	for i, src := range [][]byte{vert, frag} {
		module, ok := g.createSpvModule(src)
		if !ok {
			return errors.New("failed to create surface request shader module")
		}
		modules[i] = module
		defer func() {
			vk.DestroyShaderModule(dev, module, nil)
			ld.dbg.remove(unsafe.Pointer(module))
		}()
	}
	set := vk.DescriptorSetLayout(layout.Handle)
	push := vk.PushConstantRange{StageFlags: vk.ShaderStageFlags(vc.ShaderStageVertexBit), Size: 128}
	setup := vk.PipelineLayoutCreateInfo{SType: vc.StructureTypePipelineLayoutCreateInfo, SetLayoutCount: 1, PSetLayouts: &set,
		PushConstantRangeCount: 1, PPushConstantRanges: &push}
	var pipelineLayout vk.PipelineLayout
	if res := vk.CreatePipelineLayout(dev, &setup, nil, &pipelineLayout); res != vc.Success {
		return fmt.Errorf("surface request layout: %d", res)
	}
	ld.dbg.track(unsafe.Pointer(pipelineLayout))
	o.layout = pipelineLayout
	infos := requestPipelineInfo(o.extent, o.pass, o.layout, modules[0], modules[1])
	for i, target := range []*vk.Pipeline{&o.write, &o.pipeline} {
		var pipeline vk.Pipeline
		if res := vk.CreateGraphicsPipelines(dev, nil, 1, &infos[i], nil, &pipeline); res != vc.Success {
			return fmt.Errorf("surface request pipeline %d: %d", i, res)
		}
		ld.dbg.track(unsafe.Pointer(pipeline))
		*target = pipeline
	}
	return nil
}

// The coordinator synchronizes data writes from transfer/compute to fragment
// reads and writes before this call, then publishes the requests to compute.
// Repeat the identical original draw order for first-writer depth ties.
func (o *surfaceRequests) record(cmd vk.CommandBuffer, view, projection matrix.Mat4, order []uint32) error {
	if o == nil || o.input == nil || o.write == nil || o.pipeline == nil || !o.sets[0].IsValid() || cmd == vk.NullCommandBuffer ||
		!ownershipFinite(view) || !ownershipFinite(projection) || !ownershipOrder(order, len(o.draws)) {
		return errors.New("invalid surface request command, camera or placement order")
	}
	var clear vk.ClearValue
	clear.SetDepthStencil(1, 0)
	begin := vk.RenderPassBeginInfo{SType: vc.StructureTypeRenderPassBeginInfo, RenderPass: o.pass, Framebuffer: vk.Framebuffer(o.framebuffer.Handle),
		RenderArea: vk.Rect2D{Extent: o.extent}, ClearValueCount: 1, PClearValues: &clear}
	vk.CmdBeginRenderPass(cmd, &begin, vc.SubpassContentsInline)
	push := [2]gpuMat4{packMat4(view), packMat4(projection)}
	vk.CmdPushConstants(cmd, o.layout, vk.ShaderStageFlags(vc.ShaderStageVertexBit), 0, 128, unsafe.Pointer(&push[0]))
	set := vk.DescriptorSet(o.sets[0].Handle)
	vk.CmdBindDescriptorSets(cmd, vc.PipelineBindPointGraphics, o.layout, 0, 1, &set, 0, nil)
	buf := vk.Buffer(o.input.buffer.Handle)
	buffers, offsets := [2]vk.Buffer{buf, buf}, [2]vk.DeviceSize{0, o.modelOffset}
	vk.CmdBindVertexBuffers(cmd, 0, 2, &buffers[0], &offsets[0])
	n := len(order)
	if order == nil {
		n = len(o.draws)
	}
	for _, pipeline := range [2]vk.Pipeline{o.write, o.pipeline} {
		vk.CmdBindPipeline(cmd, vc.PipelineBindPointGraphics, pipeline)
		for i := range n {
			id := uint32(i)
			if order != nil {
				id = order[i]
			}
			d := o.draws[id]
			vk.CmdDraw(cmd, d.count, 1, d.first, id)
		}
	}
	vk.CmdEndRenderPass(cmd)
	return nil
}

// Called after retirement or before submission of a failed prepare. The
// descriptor and both pipelines must be released before the borrowed buffer.
func (o *surfaceRequests) destroy(g *GPUDevice) {
	if o == nil || o.input == nil {
		return
	}
	ld := &g.LogicalDevice
	dev := vk.Device(ld.Handle)
	if o.write != nil {
		vk.DestroyPipeline(dev, o.write, nil)
		ld.dbg.remove(unsafe.Pointer(o.write))
	}
	if o.pool.IsValid() {
		gpuBufferTrashReleaser{device: g}.FreeDescriptorSets(o.pool, validDescriptorSets(o.sets))
	}
	o.surfaceOwnership.destroy(g)
	if o.setLayout.IsValid() {
		vk.DestroyDescriptorSetLayout(dev, vk.DescriptorSetLayout(o.setLayout.Handle), nil)
		ld.dbg.remove(o.setLayout.Handle)
	}
	*o = surfaceRequests{}
}
