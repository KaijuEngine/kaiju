package rendering

import (
	"cmp"
	"slices"
	"testing"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/offscreen"
	"kaijuengine.com/vfx"
)

func testRibbon(t *testing.T) *vfx.Plan {
	t.Helper()
	l := vfx.Ribbon("Trace")
	l.Lifetime, l.Motion = matrix.Vec2{.5, .5}, nil
	l.Radius, l.Rate, l.Capacity, l.Appearance.Segments = 0, 60, 30, 8
	l.Acceleration = matrix.Vec3{.5, -1, .1}
	l.Offset = matrix.Vec3{.1, .15, -.2}
	l.Appearance.Opacity = []matrix.Float{1}
	p, err := vfx.Compile(vfx.NewEffect("Trails", l, vfx.Ribbon("Vortex")))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestVFXRibbonSelection(t *testing.T) {
	p := testRibbon(t)
	if !p.HasGPULayers(1, 240) || p.HasGPULayers(1, 241) {
		t.Fatal("threshold must count expanded segments")
	}
	player, _ := p.NewGPUPool(1, 1).Acquire()
	b := SpriteBatch{GPU: player.GPUStream(0)}
	if b.GPU == nil || b.DrawCapacity() != 240 || player.GPUStream(1) != nil {
		t.Fatal("expected GPU ballistic and CPU vortex ribbons")
	}
	if n := testing.AllocsPerRun(100, func() { player.Step(vfx.Tick, matrix.Vec3{}) }); n != 0 {
		t.Fatalf("%v allocations per tick", n)
	}
}

func TestVFXRibbonReadback(t *testing.T) {
	spv := vfxModule(t, "vfx_ribbon")
	p := testRibbon(t)
	cpu, _ := p.NewPool(1).Acquire()
	gpu, _ := p.NewGPUPool(1, 1).Acquire()
	b := SpriteBatch{GPU: gpu.GPUStream(0)}
	order := func(a, b vfx.Sprite) int {
		if a.Age != b.Age {
			return cmp.Compare(a.Age, b.Age)
		}
		return cmp.Compare(a.Phase, b.Phase)
	}
	for _, steps := range []int{5, 64, 12} {
		if steps == 12 {
			cpu.Restart()
			gpu.Restart()
		}
		for i := range steps {
			at := matrix.Vec3{matrix.Sin(matrix.Float(i) * .08), 2, matrix.Float(i) * .03}
			cpu.Step(vfx.Tick, at)
			gpu.Step(vfx.Tick, at)
		}
		want := cpu.RenderSprites(0)
		slices.SortFunc(want, order)
		for _, limit := range []int{0, 3} {
			b.MaxDraw = limit
			in := packVFX(make([]uint32, 0, vfxInputWords(b.GPU)), b.GPU, nil)
			n := b.gpuDrawCount(in, nil)
			out := make([]uint32, vfxOutputBytes(n)/4+1)
			out[len(out)-1] = 0xbeef
			if err := offscreen.RunBindings(spv, [][]uint32{in, out, make([]uint32, vfxStateStride/4)}, vfxDispatchGroups(n), 1); err != nil {
				t.Fatal(err)
			}
			if out[len(out)-1] != 0xbeef || int(out[1]) > n || n > b.DrawCapacity() {
				t.Fatalf("output overrun %d of %d", out[1], n)
			}
			if limit != 0 {
				// The middle head in the five-tick case is only two ticks old.
				if n != limit || int(out[1]) != min(limit, steps/2) {
					t.Fatalf("truncated trail has %d of %d segments", out[1], n)
				}
				continue
			}
			got := unsafe.Slice((*vfx.Sprite)(unsafe.Pointer(&out[vfxSpriteOffset/4])), int(out[1]))
			if len(got) != len(want) {
				t.Fatalf("got %d segments, want %d", len(got), len(want))
			}
			slices.SortFunc(got, order)
			for i := range got {
				a, c := (*[16]matrix.Float)(unsafe.Pointer(&got[i])), (*[16]matrix.Float)(unsafe.Pointer(&want[i]))
				for j := range a {
					if !(matrix.Abs(a[j]-c[j]) < 1e-5) {
						t.Fatalf("tick %d segment %d got %+v want %+v", steps, i, got[i], want[i])
					}
				}
			}
		}
	}
}
