package meshgi

import (
	"kaijuengine.com/matrix"
	"testing"
)

func TestSharedSweepIntervals(t *testing.T) {
	var slabs []Instance
	for _, z := range []scalar{3, 1, -1} {
		m := &Mesh{Positions: []vec{{-2, -2, z}, {2, -2, z}, {-2, 2, z}, {2, 2, z}}, Indices: []uint32{0, 1, 2, 2, 1, 3}, Albedo: vec{.75, .5, .25}}
		slabs = append(slabs, placed(m, 0))
	}
	w, err := NewScene(slabs)
	if err != nil {
		t.Fatal(err)
	}
	z := vec{0, 0, 1}
	a := sweepAxis{u: vec{1, 0, 0}, v: vec{0, 1, 0}, d: z, width: 4, pitch: 1}
	a.raster(newAreaField(w, Screen{}, Light{}))
	for i := range 16 {
		layers := a.layers[a.starts[i]:a.starts[i+1]]
		if len(layers) != 3 || layers[0].depth != -1 || layers[1].depth != 1 || layers[2].depth != 3 {
			t.Fatal("duplicate or unordered layers", layers)
		}
	}
	b := &sharedSweep{w: w, axes: []sweepAxis{a}}
	lamp := Light{Position: vec{-.5, -.5, 0}, Power: vec{1, 1, 1}}
	b.Relight(lamp)
	solver := Solver{scene: w}
	for _, sign := range []scalar{1, -1} {
		h, ok := w.Trace(lamp.Position, z.Scale(sign), 2)
		other, seen := w.Trace(lamp.Position, z.Scale(-sign), 2)
		if !ok || !seen {
			t.Fatal("missing slab")
		}
		want := solver.Direct(other, lamp).Multiply(h.Albedo)
		if got := b.Query(h); want == (vec{}) || got.Subtract(want).Length() > 1e-5 {
			t.Fatal(sign, got, want)
		}
	}
	// A further slab above an unlit face must not illuminate through it.
	lamp.Position[2] = 2
	b.Relight(lamp)
	if v := b.Query(Hit{Position: vec{-.5, -.5, -1}, Normal: z, Albedo: vec{1, 1, 1}}); v != (vec{}) {
		t.Fatal("skipped dark layer", v)
	}
}

func TestSharedSweepClosure(t *testing.T) {
	w, _ := closure27(t)
	probes := wallProbes27(t, w)
	_, lamp := pose(0)
	off := lamp
	off.Power = vec{}
	for _, s := range []Screen{{}, {Axis: 2, Plane: 0, Width: 8, Low: -1, High: 4}} {
		b := newSharedSweep(w, s, 8)
		if b.Stats().Sites <= 0 || b.Stats().Links <= 0 || b.Stats().Shadows != b.Stats().Sites {
			t.Fatal(b.Stats())
		}
		for _, l := range []Light{lamp, off, lamp} {
			lit := false
			b.Relight(l)
			for _, h := range probes {
				lit = lit || b.Query(h) != (vec{})
			}
			if lit != (s.Width == 0 && l == lamp) {
				t.Fatal("incorrect screen or blackout", s, l, lit)
			}
		}
	}
	b := newSharedSweep(w, Screen{}, 8)
	if err := w.SetTransform(1, matrix.Mat4Identity()); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if recover() == nil {
			t.Fatal("stale geometry accepted")
		}
	}()
	b.Query(probes[0])
}
