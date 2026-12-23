package meshgi

import (
	"kaijuengine.com/matrix"
	"testing"
)

func TestDirectionalClosure(t *testing.T) {
	w, open := closure27(t)
	wall := wallProbes27(t, w)
	g := newDirectional(w, DefaultConfig(), false)
	c, l := pose(0)
	check := func(s Screen, closed bool) {
		t.Helper()
		st := g.Update(c, l, s)
		if st.Rebuilt == 0 || st.Fresh != len(g.rays) || st.Bytes <= 0 || st.Bytes > 16000000 || st.Direct == 0 || st.RayChecks == 0 {
			t.Fatal(st)
		}
		for _, h := range wall {
			v, ok := g.Lookup(h)
			first, tail, four, valid := g.Components(h)
			if !valid || !ok || (v == (vec{})) != closed || first.Add(tail) != v || luminance(four) < luminance(first) || luminance(four) > luminance(v)+1e-6 {
				t.Fatal("closure", closed, ok, v, h)
			}
		}
	}
	check(Screen{}, false)
	if st := g.Update(Camera{}, l, Screen{}); st.Rebuilt != 0 || st.Active != 0 || st.Direct != 0 || st.Fresh != 0 {
		t.Fatal("camera changed transport")
	}
	check(Screen{Axis: 2, Width: 8, Low: -1, High: 4}, true)
	check(Screen{}, false)
	if err := w.SetTransform(1, matrix.Mat4Identity()); err != nil {
		t.Fatal(err)
	}
	if _, ok := g.Lookup(wall[0]); ok {
		t.Fatal("stale lookup")
	}
	check(Screen{}, true)
	if err := w.SetTransform(1, open.Transform); err != nil {
		t.Fatal(err)
	}
	check(Screen{}, false)
}

func TestDirectionalGeometryOnly(t *testing.T) {
	w, hits := cavity27(t)
	a := newDirectional(w, DefaultConfig(), false)
	b := newDirectional(w, DefaultConfig(), false)
	c, l := pose(0)
	l.Position = vec{0, 1.5, 0}
	a.Update(c, l, Screen{})
	far := l
	far.Position[0] = 6.04
	b.Update(Camera{}, far, Screen{})
	for i, v := range a.rays {
		if b.rays[i] != v {
			t.Fatalf("light or camera steered direction %d", i)
		}
	}
	for j, g := range []*directional{a, b} {
		for room, faces := range hits {
			for _, h := range faces {
				v, ok := g.Lookup(h)
				if !ok || (room == j) == (v == (vec{})) {
					t.Fatalf("cavity %d lit %d returned %v %v", room, j, v, ok)
				}
			}
		}
	}
	far.Power = vec{}
	if st := b.Update(c, far, Screen{}); st.Active != 0 {
		t.Fatal("power change rebuilt transfer")
	}
	if v, ok := b.Lookup(hits[1][0]); !ok || v != (vec{}) {
		t.Fatal("blackout", v, ok)
	}
}

func TestDirectionalKernel(t *testing.T) {
	w, _ := makeRooms(t, 1, 1)
	g := newDirectional(w, Config{Pages: 1}, true)
	c, l := pose(0)
	g.Update(c, l, Screen{})
	empty := 0
	for i := range g.centers {
		var mass [6]scalar
		for _, r := range g.rays[i*g.taps : (i+1)*g.taps] {
			if r.normal == (vec{}) {
				empty++
			}
			for axis, x := range r.weight {
				if x < 0 {
					axis += 3
					x = -x
				}
				mass[axis] += x
			}
		}
		for _, v := range mass {
			if matrix.Abs(v-1) > 1e-5 {
				t.Fatalf("cosine mass %v", mass)
			}
		}
	}
	if empty == 0 {
		t.Fatal("missing dark escape control")
	}
}
