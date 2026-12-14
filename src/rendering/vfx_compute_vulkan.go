package rendering

import (
	"errors"
	"unsafe"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_enums"
	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
	"kaijuengine.com/rendering/vulkan_const"
	"kaijuengine.com/vfx"
)

// Each view owns a simulation cache. Missing a view for any number of ticks
// is safe: the dispatch can reconstruct every survivor from the captured ring.
// Only the mapped tick inputs need independent fenced frame slots. Output
// stays on the graphics queue, ordered by barriers between successive uses.
type vfxView struct {
	words         []uint32
	capacity      int
	stateSlots    int
	analytical    bool
	procedural    bool
	points        []matrix.Vec4 // immutable across frames and leases
	flock         *vfxFlock
	state, output *geometryBlock
	initialized   bool
	frames        [maxFramesInFlight]vfxFrame
	sets          [maxFramesInFlight]gpu_types.DescriptorSet
	pool          gpu_types.DescriptorPool
	command       [5]uint32
	groups        uint32
}

type vfxFrame struct {
	input *geometryBlock
	set   vk.DescriptorSet
}

type vfxCompute struct {
	tried         bool
	shader        *Shader
	advancedTried bool
	advanced      *Shader
	jobs          []*vfxView
	control       uint32
	barrier       vk.MemoryBarrier
}

func vfxOutputBytes(capacity int) int {
	return vfxSpriteOffset + capacity*int(unsafe.Sizeof(vfx.Sprite{}))
}

func vfxDispatchGroups(n int) uint32 {
	return uint32((n + vfxWorkgroupSize - 1) / vfxWorkgroupSize)
}

// The analytical branch declares binding 2 but never accesses it. Stateful
// particles still use logical serials modulo the full simulation capacity,
// even when a lower draw limit selects a subset of those serials.
func vfxStateSlots(capacity int, analytical bool) int {
	if analytical {
		return 1
	}
	return capacity
}

func (limits *GPUPhysicalDeviceLimits) supportsVFXBuffers(draw, stateSlots, inputWords int, flock bool) bool {
	largest := max(inputWords*4, stateSlots*vfxStateStride, vfxOutputBytes(draw))
	// A draw cap only shrinks the output for a flock. Every neighbor
	// must advance even if the budget omits it from the draw.
	candidates := draw
	if flock {
		candidates = stateSlots - vfxFlockSamples
	}
	return uint64(largest) <= uint64(limits.MaxStorageBufferRange) &&
		vfxDispatchGroups(candidates) <= limits.MaxComputeWorkGroupCount[0]
}

func vfxFitsDevice(limits GPUPhysicalDeviceLimits, p *vfx.Plan, count, minCapacity, maxDrawPerLayer int) bool {
	found := false
	for _, req := range p.GPULayers(count, minCapacity) {
		draw := req.Capacity
		if maxDrawPerLayer > 0 {
			draw = min(draw, maxDrawPerLayer)
		}
		inputWords := vfxLayerWords + req.HistoryCapacity*vfxTickWords + vfxPointWords(req.PointCount)
		slots := vfxStateSlots(req.Capacity, req.Analytical)
		if req.Flock {
			slots += vfxFlockSamples
		}
		if !limits.supportsVFXBuffers(draw, slots, inputWords, req.Flock) {
			return false
		}
		found = true
	}
	return found
}

// SupportsGPUVFXPlan checks the buffers and dispatches of the selected layers
// before reserving a GPU pool. A zero draw limit means full capacity.
func (g *GPUDevice) SupportsGPUVFXPlan(p *vfx.Plan, count, minCapacity, maxDrawPerLayer int) bool {
	if !vfxFitsDevice(g.PhysicalDevice.Properties.Limits, p, count, minCapacity, maxDrawPerLayer) || !g.SupportsGPUVFX() {
		return false
	}
	for _, req := range p.GPULayers(count, minCapacity) {
		if req.Procedural {
			return g.supportsAdvancedVFX()
		}
	}
	return true
}

