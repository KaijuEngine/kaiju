//go:build surfacegi

// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"errors"
	"fmt"
	"math"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_enums"
	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/spirv"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

// FirstFace indexes the original triangle array, independently of draw order.
// The caller certifies rigid, one-sided, depth-writing opaque PBR placements.
type ownershipPlacement struct {
	FirstFace, FaceCount uint32
	Model                matrix.Mat4
}

type ownershipDraw struct{ first, count uint32 }

// One owner per immutable scene and raster extent. All records execute on
// the same graphics/compute queue. No swapchain or scene attachments alias
// these images. bytes includes Vulkan allocation padding but excludes the
// destination buffer, CPU draw list and opaque driver objects.
type surfaceOwnership struct {
	color, depth TextureId
	framebuffer  gpu_types.FrameBuffer
	pass         vk.RenderPass
	layout       vk.PipelineLayout
	pipeline     vk.Pipeline
	input        *geometryBlock
	modelOffset  vk.DeviceSize
	draws        []ownershipDraw
	extent       vk.Extent2D
	bytes        uint64
}

const ownershipMaxPlacements = 4096

// ownershipEligible checks fixed-function coverage on the active pipeline,
// including material overrides. Capture must separately certify the original
// rigid mesh, undeformed positions and ordinary opaque shader behavior.
func ownershipEligible(p *RenderPass, m *Material) bool {
	if m == nil || m.Shader == nil || m.renderPass != p || m.PrepassMaterial.Value() != nil ||
		!selectionClearPass(p, []*RenderPass{p}) || p.construction.ImageClears[3].Depth != 1 {
		return false
	}
	depth := &p.construction.AttachmentDescriptions[3]
	if !depth.IsDepthFormat() || depth.Image.Aspect&gpu_types.ImageAspectDepthBit == 0 ||
		depth.Image.Usage&gpu_types.ImageUsageDepthStencilAttachmentBit == 0 ||
		depth.Image.LayerCount != 1 || depth.Image.MipLevels != 1 ||
		!p.textures[3].Image.IsValid() || !p.textures[3].View.IsValid() {
		return false
	}
	s := m.Shader
	d, id, pipeline := &s.data, &s.RenderId, s.pipelineInfo
	if !id.IsValid() || s.renderPass.Value() != p || pipeline == nil ||
		id.geomModule.IsValid() || id.tescModule.IsValid() || id.teseModule.IsValid() || id.compModule.IsValid() ||
		d.Geometry != "" || d.TessellationControl != "" || d.TessellationEvaluation != "" || d.Compute != "" ||
		d.standaloneFragment || d.samplesScene || d.postField || d.uniformMaps || len(d.drawInputs) != 0 ||
		!d.surfaceGI || !d.surfaceGIVertex || !d.surfaceGIAtlas || !id.visibleCompatible ||
		d.modules == nil && d.DrawInstanceData != "pbr" || d.modules != nil && d.PropertyVersion != ShaderPropertyVersion {
		return false
	}
	// Match the model matrix actually fetched from each instance. A
	// skinned or procedural vertex path can omit these inputs entirely.
	attrs := s.DriverData.AttributeDescriptions
	if len(attrs) < 4 || s.DriverData.Stride < 64 {
		return false
	}
	for i, a := range attrs[:4] {
		if a.Location != baseVertexAttributeCount+uint32(i) || a.Binding != 1 ||
			a.Format != vc.FormatR32g32b32a32Sfloat || a.Offset != 16*uint32(i) {
			return false
		}
	}
	r, multi, z := &pipeline.Rasterization, &pipeline.Multisample, &pipeline.DepthStencil
	if pipeline.GraphicsPipeline.Subpass != 0 || pipeline.PushConstant.Size != 0 ||
		pipeline.InputAssembly.Topology != gpu_enums.PrimitiveTopologyTriangleList || pipeline.InputAssembly.PrimitiveRestart ||
		r.DiscardEnable || r.DepthClampEnable || r.DepthBiasEnable || r.PolygonMode != gpu_enums.PolygonModeFill ||
		r.FrontFace != gpu_enums.FrontFaceCounterClockwise || r.CullMode != gpu_enums.CullModeBackBit ||
		multi.RasterizationSamples != gpu_types.SampleCount1Bit || multi.AlphaToCoverageEnable || multi.AlphaToOneEnable ||
		!z.DepthTestEnable || !z.DepthWriteEnable || z.DepthCompareOp != gpu_enums.CompareOpLess || z.DepthBoundsTestEnable || z.StencilTestEnable ||
		pipeline.ColorBlend.LogicOpEnable || len(pipeline.ColorBlendAttachments) != 3 {
		return false
	}
	for i, a := range pipeline.ColorBlendAttachments {
		if uint32(a.ColorWriteMask) != 15 {
			return false
		}
		if !a.BlendEnable {
			continue
		}
		// The ordinary opaque Studio graph uses source-over on HDR only.
		if i != 0 || d.modules == nil || a.SrcColorBlendFactor != gpu_enums.BlendFactorSrcAlpha || a.DstColorBlendFactor != gpu_enums.BlendFactorOneMinusSrcAlpha ||
			a.ColorBlendOp != gpu_enums.BlendOpAdd || a.SrcAlphaBlendFactor != gpu_enums.BlendFactorOne ||
			a.DstAlphaBlendFactor != gpu_enums.BlendFactorZero || a.AlphaBlendOp != gpu_enums.BlendOpAdd {
			return false
		}
	}
	return true
}

