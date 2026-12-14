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

// Captures are view-specific. Device-local state, motion tables and the
// indirect output are shared by all cameras drawing this group.
type vfxView struct {
	*vfxStorage
	round      uint64
	words      []uint32
	capacity   int
	stateSlots int
	analytical bool
	kernel     vfxKernel
	batch      *vfxBatch
	points     []matrix.Vec4 // immutable across frames and leases
	schedule   []uint32      // immutable event topology, uploaded once
	flock      *vfxFlock
	frames     [maxFramesInFlight]vfxFrame
	sets       [maxFramesInFlight]gpu_types.DescriptorSet
	pool       gpu_types.DescriptorPool
	command    [5]uint32
	groups     uint32
}

type vfxFrame struct {
	input *geometryBlock
	set   vk.DescriptorSet
}

type vfxCompute struct {
	depth   vk.ImageMemoryBarrier
	tried   [vfxKernelCount]bool
	shaders [vfxKernelCount]*Shader
	jobs    []*vfxView
	control uint32
	barrier vk.MemoryBarrier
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
		draw := req.Capacity * max(1, req.RibbonSegments)
		if maxDrawPerLayer > 0 {
			draw = min(draw, maxDrawPerLayer)
		}
		inputWords := vfxLayerWords + (req.HistoryCapacity+req.EventTicks)*vfxTickWords + vfxPointWords(req.PointCount) + req.ScheduleWords
		slots := vfxStateSlots(req.Capacity, req.Analytical)
		if req.Batched {
			inputWords = vfxBatchWords(count, req.HistoryCapacity)
			draw *= count
			slots = vfxStateSlots(req.Capacity*count, req.Analytical)
			if uint32(count) > limits.MaxComputeWorkGroupCount[1] {
				return false
			}
		}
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
		if req.ScheduleWords > 0 && g.vfxPipeline(vfxSchedule) == nil {
			return false
		}
		if req.Collision.Shape == "depth" && g.vfxDepthTexture() == nil {
			return false
		}
		if g.vfxPipeline(vfxKernelFor(req)) == nil {
			return false
		}
	}
	return true
}

type vfxKernel uint8

const (
	vfxBase vfxKernel = iota
	vfxAdvanced
	vfxVariable
	vfxPooled
	vfxPooledVariable
	vfxRibbon
	vfxEvent
	vfxCollision
	vfxDepth
	vfxSchedule
	vfxKernelCount
)

var vfxModules = [vfxKernelCount]string{
	vfxBase:           "vfx.comp.spv",
	vfxAdvanced:       "vfx_advanced.comp.spv",
	vfxVariable:       "vfx_variable.comp.spv",
	vfxPooled:         "vfx_pool.comp.spv",
	vfxPooledVariable: "vfx_pool_variable.comp.spv",
	vfxRibbon:         "vfx_ribbon.comp.spv",
	vfxEvent:          "vfx_event.comp.spv",
	vfxCollision:      "vfx_collision.comp.spv",
	vfxDepth:          "vfx_depth.comp.spv",
	vfxSchedule:       "vfx_schedule.comp.spv",
}

func vfxKernelFor(r vfx.GPURequirements) vfxKernel {
	switch {
	case r.Collision.Shape == "depth":
		return vfxDepth
	case r.Collision.Shape != "":
		return vfxCollision
	case r.Event:
		return vfxEvent
	case r.Batched && r.Variable:
		return vfxPooledVariable
	case r.Batched:
		return vfxPooled
	case r.RibbonSegments != 0:
		return vfxRibbon
	case r.Variable:
		return vfxVariable
	case r.Procedural:
		return vfxAdvanced
	default:
		return vfxBase
	}
}

func (k vfxKernel) pushed() bool {
	return k == vfxAdvanced || k == vfxVariable || k == vfxCollision || k == vfxDepth
}

func (g *GPUDevice) vfxPipeline(k vfxKernel) *Shader {
	c := &g.vfx
	if !c.tried[k] {
		c.tried[k] = true
		path := vfxModules[k]
		if g.Painter.caches != nil && g.Painter.caches.AssetDatabase().Exists(path) {
			c.shaders[k] = g.createVFXCompute(path, k)
		}
	}
	return c.shaders[k]
}

// SupportsGPUVFX lazily prepares the pipeline on the render thread before
// the host chooses its pool layout. Missing assets or hardware use CPU pools.
func (g *GPUDevice) SupportsGPUVFX() bool {
	limits := g.PhysicalDevice.Properties.Limits
	return unsafe.Sizeof(vfx.Sprite{}) == 64 && g.PhysicalDevice.FindGraphicsFamiliy().IsCompute &&
		limits.MaxComputeWorkGroupSize[0] >= vfxWorkgroupSize && limits.MaxComputeWorkGroupInvocations >= vfxWorkgroupSize &&
		limits.MaxPerStageDescriptorStorageBuffers >= 3 && limits.MaxDescriptorSetStorageBuffers >= 3 &&
		g.vfxPipeline(vfxBase) != nil
}