// SupportsGPUVFX lazily prepares the pipeline on the render thread before
// the host chooses its pool layout. Missing assets or hardware use CPU pools.
func (g *GPUDevice) SupportsGPUVFX() bool {
	c := &g.vfx
	if c.tried {
		return c.shader != nil
	}
	c.tried = true
	const path = "vfx.comp.spv"
	limits := g.PhysicalDevice.Properties.Limits
	if unsafe.Sizeof(vfx.Sprite{}) != 64 || !g.PhysicalDevice.FindGraphicsFamiliy().IsCompute ||
		limits.MaxComputeWorkGroupSize[0] < vfxWorkgroupSize || limits.MaxComputeWorkGroupInvocations < vfxWorkgroupSize ||
		limits.MaxPerStageDescriptorStorageBuffers < 3 || limits.MaxDescriptorSetStorageBuffers < 3 ||
		g.Painter.caches == nil || !g.Painter.caches.AssetDatabase().Exists(path) {
		return false
	}
	c.shader = g.createVFXCompute(path, false)
	return c.shader != nil
}

// Keep the original pipeline small and usable with older asset bundles.
func (g *GPUDevice) supportsAdvancedVFX() bool {
	c := &g.vfx
	if !c.advancedTried {
		c.advancedTried = true
		const path = "vfx_advanced.comp.spv"
		if g.Painter.caches != nil && g.Painter.caches.AssetDatabase().Exists(path) {
			c.advanced = g.createVFXCompute(path, true)
		}
	}
	return c.advanced != nil
}

func (g *GPUDevice) createVFXCompute(path string, advanced bool) *Shader {
	shader := NewShader(ShaderDataCompiled{Name: path, Compute: path, LayoutGroups: []ShaderLayoutGroup{
		{Type: "Compute", Layouts: []ShaderLayout{
			{Binding: 0, Count: 1, Type: "StorageBuffer", Source: "buffer"},
			{Binding: 1, Count: 1, Type: "StorageBuffer", Source: "buffer"},
			{Binding: 2, Count: 1, Type: "StorageBuffer", Source: "buffer"},
		}},
	}})
	if advanced {
		shader.pipelineInfo = &ShaderPipelineDataCompiled{PushConstant: ShaderPipelinePushConstantCompiled{Size: 4, StageFlags: gpu_enums.ShaderStageComputeBit}}
	}
	if g.CreateShader(shader, g.Painter.caches.AssetDatabase()) != nil || !shader.RenderId.computePipeline.IsValid() {
		g.destroyShaderHandleImpl(shader.RenderId)
		return nil
	}
	return shader
}

// The application may step, restart or return this lease as soon as capture
// ends. Never retain a stream, or a slice into its ring, on the render thread.
func (d *DrawInstanceGroup) captureGPUStream(state *DrawInstanceViewState, camera any) {
	f := &state.frameData
	f.visibleCount = 0
	if !d.IsEmpty() {
		b := d.Instances[0].(*SpriteBatch)
		if b.IsDestroyed() {
			d.untrackInstance(b.Base())
			clear(d.Instances)
			d.Instances = d.Instances[:0]
		} else if b.IsInView() && b.GPU.Live > 0 {
			s := b.GPU
			if state.vfx == nil {
				state.vfx = &vfxView{
					words: make([]uint32, 0, vfxLayerWords+s.HistoryCapacity()*vfxTickWords), capacity: b.DrawCapacity(),
					stateSlots: vfxStateSlots(s.Plan.Capacity, s.Plan.Analytical), analytical: s.Plan.Analytical,
					procedural: s.Plan.Procedural, points: s.Plan.Points,
				}
				if s.Plan.Flock {
					state.vfx.flock = newVFXFlock(s.HistoryCapacity())
					state.vfx.stateSlots += vfxFlockSamples
				}
			}
			var planes []geometry.Plane
			if frustum, ok := spriteFrustum(camera); ok {
				planes = frustum.Planes[:]
			}
			v := state.vfx
			v.words = packVFX(v.words, s, planes)
			if v.flock != nil {
				v.flock.capture(s)
			}
			f.visibleCount = b.gpuDrawCount(v.words)
		}
	}
	f.revision++
	f.ready = true
	state.visibleCount, d.visibleCount = f.visibleCount, f.visibleCount
}

