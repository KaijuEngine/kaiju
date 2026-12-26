// Copyright (c) 2015-present Brent Farris. MIT License.
package rendering

import (
	_ "embed"
	"fmt"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_enums"
	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
	"log/slog"
	"unsafe"
)

//go:generate glslc -O material_visibility.vert -o material_visibility.spv
//go:embed material_visibility.spv
var materialVisibilityVertex []byte

// A private, single-sample depth buffer. This check runs before material
// descriptors are populated. No previous camera or lighting history enters it.
type materialVisibility struct {
	extent      vk.Extent2D
	depth       TextureId
	framebuffer gpu_types.FrameBuffer
	pass        vk.RenderPass
	layout      vk.PipelineLayout
	pipelines   map[uint32]vk.Pipeline
	pool        vk.QueryPool
	capacity    int
}

func (v *materialVisibility) destroy(g *GPUDevice) {
	ld := &g.LogicalDevice
	dev := vk.Device(ld.Handle)
	for _, p := range v.pipelines {
		vk.DestroyPipeline(dev, p, nil)
	}
	if v.pool != nil {
		vk.DestroyQueryPool(dev, v.pool, nil)
	}
	if v.layout != nil {
		vk.DestroyPipelineLayout(dev, v.layout, nil)
	}
	if v.framebuffer.IsValid() {
		g.DestroyFrameBuffer(v.framebuffer)
		ld.dbg.remove(v.framebuffer.Handle)
	}
	if v.pass != nil {
		vk.DestroyRenderPass(dev, v.pass, nil)
	}
	if v.depth.Image.IsValid() {
		ld.freeTextureImpl(&v.depth)
	}
	*v = materialVisibility{}
}

func (v *materialVisibility) prepare(g *GPUDevice, extent vk.Extent2D, depth gpu_types.Format, count int) error {
	if v.extent == extent && v.depth.Format == depth && count <= v.capacity {
		return nil
	}
	v.destroy(g)
	v.extent = extent
	ld := &g.LogicalDevice
	dev := vk.Device(ld.Handle)
	w, h := int32(extent.Width), int32(extent.Height)
	req := GPUImageCreateRequest{ImageType: gpu_types.ImageType2d, Extent: matrix.Vec3i{w, h, 1}, MipLevels: 1, ArrayLayers: 1, Samples: gpu_types.SampleCount1Bit, Tiling: gpu_types.ImageTilingOptimal, Format: depth, Usage: gpu_types.ImageUsageDepthStencilAttachmentBit}
	if err := g.CreateImage(&v.depth, gpu_types.MemoryPropertyDeviceLocalBit, req); err != nil {
		return err
	}
	aspect := gpu_types.ImageAspectFlags(gpu_types.ImageAspectDepthBit)
	if formatHasStencil(depth) {
		aspect |= gpu_types.ImageAspectStencilBit
	}
	if err := ld.CreateImageView(&v.depth, aspect, gpu_types.ImageViewType2d); err != nil {
		return err
	}
	att := vk.AttachmentDescription{Format: depth.ToVulkan(), Samples: vc.SampleCount1Bit, LoadOp: vc.AttachmentLoadOpClear, StoreOp: vc.AttachmentStoreOpDontCare, StencilLoadOp: vc.AttachmentLoadOpDontCare, StencilStoreOp: vc.AttachmentStoreOpDontCare, FinalLayout: vc.ImageLayoutDepthStencilAttachmentOptimal}
	sub := vk.SubpassDescription{PipelineBindPoint: vc.PipelineBindPointGraphics, PDepthStencilAttachment: &vk.AttachmentReference{Layout: vc.ImageLayoutDepthStencilAttachmentOptimal}}
	rp := vk.RenderPassCreateInfo{SType: vc.StructureTypeRenderPassCreateInfo, AttachmentCount: 1, PAttachments: &att, SubpassCount: 1, PSubpasses: &sub}
	if r := vk.CreateRenderPass(dev, &rp, nil, &v.pass); r != vc.Success {
		return fmt.Errorf("visibility pass %d", r)
	}
	var err error
	v.framebuffer, err = g.CreateFrameBuffer(&RenderPass{Handle: v.pass}, []gpu_types.ImageView{v.depth.View}, w, h)
	if err != nil {
		return err
	}
	push := vk.PushConstantRange{StageFlags: vk.ShaderStageFlags(vc.ShaderStageVertexBit), Size: 128}
	layout := vk.PipelineLayoutCreateInfo{SType: vc.StructureTypePipelineLayoutCreateInfo, PushConstantRangeCount: 1, PPushConstantRanges: &push}
	if r := vk.CreatePipelineLayout(dev, &layout, nil, &v.layout); r != vc.Success {
		return fmt.Errorf("visibility layout %d", r)
	}
	v.capacity = max(1024, count)
	q := vk.QueryPoolCreateInfo{SType: vc.StructureTypeQueryPoolCreateInfo, QueryType: vc.QueryTypeOcclusion, QueryCount: uint32(v.capacity)}
	if r := vk.CreateQueryPool(dev, &q, nil, &v.pool); r != vc.Success {
		return fmt.Errorf("visibility queries %d", r)
	}
	v.pipelines = make(map[uint32]vk.Pipeline)
	return nil
}

