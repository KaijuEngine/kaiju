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
	failed := prepare()
	if failed.Fallback == "" || failed.GPUBytes != 0 || failed.UploadedBytes != 0 {
		t.Fatal("geometry allocation failure went unnoticed")
	}
	field := state.surface.field
	before := field.Bytes()
	fail = false
	// Keep the original snapshot. Recovery must not require a scene edit.
	first := prepare()
	if state.surface.field != field || first.Updates != 1 || first.UploadedBytes == 0 || first.Fallback != "" {
		t.Fatal("lattice allocation retry", first)
	}
	if delta := field.Bytes() - before; delta <= 0 || first.CPUBytes != failed.CPUBytes+delta {
		t.Fatal("unaccounted current light storage", delta, failed, first)
	}
	if len(blocks) != 2 || first.GPUBytes != blocks[0].capacity+blocks[1].capacity || first.UploadedBytes != first.GPUBytes {
		t.Fatal("incorrect initial allocation ledger", first)
	}
	original := bytes.Clone(state.surface.slots[0].block.mapped)
	if bytes.Equal(original[16:], make([]byte, len(original)-16)) {
		t.Fatal("unlit fixture")
	}
	g.Painter.currentFrame = 1
	fail = true
	if got := prepare(); got.Fallback == "" || got.GPUBytes != first.GPUBytes || got.UploadedBytes != 0 {
		t.Fatal("stale descriptor or forgotten storage after failed slot allocation", got)
	}
	fail = false
	for i := 1; i < maxFramesInFlight; i++ {
		g.Painter.currentFrame = i
		if got := prepare(); got.Updates != 1 || !bytes.Equal(state.surface.slots[i].block.mapped, original) {
			t.Fatal(got)
		}
	}
	g.Painter.currentFrame = 0
	if got := prepare(); got.UploadedBytes != 0 || got.GPUBytes != blocks[0].capacity+maxFramesInFlight*len(original) {
		t.Fatal("stationary republish", got)
	}
	lights.Lights[0].intensity = 0
	if got := prepare(); got.Updates != 2 || got.CPUBytes != first.CPUBytes || got.UploadedBytes != len(original)-16 || !bytes.Equal(state.surface.slots[0].block.mapped[16:], make([]byte, len(original)-16)) || !bytes.Equal(state.surface.slots[1].block.mapped, original) {
		t.Fatal("blackout did not respect frame slots", got)
	}
	lights.Lights[0].intensity = 1
	if got := prepare(); got.Updates != 3 || got.CPUBytes != first.CPUBytes || !bytes.Equal(state.surface.slots[0].block.mapped, original) {
		t.Fatal("light reinsertion", got)
	}
	oneLight := field.Bytes()
	for len(lights.Lights) < MaxLocalLights {
		lights.Lights = append(lights.Lights, lights.Lights[0])
	}
	many := prepare()
	if delta := field.Bytes() - oneLight; delta <= 0 || many.CPUBytes != first.CPUBytes+delta || many.Fallback != "" {
		t.Fatal("light growth accounting", delta, many)
	}
	lights.Lights = lights.Lights[:1]
	if got := prepare(); got.CPUBytes != many.CPUBytes || got.Lights != 1 {
		t.Fatal("lost retained light storage", got)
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

func TestSurfaceGILatticeRetrySpans(t *testing.T) {
	g := &GPUDevice{}
	fixture := latticeFixture(6)
	view := RenderViewFrame{View: newRenderView(RenderViewOptions{}, 0), surface: fixture.scene}
	view.Options.surfaceGI = SurfaceGISettings{Mode: SurfaceGILive, Directions: 32, VertexLattice: true,
		Adaptive: true, AreaSampling: true, RefinedSampling: true, CompactDonors: true, DonorCell: .1, Orders: 1}
	state := &globalUniformBufferSet{}
	calls := 0
	alloc := func(_ *GPUDevice, size int, _ gpu_types.BufferUsageFlags) *geometryBlock {
		calls++
		if calls <= 2 {
			return nil
		}
		return &geometryBlock{capacity: size, mapped: make([]byte, size)}
	}
	prepare := func() SurfaceGIStats {
		g.prepareSurfaceBlocks(state, view, LightsForRender{}, alloc)
		return view.View.SurfaceGIStats()
	}
	failed := prepare()
	if got := prepare(); calls != 2 || got != failed || got.Fallback == "" || state.surface.ready {
		t.Fatal("repeated failure grew the ledger or disabled retries", calls, failed, got)
	}
	for _, d := range state.surface.lattice.draws {
		if d.spans != nil {
			t.Fatal("retained unpublished spans")
		}
	}
	mesh := fixture.scene.objects[0].mesh
	corners := mesh.corners
	mesh.corners = nil
	if got := prepare(); calls != 2 || got.Fallback == "" || state.surface.ready {
		t.Fatal("retried stale geometry", calls, got)
	}
	mesh.corners = corners
	got := prepare()
	if calls != 4 || !state.surface.ready || got.Fallback != "" || got.CPUBytes != failed.CPUBytes+got.Faces*int(unsafe.Sizeof(surfaceSpan{})) {
		t.Fatal("span accounting after retry", calls, failed, got)
	}
	if stable := prepare(); calls != 4 || stable.CPUBytes != got.CPUBytes || stable.GPUBytes != got.GPUBytes || stable.UploadedBytes != 0 {
		t.Fatal("changed storage on stationary frame", calls, stable)
	}
}

func TestSurfaceGIIsolatedAtmosphere(t *testing.T) {
	for _, mode := range []SurfaceGIMode{SurfaceGILive, SurfaceGIIndirect} {
		g := &GPUDevice{}
		fixture := latticeFixture(3)
		view := RenderViewFrame{View: newRenderView(RenderViewOptions{}, 0), surface: fixture.scene}
		view.Options.surfaceGI = fixture.settings
		view.Options.surfaceGI.Mode = mode
		state := &globalUniformBufferSet{}
		u := GlobalShaderData{}
		state.mapped[0] = unsafe.Pointer(&u)
		for _, fail := range []bool{true, false} {
			state.request.shafts = true
			u.SceneSun[3] = .1
			sky := matrix.Vec4{.2, .4, .6, 1}
			u.SceneSky, u.SceneHorizon, u.SceneGround, u.SceneSunRadiance = sky, sky, sky, sky
			u.Atmosphere.Fog = matrix.Vec4{.2, 1, 2, 1}
			u.Atmosphere.Controls = matrix.Vec4{.3, 4, 2, 1}
			g.prepareSurfaceBlocks(state, view, LightsForRender{}, func(_ *GPUDevice, n int, _ gpu_types.BufferUsageFlags) *geometryBlock {
				if fail {
					return nil
				}
				return &geometryBlock{capacity: n, mapped: make([]byte, n)}
			})
			diagnostic := !fail && mode == SurfaceGIIndirect
			gain := matrix.Float(0)
			sun, fog, controls := matrix.Float(.1), matrix.Vec4{.2, 1, 2, 1}, (matrix.Vec4{.3, 4, 2, 1})
			if diagnostic {
				gain = -1
				sun, fog[0], controls[0], controls[2] = 0, 0, 0, 0
			}
			if state.surface.ready == fail || state.request.shafts == diagnostic || u.SceneSun[3] != sun ||
				u.SceneIndirect[2] != gain ||
				u.SceneSky != sky || u.SceneHorizon != sky || u.SceneGround != sky || u.SceneSunRadiance != sky ||
				u.Atmosphere.Fog != fog || u.Atmosphere.Controls != controls {
				t.Fatalf("mode=%v fail=%v shafts=%v atmosphere=%+v", mode, fail, state.request.shafts, u.Atmosphere)
			}
		}
	}
}

func TestSurfaceGIDiffuseOwnership(t *testing.T) {
	g := &GPUDevice{rays: &rayRenderer{}}
	v := newRenderView(RenderViewOptions{}, 0)
	g.rays.view = v
	g.rays.pending = true
	g.rays.settings.GlobalIllumination = true
	s := latticeFixture(3)
	view := RenderViewFrame{View: v, surface: s.scene}
	view.Options.surfaceGI = s.settings
	u := GlobalShaderData{}
	state := &globalUniformBufferSet{}
	state.mapped[0] = unsafe.Pointer(&u)
	fail := false
	alloc := func(_ *GPUDevice, n int, _ gpu_types.BufferUsageFlags) *geometryBlock {
		if fail {
			return nil
		}
		return &geometryBlock{capacity: n, mapped: make([]byte, n)}
	}
	run := func(ok bool) {
		t.Helper()
		want := matrix.Vec4{.5, .4, .3, .2}
		u.SceneIndirect = want
		g.prepareSurfaceBlocks(state, view, LightsForRender{}, alloc)
		if ok {
			want[2] = 0
		}
		if (state.surface != nil && state.surface.ready) != ok || u.SceneIndirect != want {
			t.Fatalf("publication=%t lighting=%v want %v", ok, u.SceneIndirect, want)
		}
	}
	run(false)
	if v.SurfaceGIStats().Fallback == "" {
		t.Fatal("no reason for conflicting diffuse passes")
	}
	g.rays.settings.GlobalIllumination = false
	g.rays.settings.Reflections = true
	fail = true
	run(false)
	fail = false
	run(true)
	run(true)
	g.rays.settings.GlobalIllumination = true
	g.rays.view = newRenderView(RenderViewOptions{}, 0)
	run(true)
}
