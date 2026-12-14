package rendering

import (
	"slices"
	"testing"
	"unsafe"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	"kaijuengine.com/vfx"
)

func TestVFXComputeLayout(t *testing.T) {
	// Offsets and strides consumed by the three std430 blocks in vfx.comp.
	var h vfxLayerHeader
	if unsafe.Offsetof(h.sampling) != 92 || unsafe.Offsetof(h.planes) != 96 || unsafe.Offsetof(h.curve) != 192 ||
		unsafe.Offsetof(h.motion) != 8384 || unsafe.Sizeof(h) != 9152 ||
		unsafe.Sizeof(vfx.GPUStyle{}) != 32 || unsafe.Sizeof(vfx.GPUMotion{}) != 48 ||
		unsafe.Sizeof(vfx.GPUTick{}) != 32 || unsafe.Sizeof(vfx.Sprite{}) != 64 ||
		vfxStateStride != 48 || vfxSpriteOffset != 32 || vfxWorkgroupSize != 128 {
		t.Fatal("GPU VFX layout no longer matches vfx.comp")
	}
}

func TestVFXPackSnapshot(t *testing.T) {
	layer := vfx.Layer{
		Name: "Path", Capacity: 3, Rate: 60, Lifetime: matrix.Vec2{.05, .05},
		Offset: matrix.Vec3{2}, Radius: 3, Velocity: matrix.Vec3{4, 5, 6}, Spread: matrix.Vec3{7, 8, 9},
		Emission: vfx.Emission{Shape: "ball"}, Acceleration: matrix.Vec3{0, -1}, WindResponse: 2,
		Motion:     []vfx.Motion{{Type: "turbulence", Strength: 60, Frequency: 3, Speed: 5, Seed: 20}},
		Appearance: vfx.Appearance{Shape: "spark", Color: []string{"#ff0000"}, Size: []matrix.Float{2}, Aspect: 3},
	}
	p, err := vfx.Compile(vfx.Effect{Version: vfx.Version, Name: "Test", Layers: []vfx.Layer{layer}})
	if err != nil {
		t.Fatal(err)
	}
	player, _ := p.NewGPUPool(1, 1).Acquire()
	s := player.GPUStream(0)
	words := make([]uint32, 0, vfxInputWords(s))
	if got := packVFX(words, s, nil); len(got) != vfxLayerWords || got[0] != 0 {
		t.Fatalf("empty stream packed %d words, live %d", len(got), got[0])
	}
	for i := range 5 {
		player.SetWind(matrix.Vec3{0, matrix.Float(i)})
		player.Step(vfx.Tick, matrix.Vec3{matrix.Float(i)})
	}
	planes := make([]geometry.Plane, 6)
	planes[5] = geometry.Plane{Normal: matrix.Vec3{0, 0, -1}, Dot: 9}
	got := packVFX(words, s, planes)
	if len(got) != cap(words) {
		t.Fatalf("full ring used %d of %d words", len(got), cap(words))
	}
	check := func(at int, want ...uint32) {
		t.Helper()
		if part := got[at : at+len(want)]; !slices.Equal(part, want) {
			t.Fatalf("word %d: got %v, want %v", at, part, want)
		}
	}
	f := floatWord
	check(0, 3, 3, 3, 1, 2, 0, 2, 4, 0, 3, s.Plan.Seed, 6)
	// Weighted untextured sparks use the opacity-bounded footprint bit.
	check(12, uint32(s.Generation), 0, f(3), f(3|1<<14), f(4), f(5), f(6), f(3), f(7), f(8), f(9))
	check(44, 0, 0, f(-1), f(9))
	check(48+255*8, f(1), 0, 0, f(1), f(2), f(6))
	check(8384/4, 1, f(1), f(3), f(5), 0, 0, 0, 0, 20)
	// A later step overwrites the oldest ring entry. The render snapshot
	// must still contain the prior three ticks in chronological order.
	player.Step(vfx.Tick, matrix.Vec3Zero())
	for i := range 3 {
		check(vfxLayerWords+8*i, f(matrix.Float(i+4)), 0, 0, uint32(i+2), 0, f(matrix.Float(3+2*i)), 0, 1)
	}
	// The oldest active serial modulo capacity needs its high word, too.
	rollover := *s
	rollover.NextSerial, rollover.Generation = (1<<32)+4, (1<<32)+7
	got = packVFX(words, &rollover, nil)
	check(4, 1, 1, 2)
	check(11, 0, 7, 1)
	if n := testing.AllocsPerRun(100, func() { packVFX(words, s, planes) }); n != 0 {
		t.Fatalf("packing allocated %g times", n)
	}
}

func TestVFXPackLeaseSeed(t *testing.T) {
	p, err := vfx.Compile(vfx.NewEffect("Ring", vfx.Shockwave("Pulse")))
	if err != nil {
		t.Fatal(err)
	}
	pool := p.NewGPUPool(2, 1)
	fixed, _ := pool.Acquire()
	custom, _ := pool.AcquireSeeded(1 << 48)
	a, b := fixed.GPUStream(0), custom.GPUStream(0)
	if a.Plan != b.Plan || a.Seed != a.Plan.Seed || a.Seed == b.Seed {
		t.Fatal("shared plan or lease seeds are wrong")
	}
	words := make([]uint32, vfxInputWords(a))
	for _, stream := range []*vfx.GPUStream{b, a} {
		if packVFX(words, stream, nil)[10] != stream.Seed {
			t.Fatal("GPU snapshot did not capture the current lease seed")
		}
	}
}