func (v *materialVisibility) pipeline(g *GPUDevice, stride uint32) (vk.Pipeline, error) {
	if p := v.pipelines[stride]; p != nil {
		return p, nil
	}
	dev := vk.Device(g.LogicalDevice.Handle)
	module, ok := g.createSpvModule(materialVisibilityVertex)
	if !ok {
		return nil, fmt.Errorf("visibility vertex module")
	}
	defer func() { vk.DestroyShaderModule(dev, module, nil); g.LogicalDevice.dbg.remove(unsafe.Pointer(module)) }()
	name := [5]vk.Char{'m', 'a', 'i', 'n', 0}
	stage := vk.PipelineShaderStageCreateInfo{SType: vc.StructureTypePipelineShaderStageCreateInfo, Stage: vc.ShaderStageVertexBit, Module: module, PName: &name[0]}
	bindings := [2]vk.VertexInputBindingDescription{{Stride: uint32(geometryStride), InputRate: vc.VertexInputRateVertex}, {Binding: 1, Stride: stride, InputRate: vc.VertexInputRateInstance}}
	var attrs [5]vk.VertexInputAttributeDescription
	attrs[0] = vk.VertexInputAttributeDescription{Format: vc.FormatR32g32b32Sfloat, Offset: uint32(unsafe.Offsetof(gpuVertex{}.Position))}
	for i := uint32(0); i < 4; i++ {
		attrs[i+1] = vk.VertexInputAttributeDescription{Location: i + 1, Binding: 1, Format: vc.FormatR32g32b32a32Sfloat, Offset: 16 * i}
	}
	info := vk.GraphicsPipelineCreateInfo{
		SType: vc.StructureTypeGraphicsPipelineCreateInfo, RenderPass: v.pass, Layout: v.layout, StageCount: 1, PStages: &stage,
		PVertexInputState:   &vk.PipelineVertexInputStateCreateInfo{SType: vc.StructureTypePipelineVertexInputStateCreateInfo, VertexBindingDescriptionCount: 2, PVertexBindingDescriptions: &bindings[0], VertexAttributeDescriptionCount: 5, PVertexAttributeDescriptions: &attrs[0]},
		PInputAssemblyState: &vk.PipelineInputAssemblyStateCreateInfo{SType: vc.StructureTypePipelineInputAssemblyStateCreateInfo, Topology: vc.PrimitiveTopologyTriangleList},
		PViewportState:      &vk.PipelineViewportStateCreateInfo{SType: vc.StructureTypePipelineViewportStateCreateInfo, ViewportCount: 1, ScissorCount: 1, PViewports: &vk.Viewport{Width: float32(v.extent.Width), Height: float32(v.extent.Height), MaxDepth: 1}, PScissors: &vk.Rect2D{Extent: v.extent}},
		PRasterizationState: &vk.PipelineRasterizationStateCreateInfo{SType: vc.StructureTypePipelineRasterizationStateCreateInfo, LineWidth: 1, PolygonMode: vc.PolygonModeFill, FrontFace: vc.FrontFaceCounterClockwise, CullMode: vk.CullModeFlags(vc.CullModeBackBit)},
		PMultisampleState:   &vk.PipelineMultisampleStateCreateInfo{SType: vc.StructureTypePipelineMultisampleStateCreateInfo, RasterizationSamples: vc.SampleCount1Bit},
		PDepthStencilState:  &vk.PipelineDepthStencilStateCreateInfo{SType: vc.StructureTypePipelineDepthStencilStateCreateInfo, DepthTestEnable: vc.True, DepthWriteEnable: vc.True, DepthCompareOp: vc.CompareOpLessOrEqual},
	}
	var pipeline vk.Pipeline
	if r := vk.CreateGraphicsPipelines(dev, nil, 1, &info, nil, &pipeline); r != vc.Success {
		return nil, fmt.Errorf("visibility pipeline %d", r)
	}
	v.pipelines[stride] = pipeline
	return pipeline, nil
}

