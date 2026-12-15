package rendering

import (
	"unsafe"

	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

// Ask for sizes alongside the original static builds. Only copy a structure
// once its last user has retired, so active TLAS addresses never change.
// Keep both work and transient destination memory bounded per submission.
const (
	rayCompactQueries = 512
	rayCompactCopies  = 12
	rayCompactBudget  = 8 << 20
)

type rayCompactCopy struct {
	source  rayStructure
	target  *rayBLAS
	discard bool
}

type rayCompactSlot struct {
	pool    vk.QueryPool
	queries int
	handles [rayCompactQueries]vk.AccelerationStructureKHR
	built   [rayCompactQueries]*rayBLAS
	sizes   [rayCompactQueries]uint64
	count   int
	copies  [rayCompactCopies]rayCompactCopy
}

func (f *rayFrame) querySizes(device vk.Device, cmd vk.CommandBuffer, pending []rayBuild) {
	for i := range pending {
		if !pending[i].compact {
			continue
		}
		if f.compaction == nil {
			f.compaction = new(rayCompactSlot)
		}
		c := f.compaction
		if c.pool == nil {
			info := vk.QueryPoolCreateInfo{SType: vc.StructureTypeQueryPoolCreateInfo, QueryType: vc.QueryTypeAccelerationStructureCompactedSizeKHR, QueryCount: rayCompactQueries}
			var pool vk.QueryPool
			if vk.CreateQueryPool(device, &info, nil, &pool) != vc.Success {
				return
			}
			c.pool = pool
		}
		b := pending[i].blas
		c.handles[c.queries] = b.structure.handle
		c.built[c.queries] = b
		c.queries++
		if c.queries == rayCompactQueries {
			break
		}
	}
	c := f.compaction
	if c == nil || c.queries == 0 {
		return
	}
	n := uint32(c.queries)
	vk.CmdResetQueryPool(cmd, c.pool, 0, n)
	f.sync(cmd, rayBuildStage, rayBuildStage, rayWrite, rayRead)
	vk.CmdWriteAccelerationStructuresPropertiesKHR(cmd, n, &c.handles[0], vc.QueryTypeAccelerationStructureCompactedSizeKHR, c.pool, 0)
}

// A cache eviction can coincide with an outstanding copy. Keep both
// allocations alive until the copying slot has passed its own fence.
func (b *rayBLAS) release(device vk.Device) {
	if b.copying != nil {
		b.copying.discard = true
		return
	}
	b.structure.free(device)
}

func (c *rayCompactSlot) bytes() vk.DeviceSize {
	var n vk.DeviceSize
	for i := range c.count {
		x := &c.copies[i]
		n += x.source.backing.allocated
		if x.discard {
			n += x.target.structure.backing.allocated
		}
	}
	return n
}

func (c *rayCompactSlot) releaseCopies(device vk.Device, q *rayRetirement) {
	for i := range c.count {
		x := &c.copies[i]
		q.structure(device, &x.source)
		x.target.copying = nil
		if x.discard {
			q.structure(device, &x.target.structure)
		}
		*x = rayCompactCopy{}
	}
	c.count = 0
}

func (c *rayCompactSlot) resolve(device vk.Device, q *rayRetirement) {
	c.releaseCopies(device, q)
	if c.queries == 0 {
		return
	}
	// The slot fence already covers these queries. Never wait for a result
	// here; a missing result just leaves the original structure intact.
	if vk.GetQueryPoolResults(device, c.pool, 0, uint32(c.queries), uint(c.queries*8), unsafe.Pointer(&c.sizes[0]), 8, vk.QueryResultFlags(vc.QueryResult64Bit)) == vc.Success {
		for i, b := range c.built[:c.queries] {
			size := vk.DeviceSize(c.sizes[i])
			if size > 0 && size < b.structure.backing.size {
				b.compactSize = size
			}
		}
	}
	clear(c.built[:c.queries])
	c.queries = 0
}

func (c *rayCompactSlot) destroy(device vk.Device) {
	c.releaseCopies(device, nil)
	if c.pool != nil {
		vk.DestroyQueryPool(device, c.pool, nil)
	}
}

func (f *rayFrame) compactIdle(g *GPUDevice, cmd vk.CommandBuffer, w *rayWarmCache) int {
	if f.compaction == nil {
		f.compaction = new(rayCompactSlot)
	}
	c := f.compaction
	device := vk.Device(g.LogicalDevice.Handle)
	remaining := vk.DeviceSize(rayCompactBudget)
	// Limit attempts, too. Driver alignment can erase savings on small meshes.
	for attempts := 0; w.nextCompact != nil && attempts < rayCompactCopies; {
		b := w.nextCompact
		size := b.compactSize
		if size > remaining && c.count > 0 {
			break
		}
		w.nextCompact = b.newer
		b.compactSize = 0
		if size == 0 || size > remaining {
			continue
		}
		attempts++
		var dst rayStructure
		// Optional copies must never evict useful cached geometry.
		if dst.ensureStructure(g, size, vc.AccelerationStructureTypeBottomLevelKHR, false) != nil {
			break
		}
		if dst.backing.allocated >= b.structure.backing.allocated || dst.backing.allocated > remaining {
			dst.free(device)
			continue
		}
		addr := vk.AccelerationStructureDeviceAddressInfoKHR{SType: vc.StructureTypeAccelerationStructureDeviceAddressInfoKHR, AccelerationStructure: dst.handle}
		address := vk.GetAccelerationStructureDeviceAddressKHR(device, &addr)
		if address == 0 {
			dst.free(device)
			continue
		}
		if c.count == 0 {
			f.sync(cmd, rayBuildStage, rayBuildStage, rayWrite, rayRead|rayWrite)
		}
		info := vk.CopyAccelerationStructureInfoKHR{SType: vc.StructureTypeCopyAccelerationStructureInfoKHR, Src: b.structure.handle, Dst: dst.handle, Mode: vc.CopyAccelerationStructureModeCompactKHR}
		vk.CmdCopyAccelerationStructureKHR(cmd, &info)
		x := &c.copies[c.count]
		*x = rayCompactCopy{source: b.structure, target: b}
		b.copying = x
		w.bytes -= uint64(b.structure.backing.allocated - dst.backing.allocated)
		b.structure, b.address = dst, address
		c.count++
		remaining -= dst.backing.allocated
	}
	// A returning instance consumes the new address through the existing
	// AS build-to-build barrier before its next TLAS build.
	return c.count
}