func (g *GPUDevice) createVFXCompute(path string, k vfxKernel) *Shader {
	layouts := []ShaderLayout{
		{Binding: 0, Count: 1, Type: "StorageBuffer", Source: "buffer"},
		{Binding: 1, Count: 1, Type: "StorageBuffer", Source: "buffer"},
		{Binding: 2, Count: 1, Type: "StorageBuffer", Source: "buffer"},
	}
	if k == vfxDepth {
		layouts = append(layouts, ShaderLayout{Binding: 3, Count: 1, Type: "sampler2D"})
	}
	shader := NewShader(ShaderDataCompiled{Name: path, Compute: path, LayoutGroups: []ShaderLayoutGroup{{Type: "Compute", Layouts: layouts}}})
	if k.pushed() {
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
		switch {
		case b.IsDestroyed():
			d.untrackInstance(b.Base())
			clear(d.Instances)
			d.Instances = d.Instances[:0]
		case len(b.Pooled) > 0:
			f.visibleCount = b.capturePool(state, camera)
			if state.vfx != nil {
				d.shareVFXStorage(state.vfx)
			}
		case b.IsInView() && b.GPU.Live > 0:
			s := b.GPU
			var planes []geometry.Plane
			if frustum, ok := spriteFrustum(camera); ok {
				planes = frustum.Planes[:]
				var bounds vfxCullBounds
				if bounds.outside(s, planes) {
					break
				}
			}
			if state.vfx == nil {
				state.vfx = &vfxView{
					words:      make([]uint32, 0, vfxLayerWords+(s.HistoryCapacity()+s.EventTicks())*vfxTickWords),
					capacity:   b.DrawCapacity(),
					stateSlots: vfxStateSlots(s.Plan.Capacity, s.Plan.Analytical),
					analytical: s.Plan.Analytical,
					points:     s.Plan.Points,
					schedule:   s.Plan.Schedule,
					kernel: vfxKernelFor(vfx.GPURequirements{
						Collision: s.Plan.Collision,
						Event:     s.Plan.Event, Variable: s.Plan.Variable,
						Procedural: s.Plan.Procedural, RibbonSegments: s.Plan.RibbonSegments,
					}),
				}
				if s.Plan.Flock {
					state.vfx.flock = newVFXFlock(s.HistoryCapacity())
					state.vfx.stateSlots += vfxFlockSamples
				}
			}
			v := state.vfx
			d.shareVFXStorage(v)
			v.words = packVFX(v.words, s, planes)
			if v.flock != nil {
				v.flock.capture(s)
			}
			proj := b.coverageProjection(camera)
			f.visibleCount = b.gpuDrawCount(v.words, &proj)
		}
	}
	f.revision++
	f.ready = true
	state.visibleCount, d.visibleCount = f.visibleCount, f.visibleCount
}

func (v *vfxView) destroy(ld *GPULogicalDevice) {
	if v.pool.IsValid() {
		ld.bufferTrash.Add(bufferTrash{delay: maxFramesInFlight, pool: v.pool, sets: v.sets})
	}
	for i := range v.frames {
		ld.retireGeometryBlock(v.frames[i].input)
	}
	if v.last == v {
		v.last = nil
	}
	v.refs--
	if v.refs == 0 {
		ld.retireVFX(v.output)
		ld.retireVFX(v.state)
		ld.retireGeometryBlock(v.table)
	}
	v.vfxStorage = nil
}

func (c *vfxCompute) prepare(g *GPUDevice, v *vfxView, indices uint32, live int, view RenderViewFrame) error {
	if live <= 0 || live > v.capacity {
		return errors.New("VFX dispatch outside reserved output capacity")
	}
	if v.reuseOutput(indices) {
		return nil
	}
	frame := g.Painter.currentFrame
	f := &v.frames[frame]
	if f.set == nil {
		if err := c.allocate(g, v, frame); err != nil {
			return err
		}
	}
	if v.kernel == vfxDepth {
		if err := c.bindVFXDepth(g, view, f.set, v.words); err != nil {
			return err
		}
	}
	if f.input != nil {
		copy(unsafe.Slice((*uint32)(unsafe.Pointer(unsafe.SliceData(f.input.mapped))), len(v.words)), v.words)
	}
	v.command[0] = indices
	v.groups = vfxDispatchGroups(live)
	c.jobs = append(c.jobs, v)
	return nil
}