type visibilityDraw struct {
	group    *DrawInstanceGroup
	state    *DrawInstanceViewState
	pipeline vk.Pipeline
}

func rigidMaterialCoverage(m *Material) bool {
	c := m.SelectRoot().programConfig
	if c == nil || c.pipeline != "basic.shaderpipeline" || c.twoSided || c.alphaCutoff > 0 || m.Shader == nil || m.Shader.pipelineInfo == nil {
		return false
	}
	p := m.Shader.pipelineInfo
	r, z := p.Rasterization, p.DepthStencil
	return r.CullMode == gpu_enums.CullModeBackBit && r.FrontFace == gpu_enums.FrontFaceCounterClockwise && !r.DepthBiasEnable && !r.DepthClampEnable && r.PolygonMode == gpu_enums.PolygonModeFill &&
		p.Multisample.RasterizationSamples == gpu_types.SampleCount1Bit && !p.Multisample.AlphaToCoverageEnable &&
		z.DepthTestEnable && z.DepthWriteEnable && z.DepthCompareOp == gpu_enums.CompareOpLess && !z.StencilTestEnable && !z.DepthBoundsTestEnable
}

func (v *materialVisibility) query(g *GPUDevice, list []visibilityDraw, key depthKey, depth gpu_types.Format) ([]uint32, error) {
	extent := vk.Extent2D{Width: uint32(key.width), Height: uint32(key.height)}
	if err := v.prepare(g, extent, depth, len(list)); err != nil {
		v.destroy(g)
		return nil, err
	}
	for i, d := range list {
		p, err := v.pipeline(g, uint32(d.state.instanceBuffer.size))
		if err != nil {
			return nil, err
		}
		list[i].pipeline = p
	}
	cmd := g.beginSingleTimeCommands()
	b := cmd.buffer
	vk.CmdResetQueryPool(b, v.pool, 0, uint32(len(list)))
	var clear vk.ClearValue
	clear.SetDepthStencil(1, 0)
	begin := vk.RenderPassBeginInfo{SType: vc.StructureTypeRenderPassBeginInfo, RenderPass: v.pass, Framebuffer: vk.Framebuffer(v.framebuffer.Handle), RenderArea: vk.Rect2D{Extent: extent}, ClearValueCount: 1, PClearValues: &clear}
	vk.CmdBeginRenderPass(b, &begin, vc.SubpassContentsInline)
	camera := [2]gpuMat4{packMat4(key.camera), packMat4(key.projection)}
	vk.CmdPushConstants(b, v.layout, vk.ShaderStageFlags(vc.ShaderStageVertexBit), 0, 128, unsafe.Pointer(&camera))
	frame := g.Painter.currentFrame
	// Fill depth, then test every group against the finished surface. Equal
	// depth passes so even a tie cannot change original submission order.
	for phase := range 2 {
		for i, d := range list {
			mesh := &d.group.Mesh.MeshId
			buffers := [2]vk.Buffer{vk.Buffer(mesh.vertexBuffer.Handle), vk.Buffer(d.state.instanceBuffer.buffers[frame].Handle)}
			offsets := [2]vk.DeviceSize{0, d.state.instanceOffset(frame)}
			vk.CmdBindPipeline(b, vc.PipelineBindPointGraphics, d.pipeline)
			vk.CmdBindVertexBuffers(b, 0, 2, &buffers[0], &offsets[0])
			vk.CmdBindIndexBuffer(b, vk.Buffer(mesh.indexBuffer.Handle), 0, vc.IndexTypeUint32)
			if phase == 1 {
				vk.CmdBeginQuery(b, v.pool, uint32(i), 0)
			}
			vk.CmdDrawIndexed(b, mesh.indexCount, uint32(d.state.visibleCount), 0, 0, 0)
			if phase == 1 {
				vk.CmdEndQuery(b, v.pool, uint32(i))
			}
		}
	}
	vk.CmdEndRenderPass(b)
	if err := g.endSingleTimeCommands(cmd); err != nil {
		return nil, err
	}
	results := make([]uint32, len(list))
	if r := vk.GetQueryPoolResults(vk.Device(g.LogicalDevice.Handle), v.pool, 0, uint32(len(list)), uint(len(list)*4), unsafe.Pointer(&results[0]), 4, vk.QueryResultFlags(vc.QueryResultWaitBit)); r != vc.Success {
		return nil, fmt.Errorf("visibility results %d", r)
	}
	return results, nil
}

