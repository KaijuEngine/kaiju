// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"encoding/binary"
	"errors"
	"math"
	"unsafe"

	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

const chartPublishShader = "chart_publish.comp.spv"

// Indices are one-based, leaving zero for unallocated texels. This initial
// producer only tests immutable input. A dispatch always writes every texel,
// including unallocated space, before the ordinary transfer and sample.
type chartPublication struct {
	indices []uint32
	values  [][4]float32
}

func (p *chartPublication) bytes() int {
	return len(p.indices)*4 + len(p.values)*16
}

func (p *chartPublication) validate(n int, compute bool, limits GPUPhysicalDeviceLimits) error {
	if n <= 0 || n > chartTexelLimit || len(p.indices) != n || len(p.values) == 0 || len(p.values) > n {
		return errors.New("invalid chart publication dimensions")
	}
	if !compute || uint32(n*8+p.bytes()) > limits.MaxStorageBufferRange ||
		limits.MaxComputeWorkGroupInvocations < 64 || limits.MaxComputeWorkGroupSize[0] < 64 ||
		limits.MaxComputeWorkGroupCount[0] < uint32((n+63)/64) {
		return errors.New("chart publication exceeds graphics compute limits")
	}
	for _, index := range p.indices {
		if index > uint32(len(p.values)) {
			return errors.New("chart publication missing source")
		}
	}
	for _, v := range p.values {
		for i, f := range v {
			if !(f >= 0 && f <= 65504) || i == 3 && f > 1 {
				return errors.New("invalid chart publication sample")
			}
		}
	}
	return nil
}

// The caller passes just the input suffix. The uninitialized output prefix
// belongs entirely to the compute shader.
func (p *chartPublication) encode(dst []byte) {
	for _, id := range p.indices {
		binary.LittleEndian.PutUint32(dst, id)
		dst = dst[4:]
	}
	for _, sample := range p.values {
		for _, f := range sample {
			binary.LittleEndian.PutUint32(dst, math.Float32bits(f))
			dst = dst[4:]
		}
	}
}

type chartPublisher struct {
	shader *Shader
	sets   [maxFramesInFlight]gpu_types.DescriptorSet
	pool   gpu_types.DescriptorPool
}

// Called on failure before submission or after the upload fence.
func (p *chartPublisher) release(g *GPUDevice) {
	if p.pool.IsValid() {
		gpuBufferTrashReleaser{device: g}.FreeDescriptorSets(p.pool, validDescriptorSets(p.sets))
	}
	if p.shader != nil {
		g.releaseShaderHandle(p.shader.RenderId)
	}
	*p = chartPublisher{}
}

func (p *chartPublisher) prepare(g *GPUDevice, path string, data *geometryBlock) error {
	if g.Painter.caches == nil {
		return errors.New("chart compute shader unavailable")
	}
	p.shader = newBuiltinComputeShader(path)
	if err := g.CreateShader(p.shader, g.Painter.caches.AssetDatabase()); err != nil {
		return err
	}
	return p.describe(g, data)
}

func (p *chartPublisher) describe(g *GPUDevice, data *geometryBlock) error {
	id := &p.shader.RenderId
	var err error
	p.sets, p.pool, err = g.createDescriptorSet(id.descriptorSetLayout, 0)
	if err != nil {
		return err
	}
	set := vk.DescriptorSet(p.sets[0].Handle)
	info := [1]vk.DescriptorBufferInfo{bufferInfo(vk.Buffer(data.buffer.Handle), vk.DeviceSize(data.capacity))}
	write := prepareSetWriteBuffer(set, info[:], 0, vc.DescriptorTypeStorageBuffer)
	vk.UpdateDescriptorSets(vk.Device(g.LogicalDevice.Handle), 1, &write, 0, nil)
	return nil
}

func (p *chartPublisher) bind(cmd vk.CommandBuffer) vk.PipelineLayout {
	id := &p.shader.RenderId
	set := vk.DescriptorSet(p.sets[0].Handle)
	layout := vk.PipelineLayout(id.pipelineLayout.Handle)
	vk.CmdBindPipeline(cmd, vc.PipelineBindPointCompute, vk.Pipeline(id.computePipeline.Handle))
	vk.CmdBindDescriptorSets(cmd, vc.PipelineBindPointCompute, layout, 0, 1, &set, 0, nil)
	return layout
}

func (p *chartPublisher) record(g *GPUDevice, cmd vk.CommandBuffer, data *geometryBlock, count uint32) error {
	if err := p.prepare(g, chartPublishShader, data); err != nil {
		return err
	}
	layout := p.bind(cmd)
	vk.CmdPushConstants(cmd, layout, vk.ShaderStageFlags(vc.ShaderStageComputeBit), 0, 4, unsafe.Pointer(&count))
	vk.CmdDispatch(cmd, (count+63)/64, 1, 1)
	barrier := vk.MemoryBarrier{SType: vc.StructureTypeMemoryBarrier, SrcAccessMask: vk.AccessFlags(vc.AccessShaderWriteBit), DstAccessMask: vk.AccessFlags(vc.AccessTransferReadBit)}
	vk.CmdPipelineBarrier(cmd, vk.PipelineStageFlags(vc.PipelineStageComputeShaderBit), vk.PipelineStageFlags(vc.PipelineStageTransferBit), 0, 1, &barrier, 0, nil, 0, nil)
	return nil
}
