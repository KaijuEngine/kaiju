package meshgi

import (
	"math"
	"testing"

	"kaijuengine.com/matrix"
)

func TestAreaPolygonClip(t *testing.T) {
	x, y, z := vec{1, 0, 0}, vec{0, 1, 0}, vec{0, 0, 1}
	// A spherical octant projects to one quarter of the unit disk.
	for _, p := range []polygonFootprint{
		polygonClip(x, y, z, z),
		polygonClip(y, x, z, z),
		polygonClip(x.Scale(2), y.Scale(11), z.Scale(.1), z),
	} {
		if math.Abs(p.total-.25) > 1e-7 {
			t.Fatalf("octant mass %g", p.total)
		}
	}
	// Cutting an octant on x=y exposes exactly half the projected disk
	// of the inclined triangle measured from a normal parallel to the cut.
	n := vec{1, -1, 0}.Normal()
	m := polygonClip(x, y, z, n)
	// The visible triangle is x, (x+y)/sqrt(2), z. The three
	// oriented arcs project with dot products 0, 1, -1/sqrt(2).
	want := (1 - 1/math.Sqrt2) * .25
	if math.Abs(m.total-want) > 1e-7 {
		t.Fatalf("clipped %g vs %g", m.total, want)
	}
	a, b, c := vec{-1, 0, -1}, vec{1, 0, -1}, vec{0, 1, -1}
	if p := polygonClip(a, b, c, z); p.total != 0 {
		t.Fatalf("back hemisphere %g", p.total)
	}
	// A clipped quad split at either diagonal gives the same measure.
	a, b, c = vec{-1, 1, 1}, vec{1, 1, 1}, vec{0, 1, -1}
	quad := polygonClip(a, b, c, z)
	ref := polygonMass(a, b, vec{-.5, 1, 0}, z) + polygonMass(vec{-.5, 1, 0}, b, vec{.5, 1, 0}, z)
	if !(quad.total > 0 && math.Abs(quad.total-ref) < 1e-7) {
		t.Fatalf("clipped quad %g vs %g", quad.total, ref)
	}
}

func TestAreaPolygonFraction(t *testing.T) {
	// Single triangle parallel to a finite shutter covering exactly
	// one symmetric half of the emitter as seen from the receiver.
	m := &Mesh{Positions: []vec{{-1, 0, 1}, {1, 0, 1}, {0, 1, 1}}}
	w, err := NewScene([]Instance{{Mesh: m, Transform: matrix.Mat4Identity()}})
	if err != nil {
		t.Fatal(err)
	}
	h := Hit{Normal: vec{0, 0, 1}, Albedo: vec{.6, .7, .8}}
	f := newAreaField(w, Screen{}, Light{})
	f.Faces[0].Back = vec{1, 1, 1}
	q := newAreaPolygon(f, 1024)
	rgb, st := q.Query(h)
	if st.Rays != 1024 || !(st.Mass > 0 && st.Mass < 1) || q.Bytes() <= 0 {
		t.Fatal(rgb, st)
	}
	if rgb.Subtract(h.Albedo.Scale(st.Mass)).Length() > 1e-5 {
		t.Fatal("albedo", rgb, st)
	}
	f.S = Screen{Axis: 2, Plane: .5, Width: 2, X: 1, Low: -1, High: 2}
	half, st := q.Query(h)
	if matrix.Abs(half[0]/rgb[0]-.5) > .015 {
		t.Fatal(rgb, half, st)
	}
	f.S.X = 0
	if v, c := q.Query(h); v != (vec{}) || c.Mass != 0 {
		t.Fatal("fully occluded", v, c)
	}
}
