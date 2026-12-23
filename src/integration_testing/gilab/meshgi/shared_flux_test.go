package meshgi

import (
	"math"
	"testing"

	"kaijuengine.com/matrix"
)

func fluxPanel(t *testing.T) *Scene {
	t.Helper()
	// A near colored panel on top of a large dark panel. Place boundaries
	// off pixel centers and vary depth and vertex reflectance.
	m := &Mesh{
		Positions: []vec{{-2, -2, 2.2}, {2, -2, 2}, {2, 2, 2}, {-2, 2, 2.2}, {-.53, -.65, 1.42}, {1.05, -.65, 1.42}, {.18, 1.12, 1.42}},
		Indices:   []uint32{0, 1, 2, 0, 2, 3, 4, 5, 6},
		Colors:    []vec{{.55, .5, .49}, {.45, .52, .53}, {.48, .50, .55}, {.46, .44, .55}, {.65, .74, .67}, {.79, .8, .77}, {.8, .7, .6}},
	}
	w, err := NewScene([]Instance{{Mesh: m, Transform: matrix.Mat4Identity()}})
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func TestSharedFluxRaster(t *testing.T) {
	w := fluxPanel(t)
	a := newSharedFlux(w, Screen{}, 24).(*sharedFlux)
	b := newSharedFlux(w, Screen{}, 124).(*sharedFlux)
	var omega float64
	for _, p := range a.pixels {
		omega += float64(p.omega)
	}
	if math.Abs(omega-4*math.Pi) > 1e-6 {
		t.Fatal("integrated cube area", omega)
	}
	for _, pos := range []vec{{.15, .07, .23}, {-.3, -.12, 3.4}, {-2.2, .01, 1.48}} {
		l := Light{Position: pos, Power: vec{2, 2, 2}}
		a.Relight(l)
		b.Relight(l)
		if a.Stats().Sites == 0 || a.Stats().Traces != 3456 || b.Stats().Checks == 0 || b.Stats().Traces != 0 {
			t.Fatal(a.Stats(), b.Stats())
		}
		for i, p := range a.pixels {
			q := b.pixels[i]
			if matrix.Abs(p.depth-q.depth) > 1e-4 || p.depth != 0 && (p.rho.Subtract(q.rho).Length() > 1e-4 || p.normal.Subtract(q.normal).Length() > 1e-4) {
				t.Fatal(pos, i, p, q)
			}
		}
	}
}

func TestSharedFluxShutter(t *testing.T) {
	w := fluxPanel(t)
	l := Light{Position: vec{.16, .07, .42}, Power: vec{8, 7, 9}}
	h := Hit{Position: vec{0, 0, -1}, Normal: vec{0, 0, 1}, Albedo: vec{.5, .6, .7}}
	half := Screen{Axis: 2, Plane: 0, Width: 4, X: 2, Low: -2, High: 2}
	full := half
	full.X = 0
	for _, n := range []int{8, 24, 64, 124, -24} {
		a, b, c := newSharedFlux(w, Screen{}, n), newSharedFlux(w, half, n), newSharedFlux(w, full, n)
		a.Relight(l)
		b.Relight(l)
		c.Relight(l)
		x, y, z := a.Query(h), b.Query(h), c.Query(h)
		if !(luminance(x) > luminance(y) && luminance(y) > 0 && z == (vec{})) {
			t.Fatal(n, x, y, z)
		}
		scale := vec{.25, 0, .625}
		mod := l
		mod.Power = l.Power.Multiply(scale)
		a.Relight(mod)
		if v := a.Query(h); x.Multiply(scale).Subtract(v).Length() > 1e-5 {
			t.Fatal(n, v, x)
		}
		mod.Power = vec{}
		a.Relight(mod)
		if v := a.Query(h); v != (vec{}) {
			t.Fatal(n, v)
		}
		a.Relight(l)
		if v := a.Query(h); v != x {
			t.Fatal(n, "return", v, x)
		}
	}
}

func TestSharedFluxJunction(t *testing.T) {
	const z = scalar(.083)
	for _, geo := range []bool{true, false} {
		w, _ := closure27(t)
		s := Screen{Axis: 2, Plane: z, Width: 8, Low: -1, High: 4}
		if geo {
			s = Screen{}
			tr := matrix.Mat4Identity()
			tr.Translate(vec{0, 0, z})
			if err := w.SetTransform(1, tr); err != nil {
				t.Fatal(err)
			}
		}
		old, guard := newSharedFlux(w, s, 64), newSafeFlux(w, s, 64)
		for _, sign := range []scalar{1, -1} {
			_, l := pose(0)
			l.Position = vec{.23, 1.41, z + sign*.03}
			old.Relight(l)
			guard.Relight(l)
			near := 0
			f := old.(*sharedFlux)
			for _, r := range f.samples {
				p := f.pixels[r.index]
				if matrix.Abs(p.point[2]-z) < 1e-6 {
					near++
					if near <= 3 {
						t.Log("boundary", geo, sign, p.point, p.normal)
					}
				}
			}
			var before, after, lit int
			for i := range 60 {
				for _, side := range []scalar{-1, 1} {
					h, ok := w.Trace(vec{scalar(i)*.09 - 2.65, 1, z + sign*side*.1}, vec{0, -1, 0}, 2)
					if !ok || h.Instance != 0 {
						t.Fatal("missing floor")
					}
					if side < 0 {
						if old.Query(h) != (vec{}) {
							before++
						}
						if guard.Query(h) != (vec{}) {
							after++
						}
					} else if luminance(guard.Query(h)) > 0 {
						lit++
					}
				}
			}
			t.Log("geometry", geo, "sign", sign, "junction texels", near, "before", before, "after", after, "lit", lit)
			if after != 0 || lit != 60 {
				t.Error("junction")
			}
		}
	}
}

func TestSharedFluxSegmentReplay(t *testing.T) {
	w := fluxPanel(t)
	light := Light{Position: vec{.16, .07, .42}, Power: vec{8, 7, 9}}
	h := Hit{Position: vec{0, 0, -1}, Normal: vec{0, 0, 1}, Albedo: vec{.5, .6, .7}}
	f := newSafeFlux(w, Screen{}, 24).(*sharedFlux)
	f.Relight(light)
	v, n := f.QueryCost(h)
	var count int
	val := f.QuerySegments(h, func(o, d vec, lim scalar) {
		if !(d.LengthSquared() > 0 && lim > 1 && o == h.Position.Add(h.Normal.Scale(offset))) {
			t.Fatal("segment", o, d, lim)
		}
		count++
	})
	f.open = true
	all, remainder := f.QueryCost(h)
	if v != val || count == 0 || remainder+count != n || luminance(all) < luminance(v) {
		t.Fatal(v, val, all, n, count, remainder)
	}
}
