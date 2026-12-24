// Copyright (c) 2015-present Brent Farris. MIT License.
package rendering

import (
	"bytes"
	"slices"
	"testing"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_types"
)

// Inject mapped CPU storage only. No synthetic handle reaches a driver.
type reuseFixture struct {
	device      GPUDevice
	state       globalUniformBufferSet
	view        RenderViewFrame
	lights      LightsForRender
	allocations int
	failSlot    bool
}

func newReuseFixture() *reuseFixture {
	f := new(reuseFixture)
	f.view = RenderViewFrame{View: newRenderView(RenderViewOptions{}, 0), surface: latticeFixture(6).scene}
	top := f.view.surface.objects[1].mesh
	top.indices = []uint32{0, 2, 1, 3, 1, 2}
	for i := range top.corners {
		top.corners[i].normal[2] = -1
	}
	f.view.Options.surfaceGI = SurfaceGISettings{Mode: SurfaceGILive, Directions: 32, VertexLattice: true,
		Adaptive: true, AreaSampling: true, RefinedSampling: true, CompactDonors: true, DonorCell: .1, Orders: 1}
	f.lights.Lights = []Light{{device: &f.device, lightType: LightTypePoint, intensity: 1, constant: 1,
		diffuse: matrix.Vec3One(), position: matrix.Vec3{.5, .5, .5}}}
	return f
}

func (f *reuseFixture) prepare() SurfaceGIStats {
	f.device.prepareSurfaceBlocks(&f.state, f.view, f.lights, func(_ *GPUDevice, size int, usage gpu_types.BufferUsageFlags) *geometryBlock {
		if usage == gpu_types.BufferUsageStorageBufferBit && f.failSlot {
			return nil
		}
		f.allocations++
		b := &geometryBlock{capacity: size, mapped: make([]byte, size)}
		b.buffer.Handle = unsafe.Pointer(new(int))
		b.memory.Handle = unsafe.Pointer(new(int))
		return b
	})
	return f.view.View.SurfaceGIStats()
}

func (f *reuseFixture) move(z matrix.Float) {
	f.view.surface = &surfaceSnapshotGI{objects: slices.Clone(f.view.surface.objects)}
	f.view.surface.objects[1].model.SetTranslation(matrix.Vec3{0, 0, z})
}

func (f *reuseFixture) checkReleased(t *testing.T) {
	t.Helper()
	f.view.Options.surfaceGI = SurfaceGISettings{}
	if got := f.prepare(); got != (SurfaceGIStats{}) || f.state.surface != nil {
		t.Fatal("disable", got)
	}
	seen := make(map[gpu_types.DeviceMemory]bool)
	for _, r := range f.device.LogicalDevice.bufferTrash.trash {
		if r.delay != maxFramesInFlight {
			t.Fatal("early retirement")
		}
		for _, mem := range r.memories[:r.count] {
			if seen[mem] || !mem.IsValid() {
				t.Fatal("duplicate or invalid memory", mem)
			}
			seen[mem] = true
		}
	}
	if len(seen) != f.allocations {
		t.Fatalf("retired %d of %d", len(seen), f.allocations)
	}
}

func TestSurfaceGIReuseLattice(t *testing.T) {
	f := newReuseFixture()
	first := f.prepare()
	if first.Fallback != "" || f.allocations != 2 {
		t.Fatal(first)
	}
	block := f.state.surface.lattice.block
	// A full rewrite of the same vertex data must not pass this test.
	block.mapped[0] ^= 0xff
	untouched := bytes.Clone(block.mapped)
	for i, z := range []matrix.Float{.25, 0, .5, .75, 0} {
		old := f.state.surface
		slot := old.slots[0].block
		inFlight := slot.mapped
		prior := bytes.Clone(inFlight)
		generation := f.device.descriptorGeneration
		f.move(z)
		if i == 1 {
			f.lights.Lights[0].intensity = 0
		} else {
			f.lights.Lights[0].intensity = 1
		}
		stats := f.prepare()
		next := f.state.surface
		if stats.Fallback != "" || !next.ready || next == old || old.lattice.block != nil ||
			next.lattice.block != block || !bytes.Equal(block.mapped, untouched) || f.allocations != 3+i {
			t.Fatalf("step %d: geometry rewritten, changed or reallocated: %+v", i, stats)
		}
		if stats.UploadedBytes != len(inFlight) || stats.GPUBytes != first.GPUBytes ||
			next.slots[0].block == slot || !bytes.Equal(prior, inFlight) || slot.mapped != nil ||
			generation == f.device.descriptorGeneration {
			t.Fatal("slot publication", i, stats)
		}
		if stats.Restored != (i == 1) {
			t.Fatal("unexpected field restoration", i, stats)
		}
		for mesh, d := range next.lattice.draws {
			prev := old.lattice.draws[mesh]
			if d == prev || d.block != block || prev.block != nil || cap(d.spans) != len(mesh.indices)/3 ||
				unsafe.SliceData(d.spans) == unsafe.SliceData(prev.spans) {
				t.Fatal("copied draw state or reused coverage array", i)
			}
			if i == 1 && (!d.black || len(d.spans) != 0) {
				t.Fatal("stale lit face on blackout")
			}
		}
		if i == 1 && !bytes.Equal(next.slots[0].block.mapped[16:], make([]byte, len(inFlight)-16)) {
			t.Fatal("stale radiance after cache return")
		}
	}
	f.checkReleased(t)
	if block.mapped != nil {
		t.Fatal("retained geometry at disable")
	}
}

