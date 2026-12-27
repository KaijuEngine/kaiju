/******************************************************************************/
/* vk_buffer_destroyer.go                                                     */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"unsafe"

	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
)

type bufferTrash struct {
	delay         int
	pool          gpu_types.DescriptorPool
	sets          [maxFramesInFlight]gpu_types.DescriptorSet
	buffers       [maxFramesInFlight]gpu_types.Buffer
	memories      [maxFramesInFlight]gpu_types.DeviceMemory
	namedBuffers  [maxFramesInFlight][]gpu_types.Buffer
	namedMemories [maxFramesInFlight][]gpu_types.DeviceMemory
}

// Charge one unit per buffer/memory pair or descriptor batch. At most
// maxFramesInFlight pairs share a ticket, so even a large named buffer list
// can drain across frames without a single unbounded trip through the driver.
const retirementBudget = 64

type bufferRetirement struct {
	submitted uint64
	delay     int
	pool      gpu_types.DescriptorPool
	sets      [maxFramesInFlight]gpu_types.DescriptorSet
	buffers   [maxFramesInFlight]gpu_types.Buffer
	memories  [maxFramesInFlight]gpu_types.DeviceMemory
	mapped    [maxFramesInFlight]bool
	setCount  int
	count     int

	// One-shot release for a group of dependent resources (e.g. framebuffer,
	// depth image and command buffers) after the same fence delay as buffers.
	releaseGroup func()
}

type bufferDestroyer struct {
	device   *GPUDevice
	trash    []bufferRetirement
	head     int
	cycle    uint64
	dbg      *memoryDebugger
	releaser bufferTrashReleaser
}

type bufferTrashReleaser interface {
	FreeDescriptorSets(pool gpu_types.DescriptorPool, sets []gpu_types.DescriptorSet)
	UnmapMemory(memory gpu_types.DeviceMemory)
	DestroyBuffer(buffer gpu_types.Buffer)
	FreeMemory(memory gpu_types.DeviceMemory)
	RemoveDebug(handle unsafe.Pointer)
}

type gpuBufferTrashReleaser struct {
	device *GPUDevice
	dbg    *memoryDebugger
}

func newBufferDestroyer(device *GPUDevice, dbg *memoryDebugger) bufferDestroyer {
	return bufferDestroyer{
		device:   device,
		dbg:      dbg,
		releaser: gpuBufferTrashReleaser{device: device, dbg: dbg},
	}
}

func (b *bufferDestroyer) enqueue(delay int) *bufferRetirement {
	// Reclaim a consumed prefix only when we can amortize the copy. A
	// sustained stream can reuse the queue without shifting on each pop.
	if len(b.trash) == cap(b.trash) && b.head > 0 && b.head*2 >= len(b.trash) {
		n := copy(b.trash, b.trash[b.head:])
		clear(b.trash[n:])
		b.trash = b.trash[:n]
		b.head = 0
	}
	b.trash = append(b.trash, bufferRetirement{submitted: b.cycle, delay: delay})
	return &b.trash[len(b.trash)-1]
}

func (b *bufferDestroyer) addPair(delay int, buffer gpu_types.Buffer, memory gpu_types.DeviceMemory, mapped bool) {
	if !buffer.IsValid() && !memory.IsValid() {
		return
	}
	var r *bufferRetirement
	if len(b.trash) != 0 {
		r = &b.trash[len(b.trash)-1]
	}
	if r == nil || r.submitted != b.cycle || r.delay != delay || r.count == len(r.buffers) {
		r = b.enqueue(delay)
	}
	r.buffers[r.count], r.memories[r.count], r.mapped[r.count] = buffer, memory, mapped
	r.count++
}

// retireGeometryBlock transfers exclusive ownership to the render thread's
// fence queue. Discard all CPU aliases, including readback slices, at the call.
func (ld *GPULogicalDevice) retireGeometryBlock(block *geometryBlock) {
	if block != nil {
		ld.bufferTrash.addPair(maxFramesInFlight, block.buffer, block.memory, block.mapped != nil)
		*block = geometryBlock{}
	}
}

