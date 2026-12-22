package meshgi

import (
	"testing"

	"kaijuengine.com/matrix"
)

func TestEnergyQuantization(t *testing.T) {
	for _, v := range []vec{{}, {.025, .001, .05}, {.001, 1, 2}, {1000, 42, 123}, {65536, 0, 0}} {
		decoded := unpackLight(packLight(v))
		for i := range v {
			if matrix.Abs(v[i]-decoded[i]) > max(scalar(1./65536), max(v[0], v[1], v[2])/510) {
				t.Fatalf("radiance %v -> %v", v, decoded)
			}
		}
	}
	if packLight(vec{}) != 0 || unpackLight(0) != (vec{}) {
		t.Fatal("black must be exact")
	}
	for _, v := range []vec{{0, 1, 0}, {.5, .9, .006}} {
		if v.Subtract(unpackMaterial(packMaterial(v))).Length() > .001 {
			t.Fatal("material round trip", v)
		}
	}
}

func TestEnergyReplayDisjoint(t *testing.T) {
	g := NewSolver(nil, Config{Energy: true, Pages: 1, Rays: window}).graph
	for seq := 1; seq <= 2*window; seq++ {
		for fresh := 0; fresh <= window; fresh++ {
			p := vertex{seq: seq, count: min(seq+fresh, window), fresh: fresh}
			for j := range min(window, seq) {
				if j%5 == 0 {
					p.rays[j] = -3
				}
			}
			g.selectReplay(&p, 11)
			var used [window]bool
			for i := range p.count {
				slot := (seq + i) % window
				if i >= p.fresh {
					slot = int(g.travel[i].instance)
					if slot >= min(seq, window) || p.rays[slot] == -3 {
						t.Fatal("invalid replay", seq, fresh, slot)
					}
				}
				if used[slot] {
					t.Fatal("ring collision", seq, fresh, slot)
				}
				used[slot] = true
			}
		}
	}
}

// A white environment incident on two differently colored endpoints and
// one escaping direction. A missing donor contributes its own first bounce
// and a conditional continuation. The sky remains exactly zero.
func TestEnergyEndpointBalance(t *testing.T) {
	s := NewSolver(nil, Config{Energy: true, Pages: 1, Rays: 3})
	g := s.graph
	g.jobs = append(g.jobs, 0)
	p := &g.nodes[0]
	p.count, p.seq = 3, 3
	p.rays[0], p.rays[1], p.rays[2] = 1, -2, -1
	a := &g.energy.aux[0]
	a.valid = 2
	a.paths[0].rho = packMaterial(vec{1, 0, 0})
	a.paths[1].rho = packMaterial(vec{0, 1, 0})
	a.paths[1].direct = packLight(vec{0, 1, 0})
	g.nodes[1].outgoing = vec{1, 1, 1}
	g.nodes[1].history[0] = vec{.5, .5, .5}
	g.destinations[1], g.destinations[2] = 1, 2
	g.propagateEnergy(0)
	for i, x := range []scalar{1. / 3, 1. / 6} {
		if p.result[i].Subtract(vec{x, x, 0}).Length() > 1e-6 {
			t.Fatal("unbalanced energy at hop", i, p.result)
		}
	}
	g.insert(Hit{}, address{}, 0)
	if *a != (energyAux{}) {
		t.Fatal("reused slot retained an old path")
	}
}

// A measured endpoint without a donor cannot supply a paired delta.
// Treating its previous value as black would compound a fictitious
// positive change even when every measurement equals the history.
func TestEnergyUnpairedHit(t *testing.T) {
	g := NewSolver(nil, Config{Energy: true, Pages: 1}).graph
	g.jobs = append(g.jobs, 0)
	p := &g.nodes[0]
	p.age, p.seq, p.count, p.rays[0] = 16, 1, 1, -2
	p.history[0] = vec{1, 1, 1}
	a := &g.energy.aux[0]
	a.valid = 1
	a.paths[0].direct = packLight(p.history[0])
	g.propagateEnergy(0)
	if p.result[0] != p.history[0] {
		t.Fatal("unpaired fallback introduced a false change", p.result[0])
	}
}

func TestEnergyReceiverMaterial(t *testing.T) {
	s := NewSolver(nil, Config{Energy: true, Pages: 1})
	s.frame = 1
	h := Hit{Position: vec{.12, 0, .12}, Normal: vec{0, 1, 0}, Albedo: vec{1, 0, 0}}
	p := &s.graph.nodes[s.graph.touch(h)]
	p.Indirect = vec{.5, .25, .75}
	h.Albedo = vec{0, .5, 1}
	v, ok := s.Lookup(h)
	if !ok || v.Subtract(vec{0, .125, .75}).Length() > 1e-6 {
		t.Fatal("receiver color applied incorrectly", v)
	}
}

func TestEnergyMotionAndPower(t *testing.T) {
	world, _ := makeRooms(t, 1, 1)
	s := NewSolver(world, Config{Energy: true, Pages: 6, Width: 24, Height: 12, Spacing: .35})
	c, l := pose(0)
	for range 9 {
		s.Update(c, l)
	}
	if len(s.Samples(nil)) == 0 {
		t.Fatal("empty view")
	}
	c.Eye[0] += .01
	if r := s.Update(c, l); r.Discovery != 36 {
		t.Fatal("partial discovery", r)
	}
	if r := s.Update(c, l); r.Discovery != 288 {
		t.Fatal("unresolved view after stop", r)
	}
	l.U, l.V, l.Normal = vec{1, 0, 0}, vec{0, 0, 1}, vec{0, -1, 0}
	for step := range 10 {
		s.Screen = Screen{Axis: 2, Plane: 0, X: scalar(step) * .1, Width: 1, Low: 0, High: 3}
		s.UpdateBudget(c, l, Budget{Total: 1, Fresh: 1})
		for _, p := range s.Samples(nil) {
			for _, x := range p.Indirect {
				if !(x >= 0 && x < matrix.FloatMax) {
					t.Fatal("invalid relay", x)
				}
			}
		}
	}
	l.Power = vec{}
	for range 2 {
		s.Update(c, l)
		for _, id := range s.graph.jobs {
			if p := s.graph.nodes[id]; p.Indirect != (vec{}) || p.history != ([depth]vec{}) {
				t.Fatal("stale illumination", id)
			}
		}
	}
}