func (c *vfxCompute) allocate(g *GPUDevice, v *vfxView, frame int) error {
	const storage = gpu_types.BufferUsageStorageBufferBit
	const writable = storage | gpu_types.BufferUsageTransferDstBit
	// SpriteBatch may also be registered directly, bypassing the pool check.
	inputWords := cap(v.words) + vfxPointWords(len(v.points)) + len(v.schedule)
	limits := &g.PhysicalDevice.Properties.Limits
	if !limits.supportsVFXBuffers(v.capacity, v.stateSlots, inputWords, v.flock != nil) {
		return errors.New("VFX layer exceeds device storage or dispatch limits")
	}
	if !v.pool.IsValid() {
		shader := g.vfxPipeline(v.kernel)
		if shader == nil {
			return errors.New("VFX compute shader unavailable")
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
	arena := &g.LogicalDevice.vfxArena
	if v.state.block == nil {
		v.state = arena.reserve(g, v.stateSlots*vfxStateStride)
		if v.state.block == nil {
			return errors.New("VFX simulation storage unavailable")
		}
	}
	f := &v.frames[frame]
	input := f.input
	if len(v.schedule) != 0 && g.vfxPipeline(vfxSchedule) == nil {
		return errors.New("VFX event scheduler unavailable")
	}
	if len(v.points) != 0 || len(v.schedule) != 0 {
		if v.table == nil {
			v.table = allocateGeometryBlock(g, inputWords*4, writable, gpu_types.MemoryPropertyDeviceLocalBit)
		}
		input = v.table
	} else if f.input == nil {
		f.input = newGeometryBlock(g, inputWords*4, storage)
		input = f.input
	}
	if input == nil {
		return errors.New("VFX tick upload unavailable")
	}
	if v.output.block == nil {
		v.output = arena.reserve(g, vfxOutputBytes(v.capacity))
		if v.output.block == nil {
			return errors.New("VFX indirect output unavailable")
		}
	}
	f.set = vk.DescriptorSet(v.sets[frame].Handle)
	batch := &g.Painter.drawScratch.descriptors
	for i, info := range [...]vk.DescriptorBufferInfo{
		bufferInfo(vk.Buffer(input.buffer.Handle), vk.DeviceSize(input.capacity)),
		vfxBufferInfo(v.output, vfxOutputBytes(v.capacity)),
		vfxBufferInfo(v.state, v.stateSlots*vfxStateStride),
	} {
		batch.addBuffer(f.set, uint32(i), vulkan_const.DescriptorTypeStorageBuffer, info)
	}
	return nil
}

// Initialize the command header and any new simulation caches. Procedural
// tables also update their dynamic prefix here. Cross-submission barriers
// protect device-local storage between views and frames.
func (c *vfxCompute) record(g *GPUDevice, cmd vk.CommandBuffer) {
	defer g.beginGPUTiming(cmd, "vfx_compute").end()
	frame := g.Painter.currentFrame
	// The previous submission can still be fetching the indirect command
	// and vertex attributes, or reading a procedural layer's tick prefix.
	// Protect all three before overwriting shared buffers.
	c.barrier = vk.MemoryBarrier{SType: vulkan_const.StructureTypeMemoryBarrier,
		SrcAccessMask: vk.AccessFlags(vulkan_const.AccessIndirectCommandReadBit | vulkan_const.AccessVertexAttributeReadBit | vulkan_const.AccessTransferWriteBit | vulkan_const.AccessShaderReadBit | vulkan_const.AccessShaderWriteBit),
		DstAccessMask: vk.AccessFlags(vulkan_const.AccessTransferWriteBit | vulkan_const.AccessShaderWriteBit)}
	vk.CmdPipelineBarrier(cmd, vk.PipelineStageFlags(vulkan_const.PipelineStageDrawIndirectBit|vulkan_const.PipelineStageVertexInputBit|vulkan_const.PipelineStageTransferBit|vulkan_const.PipelineStageComputeShaderBit),
		vk.PipelineStageFlags(vulkan_const.PipelineStageTransferBit|vulkan_const.PipelineStageComputeShaderBit), 0, 1, &c.barrier, 0, nil, 0, nil)
	for _, v := range c.jobs {
		vk.CmdUpdateBuffer(cmd, vk.Buffer(v.output.block.buffer.Handle), v.output.offset, 20, &v.command[0])
		if v.table != nil {
			v.tableUpdates(func(offset int, data []uint32) {
				vk.CmdUpdateBuffer(cmd, vk.Buffer(v.table.buffer.Handle), vk.DeviceSize(offset*4), vk.DeviceSize(len(data)*4), &data[0])
			})
		}
		if !v.initialized && !v.analytical {
			vk.CmdFillBuffer(cmd, vk.Buffer(v.state.block.buffer.Handle), v.state.offset, vk.DeviceSize(v.stateSlots*vfxStateStride), 0)
		}
		v.initialized = true
	}
	c.barrier = vk.MemoryBarrier{SType: vulkan_const.StructureTypeMemoryBarrier,
		SrcAccessMask: vk.AccessFlags(vulkan_const.AccessTransferWriteBit | vulkan_const.AccessShaderWriteBit),
		DstAccessMask: vk.AccessFlags(vulkan_const.AccessShaderReadBit | vulkan_const.AccessShaderWriteBit)}
	vk.CmdPipelineBarrier(cmd, vk.PipelineStageFlags(vulkan_const.PipelineStageTransferBit|vulkan_const.PipelineStageComputeShaderBit),
		vk.PipelineStageFlags(vulkan_const.PipelineStageComputeShaderBit), 0, 1, &c.barrier, 0, nil, 0, nil)
	var bound *Shader
	// All resident graphs share one dependency. The schedule pass fills
	// binding 0's birth directories and the dispatch command in binding
	// 1's padding, so no work count has to round-trip to the host.
	var scheduler *Shader
	for _, v := range c.jobs {
		if len(v.schedule) == 0 {
			continue
		}
		if scheduler == nil {
			scheduler = g.vfxPipeline(vfxSchedule)
			vk.CmdBindPipeline(cmd, vulkan_const.PipelineBindPointCompute, vk.Pipeline(scheduler.RenderId.computePipeline.Handle))
		}
		layout := vk.PipelineLayout(scheduler.RenderId.pipelineLayout.Handle)
		vk.CmdBindDescriptorSets(cmd, vulkan_const.PipelineBindPointCompute, layout, 0, 1, &v.frames[frame].set, 0, nil)
		vk.CmdDispatch(cmd, 1, 1, 1)
	}
	if scheduler != nil {
		c.barrier = vk.MemoryBarrier{SType: vulkan_const.StructureTypeMemoryBarrier,
			SrcAccessMask: vk.AccessFlags(vulkan_const.AccessShaderWriteBit),
			DstAccessMask: vk.AccessFlags(vulkan_const.AccessShaderReadBit | vulkan_const.AccessIndirectCommandReadBit)}
		vk.CmdPipelineBarrier(cmd, vk.PipelineStageFlags(vulkan_const.PipelineStageComputeShaderBit),
			vk.PipelineStageFlags(vulkan_const.PipelineStageComputeShaderBit|vulkan_const.PipelineStageDrawIndirectBit), 0, 1, &c.barrier, 0, nil, 0, nil)
	}
	if c.depth.Image != nil {
		c.transitionDepth(cmd, true)
	}
	for _, v := range c.jobs {
		shader := g.vfxPipeline(v.kernel)
		if shader != bound {
			vk.CmdBindPipeline(cmd, vulkan_const.PipelineBindPointCompute, vk.Pipeline(shader.RenderId.computePipeline.Handle))
			bound = shader
		}
		layout := vk.PipelineLayout(shader.RenderId.pipelineLayout.Handle)
		vk.CmdBindDescriptorSets(cmd, vulkan_const.PipelineBindPointCompute, layout, 0, 1, &v.frames[frame].set, 0, nil)
		if v.batch != nil {
			vk.CmdDispatch(cmd, v.batch.x, v.batch.y, 1)
		} else if len(v.schedule) != 0 {
			vk.CmdDispatchIndirect(cmd, vk.Buffer(v.output.block.buffer.Handle), v.output.offset+20)
		} else if v.kernel.pushed() {
			// Earlier cameras may have advanced the entire flock since
			// capture. Replay only the ticks this group has yet to submit.
			if f := v.flock; f != nil {
				f.lastTick, f.lastGeneration = v.flockTick, v.flockGeneration
			}
			c.recordProcedural(cmd, layout, v)
			if f := v.flock; f != nil {
				v.flockTick, v.flockGeneration = f.lastTick, f.lastGeneration
			}
		} else {
			vk.CmdDispatch(cmd, v.groups, 1, 1)
		}
		v.last = v
	}
	if c.depth.Image != nil {
		c.transitionDepth(cmd, false)
		c.depth.Image = nil
	}
	clear(c.jobs)
	c.jobs = c.jobs[:0]
	c.barrier = vk.MemoryBarrier{SType: vulkan_const.StructureTypeMemoryBarrier,
		SrcAccessMask: vk.AccessFlags(vulkan_const.AccessShaderWriteBit | vulkan_const.AccessTransferWriteBit),
		DstAccessMask: vk.AccessFlags(vulkan_const.AccessVertexAttributeReadBit | vulkan_const.AccessIndirectCommandReadBit)}
	vk.CmdPipelineBarrier(cmd, vk.PipelineStageFlags(vulkan_const.PipelineStageComputeShaderBit|vulkan_const.PipelineStageTransferBit),
		vk.PipelineStageFlags(vulkan_const.PipelineStageVertexInputBit|vulkan_const.PipelineStageDrawIndirectBit), 0, 1, &c.barrier, 0, nil, 0, nil)
}
