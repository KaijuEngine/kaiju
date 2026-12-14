package effects

import (
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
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

// Exercise all 5,000 drawing bindings without a GPU. Group the whole cycle
// into one measured operation so even allocations at pool boundaries count.
func TestThousandPooledCampfires(t *testing.T) {
	plan, err := vfx.Campfire()
	if err != nil {
		t.Fatal(err)
	}
	fires := make([]Playback, 1000)
	pool := reserveBindings(plan, len(fires), 0)
	defer pool.Close()
	if n := testing.AllocsPerRun(1, func() {
		for i := range fires {
			var ok bool
			fires[i], ok = pool.AcquireInstance()
			if !ok {
				t.Fatalf("pool exhausted at fire %d", i)
			}
		}
		for range 12 {
			for i := range fires {
				fires[i].Step(vfx.Tick, matrix.Vec3{matrix.Float(i), 0, 0})
			}
		}
		for i := range fires {
			batches := pool.slots[fires[i].player.Index()].batches
			live := 0
			for j := range batches {
				live += len(batches[j].Sprites)
			}
			if live == 0 {
				t.Fatalf("inactive campfire %d", i)
			}
			fires[i].Close()
		}
	}); n != 0 {
		t.Fatalf("1,000 pooled campfires allocated %g times", n)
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

func TestPooledGPUDrawings(t *testing.T) {
	layer := vfx.Mesh("Pooled")
	layer.Lifetime = matrix.Vec2{1, 1}
	private := vfx.Sparks("Private")
	private.Motion = []vfx.Motion{{Type: "curl", Strength: 1, Frequency: 1}}
	p, err := vfx.Compile(vfx.NewEffect("Mixed", layer, vfx.Beam("CPU"), private))
	if err != nil {
		t.Fatal(err)
	}
	const leases = 3
	pool := reserveBindings(p, leases, 1)
	defer pool.Close()
	draws := make([]rendering.Drawing, leases*p.Layers())
	for i := range pool.slots {
		for j := range p.Layers() {
			draws[i*p.Layers()+j] = rendering.Drawing{Mesh: &rendering.Mesh{}, ShaderData: &pool.slots[i].batches[j]}
		}
	}
	got := pool.combineDrawings(draws, p.Layers())
	first := &pool.slots[0].batches[0]
	if len(got) != 1+2*leases || got[0].ShaderData != first || len(first.Pooled) != leases {
		t.Fatal("expected one pooled group and two private drawings per lease")
	}
	for j := range pool.slots {
		b := pool.slots[j].batches
		if first.Pooled[j] != &b[0] || got[1+2*j].ShaderData != &b[1] || got[2+2*j].ShaderData != &b[2] {
			t.Fatal("lost a private drawing or changed lease order")
		}
	}
}

func TestSeededBindingsZeroAllocs(t *testing.T) {
	sparks := vfx.Sparks("CPU")
	sparks.Appearance.SizeRange = matrix.Vec2{.8, 1}
	plan, err := vfx.Compile(vfx.NewEffect("Mixed", sparks, vfx.Shockwave("GPU")))
	if err != nil {
		t.Fatal(err)
	}
	pool := reserveBindings(plan, 2, 1)
	defer pool.Close()
	if n := testing.AllocsPerRun(100, func() {
		a, ok := pool.AcquireInstance()
		if !ok {
			t.Fatal("instance unavailable")
		}
		b, ok := pool.AcquireSeeded(a.Seed())
		if !ok {
			t.Fatal("seeded lease unavailable")
		}
		a.Step(.1, matrix.Vec3{})
		b.Step(.1, matrix.Vec3{})
		g := a.player.GPUStream(1)
		if a.Seed() != b.Seed() || a.player.Sprites(0)[0] != b.player.Sprites(0)[0] ||
			g == nil || g.Seed != b.player.GPUStream(1).Seed {
			t.Fatal("failed to replay mixed effect")
		}
		a.Restart()
		if a.Seed() != b.Seed() || g.Seed != b.player.GPUStream(1).Seed {
			t.Fatal("restart changed the seed")
		}
		a.Close()
		b.Close()
	}); n != 0 {
		t.Fatalf("seeded playback allocated %g times", n)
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
