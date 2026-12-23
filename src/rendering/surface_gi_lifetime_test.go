// Copyright (c) 2015-present Brent Farris. MIT License.
package rendering

import (
	"bytes"
	"testing"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_types"
)

// Exercise publication and retirement with mapped storage and injected
// allocation failures. No driver or synthetic GPU handles are submitted.
func TestSurfaceGIPublicationLifetime(t *testing.T) {
	g := &GPUDevice{}
	s := latticeFixture(6)
	top := s.scene.objects[1].mesh
	top.indices = []uint32{0, 2, 1, 3, 1, 2}
	for i := range top.corners {
		top.corners[i].normal[2] = -1
	}
	settings := SurfaceGISettings{Mode: SurfaceGILive, Directions: 32, VertexLattice: true, Adaptive: true}
	view := RenderViewFrame{View: newRenderView(RenderViewOptions{}, 0), surface: s.scene}
	view.Options.surfaceGI = settings
	state := &globalUniformBufferSet{}
	lights := LightsForRender{Lights: []Light{{device: g, lightType: LightTypePoint, intensity: 1, constant: 1, diffuse: matrix.Vec3One(), position: matrix.Vec3{.5, .5, .5}}}}
	fail := true
	var blocks []*geometryBlock
	alloc := func(_ *GPUDevice, size int, _ gpu_types.BufferUsageFlags) *geometryBlock {
		if fail {
			return nil
		}
		b := &geometryBlock{capacity: size, mapped: make([]byte, size)}
		b.buffer.Handle = unsafe.Pointer(new(int))
		b.memory.Handle = unsafe.Pointer(new(int))
		blocks = append(blocks, b)
		return b
	}
	prepare := func() SurfaceGIStats {
		t.Helper()
		g.prepareSurfaceBlocks(state, view, lights, alloc)
		stats := view.View.SurfaceGIStats()
		if state.surface != nil && state.surface.ready != (stats.Fallback == "") {
			t.Fatalf("unsafe binding %+v", stats)
		}
		return stats
	}
	if prepare().Fallback == "" {
		t.Fatal("geometry allocation failure went unnoticed")
	}
	fail = false
	view.surface = &surfaceSnapshotGI{objects: s.scene.objects}
	if got := prepare(); got.Updates != 1 || got.UploadedBytes == 0 || got.Fallback != "" {
		t.Fatal(got)
	}
	original := bytes.Clone(state.surface.slots[0].block.mapped)
	if bytes.Equal(original[16:], make([]byte, len(original)-16)) {
		t.Fatal("unlit fixture")
	}
	g.Painter.currentFrame = 1
	fail = true
	if got := prepare(); got.Fallback == "" {
		t.Fatal("stale descriptor after failed slot allocation")
	}
	fail = false
	for i := 1; i < maxFramesInFlight; i++ {
		g.Painter.currentFrame = i
		if got := prepare(); got.Updates != 1 || !bytes.Equal(state.surface.slots[i].block.mapped, original) {
			t.Fatal(got)
		}
	}
	g.Painter.currentFrame = 0
	if got := prepare(); got.UploadedBytes != 0 {
		t.Fatal("stationary republish", got)
	}
	lights.Lights[0].intensity = 0
	if got := prepare(); got.Updates != 2 || got.UploadedBytes != len(original)-16 || !bytes.Equal(state.surface.slots[0].block.mapped[16:], make([]byte, len(original)-16)) || !bytes.Equal(state.surface.slots[1].block.mapped, original) {
		t.Fatal("blackout did not respect frame slots", got)
	}
	lights.Lights[0].intensity = 1
	if got := prepare(); got.Updates != 3 || !bytes.Equal(state.surface.slots[0].block.mapped, original) {
		t.Fatal("light reinsertion", got)
	}
	for _, isolate := range []bool{true, false} {
		generation := g.descriptorGeneration
		view.Options.UIIsolation = isolate
		if !isolate {
			view.Options.surfaceGI = SurfaceGISettings{}
		}
		if got := prepare(); got != (SurfaceGIStats{}) || state.surface != nil || generation == g.descriptorGeneration {
			t.Fatal("stale GI on isolation or disable", got)
		}
		for _, b := range blocks {
			if b.mapped != nil || b.buffer.IsValid() {
				t.Fatal("still reachable after retirement")
			}
		}
		if isolate {
			view.Options.UIIsolation = false
			if got := prepare(); got.Updates != 1 || !bytes.Equal(state.surface.slots[0].block.mapped, original) {
				t.Fatal("re-enable", got)
			}
		}
	}
	count := 0
	for _, r := range g.LogicalDevice.bufferTrash.trash {
		if r.delay != maxFramesInFlight {
			t.Fatal("invalid retirement delay")
		}
		count += r.count
	}
	if count != len(blocks) {
		t.Fatalf("retired %d of %d", count, len(blocks))
	}
}
