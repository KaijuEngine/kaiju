package rendering

import (
	"slices"
	"testing"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/offscreen"
	"kaijuengine.com/vfx"
)

func TestVFXProceduralStorage(t *testing.T) {
	l := vfx.Sparks("Guides")
	l.Capacity, l.Lifetime = 1024, matrix.Vec2{1, 1}
	l.Motion = []vfx.Motion{
		{Type: "flock", Radius: 1, Strength: .3},
		{Type: "morph", Points: make([]matrix.Vec3, 4095), Strength: .3},
	}
	l.Motion[1].Points[4094] = matrix.Vec3{.3, 2, 1}
	p, err := vfx.Compile(vfx.NewEffect("Storage", l))
	if err != nil {
		t.Fatal(err)
	}
	h, _ := p.NewGPUPool(1, 1).Acquire()
	s := h.GPUStream(0)
	limits := GPUPhysicalDeviceLimits{MaxStorageBufferRange: uint32(vfxInputWords(s) * 4), MaxComputeWorkGroupCount: [3]uint32{8, 1, 1}}
	if !vfxFitsDevice(limits, p, 1, 1, 1) {
		t.Fatal("exactly fitting procedural inputs rejected")
	}
	limits.MaxStorageBufferRange--
	if vfxFitsDevice(limits, p, 1, 1, 1) {
		t.Fatal("did not charge for the point table")
	}
	limits.MaxStorageBufferRange++
	limits.MaxComputeWorkGroupCount[0]--
	if vfxFitsDevice(limits, p, 1, 1, 1) {
		t.Fatal("draw limit masked oversized flock dispatch")
	}
	words := make([]uint32, vfxInputWords(s))
	packVFXPoints(words, s.Plan.Points)
	for range 80 {
		h.Step(vfx.Tick, matrix.Vec3{})
		if len(packVFX(words, s, nil)) > len(words)-4096*4 {
			t.Fatal("frame upload overlaps the point table")
		}
	}
	last := words[len(words)-8:]
	if !slices.Equal(last, []uint32{floatWord(.3), floatWord(2), floatWord(1), 0, 0, 0, 0, 0}) {
		t.Fatal("unexpected tail of odd-length point table", last)
	}
}

func runProcedural(t *testing.T, spv []byte, view *vfxView, bindings [][]uint32) {
	t.Helper()
	var passes []offscreen.Pass
	var pushes []uint32
	view.proceduralPasses(func(groups, control uint32) {
		passes = append(passes, offscreen.Pass{SPIRV: spv, GroupsX: groups, GroupsY: 1})
		pushes = append(pushes, control)
	})
	if err := offscreen.RunBindingsPushed(passes, bindings, pushes); err != nil {
		t.Fatal(err)
	}
}

func TestVFXProceduralReadback(t *testing.T) {
	spv := vfxModule(t, "vfx_advanced")
	l := vfx.Layer{
		Name: "Orbit", Capacity: 251, Rate: 2400, Lifetime: matrix.Vec2{.11, .11},
		WindResponse: .4, Velocity: matrix.Vec3{1, 2, -1},
		Appearance: vfx.Appearance{Shape: "glow", Color: []string{"#ffffff"}, Size: []matrix.Float{.08}},
	}
	// Match deterministic operations, including negative coordinates,
	// moving origins, a fractional lifetime and a grid at a nonzero offset.
	l.Motion = []vfx.Motion{
		{Type: "curl", Frequency: .92, Speed: -1.3, Strength: 3.7, Seed: 513},
		{Type: "repel", Center: matrix.Vec3{.6, .2, -.8}, Radius: 9, Strength: 4},
		{Type: "attract", Center: matrix.Vec3{-.4, .5, .2}, Strength: 1.5},
		{Type: "drag", Strength: .6},
		{Type: "morph", Points: []matrix.Vec3{{.5, .5, .5}}, Strength: .02},
		{Type: "field", Strength: 2, Radius: 8, Center: matrix.Vec3{1, -1, 2}, Points: []matrix.Vec3{
			{.4, 1, 0}, {1, 2, 0}, {2, 0, 0}, {1, 1, 0}, {0, 1, 0}, {0, 2, 0}, {1, 1, 0}, {0, 1, 1},
		}},
	}
	t.Run("stack", func(t *testing.T) { checkVFXDispatch(t, spv, l) })
	l.Motion = []vfx.Motion{{Type: "spline", Strength: 1, Points: []matrix.Vec3{{}, {.15, .2, 0}, {0, 1, .4}}}}
	t.Run("spline", func(t *testing.T) { checkVFXDispatch(t, spv, l) })
}

