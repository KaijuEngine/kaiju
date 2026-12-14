package rendering

import (
	"errors"
	"unsafe"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
	"kaijuengine.com/rendering/vulkan_const"
	"kaijuengine.com/vfx"
)

// Each view owns a simulation cache. Missing a view for any number of ticks
// is safe: the dispatch can reconstruct every survivor from the captured ring.
// Only the input and visible output need independent fenced frame slots.
type vfxView struct {
	words       []uint32
	capacity    int
	analytical  bool
	state       *geometryBlock
	initialized bool
	frames      [maxFramesInFlight]vfxFrame
	sets        [maxFramesInFlight]gpu_types.DescriptorSet
	pool        gpu_types.DescriptorPool
	command     [5]uint32
	groups      uint32
}

type vfxFrame struct {
	input, output *geometryBlock
	set           vk.DescriptorSet
}

type vfxCompute struct {
	tried   bool
	shader  *Shader
	jobs    []*vfxView
	barrier vk.MemoryBarrier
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
	if unsafe.Sizeof(vfx.Sprite{}) != 64 || !g.PhysicalDevice.FindGraphicsFamiliy().IsCompute ||
		g.PhysicalDevice.Properties.Limits.MaxStorageBufferRange < vfxSpriteOffset+vfx.MaxParticles*64 ||
		g.Painter.caches == nil || !g.Painter.caches.AssetDatabase().Exists(path) {
		return false
	}
	shader := NewShader(ShaderDataCompiled{Name: "VFX simulation", Compute: path, LayoutGroups: []ShaderLayoutGroup{
		{Type: "Compute", Layouts: []ShaderLayout{
			{Binding: 0, Count: 1, Type: "StorageBuffer", Source: "buffer"},
			{Binding: 1, Count: 1, Type: "StorageBuffer", Source: "buffer"},
			{Binding: 2, Count: 1, Type: "StorageBuffer", Source: "buffer"},
		}},
	}})
	if g.CreateShader(shader, g.Painter.caches.AssetDatabase()) != nil || !shader.RenderId.computePipeline.IsValid() {
		g.destroyShaderHandleImpl(shader.RenderId)
		return false
	}
	c.shader = shader
	return true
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
				state.vfx = &vfxView{words: make([]uint32, 0, vfxInputWords(s)), capacity: s.Plan.Capacity, analytical: s.Plan.Analytical}
			}
			var planes []geometry.Plane
			if frustum, ok := spriteFrustum(camera); ok {
				planes = frustum.Planes[:]
			}
			v := state.vfx
			v.words = packVFX(v.words, s, planes)
			f.visibleCount = s.Live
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
		ld.retireGeometryBlock(v.frames[i].output)
	}
	ld.retireGeometryBlock(v.state)
}

func (c *vfxCompute) prepare(g *GPUDevice, v *vfxView, indices uint32, live int) error {
	frame := g.Painter.currentFrame
	f := &v.frames[frame]
	if f.set == nil {
		if err := c.allocate(g, v, frame); err != nil {
			return err
		}
	}
	copy(unsafe.Slice((*uint32)(unsafe.Pointer(unsafe.SliceData(f.input.mapped))), len(v.words)), v.words)
	v.command[0] = indices
	v.groups = uint32((live + vfxWorkgroupSize - 1) / vfxWorkgroupSize)
	c.jobs = append(c.jobs, v)
	return nil
}

func (c *vfxCompute) allocate(g *GPUDevice, v *vfxView, frame int) error {
	const storage = gpu_types.BufferUsageStorageBufferBit
	const writable = storage | gpu_types.BufferUsageTransferDstBit
	if !v.pool.IsValid() {
		sets, pool, err := g.createDescriptorSet(c.shader.RenderId.descriptorSetLayout, 0)
		if err != nil {
			return err
		}
		v.sets, v.pool = sets, pool
	}
	if !v.sets[frame].IsValid() {
		return errors.New("missing compute descriptor set")
	}
	if v.state == nil {
		slots := v.capacity
		// Binding 2 is declared but never accessed by the analytical branch.
		if v.analytical {
			slots = 1
		}
		v.state = allocateGeometryBlock(g, slots*vfxStateStride, writable, gpu_types.MemoryPropertyDeviceLocalBit)
		if v.state == nil {
			return errors.New("VFX simulation storage unavailable")
		}
	}
	f := &v.frames[frame]
	if f.input == nil {
		f.input = newGeometryBlock(g, cap(v.words)*4, storage)
		if f.input == nil {
			return errors.New("VFX tick upload unavailable")
		}
	}
	n := vfxSpriteOffset + v.capacity*int(unsafe.Sizeof(vfx.Sprite{}))
	f.output = allocateGeometryBlock(g, n, writable|gpu_types.BufferUsageVertexBufferBit|gpu_types.BufferUsageIndirectBufferBit, gpu_types.MemoryPropertyDeviceLocalBit)
	if f.output == nil {
		return errors.New("VFX indirect output unavailable")
	}
	f.set = vk.DescriptorSet(v.sets[frame].Handle)
	batch := &g.Painter.drawScratch.descriptors
	for i, b := range [...]*geometryBlock{f.input, f.output, v.state} {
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
	for _, v := range c.jobs {
		f := &v.frames[frame]
		vk.CmdUpdateBuffer(cmd, vk.Buffer(f.output.buffer.Handle), 0, 20, &v.command[0])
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
	id := &c.shader.RenderId
	vk.CmdBindPipeline(cmd, vulkan_const.PipelineBindPointCompute, vk.Pipeline(id.computePipeline.Handle))
	for _, v := range c.jobs {
		vk.CmdBindDescriptorSets(cmd, vulkan_const.PipelineBindPointCompute, vk.PipelineLayout(id.pipelineLayout.Handle), 0, 1, &v.frames[frame].set, 0, nil)
		vk.CmdDispatch(cmd, v.groups, 1, 1)
	}
	clear(c.jobs)
	c.jobs = c.jobs[:0]
	c.barrier = vk.MemoryBarrier{SType: vulkan_const.StructureTypeMemoryBarrier,
		SrcAccessMask: vk.AccessFlags(vulkan_const.AccessShaderWriteBit | vulkan_const.AccessTransferWriteBit),
		DstAccessMask: vk.AccessFlags(vulkan_const.AccessVertexAttributeReadBit | vulkan_const.AccessIndirectCommandReadBit)}
	vk.CmdPipelineBarrier(cmd, vk.PipelineStageFlags(vulkan_const.PipelineStageComputeShaderBit|vulkan_const.PipelineStageTransferBit),
		vk.PipelineStageFlags(vulkan_const.PipelineStageVertexInputBit|vulkan_const.PipelineStageDrawIndirectBit), 0, 1, &c.barrier, 0, nil, 0, nil)
}
