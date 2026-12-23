package meshgi

import (
	"kaijuengine.com/matrix"
	"testing"
)

func TestSharedHybridDepth(t *testing.T) {
	// Stack enough layers to force conservative overflow. A displaced
	// near sheet covers only the left of the beam, a repeated ray must
	// resolve a different donor on the right.
	var slabs []Instance
	for i := 0; i < hybridCapacity+3; i++ {
		z := scalar(i + 1)
		xmax := scalar(3)
		if i == 0 {
			xmax = .1
		}
		m := &Mesh{Positions: []vec{{-3, -3, z}, {xmax, -3, z}, {-3, 3, z}, {xmax, 3, z}}, Indices: []uint32{0, 1, 2, 2, 1, 3}, Albedo: vec{1, 1, 1}}
		slabs = append(slabs, placed(m, 0))
	}
	w, err := NewScene(slabs)
	if err != nil {
		t.Fatal(err)
	}
	q := newSharedHybrid(w, Screen{}, 32).(*sharedHybrid)
	checked, fallback := 0, 0
	for i := range q.projections {
		a := &q.projections[i]
		for j := range 100 {
			p := vec{unit(hash(uint32(j)))*6 - 3, unit(hash(uint32(j+91)))*6 - 3, scalar(j%15) + .29}
			for _, rev := range []bool{true, false} {
				d := a.d
				if rev {
					d = d.Scale(-1)
				}
				got, ok, uncertain := q.resolve(a, p, p.Subtract(q.origin).Scale(q.scale), d, rev)
				if uncertain {
					fallback++
					continue
				}
				want, found := w.Trace(p, d, matrix.FloatMax)
				if ok != found || ok && (got.Instance != want.Instance || got.Position.Subtract(want.Position).Length() > .0001) {
					t.Fatal("unverified depth", i, j, got, ok, want, found)
				}
				if found {
					checked++
				}
			}
		}
	}
	if checked == 0 || fallback == 0 {
		t.Fatal("inactive controls", checked, fallback)
	}
}

func TestSharedHybridParity(t *testing.T) {
	w, _ := closure27(t)
	screen := Screen{Axis: 2, Plane: .15, Width: 1, Low: 0, High: 3}
	q := newSharedHybrid(w, screen, 32).(*sharedHybrid)
	r := newSharedAxis(w, screen, 32)
	_, l := pose(0)
	q.Relight(l)
	r.Relight(l)
	positive := false
	for _, h := range wallProbes27(t, w) {
		got, casts, shadows := q.QueryDetail(h)
		if casts > 32 || shadows > 32 || got.Subtract(r.Query(h)).Length() > 1e-5 {
			t.Fatal("diverged from true depth", got, r.Query(h))
		}
		positive = positive || got != (vec{})
	}
	if !positive {
		t.Fatal("empty control")
	}
}
