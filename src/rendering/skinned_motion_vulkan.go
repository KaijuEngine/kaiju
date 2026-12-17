package rendering

import (
	"encoding/binary"
	"math"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

type skinnedMotionGPU struct {
	slots [maxFramesInFlight]*geometryBlock
	pool  gpu_types.DescriptorPool
	sets  [maxFramesInFlight]gpu_types.DescriptorSet
	set   vk.DescriptorSet
	info  [1]vk.DescriptorBufferInfo
	write vk.WriteDescriptorSet
}

func skinnedMotionSize(draws []skinnedMotionDraw, limit uint32) int {
	size := uint64(len(draws)) * uint64(jointHeaderSize+mat4Size)
	for i := range draws {
		d := &draws[i]
		size += (uint64(len(d.current)) + uint64(len(d.previous))) * uint64(mat4Size)
	}
	if size > uint64(limit) || size > math.MaxInt {
		return 0
	}
	return int(size)
}

// One buffer backs both binding 4 and the previousVP instance attributes.
// Each uvec4 holds two (vec4 offset, joint count) pairs. The matrices
// following the headers start with the instance attributes, then poses.
func packSkinnedMotion(dst []byte, draws []skinnedMotionDraw, previousVP matrix.Mat4) {
	headers := len(draws) * jointHeaderSize
	matrices := unsafe.Slice((*matrix.Mat4)(unsafe.Pointer(&dst[headers])), (len(dst)-headers)/mat4Size)
	at := len(draws)
	for i := range draws {
		d := &draws[i]
		matrices[i] = previousVP
		if d.fresh {
			matrices[i] = matrix.Mat4{}
		}
		header := dst[i*jointHeaderSize:]
		for _, pose := range [2][]matrix.Mat4{d.current, d.previous} {
			binary.NativeEndian.PutUint32(header, uint32((headers+at*mat4Size)/jointHeaderSize))
			binary.NativeEndian.PutUint32(header[4:], uint32(len(pose)))
			at += copy(matrices[at:], pose)
			header = header[8:]
		}
	}
}

func (t *gpuTemporal) uploadSkinnedMotion(g *GPUDevice, mat *Material) *geometryBlock {
	draws := t.rigid.skin.draws
	size := skinnedMotionSize(draws, g.PhysicalDevice.Properties.Limits.MaxStorageBufferRange)
	if size == 0 {
		return nil
	}
	s := &t.skin
	if !s.pool.IsValid() {
		sets, pool, err := g.createDescriptorSet(mat.Shader.RenderId.descriptorSetLayout, 0)
		if err != nil {
			return nil
		}
		s.sets, s.pool = sets, pool
	}
	slot := g.motionUpload(&s.slots, size, gpu_types.BufferUsageVertexBufferBit|gpu_types.BufferUsageStorageBufferBit)
	if slot == nil {
		return nil
	}
	packSkinnedMotion(slot.mapped[:size], draws, t.push.previous)
	s.set = vk.DescriptorSet(s.sets[g.Painter.currentFrame].Handle)
	s.info[0] = bufferInfo(vk.Buffer(slot.buffer.Handle), vk.DeviceSize(size))
	s.write = prepareSetWriteBuffer(s.set, s.info[:], jointBinding, vc.DescriptorTypeStorageBuffer)
	vk.UpdateDescriptorSets(vk.Device(g.LogicalDevice.Handle), 1, &s.write, 0, nil)
	return slot
}
