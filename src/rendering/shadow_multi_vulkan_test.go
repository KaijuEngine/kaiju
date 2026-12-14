package rendering

import (
	"testing"
	"unsafe"

	vk "kaijuengine.com/rendering/vulkan"
)

func TestShadowMultiDrawSlots(t *testing.T) {
	var g GPUDevice
	g.PhysicalDevice.Properties.Limits.MaxDrawIndirectCount = 1024
	g.shadowMeshes.blocks = []*geometryBlock{{}}
	var m shadowMultiDraw
	const bytes = shadowCommandCapacity * 20
	if bytes > 65536 || unsafe.Sizeof(vk.DrawIndexedIndirectCommand{}) != 20 {
		t.Fatal("command template exceeds Vulkan update limit or stride")
	}
	// A preallocated arena exercises the real reservation path without
	// calling Vulkan. Every slot must keep its own disjoint command span.
	block := &geometryBlock{capacity: maxFramesInFlight * bytes, free: []geometrySpan{{0, maxFramesInFlight * bytes}}}
	g.static.pages.arena.local = []*geometryBlock{block}
	for i := range maxFramesInFlight {
		g.Painter.currentFrame = i
		m.begin(&g)
		if m.dst.block != block || m.dst.offset != vk.DeviceSize(i*bytes) || m.dst.size != bytes ||
			m.limit != 1024 || len(m.commands) != shadowCommandCapacity {
			t.Fatalf("invalid slot %d: %+v", i, m.dst)
		}
	}
	if n := testing.AllocsPerRun(100, func() {
		g.Painter.currentFrame = (g.Painter.currentFrame + 1) % maxFramesInFlight
		m.begin(&g)
	}); n != 0 {
		t.Fatalf("%g allocations reusing draw commands", n)
	}
	g.shadowMeshes.blocks = nil
	m.begin(&g)
	if len(m.commands) != 0 {
		t.Fatal("a disabled pass retained access to a previous slot")
	}
}

func TestShadowMultiDrawCompatibility(t *testing.T) {
	key := shadowRunKey{source: vk.DescriptorSet(unsafe.Pointer(new(int))), geometry: &geometryBlock{}, ids: &geometryBlock{}, masked: true}
	for i, edit := range []func(*shadowRunKey){
		func(k *shadowRunKey) { k.source = nil },
		func(k *shadowRunKey) { k.geometry = nil },
		func(k *shadowRunKey) { k.ids = nil },
		func(k *shadowRunKey) { k.tail[0]++ },
		func(k *shadowRunKey) { k.tail[1]++ },
		func(k *shadowRunKey) { k.image.Sampler.Handle = unsafe.Pointer(new(int)) },
		func(k *shadowRunKey) { k.image.ImageView.Handle = unsafe.Pointer(new(int)) },
		func(k *shadowRunKey) { k.narrow = true },
		func(k *shadowRunKey) { k.masked = false },
	} {
		m := shadowMultiDraw{limit: 2}
		other := key
		edit(&other)
		for _, k := range []shadowRunKey{key, other, key, key} {
			m.add(k, nil, nil, nil)
		}
		if len(m.runs) != 3 || m.runs[0].count != 2 || m.draws[0].next != 2 || m.runs[2].first != 3 {
			t.Fatalf("case %d merged incompatible draws or exceeded the device limit", i)
		}
	}
}

func TestShadowMultiDrawRebase(t *testing.T) {
	base := pageFixture(t, 32)
	if err := base.packStaticSource(); err != nil {
		t.Fatal(err)
	}
	src := &geometryBlock{}
	a := &staticInstanceChunk{resident: src, output: staticSlice{block: src, offset: 4096}, template: base.packed[0]}
	b := &staticInstanceChunk{resident: src, output: staticSlice{block: src, offset: 8192}, template: base.packed[0]}
	leader := &staticInstanceFrame{chunk: a}
	// A private follower command has no visibility output of its own.
	follower := &staticInstanceFrame{leader: leader, chunk: &staticInstanceChunk{}}
	second := &staticInstanceFrame{chunk: b}
	x := &MeshId{indexCount: 12, shadow: shadowLayout{offset: 24, index: 120, narrow: true}}
	y := &MeshId{indexCount: 6, shadow: shadowLayout{offset: 144, index: 216, narrow: true}}
	m := shadowMultiDraw{dst: staticSlice{block: &geometryBlock{}, offset: 512}, limit: 8, commands: make([]vk.DrawIndexedIndirectCommand, 3)}
	build := func() {
		m.runs, m.draws, m.copies = m.runs[:0], m.draws[:0], m.copies[:0]
		m.used = 1
		m.add(shadowRunKey{}, nil, x, follower)
		m.add(shadowRunKey{}, nil, y, second)
		if m.emit(&m.runs[0]) != 532 {
			t.Fatal("overwrote earlier commands")
		}
	}
	build()
	if len(m.copies) != 1 || len(m.copies[0].regions) != 2 || m.copies[0].src != src || m.copies[0].dst != m.dst.block {
		t.Fatal("counts must transfer from the leader's buffer into the current slot")
	}
	for i, chunk := range []*staticInstanceChunk{a, b} {
		got := m.commands[i+1]
		if got.InstanceCount != 0 || got.FirstInstance != uint32(chunk.output.offset/4)+chunk.template.InstanceOffset(0) ||
			got.IndexCount != [2]uint32{12, 6}[i] || got.FirstIndex != [2]uint32{60, 108}[i] || got.VertexOffset != [2]int32{1, 6}[i] {
			t.Fatalf("wrong command %d: %+v", i, got)
		}
		r := m.copies[0].regions[i]
		if r.Size != 4 || r.SrcOffset != chunk.output.offset+vk.DeviceSize(chunk.template.CommandOffset(0)+1)*4 || r.DstOffset != vk.DeviceSize(536+20*i) {
			t.Fatalf("wrong count region %+v", r)
		}
	}
	if n := testing.AllocsPerRun(100, build); n != 0 {
		t.Fatalf("%g allocations in warm multi-draw", n)
	}
}
