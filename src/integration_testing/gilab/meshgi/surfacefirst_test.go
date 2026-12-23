package meshgi

import (
	"kaijuengine.com/matrix"
	"math"
	"testing"
)

// Check hidden coverage independently of brightness. Receiver allocation
// alone is enough to run this test, no transport rows or shadowing needed.
func TestSurfaceCoverage(t *testing.T) {
	if testing.Short() {
		t.Skip()
	}
	_, w, c, l, cfg := experiment27(t)
	for _, mode := range []string{"geometryhq", "wide", "surface"} {
		op := NewOperator27(mode, w, cfg).(*fixedTransport)
		st := Stats{}
		op.receivers(c, l, &st)
		op.layer = &geometryFirst{}
		op.revision = w.revision
		op.total = make([]vec, len(op.sites))
		for j := range 8 {
			v := c
			a := scalar(j) * math.Pi / 4
			v.Eye[0], v.Eye[2] = 4.9*matrix.Sin(a), 4.9*matrix.Cos(a)
			var n, m int
			by := make([]int, len(w.Instances))
			for _, p := range referenceGrid27(w, v, l, 0) {
				if p.hit.Instance < 0 {
					continue
				}
				n++
				if _, ok := op.Lookup(p.hit); !ok {
					m++
					by[p.hit.Instance]++
				}
			}
			t.Logf("COVER,%s,%d,%d,%d,%d,%v", mode, len(op.sites), j, n, m, by)
		}
	}
}

func TestFixedReuse(t *testing.T) {
	w, err := NewScene([]Instance{placed(room(1), 0)})
	if err != nil {
		t.Fatal(err)
	}
	cfg := Config{Pages: 4, Width: 12, Height: 8, Spacing: .65}
	for _, name := range []string{"geometry", "flux", "surface", "lifted"} {
		t.Run(name, func(t *testing.T) {
			c, l := pose(0)
			g := NewOperator27(name, w, cfg).(*fixedTransport)
			if v, ok := g.Lookup(Hit{}); ok || v != (vec{}) {
				t.Fatal("coverage before construction")
			}
			r := g.Update(c, l, Screen{})
			if r.Rebuilt != 1 || r.Resident == 0 || r.Bytes <= 0 || r.Fresh <= 0 || r.Resident > cfg.Pages*cells {
				t.Fatalf("build %+v", r)
			}
			saved := g.Samples(nil)
			var lit bool
			for _, s := range saved {
				if luminance(s.Indirect) > 0 {
					lit = true
				}
			}
			if !lit || len(saved) != r.Resident {
				t.Fatal("bad upload")
			}
			c.Eye[0] += .1
			if idle := g.Update(c, l, Screen{}); idle.Active != 0 || idle.Fresh != 0 || idle.Bytes != r.Bytes {
				t.Fatal("camera churn")
			}
			black := l
			black.Power = vec{}
			if g.Update(c, black, Screen{}).Active != 0 {
				t.Fatal("unnecessary relight")
			}
			for _, s := range g.Samples(nil) {
				if s.Indirect != (vec{}) {
					t.Fatal("blackout failed")
				}
			}
			moved := l
			moved.Position[0] += .08
			if m := g.Update(c, moved, Screen{}); m.Rebuilt != 0 || m.Fresh != 0 || m.Active != r.Resident {
				t.Fatalf("motion %+v", m)
			}
			g.Update(c, l, Screen{})
			for i, s := range g.Samples(nil) {
				if s != saved[i] {
					t.Fatal("irreversible relight")
				}
			}
			w.revision++
			if _, ok := g.Lookup(g.sites[0]); ok {
				t.Fatal("stale revision")
			}
			if g.Update(c, l, Screen{}).Rebuilt != 1 {
				t.Fatal("missing rebuild")
			}
		})
	}
}
