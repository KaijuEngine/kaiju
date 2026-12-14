package rendering

import (
	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
)

// A device-wide arena amortizes small state and indirect buffers across
// unrelated effects. Large buffers go directly to the retirement queue so
// stopping a single large scene never leaves a giant spare slab behind.
type vfxArena struct {
	blocks staticArena
	bytes  int
}

const vfxSlabBytes = 2 << 20

func (a *vfxArena) reserve(g *GPUDevice, bytes int) staticSlice {
	if bytes <= vfxSlabBytes/2 {
		return a.blocks.reserveBlock(g, bytes, false, vfxSlabBytes, &a.bytes)
	}
	const usage = staticStreamUsage | gpu_types.BufferUsageTransferDstBit
	block := allocateGeometryBlock(g, bytes, usage, gpu_types.MemoryPropertyDeviceLocalBit)
	// A zero suballocation size identifies a dedicated block.
	return staticSlice{block: block}
}

func (a *vfxArena) advance(g *GPUDevice) {
	if a.bytes != 0 {
		a.blocks.reclaim(g, &a.bytes)
	}
}

func (ld *GPULogicalDevice) retireVFX(s staticSlice) {
	if s.size == 0 {
		ld.retireGeometryBlock(s.block)
	} else {
		ld.vfxArena.blocks.retire(s)
	}
}

// Bind the exact logical range, excluding alignment padding and neighbors.
func vfxBufferInfo(s staticSlice, bytes int) vk.DescriptorBufferInfo {
	return vk.DescriptorBufferInfo{Buffer: vk.Buffer(s.block.buffer.Handle), Offset: s.offset, Range: vk.DeviceSize(bytes)}
}
