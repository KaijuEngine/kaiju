package rendering

import (
	"errors"
	"fmt"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_enums"
	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/lighting"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

const rayEffectsShader = "ray_effects.comp.spv"

type rayEffectPush struct {
	sunlight, ao, camera, shadows, filter matrix.Vec4
}

const rayPushBytes = 5 * 16 // five shader vec4 values

// Only these native materials write the packed ray receiver energy.
func rayShadowVariant(fragment string) string {
	switch fragment {
	case "pbr.frag.spv", "pbr_opaque.frag.spv", "pbr_masked.frag.spv":
		return "ray_" + fragment
	}
	return ""
}

// Matches the std140 Lighting block in ray_effects.comp. Compact the selected
// local lights once per frame rather than scanning all scene lights per pixel.
type rayLocalLight struct {
	position, radiation, falloff, cone matrix.Vec4
}

type rayLighting struct {
	previous matrix.Mat4
	depth    matrix.Vec4
	lights   [MaxLocalLights]rayLocalLight
	raster   [4]uint32 // active width, height, temporal mode, motion available
	jitter   matrix.Vec4
}

// Always populate the fourth descriptor, even for a camera-only dispatch.
// A disabled filter also needs the active extent for packed output rows.
func (data *rayLighting) setRaster(w, h uint32, fallback *Texture, t *gpuTemporal, denoise bool) *Texture {
	data.raster, data.jitter = [4]uint32{w, h}, matrix.Vec4{}
	if !denoise || t == nil || !t.active || t.push.valid&3 == 0 {
		return fallback
	}
	data.raster[2], data.jitter = t.push.valid&3, t.push.jitter
	if m := t.rigidTexture; m != nil && m.Width == t.width && m.Height == t.height {
		data.raster[3] = 1
		return m
	}
	return fallback
}

type rayHistory struct {
	previous, next, projection matrix.Mat4
	ready, recorded            bool
	spatial                    bool
	dst, phase                 int
	raster                     uint32
}

func (h *rayHistory) resetHistory() { *h = rayHistory{} }

// Only the current view's TAA knows whether a projection change is
// subpixel jitter or a cut. Unjittered views track their own projection.
func (h *rayHistory) samplePhase(u *GlobalShaderData, temporal *gpuTemporal, denoise bool) int {
	// A fixed scene resolution without TAA uses a spatial upscale. The
	// upscaler has no history or jitter, but ray denoising still advances
	// independently using the unjittered projection and active stride.
	spatial := temporal != nil && temporal.active && temporal.key.spatial
	if spatial != h.spatial {
		h.resetHistory()
	}
	if spatial {
		if !denoise {
			return 0
		}
		if h.raster != temporal.push.raster || h.projection != u.Projection {
			h.resetHistory()
			h.raster, h.projection = temporal.push.raster, u.Projection
		}
		h.spatial = true
		return h.phase % 8
	}
	if temporal != nil && (temporal.active || temporal.paused) {
		if temporal.push.valid&3 == 0 || h.raster != temporal.push.raster {
			h.resetHistory()
			h.raster = temporal.push.raster
		}
		return temporal.phase
	}
	if !denoise {
		return 0
	}
	if h.projection != u.Projection {
		h.resetHistory()
		h.projection = u.Projection
	}
	return h.phase % 8
}

// History follows graphics queue submission order, not swapchain image order.
// A skipped frame invalidates the sequence, including on a non-ray view.
func (h *rayHistory) submitted() {
	if !h.recorded {
		h.resetHistory()
		return
	}
	h.ready, h.recorded = true, false
	h.previous = h.next
	h.dst ^= 1
	// GI shifts its eight-frame pattern over 1024 cycles. Other effects
	// still use the low three bits or the view's TAA phase.
	h.phase = (h.phase + 1) % (8 * 1024)
}

// The ordinary descriptor pools must work on devices without acceleration
// structures. Allocate a separate pool and one set per in-flight slot on demand.
type rayEffects struct {
	id       ShaderId
	resolve  ShaderId
	pool     vk.DescriptorPool
	sets     [maxFramesInFlight]vk.DescriptorSet
	output   *geometryBlock
	uniforms [maxFramesInFlight]*geometryBlock
	raw      *geometryBlock
	history  [2]*geometryBlock
	rayHistory
	directional, local, filtered, dispatched bool
	motionReprojection                       bool
	lightCount                               int
	historyBytes                             uint64

	// Reuse the storage passed to the native calls on every dispatch.
	push         rayEffectPush
	images       [4]vk.DescriptorImageInfo
	buffers      [9]vk.DescriptorBufferInfo
	tlas         vk.AccelerationStructureKHR
	asWrite      vk.WriteDescriptorSetAccelerationStructureKHR
	writes       [10]vk.WriteDescriptorSet
	barrier      vk.MemoryBarrier
	imageBarrier vk.ImageMemoryBarrier
	region       vk.BufferImageCopy
}

func rayEffectBindings() [8]vk.DescriptorSetLayoutBinding {
	const compute = vk.ShaderStageFlags(vc.ShaderStageComputeBit)
	return [8]vk.DescriptorSetLayoutBinding{
		{Binding: 0, DescriptorType: vc.DescriptorTypeCombinedImageSampler, DescriptorCount: 4, StageFlags: compute},
		{Binding: 1, DescriptorType: vc.DescriptorTypeAccelerationStructureKHR, DescriptorCount: 1, StageFlags: compute},
		{Binding: 2, DescriptorType: vc.DescriptorTypeStorageBuffer, DescriptorCount: 1, StageFlags: compute},
		{Binding: 3, DescriptorType: vc.DescriptorTypeStorageBuffer, DescriptorCount: 1, StageFlags: compute},
		{Binding: 4, DescriptorType: vc.DescriptorTypeStorageBuffer, DescriptorCount: 1, StageFlags: compute},
		{Binding: 5, DescriptorType: vc.DescriptorTypeStorageBuffer, DescriptorCount: 1, StageFlags: compute},
		{Binding: 6, DescriptorType: vc.DescriptorTypeUniformBuffer, DescriptorCount: 1, StageFlags: compute},
		{Binding: 7, DescriptorType: vc.DescriptorTypeStorageBuffer, DescriptorCount: 1, StageFlags: compute},
	}
}

func (e *rayEffects) init(g *GPUDevice, size int, module string, bindings []vk.DescriptorSetLayoutBinding) (err error) {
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
	code, err := data.readStage(g.Painter.caches.AssetDatabase(), "Compute", module)
	if err != nil {
		return err
	}
	mod, ok := g.createSpvModule(code)
	if !ok {
		return errors.New("creating ray query module")
	}
	e.id.compModule.Handle = unsafe.Pointer(mod)
	device := vk.Device(g.LogicalDevice.Handle)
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
		Size: rayPushBytes, StageFlags: gpu_enums.ShaderStageFlags(bindings[0].StageFlags),
	}); err != nil {
		return err
	}
	sizes := make([]vk.DescriptorPoolSize, len(bindings))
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
	for i := range count {
		e.uniforms[i] = allocateGeometryBlock(g, rayLightingLayout.size, gpu_types.BufferUsageUniformBufferBit,
			gpu_types.MemoryPropertyHostVisibleBit|gpu_types.MemoryPropertyHostCoherentBit)
		if e.uniforms[i] == nil {
			return errors.New("allocating ray query light uniforms")
		}
	}
	return nil
}

