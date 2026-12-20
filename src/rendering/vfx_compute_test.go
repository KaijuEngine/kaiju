package rendering

import (
	"cmp"
	"os"
	"slices"
	"testing"
	"unsafe"

	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/offscreen"
	"kaijuengine.com/vfx"
)

// Use the shipped module, packed snapshots and persistent state. With no
// random spread, particles of equal age share all fields except phase/spin.
// The compactor is free to return workgroups in any order.
func TestVFXComputeReadback(t *testing.T) {
	spv := vfxComputeModule(t)
	layer := vfx.Layer{
		Name: "Sparks", Capacity: 251, Rate: 2400, Lifetime: matrix.Vec2{.11, .11},
		Velocity: matrix.Vec3{1, 2, -1}, Acceleration: matrix.Vec3{0, -6},
		Appearance: vfx.Appearance{
			Shape: "spark", Color: []string{"#ff0080", "#88aaff"}, Size: []matrix.Float{.02, .08},
			Aspect: 2, Emission: 3, Opacity: []matrix.Float{0, 1},
		},
	}
	t.Run("analytical", func(t *testing.T) { checkVFXDispatch(t, spv, layer) })
	layer.WindResponse = .75
	layer.Motion = []vfx.Motion{
		{Type: "vortex", Axis: matrix.Vec3Up(), Strength: 1.2},
		{Type: "drag", Strength: 2},
		{Type: "turbulence", Strength: 4, Frequency: .8, Speed: -1, Seed: 123},
	}
	t.Run("stateful", func(t *testing.T) { checkVFXDispatch(t, spv, layer) })
}

func vfxComputeModule(t *testing.T) []byte {
	return vfxModule(t, "vfx")
}

func vfxModule(t *testing.T, name string) []byte {
	t.Helper()
	if os.Getenv("KAIJU_TEST_VULKAN") == "" {
		t.Skip("set KAIJU_TEST_VULKAN=1 for VFX compute parity")
	}
	spv, err := os.ReadFile("../editor/editor_embedded_content/editor_content/renderer/spv/" + name + ".comp.spv")
	if err != nil {
		t.Fatal(err)
	}
	return spv
}

func checkVFXDispatch(t *testing.T, spv []byte, layer vfx.Layer) {
	p, err := vfx.Compile(vfx.Effect{Version: vfx.Version, Name: "Parity", Layers: []vfx.Layer{layer}})
	if err != nil {
		t.Fatal(err)
	}
	cpuPool, gpuPool := p.NewPool(1), p.NewGPUPool(1, 1)
	cpu, _ := cpuPool.Acquire()
	gpu, _ := gpuPool.Acquire()
	stream := gpu.GPUStream(0)
	if stream == nil || stream.Plan.Analytical != (len(layer.Motion) == 0) {
		t.Fatal("unexpected execution mode")
	}
	state := make([]uint32, layer.Capacity*vfxStateStride/4)
	var flock *vfxFlock
	if stream.Plan.Flock {
		flock = newVFXFlock(stream.HistoryCapacity())
		state = make([]uint32, (layer.Capacity+vfxFlockSamples)*vfxStateStride/4)
	}
	if stream.Plan.Analytical {
		state = state[:vfxStateStride/4]
	}
	input := make([]uint32, vfxInputWords(stream))
	packVFXPoints(input, stream.Plan.Points)
	output := make([]uint32, vfxSpriteOffset/4+layer.Capacity*16)
	check := func(planes []geometry.Plane) {
		t.Helper()
		clear(output)
		output[0] = 6
		packVFX(input, stream, planes)
		bindings := [][]uint32{input, output, state}
		groups := vfxDispatchGroups(stream.Live)
		if stream.Plan.Procedural {
			view := vfxView{flock: flock, words: input, groups: groups}
			if flock != nil {
				flock.capture(stream)
			}
			runProcedural(t, spv, &view, bindings)
		} else if err := offscreen.RunBindings(spv, bindings, groups, 1); err != nil {
			t.Fatal(err)
		}
		want := make([]vfx.Sprite, layer.Capacity)
		want = want[:captureSpriteBlock(want, cpu.Sprites(0), planes)]
		if !slices.Equal(output[:5], []uint32{6, uint32(len(want)), 0, 0, 0}) {
			t.Fatalf("tick %d: indirect command %v, expected %d visible sprites", stream.Tick, output[:5], len(want))
		}
		got := decodeVFXOutput(output, len(want))
		byAge := func(a, b vfx.Sprite) int { return cmp.Compare(a.Age, b.Age) }
		slices.SortFunc(got, byAge)
		slices.SortFunc(want, byAge)
		for i, a := range got {
			b := want[i]
			if !(a.Position.Distance(b.Position) <= 1e-5 && a.Velocity.Distance(b.Velocity) <= 1e-4 &&
				matrix.Abs(a.Age-b.Age) <= 1e-6 && a.Color == b.Color && float32(a.Width) == float32(b.Width) &&
				float32(a.Height) == float32(b.Height) && a.Shape == b.Shape && a.Phase >= 0 && a.Phase < 1 && a.Spin >= -1 && a.Spin < 1) {
				t.Fatalf("tick %d sprite %d: GPU %+v CPU %+v", stream.Tick, i, a, b)
			}
		}
	}
	advance := func(ticks int) {
		for i := range ticks {
			for _, player := range []vfx.Player{cpu, gpu} {
				player.SetWind(matrix.Vec3{1, matrix.Float(i), 2})
				player.Step(vfx.Tick, matrix.Vec3{matrix.Float(4*(i%2) - 2), matrix.Float(i)})
			}
		}
	}
	advance(4)
	check([]geometry.Plane{{Normal: matrix.Vec3{1}}}) // mixed visibility, partial workgroup
	advance(1)
	check(nil) // recover the hidden particles
	advance(5)
	check(nil)                                                  // replay missing ticks, wrap history and refill dropped slots
	check([]geometry.Plane{{Normal: matrix.Vec3{1}, Dot: -20}}) // paused, fully culled
	advance(12)
	check(nil) // all IDs replaced between captures
	gpu.Restart()
	cpu.Restart()
	advance(3)
	check(nil) // stale state must not survive a generation change
	// Reuse the same persistent buffers and verify that a new lease's seed
	// reaches the GPU turbulence field, including its high 32 bits.
	cpu.Release()
	gpu.Release()
	cpu, _ = cpuPool.AcquireSeeded(1 << 48)
	gpu, _ = gpuPool.AcquireSeeded(1 << 48)
	advance(3)
	check(nil)
}

