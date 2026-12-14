package vfx

import (
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func TestRefillAndPack(t *testing.T) {
	// Four ticks of life. Exercise full and partial holes, both with and
	// without births, then drain. X uniquely identifies the birth tick.
	births := []int{tileSize + 13, tileSize - 3, tileSize * 3, 0, 71, tileSize + 42, 0, tileSize, 10}
	e := fixture()
	l := &e.Layers[0]
	l.Capacity, l.Rate = tileSize*8, 0
	l.Lifetime = matrix.Vec2{4 * Tick, 4 * Tick}
	for i, n := range births {
		if n > 0 {
			l.Emission.Bursts = append(l.Emission.Bursts, Burst{Time: matrix.Float(i) * Tick, Count: n})
		}
	}
	h, _ := mustCompile(t, e).NewPool(1).Acquire()
	for step := range len(births) + 4 {
		h.Step(Tick, matrix.Vec3{matrix.Float(step), 0, 0})
		got := make([]int, len(births))
		for _, b := range h.Sprites(0) {
			id := int(b.Position[0])
			if b.Age != matrix.Float(step-id)/4 {
				t.Fatalf("tick %d: cohort %d age %v", step, id, b.Age)
			}
			got[id]++
		}
		for id, count := range births {
			if id > step || step-id >= 4 {
				count = 0
			}
			if got[id] != count {
				t.Fatalf("tick %d cohort %d: got %d, want %d", step, id, got[id], count)
			}
		}
	}
	if !h.Finished() {
		t.Fatal("effect didn't drain")
	}
}

// The portable path is the oracle for SIMD. Test irregular deaths, full
// retirement, birth tick wrap, nontrivial XYZ acceleration and all four lanes.
func TestBallisticMatchesScalar(t *testing.T) {
	e := fixture()
	l := &e.Layers[0]
	l.Capacity = tileSize
	l.Rate = 0
	l.Emission.Bursts = []Burst{{Count: tileSize}}
	l.Spread = matrix.Vec3{2, 3, 7}
	l.Radius = 2
	l.Lifetime = matrix.Vec2{.01, 1.77}
	l.Appearance.Aspect = 1.4
	p := mustCompile(t, e).NewPool(1)
	h, _ := p.Acquire()
	h.Step(Tick, matrix.Vec3{.4, 7, -1})
	s := &h.slot.streams[0]
	for i := range s.life {
		s.life[i].born = ^uint32(31)
	}
	refLife, refSprites := slices.Clone(s.life), slices.Clone(s.sprites)
	sim := &p.sim
	sim.stream, sim.layer = s, &p.plan.layers[0]
	sim.dv = matrix.Vec3{0.1, -.025, 0.05}
	sim.half = sim.dv.Scale(.5)
	n := tileSize
	for i := 1; n > 0; i++ {
		s.tickIndex = 1<<32 - 32 + uint64(i)
		want := sim.updateScalar(refLife[:n], refSprites[:n])
		n = sim.ballistic(s.life[:n], s.sprites[:n])
		if n != want {
			t.Fatalf("tick %d: got %d live sprites, want %d", i, n, want)
		}
		for j := range n {
			if refLife[j] != s.life[j] || refSprites[j] != s.sprites[j] {
				t.Fatalf("tick %d sprite %d: got %+v, want %+v", i, j, s.sprites[j], refSprites[j])
			}
		}
	}
}
