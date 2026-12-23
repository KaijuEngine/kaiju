package meshgi

import (
	"kaijuengine.com/matrix"
	"testing"
)

func TestKnotSimplex(t *testing.T) {
	for i := range 100 {
		p := vec{scalar(i%9)*.123 - .55, scalar(i%11)*.137 + .41, scalar(i%17)*.191 - .8}
		v, w := knotSimplex(p)
		var sum scalar
		var q vec
		for j, x := range w {
			if !(x >= 0 && x <= 1) {
				t.Fatal(p, w)
			}
			q.AddAssign(v[j].Scale(x))
			sum += x
		}
		if matrix.Abs(sum-1) > 1e-6 || p.Subtract(q).Length() > 1e-6 {
			t.Fatal(p, q, sum)
		}
	}
}

func TestKnotRefreshAndOrder(t *testing.T) {
	w, _ := closure27(t)
	hits := wallProbes27(t, w)
	_, l := pose(0)
	k := newKnot(w, true).(*knot)
	build := k.Build(hits[:], Screen{})
	out, control := make([]pathValue, len(hits)), make([]pathValue, len(hits))
	cold := k.Relight(l, out)
	if cold.Rebuilt != 4 || cold.Direct != k.first+4*(k.direct-k.first) || cold.Bytes != build.Bytes || cold.Bytes < k.reconnect.bytes()+size(k.cache) {
		t.Fatal(cold)
	}
	l.Position[0] += .01
	warm := k.Relight(l, out)
	if warm.Rebuilt != 0 || warm.Direct != k.first || warm.RayChecks != 4 {
		t.Fatal(warm)
	}
	k.reconnect.Relight(l, control)
	for i, c := range control {
		if c.first != out[i].first {
			t.Fatal(i, "first changed", c, out[i])
		}
	}
	// Swap the two lowest fractional coordinates. Three vertices survive.
	l.Position[1], l.Position[0] = 2.36, .30
	swapped := k.Relight(l, out)
	if swapped.Rebuilt != 1 || swapped.Direct != k.direct {
		t.Fatal(swapped)
	}
	// Exactly at a vertex, all orders agree with uninterpolated evaluation.
	l.Position = k.slots.pos[0]
	l.Power = vec{.5, 2, 0}
	k.Relight(l, out)
	k.reconnect.Relight(l, control)
	for i, c := range control {
		x := out[i]
		if c.first != x.first || c.tail.Subtract(x.tail).Length() > 1e-6 || c.four.Subtract(x.four).Length() > 1e-6 {
			t.Fatal(i, c, x)
		}
	}
	l.Power = vec{}
	k.Relight(l, out)
	for i, x := range out {
		if x != (pathValue{}) {
			t.Fatal(i, "blackout", x)
		}
	}
}

func TestKnotDivider(t *testing.T) {
	w, _ := closure27(t)
	hits := wallProbes27(t, w)
	k := newKnot(w, true)
	_, l := pose(0)
	out := make([]pathValue, len(hits))
	k.Build(hits[:], Screen{})
	k.Relight(l, out)
	for _, panel := range []bool{false, true} {
		s := Screen{Axis: 2, Plane: 0, X: 0, Width: 10, Low: -1, High: 4}
		if panel {
			if err := w.SetTransform(1, matrix.Mat4Identity()); err != nil {
				t.Fatal(err)
			}
			if st := k.Relight(l, out); st.Unmapped != len(hits) {
				t.Fatal("stale geometry", st)
			}
			s = Screen{}
		}
		k.Build(hits[:], s)
		for _, z := range []scalar{.02, -.02, .02} {
			l.Position[2] = z
			st := k.Relight(l, out)
			if st.Unmapped == 0 || st.Direct < k.(*knot).direct {
				t.Fatal("missing exact fallback", st)
			}
			var lit bool
			for i, x := range out {
				if z > 0 && x != (pathValue{}) {
					t.Fatal("leak", panel, i, x)
				}
				lit = lit || x.tail != (vec{})
			}
			if lit != (z < 0) {
				t.Fatal("tail control", panel, z, lit)
			}
		}
	}
}
