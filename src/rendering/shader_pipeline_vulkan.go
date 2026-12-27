/******************************************************************************/
/* shader_pipeline_vulkan.go                                                  */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"log/slog"
	"os"
	"runtime"
	"unsafe"

	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
	"kaijuengine.com/rendering/vulkan_const"
)

func (s *ShaderPipelineDataCompiled) ConstructPipeline(device *GPUDevice, shader *Shader, renderPass *RenderPass, stages []vk.PipelineShaderStageCreateInfo) bool {
	return s.constructPipeline(device, shader, renderPass, stages, nil, nil)
}

func (s *ShaderPipelineDataCompiled) constructPipeline(device *GPUDevice, shader *Shader, renderPass *RenderPass, stages []vk.PipelineShaderStageCreateInfo, vertex, fragment []byte) bool {
	defer tracing.NewRegion("ShaderPipelineDataCompiled.ConstructPipeline").End()
	shader.RenderId.opaqueReplacement = false
	usesTessellation := len(shader.data.TessellationControl) > 0 || len(shader.data.TessellationEvaluation) > 0
	if usesTessellation && !device.PhysicalDevice.Features.TessellationShader {
		slog.Error("device does not support tessellation", "shader", shader.data.Name)
		return false
	}
	limits := device.PhysicalDevice.Properties.Limits
	bDesc := vertexGetBindingDescription(shader)
	bDescCount := uint32(len(bDesc))
	if bDescCount > 1 {
		stride := device.PhysicalDevice.instanceVertexStride(shader)
		if stride > uintptr(limits.MaxVertexInputBindingStride) {
			slog.Error("instance stride exceeds device limit", "shader", shader.data.Name, "stride", stride, "limit", limits.MaxVertexInputBindingStride)
			return false
		}
		bDesc[1].Stride = uint32(stride)
	}
	aDesc := vertexGetAttributeDescription(shader)
	for _, a := range aDesc {
		if a.Location >= limits.MaxVertexInputAttributes || a.Offset > limits.MaxVertexInputAttributeOffset {
			slog.Error("vertex input exceeds device limits", "shader", shader.data.Name, "location", a.Location, "offset", a.Offset)
			return false
		}
	}
	pSetLayout := vk.DescriptorSetLayout(shader.RenderId.descriptorSetLayout.Handle)
	pipelineLayoutInfo := vk.PipelineLayoutCreateInfo{
		SType:          vulkan_const.StructureTypePipelineLayoutCreateInfo,
		Flags:          0, // PipelineLayoutCreateFlags
		SetLayoutCount: 1,
		PSetLayouts:    &pSetLayout,
	}
	if s.PushConstant.Size > 0 {
		pushRanges := [1]vk.PushConstantRange{{
			StageFlags: s.PushConstant.StageFlags.ToVulkan(),
			Offset:     0,
			Size:       s.PushConstant.Size,
		}}
		pipelineLayoutInfo.PushConstantRangeCount = 1
		pipelineLayoutInfo.PPushConstantRanges = &pushRanges[0]
	}
	vertexInputInfo := vk.PipelineVertexInputStateCreateInfo{
		SType:                           vulkan_const.StructureTypePipelineVertexInputStateCreateInfo,
		VertexBindingDescriptionCount:   bDescCount,
		VertexAttributeDescriptionCount: uint32(len(aDesc)),
		PVertexBindingDescriptions:      &bDesc[0],
		PVertexAttributeDescriptions:    &aDesc[0],
	}
	inputAssembly := vk.PipelineInputAssemblyStateCreateInfo{
		SType:                  vulkan_const.StructureTypePipelineInputAssemblyStateCreateInfo,
		Flags:                  0, // PipelineInputAssemblyStateCreateFlags
		Topology:               s.InputAssembly.Topology.ToVulkan(),
		PrimitiveRestartEnable: boolToVkBool(s.InputAssembly.PrimitiveRestart),
	}
	sce := device.LogicalDevice.SwapChain.Extent
	viewport := vk.Viewport{
		X:        0.0,
		Y:        0.0,
		Width:    float32(sce.Width()),
		Height:   float32(sce.Height()),
		MinDepth: 0.0,
		MaxDepth: 1.0,
	}
	scissor := vk.Rect2D{
		Offset: vk.Offset2D{X: 0, Y: 0},
		Extent: vk.Extent2D{
			Width:  uint32(sce.Width()),
			Height: uint32(sce.Height()),
		},
	}
	dynamicStates := []vulkan_const.DynamicState{
		vulkan_const.DynamicStateViewport,
		vulkan_const.DynamicStateScissor,
	}
	dynamicState := vk.PipelineDynamicStateCreateInfo{
		SType:             vulkan_const.StructureTypePipelineDynamicStateCreateInfo,
		DynamicStateCount: uint32(len(dynamicStates)),
		PDynamicStates:    &dynamicStates[0],
	}
	viewportState := vk.PipelineViewportStateCreateInfo{
		SType:         vulkan_const.StructureTypePipelineViewportStateCreateInfo,
		ViewportCount: 1,
		PViewports:    &viewport,
		ScissorCount:  1,
		PScissors:     &scissor,
	}
	rasterizer := vk.PipelineRasterizationStateCreateInfo{
		SType:                   vulkan_const.StructureTypePipelineRasterizationStateCreateInfo,
		Flags:                   0, // PipelineRasterizationStateCreateFlags
		DepthClampEnable:        boolToVkBool(s.Rasterization.DepthClampEnable),
		RasterizerDiscardEnable: boolToVkBool(s.Rasterization.DiscardEnable),
		PolygonMode:             s.Rasterization.PolygonMode.ToVulkan(),
		LineWidth:               s.Rasterization.LineWidth,
		CullMode:                s.Rasterization.CullMode.ToVulkan(),
		FrontFace:               s.Rasterization.FrontFace.ToVulkan(),
		DepthBiasEnable:         boolToVkBool(s.Rasterization.DepthBiasEnable),
		DepthBiasConstantFactor: s.Rasterization.DepthBiasConstantFactor,
		DepthBiasClamp:          s.Rasterization.DepthBiasClamp,
		DepthBiasSlopeFactor:    s.Rasterization.DepthBiasSlopeFactor,
	}
	multisampling := vk.PipelineMultisampleStateCreateInfo{
		SType:                 vulkan_const.StructureTypePipelineMultisampleStateCreateInfo,
		Flags:                 0, // PipelineMultisampleStateCreateFlags
		SampleShadingEnable:   boolToVkBool(s.Multisample.SampleShadingEnable),
		RasterizationSamples:  vulkan_const.SampleCountFlagBits(s.Multisample.RasterizationSamples.ToVulkan()),
		MinSampleShading:      s.Multisample.MinSampleShading,
		PSampleMask:           nil,
		AlphaToCoverageEnable: boolToVkBool(s.Multisample.AlphaToCoverageEnable),
		AlphaToOneEnable:      boolToVkBool(s.Multisample.AlphaToOneEnable),
	}
	colorBlendAttachment := make([]vk.PipelineColorBlendAttachmentState, len(s.ColorBlendAttachments))
	for i := range s.ColorBlendAttachments {
		colorBlendAttachment[i].BlendEnable = boolToVkBool(s.ColorBlendAttachments[i].BlendEnable)
		colorBlendAttachment[i].SrcColorBlendFactor = s.ColorBlendAttachments[i].SrcColorBlendFactor.ToVulkan()
		colorBlendAttachment[i].DstColorBlendFactor = s.ColorBlendAttachments[i].DstColorBlendFactor.ToVulkan()
		colorBlendAttachment[i].ColorBlendOp = s.ColorBlendAttachments[i].ColorBlendOp.ToVulkan()
		colorBlendAttachment[i].SrcAlphaBlendFactor = s.ColorBlendAttachments[i].SrcAlphaBlendFactor.ToVulkan()
		colorBlendAttachment[i].DstAlphaBlendFactor = s.ColorBlendAttachments[i].DstAlphaBlendFactor.ToVulkan()
		colorBlendAttachment[i].AlphaBlendOp = s.ColorBlendAttachments[i].AlphaBlendOp.ToVulkan()
		colorBlendAttachment[i].ColorWriteMask = s.ColorBlendAttachments[i].ColorWriteMask.ToVulkan()
	}
	colorBlendAttachmentCount := len(colorBlendAttachment)
	colorBlending := vk.PipelineColorBlendStateCreateInfo{
		SType:           vulkan_const.StructureTypePipelineColorBlendStateCreateInfo,
		Flags:           0, // PipelineColorBlendStateCreateFlags
		LogicOpEnable:   boolToVkBool(s.ColorBlend.LogicOpEnable),
		LogicOp:         s.ColorBlend.LogicOp.ToVulkan(),
		AttachmentCount: uint32(colorBlendAttachmentCount),
		BlendConstants:  s.ColorBlend.BlendConstants,
	}
	if colorBlendAttachmentCount > 0 {
		colorBlending.PAttachments = &colorBlendAttachment[0]
	}
	pipelineInfo := vk.GraphicsPipelineCreateInfo{
		SType:               vulkan_const.StructureTypeGraphicsPipelineCreateInfo,
		Flags:               s.GraphicsPipeline.PipelineCreateFlags.ToVulkan(),
		StageCount:          uint32(len(stages)),
		PStages:             &stages[0],
		PVertexInputState:   &vertexInputInfo,
		PInputAssemblyState: &inputAssembly,
		PViewportState:      &viewportState,
		PRasterizationState: &rasterizer,
		PMultisampleState:   &multisampling,
		PColorBlendState:    &colorBlending,
		PDynamicState:       &dynamicState,
		RenderPass:          renderPass.Handle,
		BasePipelineHandle:  vk.Pipeline(vk.NullHandle),
		Subpass:             s.GraphicsPipeline.Subpass,
	}
	hasDepth := false
	for i := 0; i < len(renderPass.construction.SubpassDescriptions) && !hasDepth; i++ {
		hasDepth = len(renderPass.construction.SubpassDescriptions[i].DepthStencilAttachment) > 0
	}
	var depthStencil vk.PipelineDepthStencilStateCreateInfo
	if hasDepth {
		depthStencil = vk.PipelineDepthStencilStateCreateInfo{
			SType:                 vulkan_const.StructureTypePipelineDepthStencilStateCreateInfo,
			Flags:                 0, // PipelineDepthStencilStateCreateFlags
			DepthTestEnable:       boolToVkBool(s.DepthStencil.DepthTestEnable),
			DepthCompareOp:        s.DepthStencil.DepthCompareOp.ToVulkan(),
			DepthBoundsTestEnable: boolToVkBool(s.DepthStencil.DepthBoundsTestEnable),
			StencilTestEnable:     boolToVkBool(s.DepthStencil.StencilTestEnable),
			MinDepthBounds:        s.DepthStencil.MinDepthBounds,
			MaxDepthBounds:        s.DepthStencil.MaxDepthBounds,
			DepthWriteEnable:      boolToVkBool(s.DepthStencil.DepthWriteEnable),
			Front:                 s.DepthStencil.Front.ToVulkan(),
			Back:                  s.DepthStencil.Back.ToVulkan(),
		}
		pipelineInfo.PDepthStencilState = &depthStencil
	}
	tess := vk.PipelineTessellationStateCreateInfo{}
	if usesTessellation {
		tess.SType = vulkan_const.StructureTypePipelineTessellationStateCreateInfo
		tess.Flags = 0 // PipelineTessellationStateCreateFlags
		tess.PatchControlPoints = s.Tessellation.PatchControlPoints
		pipelineInfo.PTessellationState = &tess
	}
	replace := device.opaqueReplacement && !usesTessellation && opaqueReplacementEligible(s, renderPass, stages, fragment)
	mobileSurface := runtime.GOOS == "android" && shader.data.surfaceGI && shader.data.modules != nil &&
		!shader.data.standaloneFragment && len(colorBlendAttachment) == 3 && len(stages) == 2 &&
		stages[0].Stage == vulkan_const.ShaderStageVertexBit && stages[1].Stage == vulkan_const.ShaderStageFragmentBit &&
		stages[0].PSpecializationInfo == nil && stages[1].PSpecializationInfo == nil && len(vertex) > 0 && len(fragment) > 0
	create := func() bool {
		var layout vk.PipelineLayout
		if vk.CreatePipelineLayout(vk.Device(device.LogicalDevice.Handle), &pipelineLayoutInfo, nil, &layout) != vulkan_const.Success {
			slog.Error("Failed to create pipeline layout")
			return false
		}
		shader.RenderId.pipelineLayout.Handle = unsafe.Pointer(layout)
		device.LogicalDevice.dbg.track(unsafe.Pointer(layout))
		pipelineInfo.Layout = layout
		var pipeline vk.Pipeline
		result, replaced := createOpaquePipeline(replace, colorBlendAttachment, func() vulkan_const.Result {
			return vk.CreateGraphicsPipelines(vk.Device(device.LogicalDevice.Handle), vk.PipelineCache(vk.NullHandle), 1, &pipelineInfo, nil, &pipeline)
		})
		if result != vulkan_const.Success {
			slog.Error("Failed to create graphics pipeline")
			return false
		}
		shader.RenderId.graphicsPipeline.Handle = unsafe.Pointer(pipeline)
		device.LogicalDevice.dbg.track(unsafe.Pointer(pipeline))
		if replaced {
			shader.RenderId.opaqueReplacement = true
			device.opaqueReplacementCount.Add(1)
		}
		if mobileSurface {
			device.createShortSurfacePipeline(shader, pipelineInfo, stages, fragment)
		}
		return true
	}
	var success bool
	if mobileSurface && !replace && !usesTessellation {
		success = device.surfacePipelines.acquire(&shader.RenderId, renderPass, s, shader.DriverData.Types,
			bDesc, aDesc, vertex, fragment, create)
	} else {
		success = create()
	}
	// A cache hit also supplies the layout for any private derived pipelines.
	pipelineInfo.Layout = vk.PipelineLayout(shader.RenderId.pipelineLayout.Handle)
	if success && opaqueDepthRequested {
		device.createOpaqueDepth(shader, renderPass, pipelineInfo, stages, colorBlendAttachment, vertex, fragment)
	}
	// Keep the ordinary pipeline for mixed static and dynamic draw groups.
	// MoltenVK's portability subset can restrict zero-stride inputs.
	if success && runtime.GOOS != "darwin" && runtime.GOOS != "ios" && os.Getenv("KAIJU_STATIC_SPLIT") != "0" {
		if split := staticPBRBindings(shader, bDesc, aDesc); split != nil {
			vertexInputInfo.VertexBindingDescriptionCount = uint32(len(split))
			vertexInputInfo.PVertexBindingDescriptions = &split[0]
			var variant vk.Pipeline
			if vk.CreateGraphicsPipelines(vk.Device(device.LogicalDevice.Handle), vk.PipelineCache(vk.NullHandle), 1, &pipelineInfo, nil, &variant) == vulkan_const.Success {
				shader.RenderId.staticPipeline.Handle = unsafe.Pointer(variant)
				device.LogicalDevice.dbg.track(unsafe.Pointer(variant))
			} else {
				slog.Warn("Failed to create static PBR pipeline, using interleaved instances")
			}
		}
		if len(stages) == 2 && os.Getenv("KAIJU_STATIC_IDS") != "0" {
			device.createPagedPipeline(shader, pipelineInfo, pipelineLayoutInfo, stages)
		}
	}
	return success
}

