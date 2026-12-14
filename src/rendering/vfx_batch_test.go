package rendering

import (
	"testing"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/offscreen"
	"kaijuengine.com/vfx"
)

func vfxTestPool(t *testing.T, count int, stateful bool) ([]vfx.Player, *SpriteBatch) {
	t.Helper()
	return vfxTestMeshPool(t, count, stateful, false)
}

func vfxTestMeshPool(t *testing.T, count int, stateful, variable bool) ([]vfx.Player, *SpriteBatch) {
	t.Helper()
	l := vfx.Mesh("Chips")
	l.Capacity, l.Rate, l.Lifetime = 256, 1200, matrix.Vec2{.25, .25}
	if variable {
		l.Lifetime[0] = .06
	}
	l.Emission = vfx.Emission{}
	l.Radius, l.Velocity, l.Spread, l.Acceleration = 0, matrix.Vec3Up(), matrix.Vec3{}, matrix.Vec3{}
	l.Appearance.Opacity = []matrix.Float{1}
	if stateful {
		l.Motion = []vfx.Motion{{Type: "drag", Strength: 2}}
	}
	p, err := vfx.Compile(vfx.NewEffect("Chips", l))
	if err != nil {
		t.Fatal(err)
	}
	pool := p.NewGPUPool(count, 16384)
	players, slots := make([]vfx.Player, count), make([]*SpriteBatch, count)
	for i := range players {
		players[i], _ = pool.AcquireSeeded(uint64(i))
		s := players[i].GPUStream(0)
		if s == nil || !s.Plan.Batched {
			t.Fatal("missing pooled mesh stream")
		}
		slots[i] = &SpriteBatch{GPU: s}
	}
	slots[0].Pooled = slots
	return players, slots[0]
}

func TestVFXPoolCapture(t *testing.T) {
	if vfxLeaseWords != 12 {
		t.Fatal("GLSL lease layout changed")
	}
	h, b := vfxTestPool(t, 1000, true)
	var state DrawInstanceViewState
	if b.capturePool(&state, nil) != 0 || state.vfx != nil {
		t.Fatal("allocated before first use")
	}
	for i := range h {
		h[i].Step(vfx.Tick, matrix.Vec3{})
	}
	b.Deactivate()
	if n := b.capturePool(&state, nil); n != 999*20 || state.vfx.batch.y != 999 || state.vfx.stateSlots != 256000 {
		t.Fatalf("pooled capture %d", n)
	}
	if a := testing.AllocsPerRun(30, func() { b.capturePool(&state, nil) }); a != 0 {
		t.Fatalf("%v allocations capturing pooled leases", a)
	}
}

func TestVFXPoolReadback(t *testing.T) {
	t.Run("fixed", func(t *testing.T) { testVFXPoolReadback(t, "vfx_pool", false) })
	t.Run("variable", func(t *testing.T) { testVFXPoolReadback(t, "vfx_pool_variable", true) })
}

func testVFXPoolReadback(t *testing.T, name string, variable bool) {
	spv := vfxModule(t, name)
	for _, stateful := range []bool{true, false} {
		h, b := vfxTestMeshPool(t, 80, stateful, variable)
		var view DrawInstanceViewState
		for i := range h {
			h[i].Step(float64(1+i%15)*vfx.Tick, matrix.Vec3{matrix.Float(i), 0, 0})
		}
		// Alternating masks shift the row indices of surviving streams.
		// Stale state would then put sprites in another lease's column.
		var state []uint32
		for frame := range 4 {
			want := make([]int, len(h))
			total := 0
			for i, m := range b.Pooled {
				h[i].Step(vfx.Tick, matrix.Vec3{matrix.Float(i), 0, 0})
				if (frame+i)%3 == 0 {
					m.Deactivate()
					continue
				}
				m.Activate()
				if frame == 2 {
					m.DrawPercent = 50
				}
				n, _ := m.gpuSampling(nil)
				want[i] = int(n)
				total += int(n)
			}
			if n := b.capturePool(&view, nil); n != total {
				t.Fatalf("got %d candidates, want %d", n, total)
			}
			v := view.vfx
			if vfxModules[v.kernel] != name+".comp.spv" {
				t.Fatal("wrong pool kernel")
			}
			if state == nil {
				state = make([]uint32, v.stateSlots*vfxStateStride/4)
			}
			out := make([]uint32, vfxOutputBytes(total)/4+1)
			out[0], out[len(out)-1] = 36, 0xbaad
			if err := offscreen.RunBindings(spv, [][]uint32{v.words, out, state}, v.batch.x, v.batch.y); err != nil {
				t.Fatal(err)
			}
			if int(out[1]) != total || out[len(out)-1] != 0xbaad || out[0] != 36 {
				t.Fatalf("indirect draw %v, want %d", out[:5], total)
			}
			for _, sprite := range unsafe.Slice((*vfx.Sprite)(unsafe.Pointer(&out[vfxSpriteOffset/4])), total) {
				k := int(sprite.Position[0])
				if k < 0 || k >= len(want) || int(sprite.Shape)&15 != 12 || sprite.Position[1] < 0 || sprite.Position[1] > .25 {
					t.Fatalf("bad sprite %+v", sprite)
				}
				want[k]--
			}
			for i, n := range want {
				if n != 0 {
					t.Fatalf("lease %d delta %d", i, n)
				}
			}
		}
	}
}
