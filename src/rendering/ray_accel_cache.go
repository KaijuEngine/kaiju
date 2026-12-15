package rendering

import (
	"weak"

	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

// Idle BLAS do not need their source buffers after construction. A weak mesh
// identity prevents this cache from pinning unloaded meshes and their virtual
// geometry. Revision, buffer handles and opacity must still match on reuse.
type rayIdleKey struct {
	mesh              weak.Pointer[Mesh]
	vertices, indices vk.Buffer
	revision          uint64
	masked            bool
}

func (k rayMeshKey) idleKey() rayIdleKey {
	return rayIdleKey{weak.Make(k.mesh), k.vertices, k.indices, k.revision, k.masked}
}

const rayWarmLifetime = 300

// Only immutable structures whose last slot has passed its fence may enter
// this list. It is ordered by retirement, so eviction and reactivation are
// constant time and a frame with no changes never scans the idle set.
type rayWarmCache struct {
	nextCompact         *rayBLAS
	entries             map[rayIdleKey]*rayBLAS
	oldest, newest      *rayBLAS
	frame, bytes, limit uint64
	maxEntries          int
}

func (c *rayWarmCache) configure(g *GPUPhysicalDevice) {
	var props vk.PhysicalDeviceMemoryProperties
	vk.GetPhysicalDeviceMemoryProperties(vk.PhysicalDevice(g.handle), &props)
	var local uint64
	for _, heap := range props.MemoryHeaps[:props.MemoryHeapCount] {
		if heap.Flags&vk.MemoryHeapFlags(vc.MemoryHeapDeviceLocalBit) != 0 {
			local = max(local, uint64(heap.Size))
		}
	}
	c.setBudget(local, g.Properties.Limits.MaxMemoryAllocationCount)
}

func (c *rayWarmCache) setBudget(local uint64, allocations uint32) {
	// Bound both VRAM and the number of independent Vulkan allocations.
	c.limit = min(local/48, 256<<20)
	c.maxEntries = int(min(allocations/8, 512))
}

func (c *rayWarmCache) unlink(b *rayBLAS) {
	if c.nextCompact == b {
		c.nextCompact = b.newer
	}
	if b.older == nil {
		c.oldest = b.newer
	} else {
		b.older.newer = b.newer
	}
	if b.newer == nil {
		c.newest = b.older
	} else {
		b.newer.older = b.older
	}
	delete(c.entries, b.idleKey)
	c.bytes -= uint64(b.structure.backing.allocated)
	b.older, b.newer, b.idleKey = nil, nil, rayIdleKey{}
}

func (c *rayWarmCache) take(k rayMeshKey) *rayBLAS {
	if c.oldest == nil || k.slot != 0 {
		return nil
	}
	b := c.entries[k.idleKey()]
	if b != nil {
		c.unlink(b)
	}
	return b
}

func (c *rayWarmCache) keep(k rayMeshKey, b *rayBLAS) bool {
	size := uint64(b.structure.backing.allocated)
	if k.slot != 0 || !b.built || b.slots != 0 || size == 0 || size > c.limit || c.maxEntries == 0 || k.revision != k.mesh.rayRevision() {
		return false
	}
	if c.entries == nil {
		c.entries = make(map[rayIdleKey]*rayBLAS)
	}
	b.idleKey, b.idleSince = k.idleKey(), c.frame
	c.entries[b.idleKey] = b
	b.older = c.newest
	if c.newest != nil {
		c.newest.newer = b
	} else {
		c.oldest = b
	}
	c.newest = b
	if c.nextCompact == nil && b.compactSize != 0 {
		c.nextCompact = b
	}
	c.bytes += size
	return true
}

func (c *rayWarmCache) evict(device vk.Device) {
	b := c.oldest
	c.unlink(b)
	b.release(device)
}

func (c *rayWarmCache) trim(device vk.Device) {
	for c.oldest != nil && (c.bytes > c.limit || len(c.entries) > c.maxEntries || c.frame-c.oldest.idleSince >= rayWarmLifetime) {
		c.evict(device)
	}
}

func (c *rayWarmCache) flush(device vk.Device) {
	for c.oldest != nil {
		c.evict(device)
	}
}
