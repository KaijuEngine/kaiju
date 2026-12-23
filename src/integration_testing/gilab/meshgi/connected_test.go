package meshgi

import (
	"kaijuengine.com/matrix"
	"testing"
)

func TestConnectedClosure(t *testing.T) {
	for _, strata := range []bool{false, true} {
		w, open := closure27(t)
		var g interface {
			Operator27
			Components(Hit) (vec, vec, vec, bool)
		} = newConnected(w, DefaultConfig(), false)
		if strata {
			g = newStratified(w, Config{Pages: 96})
		}
		c, l := pose(0)
		wall := wallProbes27(t, w)
		g.Update(c, l, Screen{})
		first, tail, four, ok := g.Components(wall[0])
		full, _ := g.Lookup(wall[0])
		if !ok || first == (vec{}) || tail == (vec{}) || difference(first.Add(tail), full) > 1e-6 || luminance(four) < luminance(first) || luminance(four) > luminance(full) {
			t.Fatal("invalid component decomposition", ok, first, tail, four, full)
		}
		check := func(s Screen, closed bool) {
			t.Helper()
			if st := g.Update(c, l, s); st.Rebuilt == 0 || st.Fresh == 0 || st.Bytes == 0 {
				t.Fatal("missing build", st)
			}
			for _, h := range wall {
				v, ok := g.Lookup(h)
				if !ok || (v == (vec{})) != closed {
					t.Fatal("unexpected light", closed, ok, v, h)
				}
			}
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

}
func TestConnectedSheetIdentity(t *testing.T) {
	w, _ := makeRooms(t, 2, 2)
	g := newConnected(w, Config{Pages: 8}, true)
	c, l := pose(0)
	g.Update(c, l, Screen{})
	sites, links, k := g.gpuGraph()
	if len(sites) == 0 || len(links)*4 != len(sites)*k {
		t.Fatal("invalid row count")
	}
	for i, h := range sites {
		id := int(g.gpuID(h))
		if id == 0 || i/4 != (id-1)/4 {
			t.Fatal("site index", i, id)
		}
		h.Side = -h.Side
		if g.gpuID(h) == uint16(id) {
			t.Fatal("shared opposite side", i)
		}
	}
	if st := g.Update(c, l, Screen{}); st.Fresh != 0 || st.Active != 0 {
		t.Fatal("unexpected reuse cost")
	}
}