func (g *GPUDevice) hiddenMaterials(pass *RenderPass, draws []ShaderDraw, view RenderViewFrame, layers RenderLayerMask, lights LightsForRender) map[*DrawInstanceGroup]bool {
	if pass.construction.Name != "opaque" || len(pass.construction.AttachmentDescriptions) < 4 || view.Options.viewportDisplay() != nil {
		return nil
	}
	extent := g.LogicalDevice.SwapChain.Extent
	key, ok := depthViewKey(view, int(extent.Width()), int(extent.Height()))
	if !ok {
		return nil
	}
	var list []visibilityDraw
	for i := range draws {
		d := &draws[i]
		m := g.materialForRenderView(view, d.material)
		if !rigidMaterialCoverage(m) {
			continue
		}
		for j := range d.instanceGroups {
			group := &d.instanceGroups[j]
			if !group.MatchesLayer(layers) || !group.IsReady() || group.static != nil || group.spriteBatch || group.Mesh.virtual != nil {
				continue
			}
			state := group.viewStateForView(view.Key())
			if !state.frameData.ready || state.frameData.visibleCount == 0 || state.chart != nil || state.lattice != nil {
				continue
			}
			if err := g.resizeBuffers(m, group, state); err != nil {
				return nil
			}
			group.UpdateDataForView(g, g.Painter.currentFrame, lights, view.Key())
			if state.visibleCount == 0 || state.instanceBuffer.size < 64 || state.instanceBuffer.bindingId != 1 {
				continue
			}
			list = append(list, visibilityDraw{group: group, state: state})
		}
	}
	if len(list) == 0 {
		return nil
	}
	hits, err := g.visibility.query(g, list, key, pass.construction.AttachmentDescriptions[3].Format)
	if err != nil {
		slog.Error("material visibility unavailable", "error", err)
		return nil
	}
	hidden := make(map[*DrawInstanceGroup]bool)
	for i, n := range hits {
		if n == 0 {
			hidden[list[i].group] = true
		}
	}
	// The query fence covers previous graphics submissions. Keep all
	// non-camera consumers (including recorded but unsubmitted shadows).
	keep := make(map[*Texture]bool)
	for i := range draws {
		for j := range draws[i].instanceGroups {
			group := &draws[i].instanceGroups[j]
			if hidden[group] || !group.MatchesLayer(layers) || !group.IsReady() {
				continue
			}
			f := &group.viewStateForView(view.Key()).frameData
			if f.ready && f.visibleCount == 0 {
				continue
			}
			for _, t := range group.MaterialInstance.Textures {
				keep[t] = true
			}
		}
	}
	g.releaseRasterImages(keep)
	return hidden
}
