//go:build windows && amd64

package d3d12

import (
	"math"
	"os"
	"testing"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/dxil"
	"kaijuengine.com/vfx"
)

// Check actual scheduler and draw arguments for the joined leaf. Only one
// tick of particles is needed to exercise both routes to the hidden root.
func TestWARPEventGraph(t *testing.T) {
	for _, kernel := range []string{"vfx_event.comp.spv", "vfx_event_cull.comp.spv"} {
		t.Run(kernel, func(t *testing.T) { testEventGraph(t, kernel) })
	}
}
func testEventGraph(t *testing.T, kernel string) {
	d, _ := warpWindow(t, 64, 64)
	raw, err := os.ReadFile("../../../../docs/examples/vfx/echo-crown.vfx")
	if err != nil {
		t.Fatal(err)
	}
	plan, err := vfx.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	player, _ := plan.NewResidentGPUPool(1, 1).Acquire()
	for range 149 {
		player.Step(vfx.Tick, matrix.Vec3Zero())
	}
	leaf := player.GPUStream(plan.Layers() - 1)
	if leaf == nil || len(leaf.Plan.Schedule) == 0 {
		t.Fatal("expected a resident event program")
	}
	before := leaf.NextSerial
	player.Step(vfx.Tick, matrix.Vec3Zero())
	births := uint32(leaf.NextSerial - before)
	if births != 12000 {
		t.Fatalf("expected the two branches to produce 12000 births, got %d", births)
	}
	const header = 48 + 256*8 + 16*12
	events := make([]vfx.GPUTick, leaf.EventTicks())
	events = events[:leaf.PackEvents(events)]
	layer := make([]uint32, header+8+len(events)*8)
	layer[0], layer[1], layer[2] = births, births, 1
	layer[6], layer[7], layer[8] = uint32(len(layer)-header)/4, uint32(leaf.Tick), 1
	layer[14] = math.Float32bits(1)
	for _, i := range []int{48, 51, 52, 53} {
		layer[i] = math.Float32bits(1)
	}
	for i, tick := range events {
		dst := layer[header+8+i*8:]
		for j := range 3 {
			dst[j], dst[j+4] = math.Float32bits(float32(tick.Origin[j])), math.Float32bits(float32(tick.Acceleration[j]))
		}
		dst[3], dst[7] = tick.First, tick.Count
	}
	buf, err := d.NewParticles((len(layer)+len(leaf.Plan.Schedule))*4, spriteOffset+int(births)*64, 48, true)
	if err != nil {
		t.Fatal(err)
	}
	defer buf.Close()
	readback, err := d.buffer(64, heapReadback, resourceCopyDest)
	if err != nil {
		t.Fatal(err)
	}
	defer release(readback)
	for frame := range 3 {
		updates := []ParticleUpdate{{Words: layer}}
		switch frame {
		case 0:
			updates = append(updates, ParticleUpdate{Offset: len(layer), Words: leaf.Plan.Schedule})
		case 1:
			// A large seek preserves emission rate and changes the high serial.
			layer[5] = 1
			before += uint64(births) << 32
		case 2:
			layer[4] = 1 // drain the whole one-tick window
			births = 0
		}
		if err := d.Begin(64, 64, [4]float32{}); err != nil {
			t.Fatal(err)
		}
		step := ParticleStep{X: 1, Y: 1}
		if kernel == CulledEventModule {
			step.Camera = new(ParticleCamera)
		}
		if err := d.SimulateParticles(buf, kernel, 6, updates, []ParticleStep{step}, nil); err != nil {
			t.Fatal(err)
		}
		for _, src := range []struct {
			resource, offset, first, size uintptr
			state                         uint32
		}{{buf.input, 0, 0, 32, computeRead}, {buf.output, 32, 0, 20, indirectRead}, {buf.dispatch, 52, dispatchOffset, 12, indirectArgument}} {
			d.transition(src.resource, src.state, resourceCopySource)
			call(d.list, 15, readback, src.offset, src.resource, src.first, src.size)
			d.transition(src.resource, resourceCopySource, src.state)
		}
		if err := d.End(); err != nil {
			t.Fatal(err)
		}
		if err := d.WaitIdle(); err != nil {
			t.Fatal(err)
		}
		raw, err := mapBuffer(readback, 64, true)
		if err != nil {
			t.Fatal(err)
		}
		got := *(*[16]uint32)(unsafe.Pointer(&raw[0]))
		call(readback, 9, 0, 0)
		if got[0] != births || got[4] != uint32(before) || got[5] != uint32(before>>32) || got[6] != uint32(before%uint64(layer[1])) ||
			got[8] != 6 || got[9] != births || got[13] != (births+127)/128 || got[14] != 1 || got[15] != 1 {
			t.Fatalf("frame %d expected first serial %d, %d births, got header %v and indirect arguments %v", frame, before, births, got[:8], got[8:])
		}
	}
}

