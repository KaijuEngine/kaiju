/******************************************************************************/
/* gpu_device_shader_vulkan.go                                                */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"log/slog"
	"runtime"
	"unsafe"
	"weak"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/spirv"
	vk "kaijuengine.com/rendering/vulkan"
	"kaijuengine.com/rendering/vulkan_const"
)

type ShaderCleanup struct {
	id     ShaderId
	device weak.Pointer[GPUDevice]
}

type FuncPipeline func(device *GPUDevice, shader *Shader, shaderStages []vk.PipelineShaderStageCreateInfo) bool

// Check the content we are about to pass to Vulkan, including after live
// edits. Older assets and the hand-built compute pipelines have no hashes.
func (sd *ShaderDataCompiled) readStage(db assets.Database, stage, path string) ([]byte, error) {
	var data []byte
	switch {
	case sd.modules != nil && stage == "Vertex":
		data = sd.modules.vertex
	case sd.modules != nil && stage == "Fragment" && !sd.standaloneFragment:
		data = sd.modules.fragment
	default:
		var err error
		data, err = db.Read(path)
		if err != nil {
			return nil, err
		}
	}
	if len(data) < 20 || len(data)%4 != 0 {
		return nil, fmt.Errorf("%s: invalid SPIR-V size for %s", sd.Name, stage)
	}
	if sd.LayoutVersion != 0 && !(stage == "Fragment" && sd.standaloneFragment) {
		group := sd.SelectLayout(stage)
		if group == nil || group.SHA256 != fmt.Sprintf("%x", sha256.Sum256(data)) {
			return nil, fmt.Errorf("%s %s: SPIR-V differs from reflected layout, rebuild shader", sd.Name, stage)
		}
	}
	return data, nil
}

func (g *GPUDevice) CreateShader(shader *Shader, assetDB assets.Database) error {
	if g != nil && g.LogicalDevice.backend != nil {
		if err := g.LogicalDevice.backend.loadProgram(shader, assetDB); err != nil {
			return err
		}
		if backend, ok := g.LogicalDevice.backend.(interface{ prepareTranslucent(*Shader) error }); ok && warmTranslucentPipelines && !shader.data.IsCompute() {
			if err := backend.prepareTranslucent(shader); err != nil {
				slog.Warn("Pipeline warmup failed", "shader", shader.data.Name, "error", err)
			}
		}
		return nil
	}
	defer tracing.NewRegion("GPUDevice.CreateShader").End()
	if err := shader.data.validateInterface(); err != nil {
		return err
	}
	if err := shader.data.validateTarget(shader.pipelineInfo, shader.renderPass.Value()); err != nil {
		return err
	}
	switch shader.Type {
	case ShaderTypeGraphics:
		err := g.createGraphicsShader(shader, assetDB)
		if err != nil && shader.RenderId.vertModule.IsValid() {
			g.destroyShaderHandleImpl(shader.RenderId)
			shader.RenderId = ShaderId{}
		}
		return err
	case ShaderTypeCompute:
		return g.createComputeShader(shader, assetDB)
	}
	return errors.New("unhandled shader type")
}

// On Windows Radeon driver 24.30.18, even a single static indexed
// draw can intermittently connect unrelated vertices with Studio materials
// (#985). Passing triangles through a geometry stage avoids the affected
// pipeline. Keep the extra stage off other drivers and out of depth/pick passes.
func (p *GPUPhysicalDevice) needsMaterialPassthrough(s *Shader) bool {
	return runtime.GOOS == "windows" && p.Properties.VendorID == 0x1002 &&
		p.Properties.DeviceID == 0x164e && p.Properties.DriverVersion == vk.MakeVersion(2, 0, 331) &&
		p.Features.GeometryShader && s.data.modules != nil && s.data.modules.opaqueDepth &&
		s.data.Geometry == "" && s.data.TessellationControl == "" && s.data.TessellationEvaluation == "" &&
		s.pipelineInfo.InputAssembly.Topology.ToVulkan() == vulkan_const.PrimitiveTopologyTriangleList
}

