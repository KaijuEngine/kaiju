/******************************************************************************/
/* vk_buffer_destroyer_test.go                                                */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"fmt"
	"testing"
	"unsafe"

	"kaijuengine.com/rendering/gpu_types"
)

var bufferDestroyerTestHandles [32]byte

type recordingBufferTrashReleaser struct {
	events []string
}

func (r *recordingBufferTrashReleaser) FreeDescriptorSets(pool gpu_types.DescriptorPool, sets []gpu_types.DescriptorSet) {
	r.events = append(r.events, fmt.Sprintf("free-descriptor-sets:%d", len(sets)))
}

func (r *recordingBufferTrashReleaser) DestroyBuffer(gpu_types.Buffer) {
	r.events = append(r.events, "destroy-buffer")
}

func (r *recordingBufferTrashReleaser) UnmapMemory(gpu_types.DeviceMemory) {
	r.events = append(r.events, "unmap-memory")
}

func (r *recordingBufferTrashReleaser) FreeMemory(gpu_types.DeviceMemory) {
	r.events = append(r.events, "free-memory")
}

func (r *recordingBufferTrashReleaser) RemoveDebug(unsafe.Pointer) {
	r.events = append(r.events, "remove-debug")
}

func TestBufferDestroyerFreesDescriptorSetsBeforeBuffers(t *testing.T) {
	recorder := &recordingBufferTrashReleaser{}
	trash := bufferTrash{
		delay: 1,
		pool:  testDescriptorPoolHandle(0),
	}
	trash.sets[0] = testDescriptorSetHandle(1)
	trash.sets[3] = testDescriptorSetHandle(2)
	trash.buffers[0] = testBufferHandle(3)
	trash.memories[0] = testMemoryHandle(4)
	trash.namedBuffers[0] = []gpu_types.Buffer{testBufferHandle(5)}
	trash.namedMemories[0] = []gpu_types.DeviceMemory{testMemoryHandle(6)}

	destroyer := bufferDestroyer{releaser: recorder}
	destroyer.Add(trash)
	destroyer.Cycle()

	if len(destroyer.trash) != 0 {
		t.Fatalf("released trash remained queued")
	}
	if len(recorder.events) == 0 {
		t.Fatalf("expected resources to be released")
	}
	if recorder.events[0] != "free-descriptor-sets:2" {
		t.Fatalf("first release event = %q, want descriptor sets before buffers; events=%v",
			recorder.events[0], recorder.events)
	}
	firstBuffer := indexString(recorder.events, "destroy-buffer")
	if firstBuffer < 0 {
		t.Fatalf("expected buffer destruction event, got %v", recorder.events)
	}
	if firstBuffer == 0 {
		t.Fatalf("buffer was destroyed before descriptor sets were freed: %v", recorder.events)
	}
}

func TestBufferDestroyerHonorsDelayBeforeReleasing(t *testing.T) {
	recorder := &recordingBufferTrashReleaser{}
	trash := bufferTrash{
		delay:   2,
		pool:    testDescriptorPoolHandle(7),
		buffers: [maxFramesInFlight]gpu_types.Buffer{testBufferHandle(8)},
	}
	trash.sets[0] = testDescriptorSetHandle(9)

	destroyer := bufferDestroyer{releaser: recorder}
	destroyer.Add(trash)
	destroyer.Cycle()

	if len(recorder.events) != 0 {
		t.Fatalf("resources released before delay elapsed: %v", recorder.events)
	}
	if len(destroyer.trash) != 1 {
		t.Fatalf("trash removed before delay elapsed")
	}

	destroyer.Cycle()
	if len(recorder.events) == 0 {
		t.Fatalf("resources were not released after delay elapsed")
	}
}