// One birth, no inherited velocity or motion. Verify compaction against
// actual pixel centers, including odd dimensions and translated views.
func TestWARPEventSampleCull(t *testing.T) {
	d, _ := warpWindow(t, 64, 64)
	const header = 48 + 256*8 + 16*12
	var layer = [header + 24]uint32{0: 1, 1: 1, 2: 1, 7: 1, 8: 1, 14: math.Float32bits(1), 15: math.Float32bits(3),
		51: math.Float32bits(1), 52: math.Float32bits(.002), 53: math.Float32bits(.002),
		header + 4: math.Float32bits(1), header + 7: 1}
	buf, err := d.NewParticles(len(layer)*4, 96, 48, false)
	if err != nil {
		t.Fatal(err)
	}
	defer buf.Close()
	readback, err := d.buffer(4, heapReadback, resourceCopyDest)
	if err != nil {
		t.Fatal(err)
	}
	defer release(readback)
	for _, tc := range []struct {
		width, shift float32
		want         uint32
	}{
		{64, 0, 0}, {64, 1.0 / 64, 1}, {65, 0, 1}, {65, 1.0 / 65, 0},
	} {
		matrices := [32]float32{0: 1, 5: 1, 10: 1, 15: 1, 12: tc.shift, 13: tc.shift, 16: 1, 21: 1, 26: 1, 31: 1}
		camera := ParticleCamera{Extent: [2]float32{tc.width, tc.width}}
		copy(camera.Matrices[:], unsafe.Slice((*byte)(unsafe.Pointer(&matrices)), 128))
		if err := d.Begin(64, 64, [4]float32{}); err != nil {
			t.Fatal(err)
		}
		if err := d.SimulateParticles(buf, CulledEventModule, 6, []ParticleUpdate{{Words: layer[:]}}, []ParticleStep{{X: 1, Y: 1, Camera: &camera}}, nil); err != nil {
			t.Fatal(err)
		}
		d.transition(buf.output, indirectRead, resourceCopySource)
		scalarCall(d.list, 15, readback, 0, buf.output, 4, 4)
		d.transition(buf.output, resourceCopySource, indirectRead)
		if err := d.End(); err != nil {
			t.Fatal(err)
		}
		if err := d.WaitIdle(); err != nil {
			t.Fatal(err)
		}
		raw, err := mapBuffer(readback, 4, true)
		if err != nil {
			t.Fatal(err)
		}
		got := *(*uint32)(unsafe.Pointer(&raw[0]))
		scalarCall(readback, 9, 0, 0)
		if got != tc.want {
			t.Fatalf("extent %.0f translation %.5f: got %d instances, want %d", tc.width, tc.shift, got, tc.want)
		}
	}
}