func (g *GPUDevice) createGraphicsShader(shader *Shader, assetDB assets.Database) error {
	defer tracing.NewRegion("GPUDevice.createGraphicsShader").End()
	var vert, frag, geom, tesc, tese vk.ShaderModule
	var vMem, fMem, gMem, cMem, eMem []byte
	vertStage := vk.PipelineShaderStageCreateInfo{}
	vMem, err := shader.data.readStage(assetDB, "Vertex", shader.data.Vertex)
	if err != nil {
		slog.Error("Failed to load vertex shader", "module", shader.data.Vertex, "error", err)
		return err
	}
	vert, ok := g.createSpvModule(vMem)
	if !ok {
		return fmt.Errorf("failed to load vertex module %s", shader.data.Vertex)
	}
	vertStage.SType = vulkan_const.StructureTypePipelineShaderStageCreateInfo
	vertStage.Stage = vulkan_const.ShaderStageVertexBit
	vertStage.Module = vert
	vertStage.PName = (*vk.Char)(unsafe.Pointer(&([]byte("main\x00"))[0]))
	shader.RenderId.vertModule.Handle = uint64(vert)

	fragStage := vk.PipelineShaderStageCreateInfo{}
	fMem, err = shader.data.readStage(assetDB, "Fragment", shader.data.Fragment)
	if err != nil {
		slog.Error("Failed to load fragment shader", "module", shader.data.Fragment, "error", err)
		return err
	}
	if g.rays != nil && g.rays.production {
		if variant := rayShadowVariant(shader.data.Fragment); variant != "" {
			// Old game packages without the optional modules retain raster
			// shadows. Only these variants mark receivers for replacement.
			if code, err := (&ShaderDataCompiled{Name: variant}).readStage(assetDB, "Fragment", variant); err == nil {
				fMem = code
			}
		}
	}
	frag, ok = g.createSpvModule(fMem)
	if !ok {
		return fmt.Errorf("failed to load fragment module %s", shader.data.Fragment)
	}
	fragStage.SType = vulkan_const.StructureTypePipelineShaderStageCreateInfo
	fragStage.Stage = vulkan_const.ShaderStageFragmentBit
	fragStage.Module = frag
	fragStage.PName = (*vk.Char)(unsafe.Pointer(&([]byte("main\x00"))[0]))
	shader.RenderId.fragModule.Handle = uint64(frag)

	geomStage := vk.PipelineShaderStageCreateInfo{}
	if len(shader.data.Geometry) > 0 {
		gMem, err = shader.data.readStage(assetDB, "Geometry", shader.data.Geometry)
		if err != nil {
			slog.Error("Failed to load geometry shader", "module", shader.data.Geometry, "error", err)
			return err
		}
	} else if g.PhysicalDevice.needsMaterialPassthrough(shader) {
		module, err := spirv.Parse(vMem)
		if err != nil {
			return err
		}
		limits := &g.PhysicalDevice.Properties.Limits
		gMem = module.TrianglePassthrough(min(limits.MaxGeometryInputComponents,
			limits.MaxGeometryOutputComponents, limits.MaxGeometryTotalOutputComponents/3))
	}
	if len(gMem) != 0 {
		geom, ok = g.createSpvModule(gMem)
		if !ok {
			return fmt.Errorf("failed to load geometry module for shader %q", shader.data.Name)
		}
		geomStage.SType = vulkan_const.StructureTypePipelineShaderStageCreateInfo
		geomStage.Stage = vulkan_const.ShaderStageGeometryBit
		geomStage.Module = geom
		shader.RenderId.geomModule.Handle = uint64(geom)
		geomStage.PName = (*vk.Char)(unsafe.Pointer(&([]byte("main\x00"))[0]))
	}

	tescStage := vk.PipelineShaderStageCreateInfo{}
	if len(shader.data.TessellationControl) > 0 {
		cMem, err = shader.data.readStage(assetDB, "TessellationControl", shader.data.TessellationControl)
		if err != nil {
			slog.Error("Failed to load tessellation control shader", "module", shader.data.TessellationControl, "error", err)
			return err
		}
		tesc, ok = g.createSpvModule(cMem)
		if !ok {
			return fmt.Errorf("failed to load tessellation control module %s", shader.data.TessellationControl)
		}
		tescStage.SType = vulkan_const.StructureTypePipelineShaderStageCreateInfo
		tescStage.Stage = vulkan_const.ShaderStageTessellationControlBit
		tescStage.Module = tesc
		tescStage.PName = (*vk.Char)(unsafe.Pointer(&([]byte("main\x00"))[0]))
		shader.RenderId.tescModule.Handle = uint64(tesc)
	}

	teseStage := vk.PipelineShaderStageCreateInfo{}
	if len(shader.data.TessellationEvaluation) > 0 {
		eMem, err = shader.data.readStage(assetDB, "TessellationEvaluation", shader.data.TessellationEvaluation)
		if err != nil {
			slog.Error("Failed to load tessellation evaluation shader", "module", shader.data.TessellationEvaluation, "error", err)
			return err
		}
		tese, ok = g.createSpvModule(eMem)
		if !ok {
			return fmt.Errorf("failed to load tessellation evaluation module %s", shader.data.TessellationEvaluation)
		}
		teseStage.SType = vulkan_const.StructureTypePipelineShaderStageCreateInfo
		teseStage.Stage = vulkan_const.ShaderStageTessellationEvaluationBit
		teseStage.Module = tese
		teseStage.PName = (*vk.Char)(unsafe.Pointer(&([]byte("main\x00"))[0]))
		shader.RenderId.teseModule.Handle = uint64(tese)
	}

	id := &shader.RenderId
	shader.DriverData.setup(&shader.data)
	id.descriptorSetLayout, err = g.createDescriptorSetLayout(shader.DriverData.DescriptorSetLayoutStructure)
	if err != nil {
		return err
	}
	stages := make([]vk.PipelineShaderStageCreateInfo, 0)
	if vertStage.SType != 0 {
		stages = append(stages, vertStage)
	}
	if fragStage.SType != 0 {
		stages = append(stages, fragStage)
	}
	if geomStage.SType != 0 {
		stages = append(stages, geomStage)
	}
	if tescStage.SType != 0 {
		stages = append(stages, tescStage)
	}
	if teseStage.SType != 0 {
		stages = append(stages, teseStage)
	}
	if !shader.pipelineInfo.ConstructPipeline(g, shader, shader.renderPass.Value(), stages) {
		return fmt.Errorf("failed to construct pipeline %s", shader.data.Name)
	}
	shader.cleanup = runtime.AddCleanup(shader, func(state ShaderCleanup) {
		d := state.device.Value()
		if d == nil {
			return
		}
		d.Painter.enqueuePreRun(func() {
			if d.LogicalDevice.IsValid() {
				d.DestroyShaderHandle(state.id)
			}
		})
	}, ShaderCleanup{shader.RenderId, weak.Make(g)})
	return nil
}