func TestGeometryRetirementWaitsForFenceAndPurges(t *testing.T) {
	recorder := &recordingBufferTrashReleaser{}
	var ld GPULogicalDevice
	ld.bufferTrash.releaser = recorder
	block := geometryBlock{buffer: testBufferHandle(0), memory: testMemoryHandle(1), mapped: []byte{0}}
	ld.retireGeometryBlock(&block)
	if block.buffer.IsValid() || block.memory.IsValid() || block.mapped != nil {
		t.Fatal("caller retained ownership of queued memory")
	}
	ld.retireGeometryBlock(&block)
	for range maxFramesInFlight - 1 {
		ld.bufferTrash.Cycle()
	}
	if len(recorder.events) != 0 {
		t.Fatal("unmapped or destroyed a stream in flight")
	}
	ld.retireGeometryBlock(&geometryBlock{buffer: testBufferHandle(2), memory: testMemoryHandle(3)})
	ld.bufferTrash.Cycle()
	if len(recorder.events) != 5 || recorder.events[0] != "unmap-memory" || recorder.events[1] != "destroy-buffer" || recorder.events[3] != "free-memory" {
		t.Fatalf("wrong release order or stale fence: %v", recorder.events)
	}
	ld.bufferTrash.Purge()
	ld.bufferTrash.Purge()
	if len(recorder.events) != 9 || recorder.events[5] != "destroy-buffer" || len(ld.bufferTrash.trash) != 0 {
		t.Fatalf("expected exactly one unmapped block to be purged: %v", recorder.events)
	}
}

func TestBufferDestroyerBoundsBurst(t *testing.T) {
	const n = retirementBudget*3 + 1
	recorder := &recordingBufferTrashReleaser{}
	d := bufferDestroyer{releaser: recorder}
	pd := bufferTrash{delay: 1, pool: testDescriptorPoolHandle(0)}
	pd.sets[0] = testDescriptorSetHandle(1)
	for i := range n {
		pd.namedBuffers[0] = append(pd.namedBuffers[0], testBufferHandle(i%32))
	}
	d.Add(pd)
	clear(pd.namedBuffers[0]) // the caller may reuse the original backing storage
	for frame := 0; frame < n && len(d.trash) > 0; frame++ {
		before := len(recorder.events)
		d.Cycle()
		calls := (len(recorder.events) - before + 1) / 2 // each buffer also removes its debug record
		if calls == 0 || calls > retirementBudget {
			t.Fatalf("frame %d released %d items", frame, calls)
		}
	}
	if len(d.trash) != 0 || len(recorder.events) != 2*n+1 || recorder.events[0] != "free-descriptor-sets:1" {
		t.Fatalf("lost or reordered a release (%d events)", len(recorder.events))
	}
}

func TestGeometryRetirementReusesStorage(t *testing.T) {
	var ld GPULogicalDevice
	ld.bufferTrash = newBufferDestroyer(nil, nil)
	pd := bufferTrash{delay: maxFramesInFlight, pool: testDescriptorPoolHandle(1)}
	pd.sets[0] = testDescriptorSetHandle(2)
	step := func() {
		ld.bufferTrash.Add(pd)
		for range 21 {
			ld.retireGeometryBlock(&geometryBlock{buffer: testBufferHandle(3), memory: testMemoryHandle(4)})
		}
		ld.bufferTrash.Cycle()
	}
	for range 10 * maxFramesInFlight {
		step()
	}
	if n := testing.AllocsPerRun(500, step); n != 0 {
		t.Fatalf("steady-state stream retirement allocated %g times", n)
	}
	ld.bufferTrash.Purge()
}

func testDescriptorPoolHandle(index int) gpu_types.DescriptorPool {
	return gpu_types.DescriptorPool{gpu_types.GpuHandle{Handle: testBufferDestroyerHandle(index)}}
}

func testDescriptorSetHandle(index int) gpu_types.DescriptorSet {
	return gpu_types.DescriptorSet{gpu_types.GpuHandle{Handle: testBufferDestroyerHandle(index)}}
}

func testDescriptorSetLayoutHandle(index int) gpu_types.DescriptorSetLayout {
	return gpu_types.DescriptorSetLayout{gpu_types.GpuHandle{Handle: testBufferDestroyerHandle(index)}}
}

func testBufferHandle(index int) gpu_types.Buffer {
	return gpu_types.Buffer{gpu_types.GpuHandle{Handle: testBufferDestroyerHandle(index)}}
}

func testMemoryHandle(index int) gpu_types.DeviceMemory {
	return gpu_types.DeviceMemory{gpu_types.GpuHandle{Handle: testBufferDestroyerHandle(index)}}
}

func testBufferDestroyerHandle(index int) unsafe.Pointer {
	return unsafe.Pointer(&bufferDestroyerTestHandles[index])
}

func indexString(values []string, target string) int {
	for i := range values {
		if values[i] == target {
			return i
		}
	}
	return -1
}
