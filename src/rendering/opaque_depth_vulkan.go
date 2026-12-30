// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"os"
	"unsafe"

	"kaijuengine.com/matrix"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

// A second, densely packed vertex stream avoids fetching tangent, skin
// and morph data on rigid Studio materials. Keep the original buffer prefix
// for picking, debug views and any other shader using the same mesh.
type rigidVertex struct {
	position, normal [3]float32
	uv               [2]float32
	color            matrix.Color
}

func useRigidStream() bool {
	return useShadowStream() && os.Getenv("KAIJU_OCCLUDERS") != "0"
}

func rigidLayout(n int) shadowLayout {
	return shadowLayout{offset: uintptr(n) * unsafe.Sizeof(gpuVertex{}), bytes: uintptr(n) * unsafe.Sizeof(rigidVertex{}), rigid: true}
}

// Prefix counts convert selected source spans to the matching subset
// of occluder indices, including the last, possibly short, cluster.
type occluderTable struct{ offsets []uint32 }

// Prime early depth tests with the large triangles of rigid opaque meshes.
// Copy only complete triangles, with their original positions and winding.
func rootOccluders(m *Mesh, indices []uint32) ([]uint32, *occluderTable) {
	if m.sky == nil || len(indices) < 96 || len(indices)%3 != 0 || len(indices) != len(m.sky.indices) {
		return nil, nil
	}
	d := m.bounds.Extent
	minArea := d.Dot(d) * .002
	var large []uint32
	offsets := make([]uint32, 0, len(m.sky.clusters)+1)
	v := m.sky.points
	for i := 0; i < len(indices); i += 3 {
		if i%skyClusterIndices == 0 {
			offsets = append(offsets, uint32(len(large)))
		}
		a, b, c := v[indices[i]], v[indices[i+1]], v[indices[i+2]]
		n := b.Subtract(a).Cross(c.Subtract(a))
		if n.Dot(n) > minArea*minArea {
			large = append(large, indices[i:i+3]...)
		}
	}
	if len(large) == 0 {
		return nil, nil
	}
	return large, &occluderTable{append(offsets, uint32(len(large)))}
}

func (g *GPUDevice) createOccluderPipeline(s *Shader, info vk.GraphicsPipelineCreateInfo) {
	compare := vc.CompareOpLess
	if g.reversedZ {
		compare = vc.CompareOpGreater
	}
	if info.PStages.Stage != vc.ShaderStageVertexBit || info.PDepthStencilState.DepthCompareOp != compare ||
		info.PDepthStencilState.DepthWriteEnable == 0 || info.PDepthStencilState.DepthTestEnable == 0 ||
		info.PDepthStencilState.StencilTestEnable != 0 || info.PRasterizationState.DepthBiasEnable != 0 {
		return
	}
	v := s.data.SelectLayout("Vertex")
	if v == nil {
		return
	}
	for _, x := range v.Layouts {
		if x.Source == "in" && x.Location >= 0 && x.Location < baseVertexAttributeCount && x.Location != 0 && x.Location != 1 && x.Location != 3 && x.Location != 4 {
			return
		}
	}
	vi := *info.PVertexInputState
	bindings := append([]vk.VertexInputBindingDescription(nil), unsafe.Slice(vi.PVertexBindingDescriptions, vi.VertexBindingDescriptionCount)...)
	bindings[0].Stride = uint32(unsafe.Sizeof(rigidVertex{}))
	vi.PVertexBindingDescriptions = &bindings[0]
	var attrs []vk.VertexInputAttributeDescription
	for _, a := range unsafe.Slice(vi.PVertexAttributeDescriptions, vi.VertexAttributeDescriptionCount) {
		if a.Binding == 0 {
			switch a.Location {
			case 0, 1:
			case 3:
				a.Offset = uint32(unsafe.Offsetof(rigidVertex{}.uv))
			case 4:
				a.Offset = uint32(unsafe.Offsetof(rigidVertex{}.color))
			default:
				continue
			}
		}
		attrs = append(attrs, a)
	}
	vi.VertexAttributeDescriptionCount = uint32(len(attrs))
	vi.PVertexAttributeDescriptions = &attrs[0]
	info.PVertexInputState = &vi
	var rigid vk.Pipeline
	if vk.CreateGraphicsPipelines(vk.Device(g.LogicalDevice.Handle), vk.PipelineCache(vk.NullHandle), 1, &info, nil, &rigid) != vc.Success {
		return
	}
	s.RenderId.rigidPipeline.Handle = uint64(rigid)
	g.LogicalDevice.dbg.track(uint64(rigid))
	if s.data.modules.sunLighting && os.Getenv("KAIJU_SUN_PIPELINE") != "0" {
		g.createSunPipeline(s, info)
	}
	// Keep the exact vertex module, cull mode, sample pattern and clipping.
	// Bias away from the camera so the surface pass resolves ties in
	// author order. No color attachment may be touched by this draw.
	info.StageCount = 1
	raster := *info.PRasterizationState
	raster.DepthBiasEnable = 1
	raster.DepthBiasConstantFactor = 8
	if g.reversedZ {
		raster.DepthBiasConstantFactor = -8
	}
	info.PRasterizationState = &raster
	blend := *info.PColorBlendState
	attachments := make([]vk.PipelineColorBlendAttachmentState, blend.AttachmentCount)
	if len(attachments) == 0 {
		return
	}
	blend.PAttachments = &attachments[0]
	info.PColorBlendState = &blend
	var pipeline vk.Pipeline
	if vk.CreateGraphicsPipelines(vk.Device(g.LogicalDevice.Handle), vk.PipelineCache(vk.NullHandle), 1, &info, nil, &pipeline) == vc.Success {
		s.RenderId.occluderPipeline.Handle = uint64(pipeline)
		g.LogicalDevice.dbg.track(uint64(pipeline))
	}
}