func (g *GPUDevice) createComputeShader(shader *Shader, assetDB assets.Database) error {
	defer tracing.NewRegion("GPUDevice.createComputeShader").End()
	cMem, err := shader.data.readStage(assetDB, "Compute", shader.data.Compute)
	if err != nil {
		return err
	}
	return g.createComputeModule(shader, cMem)
}

func (g *GPUDevice) createComputeModule(shader *Shader, cMem []byte) error {
	var err error
	comp, ok := g.createSpvModule(cMem)
	if !ok {
		return fmt.Errorf("failed to load compute module %s", shader.data.Compute)
	}
	shader.RenderId.compModule.Handle = uint64(comp)
	id := &shader.RenderId
	shader.DriverData.setup(&shader.data)
	id.descriptorSetLayout, err = g.createDescriptorSetLayout(shader.DriverData.DescriptorSetLayoutStructure)
	if err != nil {
		return err
	}
	var pc ShaderPipelinePushConstantCompiled
	if shader.pipelineInfo != nil {
		pc = shader.pipelineInfo.PushConstant
	}
	return g.createComputePipeline(id, pc)
}

// Kernels with private descriptor pools supply their own set layout.
func (g *GPUDevice) createComputePipeline(id *ShaderId, pc ShaderPipelinePushConstantCompiled) error {
	vkDevice := vk.Device(g.LogicalDevice.Handle)
	compStage := vk.PipelineShaderStageCreateInfo{
		SType:  vulkan_const.StructureTypePipelineShaderStageCreateInfo,
		Stage:  vulkan_const.ShaderStageComputeBit,
		Module: vk.ShaderModule(id.compModule.Handle),
		PName:  (*vk.Char)(unsafe.Pointer(&([]byte("main\x00"))[0])),
	}
	pSetLayouts := vk.DescriptorSetLayout(id.descriptorSetLayout.Handle)
	pipelineLayoutInfo := vk.PipelineLayoutCreateInfo{
		SType:          vulkan_const.StructureTypePipelineLayoutCreateInfo,
		SetLayoutCount: 1,
		PSetLayouts:    &pSetLayouts,
	}
	if pc.Size > 0 {
		pipelineLayoutInfo.PushConstantRangeCount = 1
		pipelineLayoutInfo.PPushConstantRanges = &vk.PushConstantRange{StageFlags: pc.StageFlags.ToVulkan(), Size: pc.Size}
	}
	var pLayout vk.PipelineLayout
	if vk.CreatePipelineLayout(vkDevice, &pipelineLayoutInfo, nil, &pLayout) != vulkan_const.Success {
		slog.Error("Failed to create pipeline layout")
		return errors.New("failed to create pipeline layout")
	} else {
		g.LogicalDevice.dbg.track(uint64(pLayout))
	}
	id.pipelineLayout.Handle = uint64(pLayout)
	pipelineInfo := vk.ComputePipelineCreateInfo{
		SType:  vulkan_const.StructureTypeComputePipelineCreateInfo,
		Stage:  compStage,
		Layout: vk.PipelineLayout(id.pipelineLayout.Handle),
	}
	pipelines := [1]vk.Pipeline{}
	if vk.CreateComputePipelines(vkDevice, vk.NullPipelineCache, 1, &pipelineInfo, nil, &pipelines[0]) != vulkan_const.Success {
		slog.Error("Failed to create compute pipeline")
		return errors.New("failed to create compute pipeline")
	} else {
		g.LogicalDevice.dbg.track(uint64(pipelines[0]))
	}
	id.computePipeline.Handle = uint64(pipelines[0])
	return nil
}

