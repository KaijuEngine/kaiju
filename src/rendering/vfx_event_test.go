package rendering

import (
	"testing"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/offscreen"
	"kaijuengine.com/vfx"
)

// Compare secondary sprites with the actual GPU parent frames. The child
// dispatch runs only after the source has expired and its history wrapped.
func TestVFXEventReadback(t *testing.T) {
	stock, secondary := vfxComputeModule(t), vfxModule(t, "vfx_event")
	draw := func(spv []byte, g *vfx.GPUStream) []vfx.Sprite {
		t.Helper()
		input := packVFX(make([]uint32, vfxInputWords(g)), g, nil)
		out := make([]uint32, vfxSpriteOffset/4+g.Live*16+1)
		out[0], out[len(out)-1] = 6, 0xfeedface
		if err := offscreen.RunBindings(spv, [][]uint32{input, out, make([]uint32, vfxStateStride/4)}, vfxDispatchGroups(g.Live), 1); err != nil {
			t.Fatal(err)
		}
		if out[1] != uint32(g.Live) || out[len(out)-1] != 0xfeedface {
			t.Fatalf("drew %d, expected %d and guard intact", out[1], g.Live)
		}
		return unsafe.Slice((*vfx.Sprite)(unsafe.Pointer(&out[vfxSpriteOffset/4])), g.Live)
	}
	for _, on := range []string{"birth", "death"} {
		t.Run(on, func(t *testing.T) {
			a := vfx.Appearance{Shape: "glow", Color: []string{"#ffffff"}, Size: []matrix.Float{1}}
			src := vfx.Layer{Name: "source", Capacity: 71, Appearance: a,
				Emission: vfx.Emission{Shape: "ball", Bursts: []vfx.Burst{{Count: 71}}},
				Lifetime: matrix.Vec2{2.75 * vfx.Tick, 2.75 * vfx.Tick},
				Radius:   3, Offset: matrix.Vec3{3, 2, 1}, Velocity: matrix.Vec3{6, 7, 8},
				Spread: matrix.Vec3{4, 8, 5}, Acceleration: matrix.Vec3{0, -12, 9}}
			dst := vfx.Layer{Name: "child", Capacity: 142, Appearance: a,
				Events:   []vfx.Event{{On: on, Count: 2, Source: src.Name, InheritVelocity: .5}},
				Lifetime: matrix.Vec2{1, 1}, Offset: matrix.Vec3{1, -4, 2},
				Velocity: matrix.Vec3{7, 2, 4}, Acceleration: matrix.Vec3{4, -10, 0}}
			p, err := vfx.Compile(vfx.NewEffect(on, src, dst))
			if err != nil {
				t.Fatal(err)
			}
			h, _ := p.NewGPUPool(1, 1).AcquireSeeded(345)
			parent, child := h.GPUStream(0), h.GPUStream(1)
			if parent == nil || child == nil || !child.Plan.Event {
				t.Fatal("missing GPU event pair")
			}
			parent.NextSerial = 1<<58 - 34
			child.NextSerial = 1<<32 - 7
			h.Step(vfx.Tick, matrix.Vec3{1, 4, 3})
			if on == "death" {
				h.Step(2*vfx.Tick, matrix.Vec3{5, 6, 7})
			}
			frames := draw(stock, parent)
			if on == "death" {
				h.Step(vfx.Tick, matrix.Vec3{9, 8, 7})
			}
			for range 7 {
				h.Step(vfx.Tick, matrix.Vec3{})
			}
			if parent.Live != 0 || child.Live != 142 {
				t.Fatal("wrong event populations")
			}
			got := draw(secondary, child)
			const dt = 7 * vfx.Tick
			dv := dst.Acceleration.Scale(dt)
			for _, f := range frames {
				v := dst.Velocity.Add(f.Velocity.Scale(.5))
				pos := f.Position.Add(dst.Offset).Add(v.Add(dv.Scale(.5)).Scale(dt))
				count := 0
				for _, b := range got {
					if b.Position.Subtract(pos).Length() < .0001 && b.Velocity.Subtract(v.Add(dv)).Length() < .0001 {
						count++
					}
				}
				if count != 2 {
					t.Fatalf("expected two children at %v with velocity %v, got %d", pos, v.Add(dv), count)
				}
			}
		})
	}
}

// A diamond-shaped dependency graph, including two rules on one cohort,
// repeated trigger requests and a receiver with its own rate. Dispatch only
// the leaf, after every source ring has wrapped. The reference has no random
// spatial spread, so CPU and GPU can be compared independently of ordering.
func TestVFXEventGraphReadback(t *testing.T) {
	t.Run("analytical", func(t *testing.T) { checkVFXEventGraph(t, false) })
	t.Run("stateful", func(t *testing.T) { checkVFXEventGraph(t, true) })
}