func TestWARPParticles(t *testing.T) {
	d, _ := warpWindow(t, 64, 64)
	for _, name := range []string{"vfx", "vfx_advanced", "vfx_collision", "vfx_depth", "vfx_event", "vfx_pool", "vfx_pool_variable", "vfx_ribbon", "vfx_schedule", "vfx_variable"} {
		if err := d.PrepareParticles(name + ".comp.spv"); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	mesh, err := d.NewMesh([]Vertex{
		{Position: [3]float32{-.5, -.5}, UV: [2]float32{0, 0}},
		{Position: [3]float32{.5, -.5}, UV: [2]float32{1, 0}},
		{Position: [3]float32{0, .5}, UV: [2]float32{.5, 1}},
	}, []uint32{0, 1, 2})
	if err != nil {
		t.Fatal(err)
	}
	defer mesh.Close()
	tex, err := d.NewTexture([]byte{255, 255, 255, 255}, 1, 1, true)
	if err != nil {
		t.Fatal(err)
	}
	defer tex.Close()
	// One analytical birth and a red style at age zero, in the packed
	// std430 Layer layout. The second frame hides it with zero opacity.
	const layerWords = 48 + 256*8 + 16*12
	layer := [layerWords + 8]uint32{0: 1, 1: 1, 2: 1, 7: 1, 8: 1, 14: math.Float32bits(10), 48: math.Float32bits(1), 51: math.Float32bits(1), 52: math.Float32bits(1), 53: math.Float32bits(1), layerWords + 2: math.Float32bits(.5), layerWords + 7: 1}
	buf, err := d.NewParticles(len(layer)*4, 96, 48, false)
	if err != nil {
		t.Fatal(err)
	}
	defer buf.Close()
	prog := Program{VS: dxil.LookupName("vfx.vert.spv"), PS: dxil.LookupName("vfx_additive.frag.spv")}
	for i, a := range [][2]uint32{{6, 0}, {6, 36}, {2, 48}, {16, 12}, {2, 20}, {4, 64}, {2, 80}, {6, 96}} {
		prog.Inputs = append(prog.Inputs, Input{uint32(i), a[0], 0, a[1]})
	}
	for i := range uint32(4) {
		prog.Inputs = append(prog.Inputs, Input{8 + i, 2, 1, 16 * i})
	}
	globals := [4096]float32{0: 1, 5: 1, 10: 1, 15: 1, 16: 1, 21: 1, 26: 1, 31: 1}
	bindings := Bindings{Globals: unsafe.Slice((*byte)(unsafe.Pointer(&globals)), unsafe.Sizeof(globals)), Textures: map[uint32][]*Texture{1: {tex}, 2: {tex}}}
	// A third frame runs the scheduler. Its one-node program emits
	// one particle at each tick, using the 12-byte dispatch arguments
	// written by the GPU in the dedicated dispatch buffer.
	scheduled, err := d.NewParticles(len(layer)*4+64, 96, 48, true)
	if err != nil {
		t.Fatal(err)
	}
	defer scheduled.Close()
	for frame := range 3 {
		if frame == 1 {
			layer[51] = 0
		}
		updates := []ParticleUpdate{{Words: layer[:]}}
		if frame == 2 {
			buf = scheduled
			layer[6], layer[51] = 2, math.Float32bits(1)
			updates = append(updates, ParticleUpdate{Offset: len(layer), Words: []uint32{
				1, 0, 0, 0,
				0, 2, 1, 0,
				0, 1, 0, 0,
				0, 0, 0, 0,
			}})
		}
		if err := d.Begin(64, 64, [4]float32{0, 0, 1, 1}); err != nil {
			t.Fatal(err)
		}
		if err := d.SimulateParticles(buf, "vfx.comp.spv", 3, updates, []ParticleStep{{X: 1, Y: 1}}, nil); err != nil {
			t.Fatal(err)
		}
		if err := d.DrawParticles(&prog, mesh, buf, 64, bindings); err != nil {
			t.Fatal(err)
		}
		if err := d.End(); err != nil {
			t.Fatal(err)
		}
		raw, w, h, err := d.ScreenshotRGBA()
		if err != nil {
			t.Fatal(err)
		}
		at := 4 * ((h/2)*w + w/2)
		if frame != 1 && raw[at] < 80 || frame == 1 && raw[at+2] != 255 {
			t.Fatalf("frame %d unexpected particle: %v", frame, raw[at:at+4])
		}
	}
}

func TestWARPParticleBatch(t *testing.T) {
	d, _ := warpWindow(t, 64, 64)
	// Independent direct and scheduled emitters use the same scratch slices.
	// Verify the exact indirect arguments after repeated reuse of the batch.
	const layerWords = 48 + 256*8 + 16*12
	layer := [layerWords + 8]uint32{0: 1, 1: 1, 2: 1, 7: 1, 8: 1, 14: math.Float32bits(10), 48: math.Float32bits(1), 51: math.Float32bits(1), 52: math.Float32bits(1), 53: math.Float32bits(1), layerWords + 2: math.Float32bits(.5), layerWords + 7: 1}
	schedule := [16]uint32{0: 1, 5: 2, 6: 1, 9: 1}
	var batch ParticleBatch
	var emitters [3]*Particles
	for i := range emitters {
		p, err := d.NewParticles(len(layer)*4+64, 96, 48, i != 1)
		if err != nil {
			t.Fatal(err)
		}
		defer p.Close()
		emitters[i] = p
	}
	const bytes = 8 * len(emitters)
	rb, err := d.buffer(bytes, heapReadback, resourceCopyDest)
	if err != nil {
		t.Fatal(err)
	}
	defer release(rb)
	if err := d.Begin(64, 64, [4]float32{}); err != nil {
		t.Fatal(err)
	}
	record := func() {
		updates := [2]ParticleUpdate{{Words: layer[:]}, {Offset: len(layer), Words: schedule[:]}}
		steps := [1]ParticleStep{{X: 1, Y: 1}}
		for i, p := range emitters {
			layer[0], layer[6] = 1, 2
			if i == 1 {
				layer[6] = 0
			} else if i == 2 {
				layer[0] = 0
			}
			if err := d.QueueParticles(&batch, p, "vfx.comp.spv", uint32(i+3), updates[:], steps[:], nil); err != nil {
				t.Fatal(err)
			}
		}
		layer[0] = 0
		clear(updates[:])
		clear(steps[:])
		if err := d.FlushParticles(&batch); err != nil {
			t.Fatal(err)
		}
	}
	if allocs := testing.AllocsPerRun(5, record); allocs != 0 {
		t.Errorf("warm particle batch allocated %v times", allocs)
	}
	for i, p := range emitters {
		d.transition(p.output, indirectRead, resourceCopySource)
		call(d.list, 15, rb, uintptr(i*8), p.output, 0, 8)
		d.transition(p.output, resourceCopySource, indirectRead)
	}
	if err := d.End(); err != nil {
		t.Fatal(err)
	}
	if err := d.WaitIdle(); err != nil {
		t.Fatal(err)
	}
	raw, err := mapBuffer(rb, bytes, true)
	if err != nil {
		t.Fatal(err)
	}
	got := *(*[6]uint32)(unsafe.Pointer(&raw[0]))
	call(rb, 9, 0, 0)
	if got != [6]uint32{3, 1, 4, 1, 5, 0} {
		t.Fatalf("batched indirect arguments %v", got)
	}
}
