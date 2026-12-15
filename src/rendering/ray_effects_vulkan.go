package rendering

import (
	"errors"
	"fmt"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_enums"
	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

const rayEffectsShader = "ray_effects.comp.spv"

type rayEffectPush struct {
	sunlight, ao, camera matrix.Vec4
}

const rayPushBytes = uint32(unsafe.Sizeof(rayEffectPush{}))

// The ordinary descriptor pools must work on devices without acceleration
// structures. Allocate a separate pool and one set per in-flight slot on demand.
type rayEffects struct {
	id     ShaderId
	pool   vk.DescriptorPool
	sets   [maxFramesInFlight]vk.DescriptorSet
	output *geometryBlock

	// Reuse the storage passed to the native calls on every dispatch.
	push         rayEffectPush
	images       [3]vk.DescriptorImageInfo
	buffer       vk.DescriptorBufferInfo
	tlas         vk.AccelerationStructureKHR
	asWrite      vk.WriteDescriptorSetAccelerationStructureKHR
	writes       [3]vk.WriteDescriptorSet
	barrier      vk.MemoryBarrier
	imageBarrier vk.ImageMemoryBarrier
	region       vk.BufferImageCopy
}

func rayEffectBindings() [3]vk.DescriptorSetLayoutBinding {
	const compute = vk.ShaderStageFlags(vc.ShaderStageComputeBit)
	return [3]vk.DescriptorSetLayoutBinding{
		{Binding: 0, DescriptorType: vc.DescriptorTypeCombinedImageSampler, DescriptorCount: 3, StageFlags: compute},
		{Binding: 1, DescriptorType: vc.DescriptorTypeAccelerationStructureKHR, DescriptorCount: 1, StageFlags: compute},
		{Binding: 2, DescriptorType: vc.DescriptorTypeStorageBuffer, DescriptorCount: 1, StageFlags: compute},
	}
}

func (e *rayEffects) init(g *GPUDevice, size int) (err error) {
	count := uint32(len(g.LogicalDevice.SwapChain.Images))
	if count == 0 || count > maxFramesInFlight || g.Painter.caches == nil {
		return errors.New("ray queries require a swapchain and renderer assets")
	}
	defer func() {
		if err != nil {
			e.destroy(g)
		}
	}()
	data := ShaderDataCompiled{Name: "Ray query lighting"}
	code, err := data.readStage(g.Painter.caches.AssetDatabase(), "Compute", rayEffectsShader)
	if err != nil {
		return err
	}
	mod, ok := g.createSpvModule(code)
	if !ok {
		return errors.New("creating ray query module")
	}
	e.id.compModule.Handle = unsafe.Pointer(mod)
	device := vk.Device(g.LogicalDevice.Handle)
	bindings := rayEffectBindings()
	info := vk.DescriptorSetLayoutCreateInfo{
		SType: vc.StructureTypeDescriptorSetLayoutCreateInfo, BindingCount: uint32(len(bindings)), PBindings: &bindings[0],
	}
	var layout vk.DescriptorSetLayout
	if res := vk.CreateDescriptorSetLayout(device, &info, nil, &layout); res != vc.Success {
		return fmt.Errorf("ray query descriptor layout: %d", res)
	}
	e.id.descriptorSetLayout.Handle = unsafe.Pointer(layout)
	g.LogicalDevice.dbg.track(unsafe.Pointer(layout))
	if err := g.createComputePipeline(&e.id, ShaderPipelinePushConstantCompiled{
		Size: rayPushBytes, StageFlags: gpu_enums.ShaderStageComputeBit,
	}); err != nil {
		return err
	}
	var sizes [len(bindings)]vk.DescriptorPoolSize
	for i, b := range bindings {
		sizes[i] = vk.DescriptorPoolSize{Type: b.DescriptorType, DescriptorCount: b.DescriptorCount * count}
	}
	pool := vk.DescriptorPoolCreateInfo{
		SType: vc.StructureTypeDescriptorPoolCreateInfo, MaxSets: count, PoolSizeCount: uint32(len(sizes)), PPoolSizes: &sizes[0],
	}
	if res := vk.CreateDescriptorPool(device, &pool, nil, &e.pool); res != vc.Success {
		return fmt.Errorf("ray query descriptor pool: %d", res)
	}
	g.LogicalDevice.dbg.track(unsafe.Pointer(e.pool))
	var layouts [maxFramesInFlight]vk.DescriptorSetLayout
	for i := range count {
		layouts[i] = layout
	}
	alloc := vk.DescriptorSetAllocateInfo{
		SType: vc.StructureTypeDescriptorSetAllocateInfo, DescriptorPool: e.pool, DescriptorSetCount: count, PSetLayouts: &layouts[0],
	}
	if res := vk.AllocateDescriptorSets(device, &alloc, &e.sets[0]); res != vc.Success {
		return fmt.Errorf("ray query descriptors: %d", res)
	}
	e.output = allocateGeometryBlock(g, size, gpu_types.BufferUsageStorageBufferBit|gpu_types.BufferUsageTransferSrcBit, gpu_types.MemoryPropertyDeviceLocalBit)
	if e.output == nil {
		return errors.New("allocating ray query output")
	}
	return nil
}

// Called after the swapchain drain or on failure before the first submission.
func (e *rayEffects) destroy(g *GPUDevice) {
	if e.pool != nil {
		vk.DestroyDescriptorPool(vk.Device(g.LogicalDevice.Handle), e.pool, nil)
		g.LogicalDevice.dbg.remove(unsafe.Pointer(e.pool))
	}
	if e.output != nil {
		e.output.destroy(g)
	}
	if e.id.compModule.IsValid() {
		g.releaseShaderHandle(e.id)
	}
	*e = rayEffects{}
}

func rayEffectsCompatible(pass *RenderPass, textures []*Texture) bool {
	if pass == nil || len(textures) < 3 || len(pass.construction.AttachmentDescriptions) < 3 {
		return false
	}
	attachments := pass.construction.AttachmentDescriptions
	if attachments[0].Image.Usage&gpu_types.ImageUsageTransferDstBit == 0 {
		return false
	}
	for i, key := range [...]string{"opaque.color", "opaque.position", "opaque.normal"} {
		t := textures[i]
		if t == nil || t.Key != key || t.Width != textures[0].Width || t.Height != textures[0].Height ||
			attachments[i].Samples != gpu_types.SampleCount1Bit || attachments[i].Image.Usage&gpu_types.ImageUsageSampledBit == 0 {
			return false
		}
	}
	return textures[0].Format == gpu_types.FormatR16g16b16a16Sfloat && textures[1].Format == gpu_types.FormatR32g32b32a32Sfloat &&
		textures[2].Format == gpu_types.FormatR16g16b16a16Sfloat
}

func rayPush(u *GlobalShaderData, settings RayTracingSettings, phase int) rayEffectPush {
	var p rayEffectPush
	if u.SkyTint[3] > 0 || u.SceneIndirect[3] < 0 || settings.MaxDistance <= 0 {
		return p // Preserve the raster debug views.
	}
	p.camera = u.CameraPosition.AsVec3().AsVec4WithW(settings.MaxDistance)
	if settings.ContactShadows && settings.ContactDistance > 0.001 {
		idx := int(u.SceneSunRadiance[3]) - 1
		if idx >= 0 && idx < len(u.LightInfos) && u.LightInfos[idx].Direction.Length() > 0 {
			p.sunlight = u.LightInfos[idx].Direction.Negative().Normal().AsVec4WithW(settings.ContactDistance)
		}
	}
	if settings.AmbientOcclusion && settings.AORadius > 0.001 && settings.AOStrength > 0 {
		p.ao = matrix.Vec4{settings.AORadius, min(1, settings.AOStrength), matrix.Float(phase), 0}
	}
	// Match indirectEnabled() after replacing only the selected raster effect.
	if (u.SceneSky[3] > 0 || u.SkyParams[0] > 0) && u.SceneIndirect[0] > 0 &&
		(u.SceneIndirect[2] > 0 || p.ao[0] == 0 && u.SceneIndirect[1] > 0) {
		p.ao[3] = 1
		if u.SkyParams[0] > 0 {
			p.ao[3] = 2
		}
	}
	return p
}

func (e *rayEffects) record(g *GPUDevice, cmd vk.CommandBuffer, key *RenderView, textures []*Texture, tlas vk.AccelerationStructureKHR, settings RayTracingSettings) error {
	if tlas == nil || !rayEffectsCompatible(g.LogicalDevice.renderPassCache["opaque"], textures) {
		return errors.New("ray queries require a TLAS and compatible opaque G-buffer")
	}
	slot := g.Painter.currentFrame
	state := g.globalUniformsForView(key)
	if state == nil || state.mapped[slot] == nil {
		return errors.New("missing ray query view uniforms")
	}
	u := (*GlobalShaderData)(state.mapped[slot])
	phase := 0
	if g.temporal.active {
		phase = g.temporal.phase
	}
	e.push = rayPush(u, settings, phase)
	if e.push.sunlight[3] == 0 && e.push.ao[0] == 0 {
		return nil
	}
	color := textures[0]
	w, h := uint32(color.Width), uint32(color.Height)
	size := uint64(w) * uint64(h) * 8
	limits := &g.PhysicalDevice.Properties.Limits
	if w == 0 || h == 0 || size > uint64(limits.MaxStorageBufferRange) || (w+7)/8 > limits.MaxComputeWorkGroupCount[0] ||
		(h+7)/8 > limits.MaxComputeWorkGroupCount[1] || !g.PhysicalDevice.FindGraphicsFamiliy().IsCompute {
		return errors.New("ray query dispatch exceeds device limits")
	}
	if e.output == nil {
		if err := e.init(g, int(size)); err != nil {
			return err
		}
	}
	if e.output.capacity != int(size) || e.sets[slot] == nil {
		return errors.New("ray query output does not match current swapchain")
	}
	// Only after all fallible setup, replace screen-space terms to avoid
	// double darkening. The host-coherent view slot has not yet been submitted.
	if e.push.sunlight[3] > 0 {
		u.SceneIndirect[3] = 0
	}
	if e.push.ao[0] > 0 {
		u.SceneIndirect[1] = 0
	}
	set := e.sets[slot]
	for i := range e.images {
		e.images[i] = imageInfoVk(vk.ImageView(textures[i].View.Handle), vk.Sampler(textures[i].Sampler.Handle))
	}
	e.tlas = tlas
	e.asWrite = vk.WriteDescriptorSetAccelerationStructureKHR{
		SType: vc.StructureTypeWriteDescriptorSetAccelerationStructureKHR, AccelerationStructureCount: 1, PAccelerationStructures: &e.tlas,
	}
	e.buffer = bufferInfo(vk.Buffer(e.output.buffer.Handle), vk.DeviceSize(size))
	e.writes[0] = prepareSetWriteImage(set, e.images[:], 0, false)
	e.writes[1] = vk.WriteDescriptorSet{
		SType: vc.StructureTypeWriteDescriptorSet, PNext: unsafe.Pointer(&e.asWrite), DstSet: set, DstBinding: 1,
		DescriptorType: vc.DescriptorTypeAccelerationStructureKHR, DescriptorCount: 1,
	}
	e.writes[2] = vk.WriteDescriptorSet{
		SType: vc.StructureTypeWriteDescriptorSet, DstSet: set, DstBinding: 2, DescriptorType: vc.DescriptorTypeStorageBuffer,
		DescriptorCount: 1, PBufferInfo: &e.buffer,
	}
	vk.UpdateDescriptorSets(vk.Device(g.LogicalDevice.Handle), uint32(len(e.writes)), &e.writes[0], 0, nil)
	const compute = vk.PipelineStageFlags(vc.PipelineStageComputeShaderBit)
	const transfer = vk.PipelineStageFlags(vc.PipelineStageTransferBit)
	// Serialize output buffer reuse with the prior copy, and sample this
	// frame's opaque attachments after their color writes and transitions.
	e.barrier = vk.MemoryBarrier{SType: vc.StructureTypeMemoryBarrier, SrcAccessMask: vk.AccessFlags(vc.AccessMemoryWriteBit), DstAccessMask: vk.AccessFlags(vc.AccessShaderReadBit | vc.AccessShaderWriteBit)}
	vk.CmdPipelineBarrier(cmd, vk.PipelineStageFlags(vc.PipelineStageAllCommandsBit), compute, 0, 1, &e.barrier, 0, nil, 0, nil)
	layout := vk.PipelineLayout(e.id.pipelineLayout.Handle)
	vk.CmdBindPipeline(cmd, vc.PipelineBindPointCompute, vk.Pipeline(e.id.computePipeline.Handle))
	vk.CmdBindDescriptorSets(cmd, vc.PipelineBindPointCompute, layout, 0, 1, &e.sets[slot], 0, nil)
	vk.CmdPushConstants(cmd, layout, vk.ShaderStageFlags(vc.ShaderStageComputeBit), 0, rayPushBytes, unsafe.Pointer(&e.push))
	vk.CmdDispatch(cmd, (w+7)/8, (h+7)/8, 1)

	// Resolve packed RGBA16F into opaque.color before temporal AA, metering and composition.
	ib := &e.imageBarrier
	*ib = vk.ImageMemoryBarrier{SType: vc.StructureTypeImageMemoryBarrier, Image: vk.Image(color.Image.Handle),
		SrcQueueFamilyIndex: vc.QueueFamilyIgnored, DstQueueFamilyIndex: vc.QueueFamilyIgnored,
		SubresourceRange: vk.ImageSubresourceRange{AspectMask: vk.ImageAspectFlags(vc.ImageAspectColorBit), LevelCount: 1, LayerCount: 1},
		OldLayout:        vc.ImageLayoutShaderReadOnlyOptimal, NewLayout: vc.ImageLayoutTransferDstOptimal,
		SrcAccessMask: vk.AccessFlags(vc.AccessShaderReadBit), DstAccessMask: vk.AccessFlags(vc.AccessTransferWriteBit)}
	e.barrier.SrcAccessMask = vk.AccessFlags(vc.AccessShaderWriteBit)
	e.barrier.DstAccessMask = vk.AccessFlags(vc.AccessTransferReadBit)
	vk.CmdPipelineBarrier(cmd, compute, transfer, 0, 1, &e.barrier, 0, nil, 1, ib)
	e.region = vk.BufferImageCopy{
		ImageSubresource: vk.ImageSubresourceLayers{AspectMask: vk.ImageAspectFlags(vc.ImageAspectColorBit), LayerCount: 1},
		ImageExtent:      vk.Extent3D{Width: w, Height: h, Depth: 1},
	}
	vk.CmdCopyBufferToImage(cmd, e.buffer.Buffer, ib.Image, ib.NewLayout, 1, &e.region)
	ib.OldLayout, ib.NewLayout = ib.NewLayout, ib.OldLayout
	ib.SrcAccessMask, ib.DstAccessMask = ib.DstAccessMask, ib.SrcAccessMask
	vk.CmdPipelineBarrier(cmd, transfer, compute|vk.PipelineStageFlags(vc.PipelineStageFragmentShaderBit), 0, 0, nil, 0, nil, 1, ib)
	return nil
}