func (s *ShaderPipelineData) PrimitiveRestartToVK() vk.Bool32 {
	return boolToVkBool(s.InputAssembly.PrimitiveRestart)
}

func (s *ShaderPipelineData) DepthClampEnableToVK() vk.Bool32 {
	return boolToVkBool(s.Rasterization.DepthClampEnable)
}

func (s *ShaderPipelineData) RasterizerDiscardEnableToVK() vk.Bool32 {
	return boolToVkBool(s.Rasterization.RasterizerDiscardEnable)
}

func (s *ShaderPipelineData) DepthBiasEnableToVK() vk.Bool32 {
	return boolToVkBool(s.Rasterization.DepthBiasEnable)
}

func (s *ShaderPipelineData) SampleShadingEnableToVK() vk.Bool32 {
	return boolToVkBool(s.Multisample.SampleShadingEnable)
}

func (s *ShaderPipelineData) AlphaToCoverageEnableToVK() vk.Bool32 {
	return boolToVkBool(s.Multisample.AlphaToCoverageEnable)
}

func (s *ShaderPipelineData) AlphaToOneEnableToVK() vk.Bool32 {
	return boolToVkBool(s.Multisample.AlphaToOneEnable)
}

func (s *ShaderPipelineData) LogicOpEnableToVK() vk.Bool32 {
	return boolToVkBool(s.ColorBlend.LogicOpEnable)
}

