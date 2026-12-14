package rendering

import (
	"math/bits"
	"slices"
	"testing"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/offscreen"
	"kaijuengine.com/vfx"
)

func TestVFXDensityBounds(t *testing.T) {
	b := SpriteBatch{GPU: &vfx.GPUStream{Plan: &vfx.GPUPlan{Capacity: vfx.MaxParticles}}}
	var words [vfxLayerWords]uint32
	for _, live := range []int{1, 31, 32, 33, 63, 64, 65, 257, 65537, 1000000, vfx.MaxParticles - 1, vfx.MaxParticles} {
		b.GPU.Live = live
		for _, limit := range []int{1, 2, 31, 32, 33, 47, 48, 128, 255, 256, 257, 987, live / 2, live - 1, live, live + 1} {
			if limit < 1 {
				continue
			}
			b.MaxDraw = limit
			for percent := 1; percent <= 100; percent++ {
				b.DrawPercent = percent
				n := b.gpuDrawCount(words[:], nil)
				target := (min(live, limit)*percent + 99) / 100
				if n < 1 || n > target || (target == live && n != live) {
					t.Fatalf("live %d cap %d percentage %d candidates %d target %d", live, limit, percent, n, target)
				}
			}
		}
	}
}

// Read back the shipped shader. Keep a full-density simulation in parallel
// to check that previously skipped particles recover the correct motion.
func TestVFXDensityReadback(t *testing.T) {
	spv := vfxComputeModule(t)
	l := vfx.Sparks("Budget")
	l.Capacity, l.Rate, l.Lifetime, l.Emission = 1003, 1003, matrix.Vec2{1, 1}, vfx.Emission{}
	l.Motion = []vfx.Motion{{Type: "drag", Strength: .3}}
	l.Appearance = vfx.Appearance{Shape: "spark", Blend: "additive", Color: []string{"#4180ff"}, Size: []matrix.Float{.05}, Opacity: []matrix.Float{.25}}
	p, err := vfx.Compile(vfx.NewEffect("Budget", l))
	if err != nil {
		t.Fatal(err)
	}
	player, _ := p.NewGPUPool(1, 1).Acquire()
	g := player.GPUStream(0)
	if g == nil || g.Plan.Analytical {
		t.Fatal("missing stateful layer")
	}
	words := make([]uint32, vfxInputWords(g))
	state := make([]uint32, l.Capacity*vfxStateStride/4)
	reference := make([]uint32, len(state))
	dispatch := func(cache []uint32, limit int, additive bool) []vfx.Sprite {
		t.Helper()
		input := packVFX(words, g, nil)
		b := SpriteBatch{GPU: g, MaxDraw: limit, Additive: additive}
		n := b.gpuDrawCount(input, nil)
		end := vfxSpriteOffset/4 + n*16
		out := make([]uint32, end+vfxWorkgroupSize*16)
		out[0] = 6
		for i := end; i < len(out); i++ {
			out[i] = 0xcafef00d
		}
		if err := offscreen.RunBindings(spv, [][]uint32{input, out, cache}, vfxDispatchGroups(n), 1); err != nil {
			t.Fatal(err)
		}
		if out[1] == 0 || out[1] > uint32(n) {
			t.Fatalf("wrote %d sprites for %d dispatch candidates", out[1], n)
		}
		for _, x := range out[end:] {
			if x != 0xcafef00d {
				t.Fatal("overran output")
			}
		}
		return unsafe.Slice((*vfx.Sprite)(unsafe.Pointer(&out[vfxSpriteOffset/4])), int(out[1]))
	}
	for range 60 {
		player.Step(vfx.Tick, matrix.Vec3Zero())
	}
	for _, limit := range []int{0, 512, 250, 1, 255, 256, 517, 0} {
		player.Step(vfx.Tick, matrix.Vec3{2, 3, 4})
		full := dispatch(reference, 0, true)
		got := dispatch(state, limit, limit != 250)
		if len(full) != g.Live {
			t.Fatalf("full draw %d/%d", len(full), g.Live)
		}
		if limit == 0 && (len(got) != len(full) || !slices.Equal(state, reference)) {
			t.Fatal("inexact state after restoring full density")
		}
		if limit > 0 && len(got) > limit {
			t.Fatal("exceeded hard limit")
		}
		if limit == 250 && !(got[0].Color[3] > .25 && got[0].Color[3] < 1) {
			t.Fatal("missing coverage compensation")
		}
		if limit == 512 && got[0].Color[2] <= full[0].Color[2] {
			t.Fatal("missing energy compensation")
		}
		if limit == 512 {
			// 16 of each 32 serials, selected by reversing the low bits.
			for i := range g.Live {
				serial := g.NextSerial - uint64(g.Live-i)
				if bits.Reverse32(uint32(serial))>>27 >= 16 {
					continue
				}
				at := int(serial%uint64(l.Capacity)) * vfxStateStride / 4
				if !slices.Equal(state[at:at+12], reference[at:at+12]) {
					t.Fatal("sampled a different birth serial")
				}
			}
		}
	}
}