func (b *bufferDestroyer) Add(pd bufferTrash) {
	if pd.pool.IsValid() {
		r := b.enqueue(pd.delay)
		r.pool = pd.pool
		for _, set := range pd.sets {
			if set.IsValid() {
				r.sets[r.setCount] = set
				r.setCount++
			}
		}
	}
	for j := range maxFramesInFlight {
		b.addPair(pd.delay, pd.buffers[j], pd.memories[j], false)
		for k, buffer := range pd.namedBuffers[j] {
			var memory gpu_types.DeviceMemory
			if k < len(pd.namedMemories[j]) {
				memory = pd.namedMemories[j][k]
			}
			b.addPair(pd.delay, buffer, memory, false)
		}
	}
}

// Purge runs after WaitForRender at shutdown, before descriptor pools die.
func (b *bufferDestroyer) Purge() {
	releaser := b.activeReleaser()
	for i := b.head; i < len(b.trash); i++ {
		b.trash[i].release(releaser)
	}
	b.trash = nil
	b.head = 0
}

// Cycle is called only after waiting for the current frame slot's fence.
// Preserve submission order, including descriptor frees before the buffers
// they reference. A backlog delays destruction but never shortens a fence wait.
func (b *bufferDestroyer) Cycle() {
	defer tracing.NewRegion("bufferDestroyer.Cycle").End()
	if len(b.trash) == 0 {
		return
	}
	b.cycle++
	remaining := retirementBudget
	for b.head < len(b.trash) {
		r := &b.trash[b.head]
		cost := r.count
		if r.releaseGroup != nil {
			cost++
		}
		if r.pool.IsValid() {
			cost++
		}
		if b.cycle-r.submitted < uint64(r.delay) || cost > remaining {
			return
		}
		r.release(b.activeReleaser())
		remaining -= cost
		*r = bufferRetirement{}
		b.head++
	}
	b.trash = b.trash[:0]
	b.head = 0
}

func (b *bufferDestroyer) activeReleaser() bufferTrashReleaser {
	if b.releaser != nil {
		return b.releaser
	}
	return gpuBufferTrashReleaser{device: b.device, dbg: b.dbg}
}

func (pd *bufferRetirement) release(releaser bufferTrashReleaser) {
	if pd.releaseGroup != nil {
		pd.releaseGroup()
	}
	if pd.setCount > 0 {
		releaser.FreeDescriptorSets(pd.pool, pd.sets[:pd.setCount])
	}
	for j := range pd.count {
		if pd.mapped[j] && pd.memories[j].IsValid() {
			releaser.UnmapMemory(pd.memories[j])
		}
		if pd.buffers[j].IsValid() {
			releaser.DestroyBuffer(pd.buffers[j])
			releaser.RemoveDebug(pd.buffers[j].Handle)
		}
		if pd.memories[j].IsValid() {
			releaser.FreeMemory(pd.memories[j])
			releaser.RemoveDebug(pd.memories[j].Handle)
		}
	}
}

func validDescriptorSets(sets [maxFramesInFlight]gpu_types.DescriptorSet) []gpu_types.DescriptorSet {
	valid := make([]gpu_types.DescriptorSet, 0, len(sets))
	for i := range sets {
		if sets[i].IsValid() {
			valid = append(valid, sets[i])
		}
	}
	return valid
}

func (r gpuBufferTrashReleaser) FreeDescriptorSets(pool gpu_types.DescriptorPool, sets []gpu_types.DescriptorSet) {
	if r.device == nil || !pool.IsValid() || len(sets) == 0 {
		return
	}
	var vkSets [maxFramesInFlight]vk.DescriptorSet
	for i := range sets {
		vkSets[i] = vk.DescriptorSet(sets[i].Handle)
	}
	vk.FreeDescriptorSets(vk.Device(r.device.LogicalDevice.Handle),
		vk.DescriptorPool(pool.Handle), uint32(len(sets)), &vkSets[0])
}

func (r gpuBufferTrashReleaser) UnmapMemory(memory gpu_types.DeviceMemory) {
	if r.device != nil && memory.IsValid() {
		r.device.UnmapMemory(memory)
	}
}

func (r gpuBufferTrashReleaser) DestroyBuffer(buffer gpu_types.Buffer) {
	if r.device != nil && buffer.IsValid() {
		r.device.DestroyBuffer(buffer)
	}
}

func (r gpuBufferTrashReleaser) FreeMemory(memory gpu_types.DeviceMemory) {
	if r.device != nil && memory.IsValid() {
		r.device.FreeMemory(memory)
	}
}

func (r gpuBufferTrashReleaser) RemoveDebug(handle unsafe.Pointer) {
	if r.dbg != nil && handle != nil {
		r.dbg.remove(handle)
	}
}