func (s *ShaderPipelineData) DepthTestEnableToVK() vk.Bool32 {
	return boolToVkBool(s.DepthStencil.DepthTestEnable)
}

func (s *ShaderPipelineData) DepthWriteEnableToVK() vk.Bool32 {
	return boolToVkBool(s.DepthStencil.DepthWriteEnable)
}

func (s *ShaderPipelineData) DepthBoundsTestEnableToVK() vk.Bool32 {
	return boolToVkBool(s.DepthStencil.DepthBoundsTestEnable)
}

func (s *ShaderPipelineData) StencilTestEnableToVK() vk.Bool32 {
	return boolToVkBool(s.DepthStencil.StencilTestEnable)
}

func (s *ShaderPipelineInputAssembly) TopologyToVK() vulkan_const.PrimitiveTopology {
	return s.TopologyToGPU().ToVulkan()
}

func (s *ShaderPipelinePipelineRasterization) PolygonModeToVK() vulkan_const.PolygonMode {
	return s.PolygonModeToGPU().ToVulkan()
}

func (s *ShaderPipelinePipelineRasterization) CullModeToVK() vulkan_const.CullModeFlagBits {
	return vulkan_const.CullModeFlagBits(s.CullModeToGPU())
}

func (s *ShaderPipelinePipelineRasterization) FrontFaceToVK() vulkan_const.FrontFace {
	return s.FrontFaceToGPU().ToVulkan()
}

