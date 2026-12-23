package meshgi

import (
	"testing"

	"kaijuengine.com/matrix"
)

// A single perfectly closed knot sees itself in every direction.
// The packed recurrence must neither mix colors nor count a sixth bounce.
func TestWorldSplitOrders(t *testing.T) {
	for _, stride := range []int{128, 256} {
		rho := vec{.75, .5, .25}
		source := vec{.25, .5, 1}
		g := worldSplit{stride: stride, prefix: 64, sites: []Hit{{Albedo: rho}}, links: make([]uint16, stride), first: make([]vec, 1), total: []vec{source}, four: make([]vec, 1), packed: make([]uint64, 2)}
		for j := range g.links {
			g.links[j] = 1
		}
		g.solve(&Stats{})
		if difference(g.first[0], source) > .0002 {
			t.Fatal("first", g.first[0])
		}
		sum := source
		for j := 2; j <= 5; j++ {
			sum = source.Add(sum.Multiply(rho))
			if j == 4 && difference(sum, g.four[0]) > .0004 {
				t.Fatal("penultimate", g.four[0], sum)
			}
		}
		if difference(sum, g.total[0]) > .0004 {
			t.Fatal("five", g.total[0], sum)
		}
		clear(g.links)
		g.solve(&Stats{})
		if g.total[0] != (vec{}) {
			t.Fatal("unmapped donor received energy")
		}
	}
}

func TestWorldSplitSealed(t *testing.T) {
	w, _ := closure27(t)
	c, l := pose(0)
	c.Eye, c.Target = vec{0, 1.5, -.1}, vec{0, 1.5, -2}
	wall := wallProbes27(t, w)
	g := newWorldSplit(w, Config{Pages: 24}, false)
	if g.gpuID(wall[0]) != 0 {
		t.Fatal("uninitialized donor")
	}
	check := func(s Screen, closed bool) {
		t.Helper()
		st := g.Update(c, l, s)
		sites, links, k := g.gpuGraph()
		if st.Rebuilt == 0 || st.Resident != len(sites) || len(links) != len(sites)*k || st.Fresh < len(links) || st.Bytes <= size(links) {
			t.Fatal("build accounting", st)
		}
		for _, id := range links {
			if int(id) > len(sites) {
				t.Fatal("invalid link", id)
			}
		}
		for _, h := range wall {
			a, b, f, ok := g.Components(h)
			if !ok || (a.Add(b) == (vec{})) != closed || (f == (vec{})) != closed {
				t.Fatal("closure", closed, h, a, b, f, ok)
			}
		}
	}
	check(Screen{}, false)
	l.Position[0] += .03
	st := g.Update(c, l, Screen{})
	if st.Direct != st.Resident/2 || st.Fresh != 0 {
		t.Fatal("unexpected shadow update", st)
	}
	if st = g.Update(c, l, Screen{}); st.Direct != st.Resident {
		t.Fatal("stop refresh", st)
	}
	if st = g.Update(c, l, Screen{}); st.Active != 0 {
		t.Fatal("idle", st)
	}
	check(Screen{Axis: 2, Width: 8, Low: -1, High: 4}, true)
	check(Screen{}, false)
	if err := w.SetTransform(1, matrix.Mat4Identity()); err != nil {
		t.Fatal(err)
	}
	if _, ok := g.Lookup(wall[0]); ok {
		t.Fatal("geometry revision stale")
	}
	check(Screen{}, true)
}
