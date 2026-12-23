package meshgi

import (
	"testing"

	"kaijuengine.com/matrix"
)

// A nested pair of planes creates a half-disk of unit radiance next to
// a nearer zero-radiance occluder. No ray should gather both surfaces.
func TestAreaDirectionOcclusion(t *testing.T) {
	m := &Mesh{Albedo: vec{1, 1, 1}}
	f := areaField{Start: []int{0}, Lamp: Light{Position: vec{1, 2, 1}, Power: vec{1, 1, 1}}}
	plane := func(y, low scalar, bright vec) {
		a, b, c, e := vec{low, y, -1000}, vec{1000, y, -1000}, vec{low, y, 1000}, vec{1000, y, 1000}
		m.Positions = append(m.Positions, a, b, c, b, e, c)
		for range 2 {
			f.Faces = append(f.Faces, areaFace{N: vec{0, -1, 0}, Front: bright})
		}
	}
	plane(2, -1000, vec{1, 1, 1})
	plane(1, 0, vec{})
	w, err := NewScene([]Instance{{Mesh: m, Transform: matrix.Mat4Identity()}})
	if err != nil {
		t.Fatal(err)
	}
	f.W = w
	h := Hit{Normal: vec{0, 1, 0}, Albedo: vec{1, .5, .25}}
	for _, q := range []areaQuery{newAreaDirection(&f, 64), newAreaFocus(&f, 1024)} {
		f.S = Screen{}
		v, cost := q.Query(h)
		if !(matrix.Abs(cost.Mass-1) < 1e-5 && cost.Rays == cost.Taps && cost.Shadows == 0 && v.Subtract(h.Albedo.Scale(.5)).Length() < .025) {
			t.Fatal(v, cost)
		}
		f.S = Screen{Axis: 1, Plane: .5, Width: 2000, Low: -1000, High: 1000}
		v, cost = q.Query(h)
		if v != (vec{}) || cost.Mass != 0 {
			t.Fatal("through opaque screen", v, cost)
		}
	}
}

func TestAreaDirectionDirect(t *testing.T) {
	w, hits := cavity27(t)
	f := areaField{W: w, Exact: true, Lamp: Light{Position: vec{0, 1.5, 0}, Power: vec{1, 2, 3}}}
	for _, n := range []int{4, 16, 64, 256} {
		for _, q := range []areaQuery{newAreaDirection(&f, n), newAreaFocus(&f, n)} {
			lit, work := q.Query(hits[0][0])
			dark, _ := q.Query(hits[1][0])
			if !(luminance(lit) > 0 && dark == (vec{}) && work.Shadows == n && work.Rays == n && q.Bytes() > 0) {
				t.Fatal(lit, dark, work)
			}
		}
	}
}
