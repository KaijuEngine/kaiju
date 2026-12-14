package effects

import (
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
	"kaijuengine.com/vfx"
)

func TestReuseDrawingBindings(t *testing.T) {
	p, err := vfx.Campfire()
	if err != nil {
		t.Fatal(err)
	}
	pool := reserveBindings(p, 2)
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
