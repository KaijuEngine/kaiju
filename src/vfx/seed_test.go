package vfx

import (
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func TestLeaseSeeds(t *testing.T) {
	e := NewEffect("Wind", Sparks("Sparks"), Smoke("Smoke"))
	e.Seed = 123
	pool := mustCompile(t, e).NewPool(2)
	fixed, _ := pool.Acquire()
	fixed.Step(.25, matrix.Vec3{})
	if fixed.Seed() != e.Seed {
		t.Fatal("fixed lease lost authored seed")
	}
	for _, seed := range []uint64{0, ^uint64(0), 1 << 48, e.Seed} {
		wantEffect := e
		wantEffect.Seed = seed
		want, _ := mustCompile(t, wantEffect).NewPool(1).Acquire()
		want.Step(.25, matrix.Vec3{})
		got, ok := pool.AcquireSeeded(seed)
		if !ok || got.Seed() != seed {
			t.Fatal("failed to acquire seeded player", seed)
		}
		for run := range 2 {
			got.Step(.25, matrix.Vec3{})
			for i := range e.Layers {
				if !slices.Equal(got.Sprites(i), want.Sprites(i)) {
					t.Fatalf("seed %d run %d layer %d differs from compiled seed", seed, run, i)
				}
				if slices.Equal(got.Sprites(i), fixed.Sprites(i)) != (seed == e.Seed) {
					t.Fatalf("seed %d interfered with fixed lease", seed)
				}
			}
			got.Restart()
		}
		got.Release()
	}
	other, _ := pool.Acquire()
	other.Step(.25, matrix.Vec3{})
	if other.Seed() != e.Seed || !slices.Equal(fixed.Sprites(0), other.Sprites(0)) {
		t.Fatal("slot retained the previous lease's override")
	}
}

func TestInstanceSeedReplay(t *testing.T) {
	pool := mustCompile(t, fixture()).NewPool(2)
	a, _ := pool.AcquireInstance()
	b, _ := pool.AcquireInstance()
	if a.Seed() == b.Seed() {
		t.Fatal("instances synchronized")
	}
	a.Step(.1, matrix.Vec3{})
	b.Release()
	replay, _ := pool.AcquireSeeded(a.Seed())
	replay.Step(.1, matrix.Vec3{})
	if b.Seed() != 0 || !slices.Equal(a.Sprites(0), replay.Sprites(0)) {
		t.Fatal("expired lease observed a new seed or replay changed")
	}
}