// Match pbrSingleSun in pbr_lighting.glsl. Ray handoff can still change
// the light ranges after recording, so both pipelines keep ray weighting.
func (g *GPUDevice) singleSunView(view *RenderView) bool {
	state := g.globalUniformsForView(view)
	if state == nil || state.mapped[g.Painter.currentFrame] == nil {
		return false
	}
	u := (*GlobalShaderData)(state.mapped[g.Painter.currentFrame])
	return u.singleSunLighting(&state.localGrid)
}

func (u *GlobalShaderData) singleSunLighting(grid *LocalLightGrid) bool {
	return len(grid.Words) >= localLightHeaderWords && grid.Words[8] == 1 &&
		grid.Words[1] == 0 && !grid.hasShadowCaster &&
		u.LightInfos[0].Type == int32(LightTypeDirectional) && u.LightInfos[0].ShadowIndex == 0 &&
		u.SceneSky[3] > 0 &&
		u.settings[0] > 0 && u.settings[3] == 0 && u.environment[3] == 0
}

func (g *GPUDevice) createSunPipeline(s *Shader, info vk.GraphicsPipelineCreateInfo) {
	if info.StageCount != 2 {
		return
	}
	stages := [2]vk.PipelineShaderStageCreateInfo{}
	copy(stages[:], unsafe.Slice(info.PStages, 2))
	if stages[1].Stage != vc.ShaderStageFragmentBit || stages[1].PSpecializationInfo != nil {
		return
	}
	// VkBool32 for constant_id 0. Never mutate the shared stages.
	enabled := uint32(1)
	entry := vk.SpecializationMapEntry{ConstantID: 0, Size: 4}
	stages[1].PSpecializationInfo = &vk.SpecializationInfo{
		MapEntryCount: 1, PMapEntries: &entry, DataSize: 4, PData: unsafe.Pointer(&enabled),
	}
	info.PStages = &stages[0]
	var pipeline vk.Pipeline
	if vk.CreateGraphicsPipelines(vk.Device(g.LogicalDevice.Handle), vk.PipelineCache(vk.NullHandle), 1, &info, nil, &pipeline) == vc.Success {
		s.RenderId.sunPipeline.Handle = uint64(pipeline)
		g.LogicalDevice.dbg.track(uint64(pipeline))
	}
}

func (g *GPUDevice) drawOccluders(cmd vk.CommandBuffer, view RenderViewFrame, draws []ShaderDraw, scratch *vulkanDrawScratch, layer RenderLayerMask, cull *rootOcclusion) {
	frame := g.Painter.currentFrame
	var bound vk.Pipeline
	for i := range draws {
		if !scratch.active[i] {
			continue
		}
		shader := scratch.materials[i].Shader
		pipeline := vk.Pipeline(shader.RenderId.occluderPipeline.Handle)
		if pipeline == 0 {
			continue
		}
		for j := range draws[i].instanceGroups {
			group := &draws[i].instanceGroups[j]
			if !group.MatchesLayer(layer) || !group.IsReady() || group.static != nil {
				continue
			}
			state := group.viewStateForView(view.Key())
			if !state.geometry.usingRoots || state.visibleCount == 0 || state.geometry.culled || state.geometry.original != nil || state.geometry.debug ||
				state.instanceBuffer.bindingId != 1 || len(state.geometry.models) != state.visibleCount {
				continue
			}
			id := &group.Mesh.MeshId
			if id.compactOffset == 0 {
				continue
			}
			if cull != nil && len(state.geometry.ranges) > 0 {
				cull.candidates = append(cull.candidates, &state.geometry)
			}
			if id.occluders == nil {
				continue
			}
			if bound != pipeline {
				vk.CmdBindPipeline(cmd, vc.PipelineBindPointGraphics, pipeline)
				bound = pipeline
			}
			scratch.bindSet(cmd, vk.PipelineLayout(shader.RenderId.pipelineLayout.Handle), vk.DescriptorSet(state.InstanceDriverData.descriptorSets[frame].Handle))
			scratch.buffers[0] = vk.Buffer(id.vertexBuffer.Handle)
			scratch.buffers[1] = vk.Buffer(state.instanceBuffer.buffers[frame].Handle)
			scratch.offsets[0], scratch.offsets[1] = vk.DeviceSize(id.compactOffset), state.instanceOffset(frame)
			vk.CmdBindVertexBuffers(cmd, 0, 2, &scratch.buffers[0], &scratch.offsets[0])
			first := id.indexCount
			if id.depthIndices {
				first += id.indexCount
			}
			vk.CmdBindIndexBuffer(cmd, vk.Buffer(id.indexBuffer.Handle), 0, vc.IndexTypeUint32)
			offsets := id.occluders.offsets
			for _, span := range state.geometry.ranges {
				start := offsets[span.first/skyClusterIndices]
				end := offsets[(span.first+span.count+skyClusterIndices-1)/skyClusterIndices]
				if end > start {
					if cull != nil {
						cull.hasDepth = true
					}
					vk.CmdDrawIndexed(cmd, end-start, span.instances, first+start, 0, span.instance)
				}
			}
		}
	}
}
