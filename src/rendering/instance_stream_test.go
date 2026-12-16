package rendering

import (
	"testing"
	"unsafe"
)

func TestInstanceStreamSharesBufferWithFencedRanges(t *testing.T) {
	const bytes = 64 << 10
	block := &geometryBlock{
		capacity: bytes, buffer: testBufferHandle(0), memory: testMemoryHandle(1),
		mapped: make([]byte, bytes), free: []geometrySpan{{0, bytes}},
	}
	device := &GPUDevice{}
	ld := &device.LogicalDevice
	ld.instanceArena.mapped = []*geometryBlock{block}
	ld.instanceArenaBytes = bytes
	group := NewDrawInstanceGroup(nil, 80, nil)
	group.Instances = make([]DrawInstance, 1)
	material := &Material{Shader: &Shader{DriverData: ShaderDriverData{Stride: 80}}}
	allocate := func() *DrawInstanceViewState {
		t.Helper()
		state := NewDrawInstanceViewState(80)
		state.generatedSets = true // skip native descriptor creation
		if err := device.resizeBuffers(material, &group, &state); err != nil {
			t.Fatal(err)
		}
		for i, ptr := range state.rawData.byteMapping {
			if state.instanceBuffer.buffers[i] != block.buffer || state.instanceBuffer.memories[i].IsValid() {
				t.Fatal("group must borrow the shared buffer without owning its memory")
			}
			if ptr != unsafe.Pointer(&block.mapped[state.instanceOffset(i)]) {
				t.Fatalf("frame %d bound a different offset than the CPU mapping", i)
			}
		}
		return &state
	}
	a, b := allocate(), allocate()
	for i := range maxFramesInFlight {
		*(*byte)(a.rawData.byteMapping[i]) = byte(i + 1)
		*(*byte)(b.rawData.byteMapping[i]) = byte(i + 11)
	}
	for i := range maxFramesInFlight {
		if block.mapped[a.instanceOffset(i)] != byte(i+1) || block.mapped[b.instanceOffset(i)] != byte(i+11) {
			t.Fatal("view or frame slots overlap")
		}
	}
	old := a.instanceStream.offset
	ld.destroyGroupViewState(a)
	if len(ld.bufferTrash.trash) != 0 || a.instanceStream.block != nil || drawInstanceViewStateHasResources(a) {
		t.Fatal("view destruction must return the range, not destroy the shared buffer")
	}
	for range maxFramesInFlight - 1 {
		ld.instanceArena.reclaim(device, &ld.instanceArenaBytes)
	}
	if allocate().instanceStream.offset == old {
		t.Fatal("premature reuse of in-flight range")
	}
	ld.instanceArena.reclaim(device, &ld.instanceArenaBytes)
	if allocate().instanceStream.offset != old {
		t.Fatal("retired range was not reused")
	}
	prev := b.instanceStream
	group.Instances = make([]DrawInstance, b.instanceCapacity.Capacity()+1)
	if err := device.resizeBuffers(material, &group, b); err != nil {
		t.Fatal(err)
	}
	if b.instanceStream.size <= prev.size || b.instanceStream.offset == prev.offset ||
		len(ld.bufferTrash.trash) != 0 || len(ld.instanceArena.retiring[ld.instanceArena.cycle]) != 1 {
		t.Fatal("resizing a shared stream must fence its old range and keep the slab alive")
	}
}
