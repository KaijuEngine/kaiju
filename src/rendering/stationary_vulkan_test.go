// Copyright (c) 2015-present Brent Farris. MIT License.
package rendering

import (
	"bytes"
	"kaijuengine.com/rendering/gpu_types"
	"testing"
	"unsafe"

	"kaijuengine.com/rendering/spirv"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

func TestStationaryAddressSuffix(t *testing.T) {
	g := new(GPUDevice)
	g.EnableStationaryProof()
	g.PhysicalDevice.Properties.Limits.MinStorageBufferOffsetAlignment = 64
	s := testChartScene()
	if err := s.prepareChartData(g, testChartBlock); err == nil || s.chart == nil || s.chart.addresses == nil {
		t.Fatal("expected unpublished chart")
	}
	a := s.chart
	o := s.scene.objects[0]
	group := o.chart.group
	suffix := a.stride * maxFramesInFlight
	immutable := bytes.Clone(a.addresses.mapped[suffix:])
	for f := range maxFramesInFlight {
		d, off, ok := a.bind(group, o.mesh, f)
		if !ok || off != suffix+d.offset {
			t.Fatal("canonical header moved", f, off)
		}
		group.visible[0], group.visible[1] = group.visible[1], group.visible[0]
		_, off, ok = a.bind(group, o.mesh, f)
		if !ok || off != f*a.stride+d.offset {
			t.Fatal("reorder did not use fenced storage", f, off)
		}
		group.visible[0], group.visible[1] = group.visible[1], group.visible[0]
		if !bytes.Equal(immutable, a.addresses.mapped[suffix:]) {
			t.Fatal("mutable descriptor suffix")
		}
	}
}

func TestStationaryTextureReload(t *testing.T) {
	image := new(Texture)
	saved := stationaryTexture(image)
	if !saved.current(image) {
		t.Fatal("unchanged texture missed")
	}
	image.pendingDataMutex.Lock()
	ok := saved.current(image)
	image.pendingDataMutex.Unlock()
	if ok {
		t.Fatal("racing texture accepted")
	}
	image.replacePixels(nil)
	if saved.current(image) {
		t.Fatal("evicted texture accepted")
	}
}

func TestStationaryRawWrite(t *testing.T) {
	g := new(GPUDevice)
	g.EnableStationaryProof()
	r := &g.stationary
	r.begin()
	k := &r.keys[0]
	k.inputs.writes = r.writes.Load()
	g.noteRawImageWrite(gpu_types.Image{})
	if k.inputs.writes == r.writes.Load() || k.late(g, 0) {
		t.Fatal("raw image write did not invalidate")
	}
	r.keys[1] = *k
	r.keys[1].inputs.writes = r.writes.Load()
	if k.compare(&r.keys[1]) != "image_write" {
		t.Fatal("raw write lost between frames")
	}
}

func TestStationaryKey(t *testing.T) {
	t.Logf("pair of keys %d bytes", 2*StationaryKeyBytes)
	var r stationaryFrames
	r.begin()
	a, b := &r.keys[0], &r.keys[1]
	a.shadows.accepted = true
	a.count, a.instances, a.used = 1, 2, 192
	*b = *a
	if a.compare(b) != "hit" {
		t.Fatal("equal keys missed")
	}
	changes := map[string]func(*stationaryKey){
		"pose":               func(k *stationaryKey) { k.draws[0].pose++ },
		"replacement":        func(k *stationaryKey) { k.draws[0].pipeline++ },
		"depth first":        func(k *stationaryKey) { k.target.depthFirst = true },
		"depth pipeline":     func(k *stationaryKey) { k.draws[0].depthWrite.Handle = unsafe.Pointer(new(byte)) },
		"shade pipeline":     func(k *stationaryKey) { k.draws[0].depthShade.Handle = unsafe.Pointer(new(byte)) },
		"material edit":      func(k *stationaryKey) { k.raw[191]++ },
		"transform":          func(k *stationaryKey) { k.raw[0]++ },
		"texture generation": func(k *stationaryKey) { k.draws[0].maps[0].upload++ },
		"texture write":      func(k *stationaryKey) { k.draws[0].maps[2].content++ },
		"shadow":             func(k *stationaryKey) { k.shadows.accepted = false },
		"shadow receive":     func(k *stationaryKey) { k.draws[0].shadows = true },
		"placement":          func(k *stationaryKey) { k.bases[1]++ },
		"resize":             func(k *stationaryKey) { k.target.raster.Width++ },
		"deletion":           func(k *stationaryKey) { k.count = 0 },
		"draw count":         func(k *stationaryKey) { k.draws[0].count++ },
		"descriptor":         func(k *stationaryKey) { k.inputs.descriptors++ },
		"texels":             func(k *stationaryKey) { k.draws[0].texels.Offset++ },
		"uniform":            func(k *stationaryKey) { k.globals[0]++ },
		"sky":                func(k *stationaryKey) { k.inputs.skyRevision++ },
		"GI":                 func(k *stationaryKey) { k.inputs.revision++ },
	}
	for name, edit := range changes {
		*b = *a
		edit(b)
		if a.compare(b) == "hit" {
			t.Errorf("missed %s", name)
		}
	}
	r.valid = true
	r.reject("resize")
	r.reject("present")
	if r.valid || r.result != "reject_resize" {
		t.Fatal("rejection lost")
	}
	r.begin()
	if r.valid || r.keys[r.next].shadows.accepted {
		t.Fatal("crossed interrupted frame")
	}
}

func TestStationaryQueries(t *testing.T) {
	var ids [10]int
	cmds := make([]vk.CommandBuffer, len(ids))
	var slot gpuQuerySlot
	slot.count = len(ids)
	slot.selectionFreeScenes = 1
	for i := range ids {
		cmds[i] = vk.CommandBuffer(unsafe.Pointer(&ids[i]))
		slot.stationaryCmds[i] = cmds[i]
		slot.names[i] = "point_shadow"
	}
	copy(slot.names[6:], []string{"opaque", "stationary-inputs", "combine", "blit"})
	if !slot.stationaryQueries(cmds, 6, true) || slot.stationaryQueries(cmds, 6, false) {
		t.Fatal("wrong full shape")
	}
	for i := range cmds {
		s := slot
		s.stationaryCmds[i] = nil
		if s.stationaryQueries(cmds, 6, true) {
			t.Fatalf("missed command %d", i)
		}
		s = slot
		s.names[i] = "extra"
		if s.stationaryQueries(cmds, 6, true) {
			t.Fatalf("missed timing %d", i)
		}
	}
	slot.omitted = 7
	var spans [][3]uint32
	read := func(i, n, dst uint32) vc.Result { spans = append(spans, [3]uint32{i, n, dst}); return vc.Success }
	if slot.readSubmitted(20, read) != vc.Success || len(spans) != 2 || spans[0] != [3]uint32{0, 12, 0} || spans[1] != [3]uint32{14, 6, 12} || slot.count != 9 || slot.names[6] != "stationary-inputs" || slot.names[8] != "blit" {
		t.Fatalf("bad query compaction %v", spans)
	}
	slot = gpuQuerySlot{count: 4, omitted: 1}
	slot.names[0] = "opaque"
	spans = nil
	if slot.readSubmitted(8, read) != vc.Success || len(spans) != 1 || spans[0] != [3]uint32{2, 6, 0} {
		t.Fatalf("bad leading hole %v", spans)
	}
	if slot.readSubmitted(8, read) == vc.Success {
		t.Fatal("accepted invalid omitted pair")
	}
}

func TestStationaryBindings(t *testing.T) {
	b := spirv.Descriptor{Kind: spirv.CombinedImageSampler, Binding: 1, Count: 4}
	if !stationaryBindings([]spirv.Descriptor{b}, false, false) || stationaryBindings([]spirv.Descriptor{b}, true, false) || stationaryBindings([]spirv.Descriptor{b}, false, true) || stationaryBindings([]spirv.Descriptor{b, b}, false, false) {
		t.Fatal("material binding shape")
	}
	b.Set = 1
	if stationaryBindings([]spirv.Descriptor{b}, false, false) {
		t.Fatal("external descriptor set")
	}
	b.Set = 0
	b.Binding = 7
	if stationaryBindings([]spirv.Descriptor{b}, false, false) {
		t.Fatal("unknown descriptor")
	}
}