func (e *rayEffects) initHistory(g *GPUDevice, size int) error {
	for _, b := range [...]**geometryBlock{&e.raw, &e.history[0], &e.history[1]} {
		bytes := size
		if b == &e.raw {
			bytes /= 2 // raw signal is one packed unorm4x8 per pixel
		}
		*b = allocateGeometryBlock(g, bytes, gpu_types.BufferUsageStorageBufferBit, gpu_types.MemoryPropertyDeviceLocalBit)
		if *b == nil {
			return errors.New("allocating ray query history")
		}
		e.historyBytes += uint64(bytes)
	}
	return nil
}

// Called after the swapchain drain or on failure before the first submission.
func (e *rayEffects) destroy(g *GPUDevice) {
	if e.pool != nil {
		vk.DestroyDescriptorPool(vk.Device(g.LogicalDevice.Handle), e.pool, nil)
		g.LogicalDevice.dbg.remove(unsafe.Pointer(e.pool))
	}
	for _, b := range [...]*geometryBlock{e.output, e.raw, e.history[0], e.history[1]} {
		if b != nil {
			b.destroy(g)
		}
	}
	for _, b := range e.uniforms {
		if b != nil {
			b.destroy(g)
		}
	}
	if e.resolve.compModule.IsValid() {
		g.releaseShaderHandle(e.resolve)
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
	// The last filter component is unused by the normal resolve.
	switch settings.Debug {
	case lighting.RayDebugShadows:
		p.filter[3] = 1
	case lighting.RayDebugAO:
		p.filter[3] = 2
	}
	if settings.DirectionalShadows && settings.ShadowDistance > .001 || settings.ContactShadows && settings.ContactDistance > 0.001 {
		idx := int(u.SceneSunRadiance[3]) - 1
		if idx >= 0 && idx < len(u.LightInfos) && u.LightInfos[idx].Type == int32(LightTypeDirectional) && u.LightInfos[idx].Direction.Length() > 0 {
			p.sunlight = u.LightInfos[idx].Direction.Negative().Normal().AsVec4WithW(0)
			if settings.DirectionalShadows {
				p.shadows[0] = settings.ShadowDistance
			} else {
				p.sunlight[3] = settings.ContactDistance
			}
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

// Mutate the mapped view slot only after successful resource setup. A negative
// farPlane asks the ray-aware PBR variant to hand off the near-field shadow,
// with a smooth transition back to CSM over the last 10% of MaxDistance.
func (e *rayEffects) prepareLights(u *GlobalShaderData, lights *viewLights, settings RayTracingSettings, data *rayLighting) {
	e.directional = e.push.shadows[0] > .001
	e.lightCount = 0
	if e.directional {
		u.LightInfos[int(u.SceneSunRadiance[3])-1].FarPlane = -float32(settings.MaxDistance)
	}
	if settings.LocalShadows {
		for i := range lights.count {
			if e.lightCount >= settings.MaxLights {
				break
			}
			l := &u.LightInfos[i]
			if !lights.values[i].CastsShadows() || l.ShadowIndex >= 0 || l.Intensity <= 0 ||
				(l.Type != int32(LightTypePoint) && l.Type != int32(LightTypeSpot)) {
				continue
			}
			radius := matrix.Float(0)
			if u.ClusterParams[0] > 0 {
				radius = matrix.Float(l.ClusterRange)
			}
			dst := &data.lights[e.lightCount]
			dst.position = l.Position.AsVec4WithW(radius)
			dst.radiation = l.Diffuse.Scale(matrix.Float(l.Intensity)).AsVec4WithW(matrix.Float(l.Constant))
			dst.falloff = matrix.NewVec4(l.Linear, l.Quadratic, l.Cutoff, l.OuterCutoff)
			dst.cone = matrix.Vec4{}
			if l.Type == int32(LightTypeSpot) && l.Direction.Length() > 0 {
				dst.cone = l.Direction.Normal().AsVec4WithW(1)
			}
			l.FarPlane = -float32(settings.MaxDistance)
			e.lightCount++
		}
	}
	e.local = e.lightCount > 0
	e.push.shadows[1] = settings.SunRadius
	e.push.shadows[2] = settings.LocalRadius
	e.push.shadows[3] = matrix.Float(max(1, min(8, settings.Samples)))
	e.push.filter[0] = matrix.Float(e.lightCount)
}

// D3D12 stages globals at draw time. Vulkan keeps them mapped until
// submission. Both must request the same receiver flags and suppress
// only the raster lighting terms actually replaced by ray tracing.
func (e *rayEffects) prepareReceiver(u *GlobalShaderData, state *globalUniformBufferSet, settings RayTracingSettings, data *rayLighting, phase int, indirect bool) bool {
	if indirect {
		if settings.GlobalIllumination && settings.Denoise {
			phase += e.phase &^ 7
		}
		e.push = indirectPush(u, &state.lights, settings, data, phase)
		prepareIndirectReceiver(u, settings)
	} else {
		e.prepareLights(u, &state.lights, settings, data)
		if !e.directional && !e.local && e.push.sunlight[3] == 0 && e.push.ao[0] == 0 {
			return false
		}
		if e.directional || e.push.sunlight[3] > 0 {
			u.SceneIndirect[3] = 0
		}
		if e.push.ao[0] > 0 {
			u.SceneIndirect[1] = 0
		}
		e.push.ao[2] = matrix.Float(phase)
	}
	return true
}

func (e *rayEffects) prepareFilter(u *GlobalShaderData, settings RayTracingSettings, data *rayLighting) {
	e.filtered, e.dispatched = settings.Denoise, true
	if e.filtered {
		data.previous = e.previous
		data.depth = matrix.Vec4{-u.View[2], -u.View[6], -u.View[10], -u.View[14]}
		if e.ready && u.CameraPosition[3] == 0 {
			e.push.filter[1] = settings.HistoryWeight
		}
		e.push.filter[2] = 1
		e.next = matrix.Mat4Multiply(u.View, u.Projection)
		e.ready, e.recorded = false, true
	}
	e.motionReprojection = e.filtered && e.push.filter[1] > 0 && data.raster[3] != 0
}

func (e *rayEffects) record(g *GPUDevice, cmd vk.CommandBuffer, key *RenderView, textures []*Texture, tlas vk.AccelerationStructureKHR, settings RayTracingSettings) error {
	return e.recordPass(g, cmd, key, textures, tlas, settings, nil)
}

// Vulkan records ray queries after the opaque commands. The mapped upload is
// still owned by this frame until queue submission. Hand off only successfully
// traced lights, leaving the atlas available when ray setup fails.
func (state *globalUniformBufferSet) handoffLocalRays(slot int, u *GlobalShaderData) {
	block := state.localUploads[slot]
	if block == nil || len(state.localGrid.Sources) == 0 {
		return
	}
	grid := &state.localGrid
	dst := unsafe.Slice((*uint32)(unsafe.Pointer(&block.mapped[0])), len(block.mapped)/4)
	for i, source := range grid.Sources {
		legacy := grid.LegacySlots[source]
		if legacy < 0 || u.LightInfos[legacy].FarPlane >= 0 {
			continue
		}
		base := localLightHeaderWords + i*localLightRecordWords
		// Keep the raster face for distant pixels and non-ray receivers.
		dst[base+22] = floatWord(matrix.Float(u.LightInfos[legacy].FarPlane))
	}
}

// Both passes share the same HDR resolve, history buffers, and fenced
// descriptor lifetime. Only the indirect pass needs hit material data.
func (e *rayEffects) recordPass(g *GPUDevice, cmd vk.CommandBuffer, key *RenderView, textures []*Texture, tlas vk.AccelerationStructureKHR, settings RayTracingSettings, indirect *rayIndirect) error {
	e.dispatched, e.filtered, e.recorded = false, false, false
	software := indirect != nil && g.rays.software != nil
	if (!software && tlas == nil) || !rayEffectsCompatible(g.LogicalDevice.renderPassCache["opaque"], textures) {
		return errors.New("ray queries require a TLAS and compatible opaque G-buffer")
	}
	slot := g.Painter.currentFrame
	state := g.globalUniformsForView(key)
	if state == nil || state.mapped[slot] == nil {
		return errors.New("missing ray query view uniforms")
	}
	u := (*GlobalShaderData)(state.mapped[slot])
	phase := e.samplePhase(u, state.temporal, settings.Denoise)
	e.push = rayPush(u, settings, phase)
	if e.push.camera[3] == 0 || indirect == nil && e.push.sunlight[3] == 0 && e.push.shadows[0] == 0 && e.push.ao[0] == 0 && !settings.LocalShadows {
		return nil
	}
	color := textures[0]
	w, h := uint32(color.Width), uint32(color.Height)
	// The backing buffers survive changes in scale. Only dispatch and
	// copy the active top-left rectangle, packed with the current stride.
	size := uint64(w) * uint64(h) * 8
	if t := state.temporal; t.upscaling() {
		extent := t.rasterExtent()
		w, h = extent.Width, extent.Height
	}
	limits := &g.PhysicalDevice.Properties.Limits
	stages := vk.ShaderStageFlags(vc.ShaderStageComputeBit)
	storageCount := uint32(5)
	if indirect != nil {
		storageCount += 2
		if software {
			storageCount++
		} else if g.LogicalDevice.RayPipelineEnabled() {
			stages |= rayPipelineStages
		}
	}
	if w == 0 || h == 0 || limits.MaxPerStageDescriptorStorageBuffers < storageCount || limits.MaxDescriptorSetStorageBuffers < storageCount || size > uint64(limits.MaxStorageBufferRange) || (w+7)/8 > limits.MaxComputeWorkGroupCount[0] ||
		(h+7)/8 > limits.MaxComputeWorkGroupCount[1] || !g.PhysicalDevice.FindGraphicsFamiliy().IsCompute {
		return errors.New("ray query dispatch exceeds device limits")
	}
	if e.output == nil {
		if indirect != nil {
			if err := indirect.initIndirect(g, int(size), stages); err != nil {
				return err
			}
		} else {
			bindings := rayEffectBindings()
			if err := e.init(g, int(size), rayEffectsShader, bindings[:]); err != nil {
				return err
			}
		}
	}
	if e.output.capacity != int(size) || e.sets[slot] == nil {
		return errors.New("ray query output does not match current swapchain")
	}
	if settings.Denoise && indirect != nil && !e.resolve.computePipeline.IsValid() {
		if err := e.initSurfaceResolve(g, stages); err != nil {
			return err
		}
	}
	if settings.Denoise && e.raw == nil {
		if err := e.initHistory(g, int(size)); err != nil {
			return err
		}
	}
	// Only after all fallible setup, replace screen-space terms to avoid
	// double darkening. The host-coherent view slot has not yet been submitted.
	lightingDst := unsafe.Pointer(&e.uniforms[slot].mapped[0])
	var cpuLights rayLighting
	data := &cpuLights
	if !narrowGPUFloats {
		data = (*rayLighting)(lightingDst)
	}
	if !e.prepareReceiver(u, state, settings, data, phase, indirect != nil) {
		return nil
	}
	if indirect == nil && e.local {
		state.handoffLocalRays(slot, u)
	}
	if indirect != nil {
		indirect.pipelineActive = !software && indirect.selectPipeline(g, settings.Backend, w, h)
	}
	motion := data.setRaster(w, h, textures[1], state.temporal, settings.Denoise)
	e.prepareFilter(u, settings, data)
	if software {
		scene := g.rays.software
		e.prepareSurfaceReuse(data, &scene.reuse, scene.tree.meshRevision, &g.rays.materials)
	}
	if narrowGPUFloats {
		rayLightingLayout.pack(lightingDst, unsafe.Pointer(data))
	}
	set := e.sets[slot]
	for i, tex := range [...]*Texture{textures[0], textures[1], textures[2], motion} {
		e.images[i] = imageInfoVk(vk.ImageView(tex.View.Handle), vk.Sampler(tex.Sampler.Handle))
	}
	e.tlas = tlas
	e.asWrite = vk.WriteDescriptorSetAccelerationStructureKHR{
		SType: vc.StructureTypeWriteDescriptorSetAccelerationStructureKHR, AccelerationStructureCount: 1, PAccelerationStructures: &e.tlas,
	}
	e.writes[0] = prepareSetWriteImage(set, e.images[:], 0, false)
	e.writes[1] = vk.WriteDescriptorSet{
		SType: vc.StructureTypeWriteDescriptorSet, PNext: unsafe.Pointer(&e.asWrite), DstSet: set, DstBinding: 1,
		DescriptorType: vc.DescriptorTypeAccelerationStructureKHR, DescriptorCount: 1,
	}
	if software {
		e.buffers[8] = g.rays.software.descriptor(slot)
		e.writes[1] = prepareSetWriteBuffer(set, e.buffers[8:], 1, vc.DescriptorTypeStorageBuffer)
	}
	for i, b := range [...]*geometryBlock{e.output, e.raw, e.history[e.dst^1], e.history[e.dst], e.uniforms[slot]} {
		if b == nil {
			b = e.output // disabled filter bindings are statically referenced
		}
		e.buffers[i] = bufferInfo(vk.Buffer(b.buffer.Handle), vk.DeviceSize(b.capacity))
	}
	e.buffers[5] = g.rays.maskBuffer(slot)
	for i, b := range rayEffectBindings() {
		if i >= 2 {
			e.writes[i] = prepareSetWriteBuffer(set, e.buffers[i-2:i-1], uint32(i), b.DescriptorType)
		}
	}
	count := uint32(8)
	if indirect != nil {
		info := g.rays.materialBuffers(slot)
		for i, b := range info {
			e.buffers[6+i] = b
			e.writes[8+i] = prepareSetWriteBuffer(set, e.buffers[6+i:7+i], uint32(8+i), vc.DescriptorTypeStorageBuffer)
		}
		count += 2
	}
	vk.UpdateDescriptorSets(vk.Device(g.LogicalDevice.Handle), count, &e.writes[0], 0, nil)
	const compute = vk.PipelineStageFlags(vc.PipelineStageComputeShaderBit)
	const transfer = vk.PipelineStageFlags(vc.PipelineStageTransferBit)
	// Serialize output buffer reuse with the prior copy, and sample this
	// frame's opaque attachments after their color writes and transitions.
	trace := compute
	if indirect != nil && indirect.pipelineActive {
		trace |= vc.PipelineStageRayTracingShaderBitKHR
	}
	e.barrier = vk.MemoryBarrier{SType: vc.StructureTypeMemoryBarrier, SrcAccessMask: vk.AccessFlags(vc.AccessMemoryWriteBit), DstAccessMask: vk.AccessFlags(vc.AccessShaderReadBit|vc.AccessShaderWriteBit) | rayRead}
	if software {
		e.barrier.DstAccessMask &^= rayRead
	}
	vk.CmdPipelineBarrier(cmd, vk.PipelineStageFlags(vc.PipelineStageAllCommandsBit), trace, 0, 1, &e.barrier, 0, nil, 0, nil)
	layout := vk.PipelineLayout(e.id.pipelineLayout.Handle)
	if trace == compute || e.filtered {
		vk.CmdBindPipeline(cmd, vc.PipelineBindPointCompute, vk.Pipeline(e.id.computePipeline.Handle))
		vk.CmdBindDescriptorSets(cmd, vc.PipelineBindPointCompute, layout, 0, 1, &e.sets[slot], 0, nil)
	}
	tw, th := w, h
	if indirect != nil {
		tw, th = settings.surfaceExtent(w, h)
	}
	if software && e.push.ao[1] > 0 {
		e.queueSurfaceTraces(cmd, layout, tw, th)
	}
	vk.CmdPushConstants(cmd, layout, stages, 0, rayPushBytes, (&pushWords{}).data(&rayPushLayout, unsafe.Pointer(&e.push)))
	if trace != compute {
		vk.CmdBindPipeline(cmd, vc.PipelineBindPointRayTracingKHR, indirect.pipeline.handle)
		vk.CmdBindDescriptorSets(cmd, vc.PipelineBindPointRayTracingKHR, layout, 0, 1, &e.sets[slot], 0, nil)
		indirect.pipeline.trace(cmd, tw, th)
	} else {
		vk.CmdDispatch(cmd, (tw+7)/8, (th+7)/8, 1)
	}
	if e.filtered {
		e.barrier.SrcAccessMask = vk.AccessFlags(vc.AccessShaderWriteBit)
		vk.CmdPipelineBarrier(cmd, trace, compute, 0, 1, &e.barrier, 0, nil, 0, nil)
		if indirect != nil {
			vk.CmdBindPipeline(cmd, vc.PipelineBindPointCompute, vk.Pipeline(e.resolve.computePipeline.Handle))
			if settings.gridFilter() {
				e.push.filter[2] = 3
				vk.CmdPushConstants(cmd, layout, stages, 0, rayPushBytes, (&pushWords{}).data(&rayPushLayout, unsafe.Pointer(&e.push)))
				vk.CmdDispatch(cmd, (tw+7)/8, (th+7)/8, 1)
				// Reconstruction now reads the completed display grid.
				vk.CmdPipelineBarrier(cmd, compute, compute, 0, 1, &e.barrier, 0, nil, 0, nil)
			}
		}
		e.push.filter[2] = 2
		vk.CmdPushConstants(cmd, layout, stages, 0, rayPushBytes, (&pushWords{}).data(&rayPushLayout, unsafe.Pointer(&e.push)))
		vk.CmdDispatch(cmd, (w+7)/8, (h+7)/8, 1)
	}

	// Resolve packed RGBA16F into opaque.color before temporal AA, metering and composition.
	ib := &e.imageBarrier
	*ib = vk.ImageMemoryBarrier{SType: vc.StructureTypeImageMemoryBarrier, Image: vk.Image(color.Image.Handle),
		SrcQueueFamilyIndex: vc.QueueFamilyIgnored, DstQueueFamilyIndex: vc.QueueFamilyIgnored,
		SubresourceRange: vk.ImageSubresourceRange{AspectMask: vk.ImageAspectFlags(vc.ImageAspectColorBit), LevelCount: 1, LayerCount: 1},
		OldLayout:        vc.ImageLayoutShaderReadOnlyOptimal, NewLayout: vc.ImageLayoutTransferDstOptimal,
		SrcAccessMask: vk.AccessFlags(vc.AccessShaderReadBit), DstAccessMask: vk.AccessFlags(vc.AccessTransferWriteBit)}
	e.barrier.SrcAccessMask = vk.AccessFlags(vc.AccessShaderWriteBit)
	e.barrier.DstAccessMask = vk.AccessFlags(vc.AccessTransferReadBit)
	vk.CmdPipelineBarrier(cmd, trace, transfer, 0, 1, &e.barrier, 0, nil, 1, ib)
	e.region = vk.BufferImageCopy{
		ImageSubresource: vk.ImageSubresourceLayers{AspectMask: vk.ImageAspectFlags(vc.ImageAspectColorBit), LayerCount: 1},
		ImageExtent:      vk.Extent3D{Width: w, Height: h, Depth: 1},
	}
	vk.CmdCopyBufferToImage(cmd, e.buffers[0].Buffer, ib.Image, ib.NewLayout, 1, &e.region)
	ib.OldLayout, ib.NewLayout = ib.NewLayout, ib.OldLayout
	ib.SrcAccessMask, ib.DstAccessMask = ib.DstAccessMask, ib.SrcAccessMask
	vk.CmdPipelineBarrier(cmd, transfer, compute|vk.PipelineStageFlags(vc.PipelineStageFragmentShaderBit), 0, 0, nil, 0, nil, 1, ib)
	return nil
}