func ownershipFinite(m matrix.Mat4) bool {
	for _, v := range m {
		if !(v >= -math.MaxFloat32 && v <= math.MaxFloat32) {
			return false
		}
	}
	return true
}

func ownershipInput(corners []matrix.Vec3, ordered []ownershipPlacement) (int, error) {
	if len(corners) == 0 || len(corners)%3 != 0 || len(corners) > 3*65536 ||
		len(ordered) == 0 || len(ordered) > ownershipMaxPlacements {
		return 0, errors.New("invalid ownership geometry size")
	}
	for _, p := range corners {
		for _, x := range p {
			if !(x >= -math.MaxFloat32 && x <= math.MaxFloat32) {
				return 0, errors.New("non-finite ownership corner")
			}
		}
	}
	var seen [65536 / 64]uint64
	count, total := uint32(0), uint32(len(corners)/3)
	for _, d := range ordered {
		if d.FirstFace >= total || d.FaceCount == 0 || d.FaceCount > total-d.FirstFace || !ownershipFinite(d.Model) {
			return 0, errors.New("invalid ownership placement")
		}
		for i := d.FirstFace; i < d.FirstFace+d.FaceCount; i++ {
			bit := uint64(1) << (i % 64)
			if seen[i/64]&bit != 0 {
				return 0, errors.New("overlapping ownership placements")
			}
			seen[i/64] |= bit
		}
		count += d.FaceCount
	}
	if count != total {
		return 0, errors.New("missing ownership faces")
	}
	return (12*len(corners) + 15) &^ 15, nil
}

func (o *surfaceOwnership) pack(corners []matrix.Vec3, ordered []ownershipPlacement) {
	data := o.input.mapped
	positions := unsafe.Slice((*[3]float32)(unsafe.Pointer(&data[0])), len(corners))
	for i, p := range corners {
		positions[i] = [3]float32{float32(p[0]), float32(p[1]), float32(p[2])}
	}
	models := unsafe.Slice((*gpuMat4)(unsafe.Pointer(&data[o.modelOffset])), len(ordered))
	o.draws = make([]ownershipDraw, len(ordered))
	for i, d := range ordered {
		models[i] = packMat4(d.Model)
		o.draws[i] = ownershipDraw{3 * d.FirstFace, 3 * d.FaceCount}
	}
}