func checkVFXEventGraph(t *testing.T, stateful bool) {
	spv := vfxModule(t, "vfx_event")
	a := vfx.Appearance{Shape: "glow", Color: []string{"#ffffff"}, Size: []matrix.Float{1}}
	layer := func(name string, n matrix.Float, vel matrix.Vec3, rules ...vfx.Event) vfx.Layer {
		return vfx.Layer{Name: name, Capacity: 512, Lifetime: matrix.Vec2{n * vfx.Tick, n * vfx.Tick},
			Offset: vel.Scale(.1), Velocity: vel, Acceleration: vel.Scale(-.4), Events: rules, Appearance: a}
	}
	root := layer("root", 3.2, matrix.Vec3{11, 8, 4})
	root.Rate = 120
	b := layer("left", 3, matrix.Vec3{5, -7, 9},
		vfx.Event{On: "birth", Count: 1, Source: "root", InheritVelocity: .5},
		vfx.Event{On: "trigger", Count: 1, Name: "pulse"})
	b.Rate = 60
	c := layer("right", 2.8, matrix.Vec3{2, 6, 5}, vfx.Event{On: "death", Source: "root", Count: 1, InheritVelocity: .8})
	d := layer("join", 5, matrix.Vec3{7, 9, 3},
		vfx.Event{On: "threshold", Source: "left", Threshold: .5, Count: 2, InheritVelocity: .3},
		vfx.Event{On: "threshold", Source: "left", Threshold: .6, Count: 1, InheritVelocity: .9},
		vfx.Event{On: "death", Source: "right", Count: 1, InheritVelocity: .6},
		vfx.Event{On: "birth", Source: "right", Count: 1, InheritVelocity: .4})
	leaf := layer("leaf", 3, matrix.Vec3{-9, 4, -7},
		vfx.Event{On: "death", Source: "join", Count: 3, InheritVelocity: .5})
	if stateful {
		leaf.Rate = 60
		leaf.Motion = []vfx.Motion{
			{Type: "drag", Strength: 2},
			{Type: "spline", Strength: .01, Points: []matrix.Vec3{{1, 1, 0}, {0, 1, 2}, {3, -1, 1}}},
		}
		leaf.WindResponse = .7
	}
	plan, err := vfx.Compile(vfx.NewEffect("diamond", leaf, d, c, b, root))
	if err != nil {
		t.Fatal(err)
	}
	cpu, _ := plan.NewPool(1).Acquire()
	gpu, _ := plan.NewGPUPool(1, 1).Acquire()
	for i := range 5 {
		if gpu.GPUStream(i) == nil {
			t.Fatalf("missing stream %d", i)
		}
		gpu.GPUStream(i).NextSerial = 1<<44 - 3
	}
	for i := range 36 {
		for _, h := range []vfx.Player{gpu, cpu} {
			h.SetWind(matrix.Vec3{matrix.Float(i), -1, 0})
			if i%2 == 0 {
				h.Trigger("pulse")
			}
			h.Step(vfx.Tick, matrix.Vec3{matrix.Float(i), -5, 6})
		}
	}
	s := gpu.GPUStream(0)
	want := cpu.Sprites(0)
	if s.Live != len(want) || s.Live < 128 {
		t.Fatalf("expected a multi-workgroup draw: %d, CPU %d", s.Live, len(want))
	}
	buf := make([]uint32, vfxInputWords(s))
	packVFXPoints(buf, s.Plan.Points)
	input := packVFX(buf, s, nil)
	if len(input)+vfxPointWords(len(s.Plan.Points)) != len(buf) {
		t.Fatal("full graph used unexpected number of records")
	}
	if n := testing.AllocsPerRun(50, func() { packVFX(buf, s, nil) }); n != 0 {
		t.Fatalf("%v allocations packing a graph", n)
	}
	// Restart immediately after capture. No references to the lease may be
	// used to finish dispatch, even if an ancestor isn't visible this frame.
	gpu.Restart()
	out := make([]uint32, vfxSpriteOffset/4+len(want)*16+1)
	out[0], out[len(out)-1] = 6, 0xfeedface
	if s.Plan.Analytical == stateful {
		t.Fatal("incorrect graph backend")
	}
	state := make([]uint32, vfxStateSlots(leaf.Capacity, s.Plan.Analytical)*vfxStateStride/4)
	if err := offscreen.RunBindings(spv, [][]uint32{buf, out, state}, vfxDispatchGroups(len(want)), 1); err != nil {
		t.Fatal(err)
	}
	if out[1] != uint32(len(want)) || out[len(out)-1] != 0xfeedface {
		t.Fatalf("incorrect count %d or corrupted guard", out[1])
	}
	got := unsafe.Slice((*vfx.Sprite)(unsafe.Pointer(&out[vfxSpriteOffset/4])), len(want))
	for _, expected := range want {
		found := false
		for j, actual := range got {
			if actual.Position.Distance(expected.Position) < .0001 && actual.Velocity.Distance(expected.Velocity) < .0001 && matrix.Abs(actual.Age-expected.Age) < .0001 {
				got[j] = got[len(got)-1]
				got = got[:len(got)-1]
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("missing %v / %v at age %g, first remaining %v", expected.Position, expected.Velocity, expected.Age, got[0])
		}
	}
}