func (g *GPUDevice) createSpvModule(mem []byte) (vk.ShaderModule, bool) {
	defer tracing.NewRegion("GPUDevice.createSpvModule").End()
	info := vk.ShaderModuleCreateInfo{}
	info.SType = vulkan_const.StructureTypeShaderModuleCreateInfo
	info.CodeSize = uint(len(mem))
	info.PCode = (*uint32)(unsafe.Pointer(&mem[0]))
	var outModule vk.ShaderModule
	vkDevice := vk.Device(g.LogicalDevice.Handle)
	if vk.CreateShaderModule(vkDevice, &info, nil, &outModule) != vulkan_const.Success {
		slog.Error("Failed to create shader module", slog.String("module", string(mem)))
		return outModule, false
	} else {
		g.LogicalDevice.dbg.track(uint64(outModule))
		return outModule, true
	}
}

func (g *GPUDevice) destroyShaderHandleImpl(id ShaderId) {
	defer tracing.NewRegion("GPUDevice.destroyShaderHandleImpl").End()
	g.LogicalDevice.WaitIdle()
	g.releaseShaderHandle(id)
}

// releaseShaderHandle is also used for whole programs after a single
// device drain, and for private pipelines that were never submitted.
func (g *GPUDevice) releaseShaderHandle(id ShaderId) {
	vkDevice := vk.Device(g.LogicalDevice.Handle)
	vk.DestroyPipeline(vkDevice, vk.Pipeline(id.graphicsPipeline.Handle), nil)
	g.LogicalDevice.dbg.remove(id.graphicsPipeline.Handle)
	for _, p := range [...]gpu_types.Pipeline{id.staticPipeline, id.pagedPipeline, id.pagedShadowPipeline, id.occluderPipeline, id.rigidPipeline, id.sunPipeline} {
		if p.IsValid() {
			vk.DestroyPipeline(vkDevice, vk.Pipeline(p.Handle), nil)
			g.LogicalDevice.dbg.remove(p.Handle)
		}
	}
	if id.pagedLayout.IsValid() {
		vk.DestroyPipelineLayout(vkDevice, vk.PipelineLayout(id.pagedLayout.Handle), nil)
		g.LogicalDevice.dbg.remove(id.pagedLayout.Handle)
	}
	if id.pagedSetLayout.IsValid() {
		vk.DestroyDescriptorSetLayout(vkDevice, vk.DescriptorSetLayout(id.pagedSetLayout.Handle), nil)
		g.LogicalDevice.dbg.remove(id.pagedSetLayout.Handle)
	}
	vk.DestroyPipeline(vkDevice, vk.Pipeline(id.computePipeline.Handle), nil)
	g.LogicalDevice.dbg.remove(id.computePipeline.Handle)
	vk.DestroyPipelineLayout(vkDevice, vk.PipelineLayout(id.pipelineLayout.Handle), nil)
	g.LogicalDevice.dbg.remove(id.pipelineLayout.Handle)
	vk.DestroyShaderModule(vkDevice, vk.ShaderModule(id.vertModule.Handle), nil)
	g.LogicalDevice.dbg.remove(id.vertModule.Handle)
	vk.DestroyShaderModule(vkDevice, vk.ShaderModule(id.fragModule.Handle), nil)
	g.LogicalDevice.dbg.remove(id.fragModule.Handle)
	if id.geomModule.IsValid() {
		vk.DestroyShaderModule(vkDevice, vk.ShaderModule(id.geomModule.Handle), nil)
		g.LogicalDevice.dbg.remove(id.geomModule.Handle)
	}
	if id.tescModule.IsValid() {
		vk.DestroyShaderModule(vkDevice, vk.ShaderModule(id.tescModule.Handle), nil)
		g.LogicalDevice.dbg.remove(id.tescModule.Handle)
	}
	if id.teseModule.IsValid() {
		vk.DestroyShaderModule(vkDevice, vk.ShaderModule(id.teseModule.Handle), nil)
		g.LogicalDevice.dbg.remove(id.teseModule.Handle)
	}
	if id.compModule.IsValid() {
		vk.DestroyShaderModule(vkDevice, vk.ShaderModule(id.compModule.Handle), nil)
		g.LogicalDevice.dbg.remove(id.compModule.Handle)
	}
	delete(g.Painter.updateAfterBindLayouts, id.descriptorSetLayout.Handle)
	vk.DestroyDescriptorSetLayout(vkDevice, vk.DescriptorSetLayout(id.descriptorSetLayout.Handle), nil)
	g.LogicalDevice.dbg.remove(id.descriptorSetLayout.Handle)
}

