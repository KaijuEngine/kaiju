package rendering

import (
	"log/slog"
	"unsafe"

	"kaijuengine.com/rendering/gpu_enums"
	vk "kaijuengine.com/rendering/vulkan"
	"kaijuengine.com/rendering/vulkan_const"
)

// Paged draws index a persistent source matrix with a single per-instance
// word. Keep the exact locations of all material or shadow attributes on
// binding 2, including the gap at locations 9–11 left by removing the mat4.
func pagedVertexInput(s *Shader) (string, []vk.VertexInputBindingDescription, []vk.VertexInputAttributeDescription) {
	var path string
	switch {
	case s.data.staticPBR():
		path = "pbr_paged.vert.spv"
	case s.data.Vertex == "depth.vert.spv" && s.data.Fragment == "depth.frag.spv":
		path = "depth_paged.vert.spv"
	case s.data.Vertex == "depth_masked.vert.spv" && s.data.Fragment == "depth_masked.frag.spv":
		path = "depth_masked_paged.vert.spv"
	default:
		return "", nil, nil
	}
	bindings := vertexGetBindingDescription(s)
	attrs := vertexGetAttributeDescription(s)
	if s.data.staticPBR() {
		bindings = staticPBRBindings(s, bindings, attrs)
		if bindings == nil {
			return "", nil, nil
		}
	} else {
		// Ordinary depth draws keep their interleaved inputs. Only the
		// paged variant shares the light index and optional opacity.
		n := 5
		if s.data.Vertex == "depth_masked.vert.spv" {
			n++
		}
		instance := attrs[baseVertexAttributeCount:]
		if len(bindings) != 2 || len(instance) != n {
			return "", nil, nil
		}
		for i, a := range instance {
			offset, format := uint32(16*i), vulkan_const.FormatR32g32b32a32Sfloat
			switch i {
			case 4:
				format = vulkan_const.FormatR32Sint
			case 5:
				offset, format = 68, vulkan_const.FormatR32Sfloat
			}
			if a.Binding != 1 || a.Location != uint32(baseVertexAttributeCount+i) || a.Offset != offset || a.Format != format {
				return "", nil, nil
			}
			if i >= 4 {
				instance[i].Binding = 2
				instance[i].Offset -= 64
			}
		}
		bindings = append(bindings, vk.VertexInputBindingDescription{Binding: 2, InputRate: vulkan_const.VertexInputRateInstance})
	}
	bindings[1].Stride = 4
	attrs[baseVertexAttributeCount].Format = vulkan_const.FormatR32Uint
	attrs = append(attrs[:baseVertexAttributeCount+1], attrs[baseVertexAttributeCount+4:]...)
	return path, bindings, attrs
}

func (g *GPUDevice) createPagedPipeline(s *Shader, info vk.GraphicsPipelineCreateInfo, layout vk.PipelineLayoutCreateInfo, stages []vk.PipelineShaderStageCreateInfo) {
	path, bindings, attrs := pagedVertexInput(s)
	if path == "" || g.Painter.caches == nil {
		return
	}
	code, err := g.Painter.caches.AssetDatabase().Read(path)
	if err != nil || len(code) == 0 {
		slog.Warn("Paged vertex shader unavailable, using matrix instances", "shader", path, "error", err)
		return
	}
	module, ok := g.createSpvModule(code)
	if !ok {
		return
	}
	device := vk.Device(g.LogicalDevice.Handle)
	defer func() {
		vk.DestroyShaderModule(device, module, nil)
		g.LogicalDevice.dbg.remove(unsafe.Pointer(module))
	}()

	// Set zero and the push constants remain compatible with ordinary
	// draws. Set one has the same layout for all materials and cascades.
	id := &s.RenderId
	id.pagedSetLayout, err = g.createDescriptorSetLayout(DescriptorSetLayoutStructure{Types: []DescriptorSetLayoutStructureType{
		{Binding: 0, Count: 1, Type: vulkan_const.DescriptorTypeStorageBuffer, Flags: vulkan_const.ShaderStageVertexBit},
		{Binding: 1, Count: 1, Type: vulkan_const.DescriptorTypeStorageBuffer, Flags: vulkan_const.ShaderStageVertexBit},
	}})
	if err != nil {
		slog.Warn("Cannot create paged vertex descriptor layout", "error", err)
		return
	}
	sets := [...]vk.DescriptorSetLayout{vk.DescriptorSetLayout(id.descriptorSetLayout.Handle), vk.DescriptorSetLayout(id.pagedSetLayout.Handle)}
	layout.SetLayoutCount, layout.PSetLayouts = uint32(len(sets)), &sets[0]
	var pipelineLayout vk.PipelineLayout
	if vk.CreatePipelineLayout(device, &layout, nil, &pipelineLayout) != vulkan_const.Success {
		slog.Warn("Cannot create paged pipeline layout", "shader", path)
		return
	}
	id.pagedLayout.Handle = unsafe.Pointer(pipelineLayout)
	g.LogicalDevice.dbg.track(id.pagedLayout.Handle)
	info.Layout = pipelineLayout
	input := *info.PVertexInputState
	input.VertexBindingDescriptionCount, input.PVertexBindingDescriptions = uint32(len(bindings)), &bindings[0]
	input.VertexAttributeDescriptionCount, input.PVertexAttributeDescriptions = uint32(len(attrs)), &attrs[0]
	info.PVertexInputState = &input
	variant := [...]vk.PipelineShaderStageCreateInfo{stages[0], stages[1]}
	variant[0].Module = module
	info.PStages = &variant[0]
	var pipeline vk.Pipeline
	if result := vk.CreateGraphicsPipelines(device, vk.PipelineCache(vk.NullHandle), 1, &info, nil, &pipeline); result != vulkan_const.Success {
		slog.Warn("Paged vertex pipeline unavailable, using matrix instances", "shader", path, "result", result)
		return
	}
	id.pagedPipeline.Handle = unsafe.Pointer(pipeline)
	g.LogicalDevice.dbg.track(id.pagedPipeline.Handle)
	if id.maskedDepthPipeline.IsValid() {
		g.createMaskedPipeline(&id.pagedDepthPipeline, info, variant[:], true)
	}
	if id.maskedShadingPipeline.IsValid() {
		g.createMaskedPipeline(&id.pagedShadingPipeline, info, variant[:], false)
	}
	if s.clipsShadowDepth() && s.pipelineInfo.InputAssembly.Topology == gpu_enums.PrimitiveTopologyTriangleList &&
		!s.pipelineInfo.InputAssembly.PrimitiveRestart && info.PColorBlendState.AttachmentCount == 0 && useShadowStream() {
		attrs = shadowVertexInput(bindings, attrs, path == "depth_masked_paged.vert.spv")
		input.VertexAttributeDescriptionCount = uint32(len(attrs))
		var shadow vk.Pipeline
		if vk.CreateGraphicsPipelines(device, vk.PipelineCache(vk.NullHandle), 1, &info, nil, &shadow) == vulkan_const.Success {
			id.pagedShadowPipeline.Handle = unsafe.Pointer(shadow)
			g.LogicalDevice.dbg.track(id.pagedShadowPipeline.Handle)
		} else {
			slog.Warn("Compact shadow vertex pipeline unavailable", "shader", path)
		}
	}
}
