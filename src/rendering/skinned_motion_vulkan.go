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

func skinnedMotionSize(draws []skinnedMotionDraw, positions int, limit uint32) int {
	size := uint64(len(draws))*uint64(jointHeaderSize+mat4Size) + uint64(positions)*jointHeaderSize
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
// Headers address the two world-space palettes and optional mesh-local
// positions in vec4 units. Matching palettes always have the same size.
func packSkinnedMotion(dst []byte, draws []skinnedMotionDraw, previousVP matrix.Mat4, deform *deformMotionFrame) {
	headers := len(draws) * jointHeaderSize
	points := len(dst) - deform.count*jointHeaderSize
	matrices := unsafe.Slice((*gpuMat4)(unsafe.Pointer(&dst[headers])), (points-headers)/mat4Size)
	at := len(draws)
	for i := range draws {
		d := &draws[i]
		matrices[i] = packMat4(previousVP)
		if d.fresh {
			matrices[i] = gpuMat4{}
		}
		count := uint32(len(d.current))
		if d.unskinned {
			count = math.MaxUint32
		}
		current := uint32((headers + at*mat4Size) / jointHeaderSize)
		at += packMatrices(matrices[at:], d.current)
		var previous, position uint32
		if !d.fresh {
			previous = uint32((headers + at*mat4Size) / jointHeaderSize)
			at += packMatrices(matrices[at:], d.previous)
			if d.positionOffset != 0 {
				position = uint32(points/jointHeaderSize + d.positionOffset - 1)
			}
		}
		header := dst[i*jointHeaderSize:]
		binary.NativeEndian.PutUint32(header, current)
		binary.NativeEndian.PutUint32(header[4:], count)
		binary.NativeEndian.PutUint32(header[8:], previous)
		binary.NativeEndian.PutUint32(header[12:], position)
	}
	for _, mesh := range deform.upload {
		vertices := unsafe.Slice((*[4]float32)(unsafe.Pointer(&dst[points])), len(mesh))
		for i, p := range mesh {
			vertices[i] = [4]float32{float32(p[0]), float32(p[1]), float32(p[2]), 1}
		}
		points += len(mesh) * jointHeaderSize
	}
}

func (t *gpuTemporal) uploadSkinnedMotion(g *GPUDevice, mat *Material) *geometryBlock {
	draws := t.rigid.skin.draws
	size := skinnedMotionSize(draws, t.rigid.deform.count, g.PhysicalDevice.Properties.Limits.MaxStorageBufferRange)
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
	packSkinnedMotion(slot.mapped[:size], draws, t.push.previous, &t.rigid.deform)
	s.set = vk.DescriptorSet(s.sets[g.Painter.currentFrame].Handle)
	s.info[0] = bufferInfo(vk.Buffer(slot.buffer.Handle), vk.DeviceSize(size))
	s.write = prepareSetWriteBuffer(s.set, s.info[:], jointBinding, vc.DescriptorTypeStorageBuffer)
	vk.UpdateDescriptorSets(vk.Device(g.LogicalDevice.Handle), 1, &s.write, 0, nil)
	return slot
}