func (g *GPUDevice) createDescriptorSetLayout(structure DescriptorSetLayoutStructure) (gpu_types.DescriptorSetLayout, error) {
	defer tracing.NewRegion("GPUDevice.createDescriptorSetLayout").End()
	if err := structure.validatePoolCapacity(); err != nil {
		return gpu_types.DescriptorSetLayout{}, err
	}
	updateAfterBind, err := structure.validateSamplerLimits(&g.PhysicalDevice.Properties.Limits, g.LogicalDevice.updateAfterBind)
	if err != nil {
		return gpu_types.DescriptorSetLayout{}, err
	}
	structureCount := len(structure.Types)
	bindings := make([]vk.DescriptorSetLayoutBinding, structureCount)
	for i := 0; i < structureCount; i++ {
		if structure.Types[i].Set != 0 {
			return gpu_types.DescriptorSetLayout{}, fmt.Errorf("unsupported descriptor set %d", structure.Types[i].Set)
		}
		bindings[i].Binding = structure.Types[i].Binding
		bindings[i].DescriptorType = structure.Types[i].Type
		bindings[i].DescriptorCount = structure.Types[i].Count
		bindings[i].PImmutableSamplers = nil // Optional
		bindings[i].StageFlags = vk.ShaderStageFlags(structure.Types[i].Flags)
	}

	info := vk.DescriptorSetLayoutCreateInfo{
		SType:        vulkan_const.StructureTypeDescriptorSetLayoutCreateInfo,
		BindingCount: uint32(structureCount),
	}
	if updateAfterBind {
		info.Flags |= vk.DescriptorSetLayoutCreateFlags(vulkan_const.DescriptorSetLayoutCreateUpdateAfterBindPoolBit)
	}
	if structureCount > 0 {
		info.PBindings = &bindings[0]
	}
	var layout vk.DescriptorSetLayout
	if vk.CreateDescriptorSetLayout(vk.Device(g.LogicalDevice.Handle), &info, nil, &layout) != vulkan_const.Success {
		return gpu_types.DescriptorSetLayout{}, errors.New("failed to create descriptor set layout")
	}
	handle := uint64(layout)
	g.LogicalDevice.dbg.track(handle)
	if updateAfterBind {
		if g.Painter.updateAfterBindLayouts == nil {
			g.Painter.updateAfterBindLayouts = make(map[uint64]struct{})
		}
		g.Painter.updateAfterBindLayouts[handle] = struct{}{}
	}
	return gpu_types.DescriptorSetLayout{GpuHandle: gpu_types.GpuHandle{Handle: handle}}, nil
}