func TestSurfaceGIReuseIncompatible(t *testing.T) {
	for _, reason := range []string{"new mesh", "order", "corner replacement", "scale", "same-level scale", "levels", "material", "settings", "failed build", "invalidated corners"} {
		t.Run(reason, func(t *testing.T) {
			f := newReuseFixture()
			if got := f.prepare(); got.Fallback != "" {
				t.Fatal(got)
			}
			old := f.state.surface
			block := old.lattice.block
			f.move(.25)
			objects := f.view.surface.objects
			switch reason {
			case "new mesh":
				m := *objects[0].mesh
				objects[0].mesh = &m
			case "order":
				objects[0], objects[1] = objects[1], objects[0]
			case "corner replacement":
				m := objects[0].mesh
				m.corners = slices.Clone(m.corners)
			case "scale":
				objects[0].model.Scale(matrix.Vec3{4, 4, 4})
			case "same-level scale":
				objects[0].model.Scale(matrix.Vec3{1.01, 1, 1})
			case "levels":
				old.lattice.levels[0]++
			case "material":
				objects[0].material.tint[0] = .25
			case "settings":
				f.view.Options.surfaceGI.Mode = SurfaceGIIndirect
			case "failed build":
				f.view.surface.failure = "simulated capture failure"
			case "invalidated corners":
				objects[0].mesh.corners = nil
			}
			got := f.prepare()
			if block.mapped != nil || old.lattice.block != nil {
				t.Fatal("incompatible old geometry remained live")
			}
			next := f.state.surface
			if reason == "failed build" || reason == "invalidated corners" {
				if got.Fallback == "" || next.ready || next.lattice.block != nil || f.allocations != 2 {
					t.Fatal(got)
				}
			} else if got.Fallback != "" || !next.ready || next.lattice.block == nil || f.allocations != 4 || got.UploadedBytes != got.GPUBytes {
				t.Fatal("did not fully replace incompatible geometry", got)
			}
			if reason == "scale" && slices.Equal(next.lattice.levels, old.lattice.levels) {
				t.Fatal("fixture did not cross a subdivision boundary")
			}
			if reason == "same-level scale" && !slices.Equal(next.lattice.levels, old.lattice.levels) {
				t.Fatal("fixture crossed a subdivision boundary")
			}
			f.checkReleased(t)
		})
	}
}

func TestSurfaceGIReusePublicationRetry(t *testing.T) {
	f := newReuseFixture()
	first := f.prepare()
	if first.Fallback != "" {
		t.Fatal(first)
	}
	block := f.state.surface.lattice.block
	f.move(.25)
	f.failSlot = true
	failed := f.prepare()
	if failed.Fallback == "" || failed.GPUBytes != block.capacity || failed.UploadedBytes != 0 ||
		f.state.surface.ready || f.state.surface.lattice.block != block {
		t.Fatal(failed)
	}
	f.failSlot = false
	got := f.prepare()
	if got.Fallback != "" || !f.state.surface.ready || f.state.surface.lattice.block != block ||
		got.GPUBytes != first.GPUBytes || got.UploadedBytes != first.GPUBytes-block.capacity || f.allocations != 3 {
		t.Fatal("recovery rewrote the geometry", got)
	}
	f.checkReleased(t)
}