func (s *ShaderPipelinePipelineMultisample) RasterizationSamplesToVK(device *GPUPhysicalDevice) gpu_types.SampleCountFlags {
	return s.RasterizationSamplesToGPU(device)
}

func (s *ShaderPipelineColorBlend) LogicOpToVK() vulkan_const.LogicOp {
	return s.LogicOpToGPU().ToVulkan()
}

func (s *ShaderPipelineTessellation) PatchControlPointsToVK() uint32 {
	return s.PatchControlPointsToGPU()
}

func (s *ShaderPipelineData) FrontStencilOpStateToVK() vk.StencilOpState {
	return s.FrontStencilOpStateToGPU().ToVulkan()
}

func (s *ShaderPipelineData) BackStencilOpStateToVK() vk.StencilOpState {
	return s.BackStencilOpStateToGPU().ToVulkan()
}

func (s *ShaderPipelineGraphicsPipeline) PipelineCreateFlagsToVK() vk.PipelineCreateFlags {
	return s.PipelineCreateFlagsToGPU().ToVulkan()
}

func (s *ShaderPipelinePushConstant) ShaderStageFlagsToVK() vk.ShaderStageFlags {
	return s.ShaderStageFlagsToGPU().ToVulkan()
}

func (a *ShaderPipelineColorBlendAttachments) SrcColorBlendFactorToVK() vulkan_const.BlendFactor {
	return a.SrcColorBlendFactorToGPU().ToVulkan()
}

func (a *ShaderPipelineColorBlendAttachments) DstColorBlendFactorToVK() vulkan_const.BlendFactor {
	return a.DstColorBlendFactorToGPU().ToVulkan()
}

func (a *ShaderPipelineColorBlendAttachments) ColorBlendOpToVK() vulkan_const.BlendOp {
	return a.ColorBlendOpToGPU().ToVulkan()
}

func (a *ShaderPipelineColorBlendAttachments) SrcAlphaBlendFactorToVK() vulkan_const.BlendFactor {
	return a.SrcAlphaBlendFactorToGPU().ToVulkan()
}

func (a *ShaderPipelineColorBlendAttachments) DstAlphaBlendFactorToVK() vulkan_const.BlendFactor {
	return a.DstAlphaBlendFactorToGPU().ToVulkan()
}

func (a *ShaderPipelineColorBlendAttachments) AlphaBlendOpToVK() vulkan_const.BlendOp {
	return a.AlphaBlendOpToGPU().ToVulkan()
}

func (a *ShaderPipelineColorBlendAttachments) ColorWriteMaskToVK() vulkan_const.ColorComponentFlagBits {
	return vulkan_const.ColorComponentFlagBits(a.ColorWriteMaskToGPU())
}