func bufferInfo(buffer vk.Buffer, bufferSize vk.DeviceSize) vk.DescriptorBufferInfo {
	bufferInfo := vk.DescriptorBufferInfo{}
	bufferInfo.Buffer = buffer
	bufferInfo.Offset = 0
	bufferInfo.Range = bufferSize
	return bufferInfo
}

func prepareSetWriteBuffer(set vk.DescriptorSet, bufferInfos []vk.DescriptorBufferInfo, bindingIndex uint32, descriptorType vulkan_const.DescriptorType) vk.WriteDescriptorSet {
	write := vk.WriteDescriptorSet{}
	write.SType = vulkan_const.StructureTypeWriteDescriptorSet
	write.DstSet = set
	write.DstBinding = bindingIndex
	write.DstArrayElement = 0
	write.DescriptorType = descriptorType
	write.DescriptorCount = uint32(len(bufferInfos))
	write.PBufferInfo = &bufferInfos[0]
	return write
}

func imageInfo(view vk.ImageView, sampler vk.Sampler) gpu_types.DescriptorImageInfo {
	imageInfo := gpu_types.DescriptorImageInfo{}
	imageInfo.ImageLayout.FromVulkan(vulkan_const.ImageLayoutShaderReadOnlyOptimal)
	imageInfo.ImageView.Handle = uint64(view)
	imageInfo.Sampler.Handle = uint64(sampler)
	return imageInfo
}

func imageInfoVk(view vk.ImageView, sampler vk.Sampler) vk.DescriptorImageInfo {
	return vk.DescriptorImageInfo{
		ImageLayout: vulkan_const.ImageLayoutShaderReadOnlyOptimal,
		ImageView:   view,
		Sampler:     sampler,
	}
}

func prepareSetWriteImage(set vk.DescriptorSet, imageInfos []vk.DescriptorImageInfo, bindingIndex uint32, asAttachment bool) vk.WriteDescriptorSet {
	write := vk.WriteDescriptorSet{
		SType:           vulkan_const.StructureTypeWriteDescriptorSet,
		DstSet:          set,
		DstBinding:      bindingIndex,
		DstArrayElement: 0,
	}
	if asAttachment {
		write.DescriptorType = vulkan_const.DescriptorTypeInputAttachment
	} else {
		write.DescriptorType = vulkan_const.DescriptorTypeCombinedImageSampler
	}
	write.DescriptorCount = uint32(len(imageInfos))
	write.PImageInfo = &imageInfos[0]
	return write
}
