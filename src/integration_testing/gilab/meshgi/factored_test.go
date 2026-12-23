package meshgi

import (
	"kaijuengine.com/matrix"
	"testing"
)

// Two exchanging basis functions with unequal colors, a loss and an
// isolated third cell. Compare every positive unit input to explicit replay.
func TestFactoredPositiveResponse(t *testing.T) {
	const n = 4
	f := factored{pooled: make([]vec, n)}
	c := make([]vec, n*n)
	c[1*n+2] = vec{.2, .25, .8}
	c[2*n+1] = vec{.8, .35, .25}
	c[3*n+3] = vec{.25, .8, .2}
	f.compile(c)
	for j := range n {
		var a, b, y [n]vec
		a[j] = vec{1, 1, 1}
		for order := 2; order <= depth; order++ {
			clear(b[:])
			for i := range n {
				for k := range n {
					b[i].AddAssign(c[i*n+k].Multiply(a[k]))
				}
				y[i].AddAssign(b[i])
				got := f.response[i*n+j]
				if order == 4 && difference(y[i], got.throughFour) > 1e-6 || order == 5 && difference(b[i], got.last) > 1e-6 {
					t.Fatal(i, j, order, y[i], b[i], got)
				}
				if i == 0 || j == 0 || (i == 3) != (j == 3) {
					if got != (factorResponse{}) {
						t.Fatal("leak", i, j, got)
					}
				}
			}
			a = b
		}
	}
}

func TestFactoredClosure(t *testing.T) {
	w, open := closure27(t)
	c, l := pose(0)
	wall := wallProbes27(t, w)
	f := newFactored(w, Config{Pages: 64}, false)
	check := func(s Screen, closed bool) {
		t.Helper()
		st := f.Update(c, l, s)
		if st.Rebuilt == 0 || st.Fresh == 0 || st.Bytes == 0 || st.TransferRegions == 0 || st.TransferRegions > f.rank {
			t.Fatal(st)
		}
		c.Eye[0]++
		if st := f.Update(c, l, s); st.Rebuilt != 0 || st.Direct != 0 || st.Edges != 0 {
			t.Fatal("camera invalidation", st)
		}
		for _, h := range wall {
			v, ok := f.Lookup(h)
			first, tail, four, found := f.Components(h)
			if !ok || !found || (v == (vec{})) != closed || difference(v, first.Add(tail)) > 1e-6 || luminance(four) < luminance(first) || luminance(four) > luminance(v) {
				t.Fatal(closed, h, ok, v, first, tail, four)
			}
		}
	}
	check(Screen{}, false)
	check(Screen{Axis: 2, Width: 8, Low: -1, High: 4}, true)
	check(Screen{}, false)
	for _, m := range []matrix.Mat4{matrix.Mat4Identity(), open.Transform} {
		if err := w.SetTransform(1, m); err != nil {
			t.Fatal(err)
		}
		if _, ok := f.Lookup(wall[0]); ok {
			t.Fatal("stale lookup")
		}
		check(Screen{}, m == matrix.Mat4Identity())
	}
}

func TestFactoredNoInputFitting(t *testing.T) {
	w, faces := cavity27(t)
	c, l := pose(0)
	a, b := newFactored(w, Config{Pages: 32}, false), newFactored(w, Config{Pages: 32}, false)
	a.Update(c, l, Screen{})
	c.Eye[0] += 6.04
	l.Position[0] += 6.04
	a.Update(c, l, Screen{})
	b.Update(c, l, Screen{})
	var lit int
	for room, probes := range faces {
		for _, h := range probes {
			x, ok := a.Lookup(h)
			y, valid := b.Lookup(h)
			if !ok || !valid || x != y || room == 0 && x != (vec{}) {
				t.Fatal(room, x, y, ok, valid)
			}
			if x != (vec{}) {
				lit++
			}
		}
	}
	if lit == 0 {
		t.Fatal("no response")
	}
}

func TestFactoredZeroLightBuild(t *testing.T) {
	w, faces := cavity27(t)
	f := newFactored(w, Config{Pages: 16}, true)
	if st := f.Update(Camera{}, Light{}, Screen{}); st.Rebuilt == 0 || st.Direct == 0 {
		t.Fatal(st)
	}
	for _, h := range faces[0] {
		if v, ok := f.Lookup(h); !ok || v != (vec{}) {
			t.Fatal("zero lamp", v, ok)
		}
	}
	// A lamp at the origin is on the floor. Unit-power visibility still
	// illuminates walls, even when built during blackout.
	if st := f.Update(Camera{}, Light{Power: vec{1, 1, 1}}, Screen{}); st.Direct != 0 || st.Rebuilt != 0 {
		t.Fatal(st)
	}
	for _, h := range faces[0] {
		if v, ok := f.Lookup(h); ok && v != (vec{}) {
			return
		}
	}
	t.Fatal("power-only change after blackout produced no response")
}