// Compare an uninterrupted simulation against a render gap across death,
// rebirth and serial slot reuse. A draw cap must never thin the sample.
func TestVFXFlockReadback(t *testing.T) {
	spv := vfxModule(t, "vfx_advanced")
	l := vfx.Layer{Name: "Swarm", Capacity: 301, Rate: 4200, Lifetime: matrix.Vec2{.075, .075},
		Radius: .36, Spread: matrix.Vec3{.1, .5, .2},
		Appearance: vfx.Appearance{Shape: "glow", Color: []string{"#ffffff"}, Size: []matrix.Float{.12}},
		Motion:     []vfx.Motion{{Type: "flock", Radius: 1.5, Strength: 4}, {Type: "oscillate", Axis: matrix.Vec3Up(), Frequency: 2, Strength: .16}},
	}
	p, err := vfx.Compile(vfx.NewEffect("Swarm", l))
	if err != nil {
		t.Fatal(err)
	}
	h, _ := p.NewGPUPool(1, 1).Acquire()
	s := h.GPUStream(0)
	if s == nil || !s.Plan.Flock {
		t.Fatal("missing GPU flock")
	}
	newView := func() *vfxView {
		return &vfxView{words: make([]uint32, vfxInputWords(s)), flock: newVFXFlock(s.HistoryCapacity())}
	}
	a, b := newView(), newView()
	state := make([]uint32, (l.Capacity+vfxFlockSamples)*vfxStateStride/4)
	replay := make([]uint32, len(state))
	draw := func(v *vfxView, particles []uint32, limit int) {
		t.Helper()
		v.words = packVFX(v.words, s, nil)
		v.flock.capture(s)
		batch := SpriteBatch{GPU: s, MaxDraw: limit}
		n := batch.gpuDrawCount(v.words, nil)
		v.groups = vfxDispatchGroups(n)
		out := make([]uint32, vfxSpriteOffset/4+n*16)
		out[0] = 6
		runProcedural(t, spv, v, [][]uint32{v.words, out, particles})
		if out[1] != uint32(n) {
			t.Fatalf("tick %d: drew %d, want %d", s.Tick, out[1], n)
		}
		// The fused draw uses register values, while the capped draw reads
		// storage. Match by position and velocity since workgroups can emit
		// in any order and the draw budget changes opacity.
		type motion [6]uint32
		live := make(map[motion]int, s.Live)
		for i := range s.Live {
			serial := s.NextSerial - uint64(s.Live-i)
			slot := int(serial % uint64(l.Capacity))
			p := particles[slot*(vfxStateStride/4):]
			if p[0] != uint32(serial) || p[11] != uint32(s.Tick) {
				t.Fatalf("tick %d slot %d: serial %d updated %d, want serial %d", s.Tick, slot, p[0], p[11], serial)
			}
			live[motion{p[4], p[5], p[6], p[8], p[9], p[10]}]++
		}
		for i := range n {
			sprite := out[vfxSpriteOffset/4+i*16:]
			m := motion{sprite[0], sprite[1], sprite[2], sprite[12], sprite[13], sprite[14]}
			if live[m] == 0 {
				t.Fatalf("tick %d draw limit %d: sprite %d does not match a live particle", s.Tick, limit, i)
			}
			live[m]--
		}
	}
	for tick := range 9 {
		h.Step(vfx.Tick, matrix.Vec3{matrix.Float(tick) * .03, 0, 0})
		if tick < 4 {
			continue
		}
		draw(a, state, 0)
		if tick == 4 || tick == 8 {
			draw(b, replay, 17)
			for i, word := range state {
				if word != replay[i] {
					const stride = vfxStateStride / 4
					t.Fatalf("flock diverged at tick %d slot %d word %d: full %#08x, capped replay %#08x",
						tick, i/stride, i%stride, word, replay[i])
				}
			}
		}
	}
}

// CPU and GPU use independent random sequences. Verify per-particle
// oscillation and target selection against the GPU's own stable phase.
func TestVFXPhaseReadback(t *testing.T) {
	spv := vfxModule(t, "vfx_advanced")
	points := []matrix.Vec3{{1, 2, 3}, {3, 0, 2}, {-2, -1, 1}}
	l := vfx.Layer{Name: "Phase", Capacity: 131, Lifetime: matrix.Vec2{1, 1},
		Emission:   vfx.Emission{Bursts: []vfx.Burst{{Count: 131}}},
		Appearance: vfx.Appearance{Shape: "glow", Color: []string{"#ffffff"}, Size: []matrix.Float{.08}},
		Motion:     []vfx.Motion{{Type: "oscillate", Axis: matrix.Vec3Up(), Frequency: 3, Strength: .4}, {Type: "morph", Points: points, Strength: 1}},
	}
	p, err := vfx.Compile(vfx.NewEffect("Phase", l))
	if err != nil {
		t.Fatal(err)
	}
	h, _ := p.NewGPUPool(1, 1).Acquire()
	for range 2 {
		h.Step(vfx.Tick, matrix.Vec3{})
	}
	s := h.GPUStream(0)
	if s == nil {
		t.Fatal("missing GPU stream")
	}
	v := vfxView{words: make([]uint32, vfxInputWords(s)), groups: vfxDispatchGroups(s.Live)}
	packVFXPoints(v.words, s.Plan.Points)
	packVFX(v.words, s, nil)
	out := make([]uint32, vfxSpriteOffset/4+s.Live*16)
	runProcedural(t, spv, &v, [][]uint32{v.words, out, make([]uint32, l.Capacity*vfxStateStride/4)})
	if out[1] != uint32(l.Capacity) {
		t.Fatal("missing phase particles")
	}
	for _, b := range unsafe.Slice((*vfx.Sprite)(unsafe.Pointer(&out[vfxSpriteOffset/4])), s.Live) {
		op := s.Plan.Motion[0]
		d := op.Axis.Scale(op.Gain * matrix.Cos(.5*op.Frequency+b.Phase*6.28318530718))
		target := points[int(b.Phase*matrix.Float(len(points)))]
		want := d.Add(target.Subtract(d).Shrink(59))
		if !(b.Position.Distance(want) < 1e-5) {
			t.Fatalf("phase %v: got %v, want %v", b.Phase, b.Position, want)
		}
	}
}