func (v *vfxView) destroy(ld *GPULogicalDevice) {
	ld.bufferTrash.Add(bufferTrash{delay: maxFramesInFlight, pool: v.pool, sets: v.sets})
	for i := range v.frames {
		ld.retireGeometryBlock(v.frames[i].input)
	}
	ld.retireGeometryBlock(v.output)
	ld.retireGeometryBlock(v.state)
}

func (c *vfxCompute) prepare(g *GPUDevice, v *vfxView, indices uint32, live int) error {
	if live <= 0 || live > v.capacity {
		return errors.New("VFX dispatch outside reserved output capacity")
	}
	frame := g.Painter.currentFrame
	f := &v.frames[frame]
	if f.set == nil {
		if err := c.allocate(g, v, frame); err != nil {
			return err
		}
	}
	copy(unsafe.Slice((*uint32)(unsafe.Pointer(unsafe.SliceData(f.input.mapped))), len(v.words)), v.words)
	v.command[0] = indices
	v.groups = vfxDispatchGroups(live)
	c.jobs = append(c.jobs, v)
	return nil
}

func (c *vfxCompute) allocate(g *GPUDevice, v *vfxView, frame int) error {
	const storage = gpu_types.BufferUsageStorageBufferBit
	const writable = storage | gpu_types.BufferUsageTransferDstBit
	// SpriteBatch may also be registered directly, bypassing the pool check.
	inputWords := cap(v.words) + vfxPointWords(len(v.points))
	limits := &g.PhysicalDevice.Properties.Limits
	if !limits.supportsVFXBuffers(v.capacity, v.stateSlots, inputWords, v.flock != nil) {
		return errors.New("VFX layer exceeds device storage or dispatch limits")
	}
	if !v.pool.IsValid() {
		shader := c.shader
		if v.procedural {
			if !g.supportsAdvancedVFX() {
				return errors.New("VFX procedural compute shader unavailable")
			}
			shader = c.advanced
		}
		sets, pool, err := g.createDescriptorSet(shader.RenderId.descriptorSetLayout, 0)
		if err != nil {
			return err
		}
		v.sets, v.pool = sets, pool
	}
	if !v.sets[frame].IsValid() {
		return errors.New("missing compute descriptor set")
	}
	if v.state == nil {
		v.state = allocateGeometryBlock(g, v.stateSlots*vfxStateStride, writable, gpu_types.MemoryPropertyDeviceLocalBit)
		if v.state == nil {
			return errors.New("VFX simulation storage unavailable")
		}
	}
	f := &v.frames[frame]
	if f.input == nil {
		f.input = newGeometryBlock(g, inputWords*4, storage)
		if f.input == nil {
			return errors.New("VFX tick upload unavailable")
		}
		// Only the header and tick prefix change after this frame slot's first use.
		packVFXPoints(unsafe.Slice((*uint32)(unsafe.Pointer(unsafe.SliceData(f.input.mapped))), inputWords), v.points)
	}
	if v.output == nil {
		v.output = allocateGeometryBlock(g, vfxOutputBytes(v.capacity), writable|gpu_types.BufferUsageVertexBufferBit|gpu_types.BufferUsageIndirectBufferBit, gpu_types.MemoryPropertyDeviceLocalBit)
		if v.output == nil {
			return errors.New("VFX indirect output unavailable")
		}
	}
	f.set = vk.DescriptorSet(v.sets[frame].Handle)
	batch := &g.Painter.drawScratch.descriptors
	for i, b := range [...]*geometryBlock{f.input, v.output, v.state} {
		batch.addBuffer(f.set, uint32(i), vulkan_const.DescriptorTypeStorageBuffer, bufferInfo(vk.Buffer(b.buffer.Handle), vk.DeviceSize(b.capacity)))
	}
	return nil
}

