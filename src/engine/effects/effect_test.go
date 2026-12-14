package effects

import (
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
	"kaijuengine.com/vfx"
)

func TestRoundMeshCoverage(t *testing.T) {
	verts, indices := roundMeshData()
	var area matrix.Float
	for i := 0; i < len(indices); i += 3 {
		a, b, c := verts[indices[i]].Position, verts[indices[i+1]].Position, verts[indices[i+2]].Position
		cross := b.Subtract(a).Cross(c.Subtract(a))
		if cross[2] <= 0 {
			t.Fatal("reversed winding")
		}
		area += .5 * cross[2]
	}
	if matrix.Abs(area-.828427) > 1e-5 {
		t.Fatalf("covered area %g", area)
	}
	for i, v := range verts {
		a, b := v.Position, verts[(i+1)%len(verts)].Position
		if matrix.Abs(a.Add(b).Length()-1) > 1e-5 || v.UV0 != (matrix.Vec2{a[0] + .5, .5 - a[1]}) {
			t.Fatalf("edge %d clips the disk or has distorted UVs", i)
		}
	}
}

func TestReuseDrawingBindings(t *testing.T) {
	p, err := vfx.Campfire()
	if err != nil {
		t.Fatal(err)
	}
	pool := reserveBindings(p, 2, 0)
	first, _ := pool.Acquire()
	other, _ := pool.Acquire()
	if _, ok := pool.Acquire(); ok {
		t.Fatal("overcommitted")
	}
	first.Close()
	first.Close()
	e := engine.NewEntity(nil)
	if allocs := testing.AllocsPerRun(100, func() {
		b, ok := pool.Acquire()
		if !ok {
			t.Fatal("unavailable")
		}
		b.Attach(e)
		pool.update(.1)
		first.SetVisible(false)
		first.Close()
		first.Restart()
		batch := &pool.slots[b.player.Index()].batches[0]
		if len(batch.Sprites) == 0 || !batch.IsInView() {
			t.Fatal("stale lease changed current binding")
		}
		b.SetWind(matrix.Vec3One())
		b.Restart()
		b.Step(.1, matrix.Vec3Zero())
		b.Close()
		if len(batch.Sprites) != 0 {
			t.Fatal("released stream is visible")
		}
	}); allocs != 0 {
		t.Fatalf("%g allocations per playback", allocs)
	}
	pool.Close()
	if other.player.Valid() {
		t.Fatal("lease survived pool teardown")
	}
	if _, ok := pool.Acquire(); ok {
		t.Fatal("closed pool returned a lease")
	}
}

func TestPlaybackLayerControls(t *testing.T) {
	burst := vfx.Spiral("Burst")
	burst.Capacity = 3
	plan, err := vfx.Compile(vfx.NewEffect("Pulse", burst, vfx.Shockwave("Ring")))
	if err != nil {
		t.Fatal(err)
	}
	pool := reserveBindings(plan, 1, 0)
	defer pool.Close()
	b, _ := pool.Acquire()
	b.SetLayerVisible(0, false)
	b.Step(vfx.Tick, matrix.Vec3{})
	batches := pool.slots[0].batches
	if batches[0].IsInView() || !batches[1].IsInView() {
		t.Fatal("hidden layer affected a different draw")
	}
	if n, dropped := b.LayerStats(0); n != 3 || dropped != 61 {
		t.Fatalf("hidden layer got %d live and %d dropped", n, dropped)
	}
	b.Restart()
	if n, dropped := b.LayerStats(0); n != 0 || dropped != 0 || batches[0].IsInView() {
		t.Fatal("restart must clear counters and preserve visibility")
	}
	b.Close()
	next, _ := pool.Acquire()
	next.Step(vfx.Tick, matrix.Vec3{})
	b.SetLayerVisible(1, false)
	if !batches[0].IsInView() || !batches[1].IsInView() {
		t.Fatal("prior lease affected visibility")
	}
	if n, dropped := b.LayerStats(0); n != 0 || dropped != 0 {
		t.Fatal("prior lease can see current stats")
	}
	for _, idx := range []int{-1, 2} {
		next.SetLayerVisible(idx, false)
		if n, dropped := next.LayerStats(idx); n != 0 || dropped != 0 {
			t.Fatalf("invalid layer %d has stats", idx)
		}
	}
}

func TestGPUPlaybackBindingReuse(t *testing.T) {
	l := vfx.Shockwave("GPU")
	l.Capacity = 16384
	wind := l.Clone("Wind")
	wind.WindResponse = 1
	p, err := vfx.Compile(vfx.NewEffect("Mixed", l, vfx.Sparks("CPU"), wind))
	if err != nil {
		t.Fatal(err)
	}
	pool := reserveBindings(p, 1, 16384)
	defer pool.Close()
	first, _ := pool.Acquire()
	batch := &pool.slots[0].batches[0]
	g := batch.GPU
	if !first.GPULayer(0) || first.GPULayer(1) || first.GPULayer(-1) || first.GPULayer(3) || g == nil {
		t.Fatal("unexpected execution path")
	}
	for i, want := range []string{"analytical", "cpu", "compute", ""} {
		if got := first.LayerExecution(i); got != want {
			t.Fatalf("layer %d execution %q, want %q", i, got, want)
		}
	}
	first.SetLayerVisible(0, false)
	first.Step(.1, matrix.Vec3Zero())
	if n, dropped := first.LayerStats(0); n != 1 || dropped != 0 || g.Live != n || batch.IsInView() {
		t.Fatal("hidden GPU layer failed to advance")
	}
	generation := g.Generation
	first.Close()
	if g.Live != 0 || first.GPULayer(0) || first.LayerExecution(0) != "" {
		t.Fatal("GPU particles survived release")
	}
	if n := testing.AllocsPerRun(100, func() {
		b, _ := pool.Acquire()
		b.Step(.1, matrix.Vec3One())
		first.Restart()
		first.Close()
		if batch.GPU != g || g.Generation == generation || g.Live != 1 || !batch.IsInView() || len(pool.slots[0].batches[1].Sprites) == 0 {
			t.Fatal("stale lease affected new playback")
		}
		generation = g.Generation
		b.Close()
	}); n != 0 {
		t.Fatalf("mixed playback allocated %g times", n)
	}
}
