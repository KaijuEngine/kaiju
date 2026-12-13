package rendering

import (
	"fmt"
	"os"
	"slices"
	"unsafe"

	"kaijuengine.com/rendering/gpu_enums"
	"kaijuengine.com/rendering/gpu_types"
	vg "kaijuengine.com/rendering/virtual_geometry"
	vk "kaijuengine.com/rendering/vulkan"
	"kaijuengine.com/rendering/vulkan_const"
)

// Like Adventure, keep the CPU cut for page requests, verification, debug
// rendering and devices without multi-draw. In shaded views the GPU resolves
// shared parents and emits contiguous indexed runs for each resident page.
const geometryCommandBytes = 2 << 20
const geometryGroupWords = 8
const absentGeometryGroup = ^uint32(0)

type geometryIndirect struct {
	page         *geometryPage
	offset, runs uint32
}

type geometryCommands struct {
	dispatchSet vk.DescriptorSet
	jobOffset   uint32
	barrier     vk.MemoryBarrier
	block       *geometryBlock
	words       []uint32
	jobs        []uint32
	expected    []geometryCheck
}

type geometryCheck struct {
	at      uint32
	command [5]uint32
}

type geometryCompute struct {
	shader        *Shader
	tried, verify bool
	sets          [maxFramesInFlight]gpu_types.DescriptorSet
	frames        [maxFramesInFlight]geometryCommands
	ids           []uint32
	resident      []int
	verified      uint64
}

func (c *geometryCompute) init(g *GPUDevice) {
	c.tried = true
	c.verify = os.Getenv("KAIJU_VERIFY_GEOMETRY") == "1"
	device := &g.PhysicalDevice
	if !device.Features.MultiDrawIndirect || !device.Features.DrawIndirectFirstInstance ||
		!device.FindGraphicsFamiliy().IsCompute || device.Properties.Limits.MaxStorageBufferRange < geometryCommandBytes ||
		device.Properties.Limits.MaxDrawIndirectCount < vg.ClustersPerGroup/2 || g.Painter.caches == nil {
		return
	}
	const path = "virtual_geometry.comp.spv"
	db := g.Painter.caches.AssetDatabase()
	if !db.Exists(path) {
		return
	}
	shader := NewShader(ShaderDataCompiled{Name: "Virtualized Geometry", Compute: path, LayoutGroups: []ShaderLayoutGroup{
		{Type: "Compute", Layouts: []ShaderLayout{{Binding: 0, Count: 1, Type: "StorageBuffer", Source: "buffer"}}},
	}})
	shader.pipelineInfo = &ShaderPipelineDataCompiled{PushConstant: ShaderPipelinePushConstantCompiled{Size: 4, StageFlags: gpu_enums.ShaderStageComputeBit}}
	if g.CreateShader(shader, db) != nil {
		return
	}
	sets, _, err := g.createDescriptorSet(shader.RenderId.descriptorSetLayout, 0)
	if err != nil {
		g.destroyShaderHandleImpl(shader.RenderId)
		return
	}
	c.shader = shader
	c.sets = sets
}

func (c *geometryCompute) destroy(g *GPUDevice) {
	for i := range c.frames {
		if b := c.frames[i].block; b != nil {
			b.destroy(g)
		}
	}
	if c.shader != nil {
		g.destroyShaderHandleImpl(c.shader.RenderId)
	}
}

// The previous writer of this slot has completed. Validation reads coherent
// memory only after its fence, without stalling a live frame for readback.
func (c *geometryCompute) beginFrame(frame int) {
	f := &c.frames[frame]
	if len(f.expected) > 0 {
		for _, check := range f.expected {
			got := f.words[check.at : check.at+5]
			if !slices.Equal(check.command[:], got) {
				panic(fmt.Sprintf("Virtualized Geometry indirect command at %d: got %v, expected %v", check.at, got, check.command))
			}
		}
		c.verified++
	}
	f.expected = f.expected[:0]
	f.words = f.words[:0]
	f.jobs = f.jobs[:0]
}

func (c *geometryCompute) ensureFrame(g *GPUDevice) *geometryCommands {
	if !c.tried {
		c.init(g)
	}
	idx := g.Painter.currentFrame
	if c.shader == nil || !c.sets[idx].IsValid() {
		return nil
	}
	f := &c.frames[idx]
	if f.block == nil {
		f.block = newGeometryBlock(g, geometryCommandBytes, gpu_types.BufferUsageStorageBufferBit|gpu_types.BufferUsageIndirectBufferBit)
		if f.block == nil {
			return nil
		}
		f.words = unsafe.Slice((*uint32)(unsafe.Pointer(&f.block.mapped[0])), geometryCommandBytes/4)[:0]
		info := bufferInfo(vk.Buffer(f.block.buffer.Handle), geometryCommandBytes)
		write := prepareSetWriteBuffer(vk.DescriptorSet(c.sets[idx].Handle), []vk.DescriptorBufferInfo{info}, 0, vulkan_const.DescriptorTypeStorageBuffer)
		vk.UpdateDescriptorSets(vk.Device(g.LogicalDevice.Handle), 1, &write, 0, nil)
	}
	return f
}

