package vfx

import (
	"bytes"
	"testing"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/concurrent"
)

// Compare exactly what the renderer uploads, including the sign of zero.
func spriteBytes(s []Sprite) []byte {
	return unsafe.Slice((*byte)(unsafe.Pointer(unsafe.SliceData(s))), len(s)*int(unsafe.Sizeof(Sprite{})))
}

func startWorkers(t testing.TB) *concurrent.Threads {
	t.Helper()
	threads := &concurrent.Threads{}
	threads.Initialize()
	threads.Start()
	t.Cleanup(threads.Stop)
	return threads
}

func TestParallelReplay(t *testing.T) {
	// Prime capacities leave partial chunks. The short-lived layer overflows,
	// then retires particles throughout its live prefix. The other layer
	// retires entire birth cohorts and should never drop a birth.
	e := fixture()
	ash := &e.Layers[0]
	ash.Capacity, ash.Rate = 100_003, 1_000_003
	ash.Lifetime = matrix.Vec2{0.07, 0.25}
	ash.Spread = matrix.Vec3{1, 2, 3}
	ash.Acceleration = matrix.Vec3{0, -1, 0}
	ash.Motion = []Motion{{Type: "drag", Strength: 0.3}}
	light := *ash
	light.Name, light.Motion = "Light", nil
	light.Capacity, light.Rate = 100_019, 400_076
	light.Lifetime = matrix.Vec2{0.25, 0.25}
	e.Layers = append(e.Layers, light)

	plan := mustCompile(t, e)
	workers := startWorkers(t)
	pool := plan.NewPool(1)
	pool.SetThreads(workers)
	serial, _ := plan.NewPool(1).Acquire()
	parallel, _ := pool.Acquire()
	for frame := range 72 {
		switch frame {
		case 19:
			pool.SetThreads(nil)
		case 23:
			pool.SetThreads(workers)
		case 32:
			serial.Restart()
			parallel.Restart()
		case 50:
			serial.Restart()
			parallel.Release()
			parallel, _ = pool.Acquire()
		}
		origin := matrix.Vec3{matrix.Float(frame) / 10, 1, -2}
		wind := matrix.Vec3{matrix.Float(frame%7) - 3, 0, 1}
		for _, player := range [...]Player{serial, parallel} {
			if !player.SetWind(wind) {
				t.Fatal("lost lease")
			}
			player.Step(Tick, origin)
		}
		for i := range plan.Layers() {
			got, want := parallel.Sprites(i), serial.Sprites(i)
			if len(got) != len(want) || parallel.Dropped(i) != serial.Dropped(i) {
				t.Fatalf("frame %d layer %d: live/dropped %d/%d, want %d/%d", frame, i,
					len(got), parallel.Dropped(i), len(want), serial.Dropped(i))
			}
			if !bytes.Equal(spriteBytes(got), spriteBytes(want)) {
				t.Fatalf("frame %d layer %d: serial and parallel sprite data differ", frame, i)
			}
		}
	}
	if parallel.Dropped(0) == 0 || parallel.Dropped(1) != 0 || len(parallel.Sprites(1)) != light.Capacity {
		t.Fatal("expected only the variable-lifetime layer to overflow")
	}
}

func TestParallelBurstDrainAcrossRollover(t *testing.T) {
	// The stream clock is 64-bit, but each particle stores a 32-bit birth
	// tick. Both cohorts remain alive across the wrap. When the first dies,
	// the second must pack into the prefix with its age and position intact.
	const first, second = 100_013, 60_000
	e := fixture()
	l := &e.Layers[0]
	l.Capacity, l.Rate = first+second, 0
	l.Lifetime = matrix.Vec2{5 * Tick, 5 * Tick}
	l.Emission = Emission{Duration: 8 * Tick, Loop: true, Bursts: []Burst{
		{Time: 4 * Tick, Count: first}, {Time: 5 * Tick, Count: second},
	}}
	pool := mustCompile(t, e).NewPool(1)
	pool.SetThreads(startWorkers(t))
	h, _ := pool.Acquire()
	h.slot.streams[0].tickIndex = 1<<32 - 4
	for tick, want := range []int{first, first + second, first + second, first + second, first + second, second, 0} {
		h.Step(Tick, matrix.Vec3{matrix.Float(tick), 0, 0})
		sprites := h.Sprites(0)
		if len(sprites) != want || h.Dropped(0) != 0 {
			t.Fatalf("tick %d: live %d, want %d, dropped %d", tick, len(sprites), want, h.Dropped(0))
		}
		if tick == 5 {
			for i, s := range sprites {
				if s.Position[0] != 1 || matrix.Abs(s.Age-0.8) > 0.00001 {
					t.Fatalf("survivor %d: got x=%v, age=%v", i, s.Position[0], s.Age)
				}
			}
		}
	}
}

func TestParallelZeroAllocs(t *testing.T) {
	e := fixture()
	l := &e.Layers[0]
	l.Capacity, l.Rate = 100_003, 1_000_003
	l.Motion = []Motion{{Type: "drag", Strength: 0.2}}
	l.Lifetime = matrix.Vec2{0.07, 0.25}
	pool := mustCompile(t, e).NewPool(1)
	pool.SetThreads(startWorkers(t))
	player, _ := pool.Acquire()
	step := func() { player.Step(Tick, matrix.Vec3Zero()) }
	for range 30 {
		step()
	}
	if n := testing.AllocsPerRun(50, step); n != 0 {
		t.Fatalf("%v allocations per parallel tick", n)
	}
}

// Match BenchmarkLive100K and BenchmarkLive1M, including steady-state births
// and deaths. The variable version leaves room for lifetime variation.
func BenchmarkAuto100K(b *testing.B)           { benchmarkParallel(b, 100_000, false) }
func BenchmarkParallel1M(b *testing.B)         { benchmarkParallel(b, 1_000_000, false) }
func BenchmarkParallelVariable1M(b *testing.B) { benchmarkParallel(b, 1_000_000, true) }

func benchmarkParallel(b *testing.B, count int, variable bool) {
	e := fixture()
	l := &e.Layers[0]
	l.Capacity, l.Rate = count, matrix.Float(count)
	warmup := 60
	if variable {
		// Keep the original 1M benchmark's headroom independent of the
		// engine limit. Larger reserves change both memory and worker setup.
		l.Capacity, l.Lifetime = 1<<20, matrix.Vec2{0.5, 1.5}
		warmup = 90
	}
	pool := mustCompile(b, e).NewPool(1)
	pool.SetThreads(startWorkers(b))
	h, _ := pool.Acquire()
	for range warmup {
		h.Step(Tick, matrix.Vec3Zero())
	}
	check := func() {
		if n := len(h.Sprites(0)); n < count || n > l.Capacity || h.Dropped(0) != 0 {
			b.Fatalf("unexpected population %d, dropped %d", n, h.Dropped(0))
		}
	}
	check()
	b.ReportAllocs()
	for b.Loop() {
		h.Step(Tick, matrix.Vec3Zero())
	}
	check()
}