// Initialize only the command header and new simulation caches. The GPU
// writes the instance count and the matching compact prefix in one dispatch.
// A cross-submission dependency protects persistent state between frames.
func (c *vfxCompute) record(g *GPUDevice, cmd vk.CommandBuffer) {
	defer g.beginGPUTiming(cmd, "vfx_compute").end()
	frame := g.Painter.currentFrame
	// The previous submission can still be fetching the indirect command
	// and vertex attributes. Protect both before rewriting the shared buffer,
	// including when no draw consumed the prior dispatch's writes.
	c.barrier = vk.MemoryBarrier{SType: vulkan_const.StructureTypeMemoryBarrier,
		SrcAccessMask: vk.AccessFlags(vulkan_const.AccessIndirectCommandReadBit | vulkan_const.AccessVertexAttributeReadBit | vulkan_const.AccessTransferWriteBit | vulkan_const.AccessShaderWriteBit),
		DstAccessMask: vk.AccessFlags(vulkan_const.AccessTransferWriteBit | vulkan_const.AccessShaderWriteBit)}
	vk.CmdPipelineBarrier(cmd, vk.PipelineStageFlags(vulkan_const.PipelineStageDrawIndirectBit|vulkan_const.PipelineStageVertexInputBit|vulkan_const.PipelineStageTransferBit|vulkan_const.PipelineStageComputeShaderBit),
		vk.PipelineStageFlags(vulkan_const.PipelineStageTransferBit|vulkan_const.PipelineStageComputeShaderBit), 0, 1, &c.barrier, 0, nil, 0, nil)
	for _, v := range c.jobs {
		vk.CmdUpdateBuffer(cmd, vk.Buffer(v.output.buffer.Handle), 0, 20, &v.command[0])
		if !v.initialized && !v.analytical {
			vk.CmdFillBuffer(cmd, vk.Buffer(v.state.buffer.Handle), 0, vk.DeviceSize(v.state.capacity), 0)
			v.initialized = true
		}
	}
	c.barrier = vk.MemoryBarrier{SType: vulkan_const.StructureTypeMemoryBarrier,
		SrcAccessMask: vk.AccessFlags(vulkan_const.AccessTransferWriteBit | vulkan_const.AccessShaderWriteBit),
		DstAccessMask: vk.AccessFlags(vulkan_const.AccessShaderReadBit | vulkan_const.AccessShaderWriteBit)}
	vk.CmdPipelineBarrier(cmd, vk.PipelineStageFlags(vulkan_const.PipelineStageTransferBit|vulkan_const.PipelineStageComputeShaderBit),
		vk.PipelineStageFlags(vulkan_const.PipelineStageComputeShaderBit), 0, 1, &c.barrier, 0, nil, 0, nil)
	var bound *Shader
	for _, v := range c.jobs {
		shader := c.shader
		if v.procedural {
			shader = c.advanced
		}
		if shader != bound {
			vk.CmdBindPipeline(cmd, vulkan_const.PipelineBindPointCompute, vk.Pipeline(shader.RenderId.computePipeline.Handle))
			bound = shader
		}
		layout := vk.PipelineLayout(shader.RenderId.pipelineLayout.Handle)
		vk.CmdBindDescriptorSets(cmd, vulkan_const.PipelineBindPointCompute, layout, 0, 1, &v.frames[frame].set, 0, nil)
		if v.procedural {
			c.recordProcedural(cmd, layout, v)
		} else {
			vk.CmdDispatch(cmd, v.groups, 1, 1)
		}
	}
	clear(c.jobs)
	c.jobs = c.jobs[:0]
	c.barrier = vk.MemoryBarrier{SType: vulkan_const.StructureTypeMemoryBarrier,
		SrcAccessMask: vk.AccessFlags(vulkan_const.AccessShaderWriteBit | vulkan_const.AccessTransferWriteBit),
		DstAccessMask: vk.AccessFlags(vulkan_const.AccessVertexAttributeReadBit | vulkan_const.AccessIndirectCommandReadBit)}
	vk.CmdPipelineBarrier(cmd, vk.PipelineStageFlags(vulkan_const.PipelineStageComputeShaderBit|vulkan_const.PipelineStageTransferBit),
		vk.PipelineStageFlags(vulkan_const.PipelineStageVertexInputBit|vulkan_const.PipelineStageDrawIndirectBit), 0, 1, &c.barrier, 0, nil, 0, nil)
}
