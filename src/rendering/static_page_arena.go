package rendering

import (
	"slices"

	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
)

// Suballocate view outputs and fenced headers. A teleport can activate
// thousands of view/section pairs, but only a few new Vulkan allocations.
type staticSlice struct {
	block  *geometryBlock
	offset vk.DeviceSize
	size   int
}

type staticArena struct {
	local, mapped []*geometryBlock
	retiring      [maxFramesInFlight][]staticSlice
	cycle         int
}

func (a *staticArena) reserve(g *GPUDevice, bytes int, mapped bool) staticSlice {
	capacity := 64 << 20
	if mapped {
		capacity = 8 << 20
	}
	return a.reserveBlock(g, bytes, mapped, capacity, &g.static.pages.stats.ArenaBytes)
}

// Static geometry and VFX use the same buffer flags and fence discipline,
// with separate slab sizes, ownership and accounting.
func (a *staticArena) reserveBlock(g *GPUDevice, bytes int, mapped bool, capacity int, allocated *int) staticSlice {
	align := max(64, int(g.PhysicalDevice.Properties.Limits.MinStorageBufferOffsetAlignment))
	size := (bytes + align - 1) & -align
	pool := &a.local
	if mapped {
		pool = &a.mapped
	}
	for _, block := range *pool {
		if offset, ok := block.allocate(size); ok {
			return staticSlice{block, vk.DeviceSize(offset), size}
		}
	}
	capacity = max(size, capacity)
	const usage = staticStreamUsage | gpu_types.BufferUsageTransferDstBit | gpu_types.BufferUsageTransferSrcBit
	var block *geometryBlock
	for {
		if mapped {
			block = newGeometryBlock(g, capacity, usage)
		} else {
			block = allocateGeometryBlock(g, capacity, usage, gpu_types.MemoryPropertyDeviceLocalBit)
		}
		if block != nil {
			break
		}
		if capacity == size {
			return staticSlice{}
		}
		// A full arena block can fail under pressure while the required
		// subrange still fits.
		capacity = size
	}
	*pool = append(*pool, block)
	block.allocate(size)
	*allocated += capacity
	return staticSlice{block, 0, size}
}

func (a *staticArena) retire(s staticSlice) {
	if s.block != nil {
		a.retiring[a.cycle] = append(a.retiring[a.cycle], s)
	}
}

// Called after a slot fence. Keep the same minimum age as bufferTrash,
// including when an output grows while older slots still bind its old range.
func (a *staticArena) advance(g *GPUDevice) {
	a.reclaim(g, &g.static.pages.stats.ArenaBytes)
}

func (a *staticArena) reclaim(g *GPUDevice, allocated *int) {
	a.cycle = (a.cycle + 1) % maxFramesInFlight
	spans := a.retiring[a.cycle]
	// A mass unload can leave thousands of ranges. Any excess stays
	// fenced for another cycle. Keep one spare slab per memory type.
	const maxReclaims = 256
	n := min(maxReclaims, len(spans))
	for _, s := range spans[:n] {
		s.block.release(int(s.offset), s.size)
		b := s.block
		if len(b.free) != 1 || b.free[0].size != b.capacity {
			continue
		}
		pool := &a.local
		if b.mapped != nil {
			pool = &a.mapped
		}
		if len(*pool) > 1 {
			idx := slices.Index(*pool, b)
			*pool = slices.Delete(*pool, idx, idx+1)
			*allocated -= b.capacity
			g.LogicalDevice.retireGeometryBlock(b)
		}
	}
	clear(spans[:n])
	if n == len(spans) {
		a.retiring[a.cycle] = spans[:0]
	} else {
		a.retiring[a.cycle] = spans[n:]
	}
}

func (a *staticArena) destroy(g *GPUDevice) {
	for _, b := range a.local {
		b.destroy(g)
	}
	for _, b := range a.mapped {
		b.destroy(g)
	}
	*a = staticArena{}
}
