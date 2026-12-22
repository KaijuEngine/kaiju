package meshgi

import "testing"

// Two independently attenuated transfers and a disconnected receiver.
// Compute both an absolute baseline and the expected signed change by hand.
func TestDifferentialOperator(t *testing.T) {
	g := NewSolver(nil, Config{Differential: true, Pages: 1}).graph
	d := g.delta
	d.bins = d.bins[:4]
	for i := range d.bins {
		d.bins[i].launches = 2
		d.bins[i].inv = .5
	}
	d.deposit(0, 1, vec{1, .5, 1})
	d.deposit(1, 2, vec{.5, 1, .5})
	d.bins[0].old[0] = vec{4, 8, 2}
	d.bins[0].delta[0] = vec{-2, 4, -2}
	g.jobs = append(g.jobs, 1, 2, 3)
	for _, id := range g.jobs {
		g.nodes[id].group = int32(id)
		g.nodes[id].age = 5
	}
	g.nodes[1].history[0] = vec{2, 2, 1}
	g.nodes[2].history[1] = vec{.5, 1, .25}
	g.nodes[3].history[0] = vec{1, 1, 1}
	d.transport(g)
	if d.bins[1].delta[1] != (vec{-1, 1, -1}) || d.bins[2].delta[2] != (vec{-.25, .5, -.25}) {
		t.Fatal("wrong differential", d.bins)
	}
	if g.nodes[1].history[0].Subtract(vec{1, 3, 0}).Length() > 1e-5 ||
		g.nodes[2].history[1].Subtract(vec{.25, 1.5, 0}).Length() > 1e-5 ||
		g.nodes[3].history[0] != (vec{1, 1, 1}) {
		t.Fatal("incorrect fine correction")
	}
	if g.s.stats.Corrected != 2 || g.s.stats.TransferEdges != 2 {
		t.Fatal("unrelated work", g.s.stats)
	}
}

func TestDifferentialVisibilityProduct(t *testing.T) {
	// The emitter doubles as the shutter closes. A missing cross term
	// would leave an entire old contribution after the complete occlusion.
	d := &differentialField{bins: make([]transportBin, 2)}
	source, target := &d.bins[0], &d.bins[1]
	source.center = vec{0, 0, 2}
	source.old[0] = vec{1, 2, 3}
	source.delta[0] = source.old[0]
	target.inv = 1
	panel := Screen{Axis: 2, Width: 3, Plane: 1, Low: -2, High: 2}
	s := &Solver{Screen: panel}
	edge := transfer{receiver: 1, sum: vec{1, 1, 1}}
	d.send(s, &edge, source, 0)
	if target.delta[1] != (vec{-1, -2, -3}) {
		t.Fatal("occluder failed to extinguish old energy", target.delta)
	}
	s.lastScreen, s.Screen = panel, Screen{}
	*target = transportBin{inv: 1}
	d.send(s, &edge, source, 0)
	if target.delta[1] != (vec{2, 4, 6}) {
		t.Fatal("failed to restore doubled illumination", target.delta)
	}
}

func TestDifferentialCapacity(t *testing.T) {
	s := NewSolver(nil, Config{Differential: true, Pages: 1})
	d := s.graph.delta
	n := cap(d.bins)
	d.pitch, d.slab = 1, 1
	for i := range n + 1 {
		p := vertex{Sample: Sample{Instance: i, Normal: vec{0, 1, 0}}}
		got := d.bin(&p)
		if i == n && got != -1 || i < n && int(got) != i {
			t.Fatal("bad region ID", i, got)
		}
	}
	for i := range cap(d.links) + 1 {
		d.deposit(int32(i/n), int32(i%n), vec{1, 1, 1})
	}
	if d.overflow != 1 || len(d.links) != cap(d.links) {
		t.Fatal("unbounded transfers")
	}
	d.deposit(0, 0, vec{1, 1, 1})
	if d.links[0].sum != (vec{2, 2, 2}) {
		t.Fatal("full table lost an existing pair")
	}
}