// Match the vfx-million benchmark after warmup. Prove that the measured
// dispatch draws the entire population, including a partial final workgroup.
func TestVFXComputeMillion(t *testing.T) {
	spv := vfxComputeModule(t)
	const count = 1_000_000
	layer := vfx.Layer{
		Name: "Field", Capacity: count, Rate: count, Lifetime: matrix.Vec2{1, 1},
		Radius: 1.3, Emission: vfx.Emission{Shape: "ball"}, Spread: matrix.Vec3{.13, .13, .13},
		Appearance: vfx.Appearance{Shape: "spark", Blend: "additive", Size: []matrix.Float{.006}, Aspect: 2,
			Color: []string{"#602bf0", "#26a6ff"}, Opacity: []matrix.Float{.18}},
	}
	p, err := vfx.Compile(vfx.Effect{Version: vfx.Version, Name: "Million sparks", Layers: []vfx.Layer{layer}})
	if err != nil {
		t.Fatal(err)
	}
	player, _ := p.NewGPUPool(1, 1).Acquire()
	for range 120 {
		player.Step(vfx.Tick, matrix.Vec3Zero())
	}
	s := player.GPUStream(0)
	if s == nil || !s.Plan.Analytical || s.Live != count || player.Dropped(0) != 0 {
		t.Fatal("million-sprite fixture failed to reach steady state")
	}
	cam := cameras.NewStandardCamera(1280, 720, 1280, 720, matrix.Vec3{0, 0, 4})
	cam.SetFOV(55)
	cam.SetPositionAndLookAt(matrix.Vec3{0, 0, 4}, matrix.Vec3Zero())
	frustum, ok := spriteFrustum(cam)
	if !ok {
		t.Fatal("missing benchmark frustum")
	}
	input := packVFX(make([]uint32, vfxInputWords(s)), s, frustum.Planes[:])
	const end = vfxSpriteOffset/4 + count*16
	output := make([]uint32, end+vfxWorkgroupSize*16)
	output[0] = 6
	for i := end; i < len(output); i++ {
		output[i] = 0xdeadbeef
	}
	const groups = (count + vfxWorkgroupSize - 1) / vfxWorkgroupSize
	if err := offscreen.RunBindings(spv, [][]uint32{input, output, make([]uint32, vfxStateStride/4)}, groups, 1); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(output[:5], []uint32{6, count, 0, 0, 0}) {
		t.Fatalf("expected %d instances, indirect command %v", count, output[:5])
	}
	for _, word := range output[end:] {
		if word != 0xdeadbeef {
			t.Fatal("partial workgroup wrote beyond the layer capacity")
		}
	}
	var ages [60]int
	var center matrix.Vec3
	inner := 0
	for i, b := range decodeVFXOutput(output, count) {
		// One-second lifetime means normalized age is time in seconds.
		start := b.Position.Subtract(b.Velocity.Scale(b.Age))
		r2 := start.LengthSquared()
		if !(r2 <= layer.Radius*layer.Radius+.00001 && b.Age >= 0 && b.Age <= .99 &&
			float32(b.Width) == .006 && float32(b.Height) == .012 && b.Color[3] == .18 && b.Shape == 3) {
			t.Fatalf("invalid spark %d: %+v", i, b)
		}
		if r2 < layer.Radius*layer.Radius/4 {
			inner++
		}
		center.AddAssign(start)
		ages[int(matrix.Round(b.Age*60))]++
	}
	// A ball with half the radius contains one eighth of the volume.
	if inner < 122000 || inner > 128000 || center.Shrink(count).Length() > .005 {
		t.Fatalf("unexpected spawn distribution: %d inside half-radius, mean %v", inner, center.Shrink(count))
	}
	for age, n := range ages {
		if n != count/60 && n != count/60+1 {
			t.Fatalf("tick age %d has %d sprites", age, n)
		}
	}
}

// A sprite always uses four FP32 vec4s, even when simulation uses F64.
func decodeVFXOutput(words []uint32, count int) []vfx.Sprite {
	src := unsafe.Slice((*packedSprite)(unsafe.Pointer(&words[vfxSpriteOffset/4])), count)
	out := make([]vfx.Sprite, count)
	for i, p := range src {
		out[i] = vfx.Sprite{
			Position: matrix.NewVec3(p[0], p[1], p[2]), Phase: matrix.Float(p[3]),
			Color: matrix.Color(p[4:8]), Width: matrix.Float(p[8]), Height: matrix.Float(p[9]),
			Age: matrix.Float(p[10]), Shape: matrix.Float(p[11]),
			Velocity: matrix.NewVec3(p[12], p[13], p[14]), Spin: matrix.Float(p[15]),
		}
	}
	return out
}