func ownershipExtent(width, height int, depth gpu_types.Format, limits *GPUPhysicalDeviceLimits) (vk.Extent2D, error) {
	a := RenderPassAttachmentDescriptionCompiled{Format: depth}
	if width <= 0 || height <= 0 || !a.IsDepthFormat() ||
		width > int(min(limits.MaxImageDimension2D, limits.MaxFramebufferWidth, limits.MaxViewportDimensions[0])) ||
		height > int(min(limits.MaxImageDimension2D, limits.MaxFramebufferHeight, limits.MaxViewportDimensions[1])) ||
		uint64(width) > uint64(limits.MaxStorageBufferRange)/4/uint64(height) ||
		limits.MaxPushConstantsSize < 128 || limits.MaxVertexInputAttributes < 5 || limits.MaxVertexInputBindings < 2 ||
		limits.MaxVertexInputAttributeOffset < 48 || limits.MaxVertexInputBindingStride < 64 {
		return vk.Extent2D{}, errors.New("unsupported ownership raster, vertex inputs or storage size")
	}
	return vk.Extent2D{Width: uint32(width), Height: uint32(height)}, nil
}

// The two trusted renderer modules are descriptor-free. Fail before creating
// native modules if the expected stage or camera push range is missing.
func ownershipModule(code []byte, stage spirv.ExecutionModel) bool {
	if len(code) == 0 || len(code) > 64<<10 || len(code)%4 != 0 || uintptr(unsafe.Pointer(&code[0]))%4 != 0 {
		return false
	}
	m, err := spirv.Parse(code)
	if err != nil {
		return false
	}
	s, err := m.Reflect("main", stage)
	if err != nil || len(s.Descriptors) != 0 || len(s.SpecializationConstants) != 0 {
		return false
	}
	id := func(v spirv.Variable) bool {
		return v.Location != nil && *v.Location == 0 && v.Component == 0 && v.Index == 0 &&
			v.Type.Kind == spirv.Uint && v.Type.Width == 32
	}
	if stage == spirv.Fragment {
		return len(s.PushConstants) == 0 && len(s.Inputs) == 1 && id(s.Inputs[0]) && s.Inputs[0].Flat &&
			len(s.Outputs) == 1 && id(s.Outputs[0])
	}
	if stage != spirv.Vertex || len(s.PushConstants) != 1 || len(s.Outputs) == 0 || !id(s.Outputs[0]) || !s.Outputs[0].Flat ||
		len(s.Inputs) != 3 || s.Inputs[0].Location == nil || *s.Inputs[0].Location != 0 ||
		s.Inputs[1].Location == nil || *s.Inputs[1].Location != 1 || s.Inputs[2].BuiltIn == nil || *s.Inputs[2].BuiltIn != 42 {
		return false
	}
	vector := func(t *spirv.Type, n uint32) bool {
		return t.Kind == spirv.Vector && t.Length.Value == n && t.Element.Kind == spirv.Float && t.Element.Width == 32
	}
	mat := s.Inputs[1].Type
	b := s.PushConstants[0].Block
	if !vector(s.Inputs[0].Type, 3) || mat.Kind != spirv.Matrix || mat.Length.Value != 4 || !vector(mat.Element, 4) ||
		b == nil || b.Start != 0 || b.End != 128 || b.Unresolved || len(b.Type.Members) != 2 {
		return false
	}
	for i, v := range b.Type.Members {
		if v.Offset == nil || *v.Offset != uint32(i*64) || v.RowMajor || v.MatrixStride != 16 || v.Type.ID != mat.ID {
			return false
		}
	}
	return true
}

