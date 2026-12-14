package rendering

import (
	"cmp"
	"slices"
	"testing"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/vfx"
)

func TestVFXVariableReadback(t *testing.T) {
	for _, mode := range []string{"analytical", "stateful", "spline", "collision"} {
		t.Run(mode, func(t *testing.T) {
			module := "vfx_variable"
			l := vfx.Layer{
				Name: "Variable", Capacity: 521, Rate: 6000,
				Lifetime:   matrix.Vec2{1.25 * vfx.Tick, 11.25 * vfx.Tick},
				Appearance: vfx.Appearance{Shape: "glow", Color: []string{"#ffffff"}, Size: []matrix.Float{1}},
				Velocity:   matrix.Vec3{0, 60, 0},
			}
			if mode == "stateful" {
				l.WindResponse = 1
			} else if mode == "spline" {
				l.Motion = []vfx.Motion{{Type: "spline", Strength: 1, Points: []matrix.Vec3{{}, {0, 1, 0}}}}
			} else if mode == "collision" {
				module = "vfx_collision"
				l.Collision = vfx.Collision{Shape: "plane", Center: matrix.Vec3{0, 2.5},
					Normal: matrix.Vec3Down(), Response: "bounce", Restitution: .5}
			}
			spv := vfxModule(t, module)
			p, err := vfx.Compile(vfx.NewEffect(mode, l))
			if err != nil {
				t.Fatal(err)
			}
			h, _ := p.NewGPUPool(1, 1).Acquire()
			g := h.GPUStream(0)
			if g == nil || !g.Plan.Variable || g.Plan.Analytical != (mode == "analytical") {
				t.Fatal("unexpected variable lifetime execution path")
			}
			g.NextSerial = 1<<32 - 230
			input := make([]uint32, vfxInputWords(g))
			packVFXPoints(input, g.Plan.Points)
			state := make([]uint32, vfxStateSlots(l.Capacity, g.Plan.Analytical)*vfxStateStride/4)
			draw := func(cache []uint32, limit int) []vfx.Sprite {
				t.Helper()
				words := packVFX(input, g, nil)
				batch := SpriteBatch{GPU: g, MaxDraw: limit}
				n := batch.gpuDrawCount(words, nil)
				out := make([]uint32, vfxSpriteOffset/4+n*16+1)
				out[0], out[len(out)-1] = 6, 0xdeadbeef
				view := vfxView{words: words, groups: vfxDispatchGroups(n)}
				runProcedural(t, spv, &view, [][]uint32{input, out, cache})
				if out[1] != uint32(n) || out[len(out)-1] != 0xdeadbeef {
					t.Fatalf("tick %d: drew %d, expected %d with guard intact", g.Tick, out[1], n)
				}
				got := unsafe.Slice((*vfx.Sprite)(unsafe.Pointer(&out[vfxSpriteOffset/4])), n)
				slices.SortFunc(got, func(a, b vfx.Sprite) int {
					return cmp.Or(cmp.Compare(a.Position[0], b.Position[0]), cmp.Compare(a.Age, b.Age), cmp.Compare(a.Phase, b.Phase))
				})
				return got
			}
			for tick := range 16 {
				h.SetWind(matrix.Vec3{0, 0, matrix.Float(tick)})
				h.Step(vfx.Tick, matrix.Vec3{matrix.Float(tick), 0, 0})
				if tick == 4 {
					draw(state, 0)
				}
				if tick == 9 {
					draw(state, 17)
				}
			}
			got := draw(state, 0)
			// Resume across a render gap with holes, expired particles,
			// aliased cache slots and previously downsampled populations.
			if !slices.Equal(got, draw(make([]uint32, len(state)), 0)) {
				t.Fatal("cached and reconstructed motion diverged")
			}
			if h.Dropped(0) == 0 {
				t.Fatal("expected saturation")
			}
			if mode == "spline" {
				for _, b := range got {
					if !(b.Position[1] >= 0 && b.Position[1] <= 1.0001) {
						t.Fatalf("invalid spline position %+v", b)
					}
				}
				return
			}
			a, b := g.History()
			history := slices.Concat(a, b)
			for i, tick := range history {
				age := matrix.Float(len(history) - 1 - i)
				height := age
				if mode == "collision" && age >= 3 {
					height = 2.5 - .5*(age-3)
				}
				end := uint32(g.NextSerial)
				if i+1 < len(history) {
					end = history[i+1].First
				}
				n := matrix.Float(end - tick.First)
				// Every surviving birth is in a distinct stratum. Longest
				// life comes first, so normalized age increases within a tick.
				for j := range tick.Count {
					b := got[0]
					got = got[1:]
					span := g.Plan.Lifetime - g.Plan.MinLifetime
					maxLife := g.Plan.Lifetime - span*matrix.Float(j)/n
					minLife := g.Plan.Lifetime - span*matrix.Float(j+1)/n
					if !(b.Position[0] == tick.Origin[0] && matrix.Abs(b.Position[1]-height) < .0001 &&
						b.Age >= age/maxLife-.0001 && b.Age <= age/minLife+.0001 && b.Age < 1) {
						t.Fatalf("tick %d rank %d: unexpected sprite %+v", i, j, b)
					}
				}
			}
			if len(got) != 0 {
				t.Fatal("more sprites than live births")
			}
		})
	}
}

// Appending births should leave sampled survivors unchanged when the period
// and quota stay constant, even as the newest serial crosses 2^32.
func TestVFXVariableSampling(t *testing.T) {
	spv := vfxModule(t, "vfx_variable")
	l := vfx.Layer{Name: "stream", Capacity: 1000, Rate: 1260,
		Emission: vfx.Emission{Bursts: []vfx.Burst{{Count: 579}}},
		Lifetime: matrix.Vec2{1, 2}, Radius: 5,
		Appearance: vfx.Appearance{Shape: "glow", Color: []string{"#ffffff"}, Size: []matrix.Float{1}}}
	p, err := vfx.Compile(vfx.NewEffect("sampling", l))
	if err != nil {
		t.Fatal(err)
	}
	h, _ := p.NewGPUPool(1, 1).Acquire()
	g := h.GPUStream(0)
	g.NextSerial = 1<<32 - 610
	b := SpriteBatch{GPU: g, MaxDraw: 256}
	draw := func() map[matrix.Vec3]bool {
		t.Helper()
		h.Step(vfx.Tick, matrix.Vec3{})
		input := packVFX(make([]uint32, vfxInputWords(g)), g, nil)
		n := b.gpuDrawCount(input, nil)
		out := make([]uint32, vfxSpriteOffset/4+n*16)
		out[0] = 6
		view := vfxView{words: input, groups: vfxDispatchGroups(n)}
		runProcedural(t, spv, &view, [][]uint32{input, out, make([]uint32, vfxStateStride/4)})
		if out[1] == 0 || out[1] > uint32(n) {
			t.Fatalf("invalid visible count %d", out[1])
		}
		sampled := map[matrix.Vec3]bool{}
		for _, s := range unsafe.Slice((*vfx.Sprite)(unsafe.Pointer(&out[vfxSpriteOffset/4])), int(out[1])) {
			sampled[s.Position] = true
		}
		return sampled
	}
	first, second := draw(), draw()
	for point := range first {
		if !second[point] {
			t.Fatalf("lost sampled survivor %v on append", point)
		}
	}
}