func (c *geometryCompute) prepare(g *GPUDevice, s *geometryDrawState, a *virtualMesh, p geometryProjection) {
	if len(s.ranges) == 0 || len(s.ranges) < len(s.models) {
		return
	}
	// Identical cuts already benefit from direct instancing.
	for _, r := range s.ranges {
		if r.instances > 1 {
			return
		}
	}
	f := c.ensureFrame(g)
	if f == nil {
		return
	}
	h := a.h
	c.ids = slices.Grow(c.ids[:0], len(h.Groups))[:len(h.Groups)]
	c.resident = c.resident[:0]
	size := 2
	for i, group := range h.Groups {
		c.ids[i] = absentGeometryGroup
		if !h.Root(i) && a.pages[i].block == nil {
			continue
		}
		c.ids[i] = uint32(len(c.resident)) * geometryGroupWords
		c.resident = append(c.resident, i)
		size += geometryGroupWords + len(h.Parents(i)) + len(group.Clusters)*2 + 5*((len(group.Clusters)+1)/2)
	}
	if len(s.models) > (cap(f.words)-len(f.words)-len(f.jobs))/(size+1) {
		return
	}
	next := 0
	for instance, model := range s.models {
		base := uint32(len(f.words))
		f.jobs = append(f.jobs, base)
		f.words = f.words[:len(f.words)+size]
		w := f.words
		w[base], w[base+1] = uint32(len(c.resident)), uint32(instance)
		table := base + 2
		flag := func(i int) uint32 {
			if i < 0 || c.ids[i] == absentGeometryGroup {
				return absentGeometryGroup
			}
			return table + c.ids[i]
		}
		at := table + uint32(len(c.resident))*geometryGroupWords
		scale := geometryScale(model)
		for _, i := range c.resident {
			group := h.Groups[i]
			page := &a.pages[i]
			parents := h.Parents(i)
			header := flag(i)
			// Each record stores expanded, desired, parents offset/count,
			// clusters offset/count, base index and output offset.
			want := uint32(0)
			if p.want(h, i, model, scale, g.geometry.settings.PixelError) {
				want = 1
			}
			w[header+1], w[header+2], w[header+3] = want, at, uint32(len(parents))
			for _, parent := range parents {
				w[at] = flag(parent)
				at++
			}
			w[header+4], w[header+5], w[header+6] = at, uint32(len(group.Clusters)), page.first
			for _, cluster := range group.Clusters {
				w[at], w[at+1] = flag(cluster.Refined), cluster.Count
				at += 2
			}
			w[header+7] = at
			runs := uint32((len(group.Clusters) + 1) / 2)
			s.indirect = append(s.indirect, geometryIndirect{page, at, runs})
			if c.verify {
				for j := range runs {
					check := geometryCheck{at: at + j*5}
					if next < len(s.ranges) {
						r := s.ranges[next]
						if r.page == page && r.instance == uint32(instance) {
							check.command = [5]uint32{r.count, 1, r.first, 0, r.instance}
							next++
						}
					}
					f.expected = append(f.expected, check)
				}
			}
			at += runs * 5
		}
	}
}

func (c *geometryCompute) record(cmd vk.CommandBuffer, frame int) {
	f := &c.frames[frame]
	if len(f.jobs) == 0 {
		return
	}
	id := &c.shader.RenderId
	layout := vk.PipelineLayout(id.pipelineLayout.Handle)
	f.dispatchSet = vk.DescriptorSet(c.sets[frame].Handle)
	vk.CmdBindPipeline(cmd, vulkan_const.PipelineBindPointCompute, vk.Pipeline(id.computePipeline.Handle))
	vk.CmdBindDescriptorSets(cmd, vulkan_const.PipelineBindPointCompute, layout, 0, 1, &f.dispatchSet, 0, nil)
	f.jobOffset = uint32(len(f.words))
	f.words = append(f.words, f.jobs...)
	vk.CmdPushConstants(cmd, layout, vk.ShaderStageFlags(vulkan_const.ShaderStageComputeBit), 0, 4, unsafe.Pointer(&f.jobOffset))
	vk.CmdDispatch(cmd, uint32(len(f.jobs)), 1, 1)
	f.jobs = f.jobs[:0]
	f.barrier = vk.MemoryBarrier{SType: vulkan_const.StructureTypeMemoryBarrier, SrcAccessMask: vk.AccessFlags(vulkan_const.AccessShaderWriteBit), DstAccessMask: vk.AccessFlags(vulkan_const.AccessIndirectCommandReadBit | vulkan_const.AccessHostReadBit)}
	vk.CmdPipelineBarrier(cmd, vk.PipelineStageFlags(vulkan_const.PipelineStageComputeShaderBit), vk.PipelineStageFlags(vulkan_const.PipelineStageDrawIndirectBit|vulkan_const.PipelineStageHostBit), 0, 1, &f.barrier, 0, nil, 0, nil)
}