// Prepare only on the render thread. Rebuild into a fresh owner on a resize,
// model or mesh edit, or replacement of the actual opaque depth format.
func (o *surfaceOwnership) prepare(g *GPUDevice, width, height int, depth gpu_types.Format, corners []matrix.Vec3, ordered []ownershipPlacement, vert, frag []byte) error {
	if o == nil || o.input != nil || g == nil || g.LogicalDevice.backend != nil || !g.LogicalDevice.IsValid() ||
		g.PhysicalDevice.handle == nil || g.LogicalDevice.graphicsQueue == nil || g.Painter.cleanupClosed ||
		!g.PhysicalDevice.FindGraphicsFamiliy().IsCompute {
		return errors.New("ownership requires a fresh owner on a live graphics/compute queue")
	}
	extent, err := ownershipExtent(width, height, depth, &g.PhysicalDevice.Properties.Limits)
	if err != nil {
		return err
	}
	offset, err := ownershipInput(corners, ordered)
	if err != nil {
		return err
	}
	if !ownershipModule(vert, spirv.Vertex) || !ownershipModule(frag, spirv.Fragment) {
		return errors.New("invalid ownership shader interface")
	}
	next := surfaceOwnership{extent: extent, modelOffset: vk.DeviceSize(offset)}
	next.input = newGeometryBlock(g, offset+64*len(ordered), gpu_types.BufferUsageVertexBufferBit)
	if next.input == nil {
		return errors.New("ownership vertex buffer allocation failed")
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
	if err = next.attachments(g, depth); err != nil {
		return err
	}
	if err = next.createPipeline(g, vert, frag); err != nil {
		return err
	}
	*o, next = next, surfaceOwnership{}
	return nil
}

func (o *surfaceOwnership) attachments(g *GPUDevice, depth gpu_types.Format) error {
	ld := &g.LogicalDevice
	w, h := o.extent.Width, o.extent.Height
	for _, t := range []*TextureId{&o.color, &o.depth} {
		req := GPUImageCreateRequest{
			ImageType: gpu_types.ImageType2d, Extent: matrix.Vec3i{int32(w), int32(h), 1},
			MipLevels: 1, ArrayLayers: 1, Samples: gpu_types.SampleCount1Bit, Tiling: gpu_types.ImageTilingOptimal,
			Format: gpu_types.FormatR32Uint, Usage: gpu_types.ImageUsageColorAttachmentBit | gpu_types.ImageUsageTransferSrcBit,
		}
		aspect := gpu_types.ImageAspectFlags(gpu_types.ImageAspectColorBit)
		if t == &o.depth {
			req.Format, req.Usage = depth, gpu_types.ImageUsageDepthStencilAttachmentBit
			aspect = gpu_types.ImageAspectDepthBit
			if formatHasStencil(depth) {
				aspect |= gpu_types.ImageAspectStencilBit
			}
		}
		var props vk.ImageFormatProperties
		res := vk.GetPhysicalDeviceImageFormatProperties(vk.PhysicalDevice(g.PhysicalDevice.handle), req.Format.ToVulkan(),
			req.ImageType.ToVulkan(), req.Tiling.ToVulkan(), req.Usage.ToVulkan(), req.Flags.ToVulkan(), &props)
		if res != vc.Success || props.MaxExtent.Width < w || props.MaxExtent.Height < h || props.SampleCounts&vk.SampleCountFlags(vc.SampleCount1Bit) == 0 {
			return fmt.Errorf("unsupported ownership image %v at %dx%d: %d", req.Format, w, h, res)
		}
		if err := g.CreateImage(t, gpu_types.MemoryPropertyDeviceLocalBit, req); err != nil {
			return err
		}
		o.bytes += uint64(ld.ImageMemoryRequirements(t.Image).Size)
		if err := ld.CreateImageView(t, aspect, gpu_types.ImageViewType2d); err != nil {
			return err
		}
	}
	info := ownershipPassInfo(depth)
	var pass vk.RenderPass
	if res := vk.CreateRenderPass(vk.Device(ld.Handle), &info, nil, &pass); res != vc.Success {
		return fmt.Errorf("ownership render pass: %d", res)
	}
	ld.dbg.track(unsafe.Pointer(pass))
	o.pass = pass
	var err error
	o.framebuffer, err = g.CreateFrameBuffer(&RenderPass{Handle: pass}, []gpu_types.ImageView{o.color.View, o.depth.View}, int32(w), int32(h))
	return err
}

func ownershipPassInfo(depth gpu_types.Format) vk.RenderPassCreateInfo {
	attachments := [2]vk.AttachmentDescription{
		{Format: vc.FormatR32Uint, Samples: vc.SampleCount1Bit, LoadOp: vc.AttachmentLoadOpClear, StoreOp: vc.AttachmentStoreOpStore,
			StencilLoadOp: vc.AttachmentLoadOpDontCare, StencilStoreOp: vc.AttachmentStoreOpDontCare, FinalLayout: vc.ImageLayoutTransferSrcOptimal},
		{Format: depth.ToVulkan(), Samples: vc.SampleCount1Bit, LoadOp: vc.AttachmentLoadOpClear, StoreOp: vc.AttachmentStoreOpDontCare,
			StencilLoadOp: vc.AttachmentLoadOpDontCare, StencilStoreOp: vc.AttachmentStoreOpDontCare, FinalLayout: vc.ImageLayoutDepthStencilAttachmentOptimal},
	}
	sub := vk.SubpassDescription{PipelineBindPoint: vc.PipelineBindPointGraphics, ColorAttachmentCount: 1,
		PColorAttachments:       &vk.AttachmentReference{Attachment: 0, Layout: vc.ImageLayoutColorAttachmentOptimal},
		PDepthStencilAttachment: &vk.AttachmentReference{Attachment: 1, Layout: vc.ImageLayoutDepthStencilAttachmentOptimal}}
	// Reuse both images across ordered submissions. InitialLayout=UNDEFINED
	// discards contents but does not order prior transfers or depth writes.
	const tests = vc.PipelineStageEarlyFragmentTestsBit | vc.PipelineStageLateFragmentTestsBit
	deps := [2]vk.SubpassDependency{
		{SrcSubpass: vc.SubpassExternal, DstSubpass: 0,
			SrcStageMask:  vk.PipelineStageFlags(vc.PipelineStageTransferBit | tests | vc.PipelineStageColorAttachmentOutputBit),
			SrcAccessMask: vk.AccessFlags(vc.AccessTransferReadBit | vc.AccessDepthStencilAttachmentWriteBit | vc.AccessColorAttachmentWriteBit),
			DstStageMask:  vk.PipelineStageFlags(tests | vc.PipelineStageColorAttachmentOutputBit),
			DstAccessMask: vk.AccessFlags(vc.AccessColorAttachmentWriteBit | vc.AccessDepthStencilAttachmentReadBit | vc.AccessDepthStencilAttachmentWriteBit)},
		{SrcSubpass: 0, DstSubpass: vc.SubpassExternal,
			SrcStageMask: vk.PipelineStageFlags(vc.PipelineStageColorAttachmentOutputBit), SrcAccessMask: vk.AccessFlags(vc.AccessColorAttachmentWriteBit),
			DstStageMask: vk.PipelineStageFlags(vc.PipelineStageTransferBit), DstAccessMask: vk.AccessFlags(vc.AccessTransferReadBit)},
	}
	return vk.RenderPassCreateInfo{SType: vc.StructureTypeRenderPassCreateInfo, AttachmentCount: 2, PAttachments: &attachments[0],
		SubpassCount: 1, PSubpasses: &sub, DependencyCount: 2, PDependencies: &deps[0]}
}

func ownershipPipelineInfo(extent vk.Extent2D, pass vk.RenderPass, layout vk.PipelineLayout, vert, frag vk.ShaderModule) vk.GraphicsPipelineCreateInfo {
	name := [5]vk.Char{'m', 'a', 'i', 'n', 0}
	stages := [2]vk.PipelineShaderStageCreateInfo{
		{SType: vc.StructureTypePipelineShaderStageCreateInfo, Stage: vc.ShaderStageVertexBit, Module: vert, PName: &name[0]},
		{SType: vc.StructureTypePipelineShaderStageCreateInfo, Stage: vc.ShaderStageFragmentBit, Module: frag, PName: &name[0]},
	}
	bindings := [2]vk.VertexInputBindingDescription{
		{Binding: 0, Stride: 12, InputRate: vc.VertexInputRateVertex},
		{Binding: 1, Stride: 64, InputRate: vc.VertexInputRateInstance},
	}
	var attrs [5]vk.VertexInputAttributeDescription
	attrs[0] = vk.VertexInputAttributeDescription{Format: vc.FormatR32g32b32Sfloat}
	for i := uint32(0); i < 4; i++ {
		attrs[i+1] = vk.VertexInputAttributeDescription{Location: i + 1, Binding: 1, Format: vc.FormatR32g32b32a32Sfloat, Offset: 16 * i}
	}
	return vk.GraphicsPipelineCreateInfo{
		SType: vc.StructureTypeGraphicsPipelineCreateInfo, RenderPass: pass, Layout: layout, StageCount: 2, PStages: &stages[0],
		PVertexInputState: &vk.PipelineVertexInputStateCreateInfo{SType: vc.StructureTypePipelineVertexInputStateCreateInfo,
			VertexBindingDescriptionCount: 2, PVertexBindingDescriptions: &bindings[0], VertexAttributeDescriptionCount: 5, PVertexAttributeDescriptions: &attrs[0]},
		PInputAssemblyState: &vk.PipelineInputAssemblyStateCreateInfo{SType: vc.StructureTypePipelineInputAssemblyStateCreateInfo, Topology: vc.PrimitiveTopologyTriangleList},
		PViewportState: &vk.PipelineViewportStateCreateInfo{SType: vc.StructureTypePipelineViewportStateCreateInfo, ViewportCount: 1, ScissorCount: 1,
			PViewports: &vk.Viewport{Width: float32(extent.Width), Height: float32(extent.Height), MaxDepth: 1}, PScissors: &vk.Rect2D{Extent: extent}},
		PRasterizationState: &vk.PipelineRasterizationStateCreateInfo{SType: vc.StructureTypePipelineRasterizationStateCreateInfo, LineWidth: 1,
			PolygonMode: vc.PolygonModeFill, FrontFace: vc.FrontFaceCounterClockwise, CullMode: vk.CullModeFlags(vc.CullModeBackBit)},
		PMultisampleState: &vk.PipelineMultisampleStateCreateInfo{SType: vc.StructureTypePipelineMultisampleStateCreateInfo, RasterizationSamples: vc.SampleCount1Bit},
		PDepthStencilState: &vk.PipelineDepthStencilStateCreateInfo{SType: vc.StructureTypePipelineDepthStencilStateCreateInfo,
			DepthTestEnable: vc.True, DepthWriteEnable: vc.True, DepthCompareOp: vc.CompareOpLess},
		PColorBlendState: &vk.PipelineColorBlendStateCreateInfo{SType: vc.StructureTypePipelineColorBlendStateCreateInfo, AttachmentCount: 1,
			PAttachments: &vk.PipelineColorBlendAttachmentState{ColorWriteMask: vk.ColorComponentFlags(vc.ColorComponentRBit)}},
	}
}

func (o *surfaceOwnership) createPipeline(g *GPUDevice, vert, frag []byte) error {
	ld := &g.LogicalDevice
	dev := vk.Device(ld.Handle)
	var modules [2]vk.ShaderModule
	for i, src := range [][]byte{vert, frag} {
		module, ok := g.createSpvModule(src)
		if !ok {
			return errors.New("failed to create ownership shader module")
		}
		modules[i] = module
		defer func() {
			vk.DestroyShaderModule(dev, module, nil)
			ld.dbg.remove(unsafe.Pointer(module))
		}()
	}
	push := vk.PushConstantRange{StageFlags: vk.ShaderStageFlags(vc.ShaderStageVertexBit), Size: 128}
	setup := vk.PipelineLayoutCreateInfo{SType: vc.StructureTypePipelineLayoutCreateInfo, PushConstantRangeCount: 1, PPushConstantRanges: &push}
	var layout vk.PipelineLayout
	if res := vk.CreatePipelineLayout(dev, &setup, nil, &layout); res != vc.Success {
		return fmt.Errorf("ownership layout: %d", res)
	}
	ld.dbg.track(unsafe.Pointer(layout))
	o.layout = layout
	info := ownershipPipelineInfo(o.extent, o.pass, layout, modules[0], modules[1])
	var pipeline vk.Pipeline
	if res := vk.CreateGraphicsPipelines(dev, nil, 1, &info, nil, &pipeline); res != vc.Success {
		return fmt.Errorf("ownership pipeline: %d", res)
	}
	ld.dbg.track(unsafe.Pointer(pipeline))
	o.pipeline = pipeline
	return nil
}

func ownershipOrder(order []uint32, count int) bool {
	if count < 1 || count > ownershipMaxPlacements || len(order) > count {
		return false
	}
	var seen [ownershipMaxPlacements / 64]uint64
	for _, id := range order {
		if id >= uint32(count) {
			return false
		}
		bit := uint64(1) << (id % 64)
		if seen[id/64]&bit != 0 {
			return false
		}
		seen[id/64] |= bit
	}
	return true
}

func ownershipCopy(extent vk.Extent2D, offset, capacity uint64) (vk.BufferImageCopy, bool) {
	if extent.Width == 0 || extent.Height == 0 || offset%4 != 0 || offset > capacity ||
		uint64(extent.Width) > (capacity-offset)/4/uint64(extent.Height) {
		return vk.BufferImageCopy{}, false
	}
	return vk.BufferImageCopy{BufferOffset: vk.DeviceSize(offset),
		ImageSubresource: vk.ImageSubresourceLayers{AspectMask: vk.ImageAspectFlags(vc.ImageAspectColorBit), LayerCount: 1},
		ImageExtent:      vk.Extent3D{Width: extent.Width, Height: extent.Height, Depth: 1}}, true
}

// Record into a primary command buffer outside any render pass. dst must
// support TRANSFER_DST and STORAGE_BUFFER. byteSize is the total buffer size.
// Use nil order for all placements. A non-nil list contains exactly the
// zero-based visible placement IDs in the order resolved by the opaque pass.
func (o *surfaceOwnership) record(cmd vk.CommandBuffer, view, projection matrix.Mat4, dst gpu_types.Buffer, byteOffset, byteSize uint64, order []uint32) error {
	if o == nil || o.pipeline == nil || cmd == vk.NullCommandBuffer || !dst.IsValid() || dst == o.input.buffer ||
		!ownershipFinite(view) || !ownershipFinite(projection) || !ownershipOrder(order, len(o.draws)) {
		return errors.New("invalid ownership command, camera or placement order")
	}
	region, ok := ownershipCopy(o.extent, byteOffset, byteSize)
	if !ok {
		return errors.New("ownership output range exceeds buffer or is misaligned")
	}
	var clear [2]vk.ClearValue
	clear[1].SetDepthStencil(1, 0)
	begin := vk.RenderPassBeginInfo{SType: vc.StructureTypeRenderPassBeginInfo, RenderPass: o.pass, Framebuffer: vk.Framebuffer(o.framebuffer.Handle),
		RenderArea: vk.Rect2D{Extent: o.extent}, ClearValueCount: 2, PClearValues: &clear[0]}
	vk.CmdBeginRenderPass(cmd, &begin, vc.SubpassContentsInline)
	vk.CmdBindPipeline(cmd, vc.PipelineBindPointGraphics, o.pipeline)
	push := [2]gpuMat4{packMat4(view), packMat4(projection)}
	vk.CmdPushConstants(cmd, o.layout, vk.ShaderStageFlags(vc.ShaderStageVertexBit), 0, 128, unsafe.Pointer(&push[0]))
	buf := vk.Buffer(o.input.buffer.Handle)
	buffers, offsets := [2]vk.Buffer{buf, buf}, [2]vk.DeviceSize{0, o.modelOffset}
	vk.CmdBindVertexBuffers(cmd, 0, 2, &buffers[0], &offsets[0])
	n := len(order)
	if order == nil {
		n = len(o.draws)
	}
	for i := range n {
		id := uint32(i)
		if order != nil {
			id = order[i]
		}
		d := o.draws[id]
		vk.CmdDraw(cmd, d.count, 1, d.first, id)
	}
	vk.CmdEndRenderPass(cmd)

	// Order the last compute consumer and any preceding transfer before
	// overwriting this range. Publish only the new ID array to compute.
	barrier := vk.BufferMemoryBarrier{SType: vc.StructureTypeBufferMemoryBarrier,
		SrcQueueFamilyIndex: vc.QueueFamilyIgnored, DstQueueFamilyIndex: vc.QueueFamilyIgnored,
		Buffer: vk.Buffer(dst.Handle), Offset: region.BufferOffset, Size: vk.DeviceSize(o.extent.Width) * vk.DeviceSize(o.extent.Height) * 4,
		SrcAccessMask: vk.AccessFlags(vc.AccessShaderReadBit | vc.AccessShaderWriteBit | vc.AccessTransferReadBit | vc.AccessTransferWriteBit),
		DstAccessMask: vk.AccessFlags(vc.AccessTransferWriteBit)}
	const transfer = vk.PipelineStageFlags(vc.PipelineStageTransferBit)
	const compute = vk.PipelineStageFlags(vc.PipelineStageComputeShaderBit)
	vk.CmdPipelineBarrier(cmd, compute|transfer, transfer, 0, 0, nil, 1, &barrier, 0, nil)
	vk.CmdCopyImageToBuffer(cmd, vk.Image(o.color.Image.Handle), vc.ImageLayoutTransferSrcOptimal, barrier.Buffer, 1, &region)
	barrier.SrcAccessMask = vk.AccessFlags(vc.AccessTransferWriteBit)
	barrier.DstAccessMask = vk.AccessFlags(vc.AccessShaderReadBit | vc.AccessShaderWriteBit)
	vk.CmdPipelineBarrier(cmd, transfer, compute, 0, 0, nil, 1, &barrier, 0, nil)
	return nil
}

// The caller owns submission. Only destroy a retired owner after its last
// fence, or during a failed prepare before any commands referenced it.
func (o *surfaceOwnership) destroy(g *GPUDevice) {
	if o == nil || o.input == nil {
		return
	}
	ld := &g.LogicalDevice
	dev := vk.Device(ld.Handle)
	if o.pipeline != nil {
		vk.DestroyPipeline(dev, o.pipeline, nil)
		ld.dbg.remove(unsafe.Pointer(o.pipeline))
	}
	if o.layout != nil {
		vk.DestroyPipelineLayout(dev, o.layout, nil)
		ld.dbg.remove(unsafe.Pointer(o.layout))
	}
	if o.framebuffer.IsValid() {
		g.DestroyFrameBuffer(o.framebuffer)
		ld.dbg.remove(o.framebuffer.Handle)
	}
	if o.pass != nil {
		vk.DestroyRenderPass(dev, o.pass, nil)
		ld.dbg.remove(unsafe.Pointer(o.pass))
	}
	ld.freeTextureImpl(&o.color)
	ld.freeTextureImpl(&o.depth)
	o.input.destroy(g)
	*o = surfaceOwnership{}
}
