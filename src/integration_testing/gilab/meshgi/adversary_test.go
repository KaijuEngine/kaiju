package meshgi

import (
	"math"
	"os"
	"strings"
	"testing"

	"kaijuengine.com/matrix"
)

// A blind second mesh, with no asset dependency or shared camera path.
// The fluted columns are continuous indexed strips. The thin louvres run
// between them. Light from the near wall (instance zero) must survive
// a camera cut from a view in which the entire wall was out of frame.
func adversaryScene(t *testing.T, dark bool) (*Scene, []heldView) {
	t.Helper()
	var parts []Instance
	panel := func(name string, o, u, v, color vec) {
		m := &Mesh{Name: name, Positions: []vec{o, o.Add(u), o.Add(v), o.Add(u).Add(v)},
			Indices: []uint32{0, 1, 2, 2, 1, 3}, Albedo: color}
		parts = append(parts, placed(m, 0))
	}
	donor := vec{.84, .55, .32}
	if dark {
		donor = vec{}
	}
	floor := vec{-4, 0, -3}
	x, y, z := vec{8, 0, 0}, vec{0, 3.7, 0}, vec{0, 0, 6}
	plaster := vec{.69, .68, .67}
	panel("hidden", floor.Add(z), y, x, donor)
	panel("end", floor, x, y, plaster)
	panel("floor", floor, z, x, vec{.58, .54, .51})
	panel("roof", floor.Add(y), x, z, plaster)
	panel("west", floor, y, z, vec{.31, .49, .74})
	panel("east", floor.Add(x), z, y, plaster)

	const sides, rows = 48, 32
	column := &Mesh{Name: "fluted", Albedo: vec{.58, .7, .56}}
	for j := 0; j <= rows; j++ {
		f := scalar(j) / rows
		for i := range sides {
			a := scalar(i) * (2 * math.Pi / sides)
			r := .55 + .13*matrix.Cos(f*4*math.Pi) + .055*matrix.Sin(8*a+5*f)
			column.Positions = append(column.Positions, vec{r * matrix.Cos(a), y[1] * f, r * matrix.Sin(a)})
			if j < rows {
				p := uint32(j*sides + i)
				q := uint32(j*sides + (i+1)%sides)
				column.Indices = append(column.Indices, p, p+sides, q, q, p+sides, q+sides)
			}
		}
	}
	parts = append(parts, placed(column, -1.67), placed(column, 1.67))
	for i := range 7 {
		panel("louvre", vec{-.83, .32 + .401*scalar(i), -.12}, vec{1.66, 0, 0}, vec{0, .192, .31}, vec{.65, .41, .3})
	}
	w, err := NewScene(parts)
	if err != nil {
		t.Fatal(err)
	}
	front := Camera{Eye: vec{-.27, 1.45, 2.55}, Target: vec{0, 1.6, 0}, Up: vec{0, 1, 0}, FovY: 67, Aspect: 16. / 9}
	reverse := front
	reverse.Eye, reverse.Target = vec{.38, 1.98, -2.68}, vec{-.3, 1.32, 0}
	l := Light{Position: vec{.85, 2.33, 1.91}, Power: vec{9, 8, 7}}
	moved := l
	moved.Position = vec{-1.1, 1.04, -1.72}
	return w, []heldView{{"front", front, l}, {"reverse", reverse, l}, {"relit", reverse, moved}}
}

// Reject fixtures that cannot test the failure. Count only actual primary
// hits, and verify both curves and opposite sides of a zero-thickness blade.
func TestAdversaryScene(t *testing.T) {
	w, views := adversaryScene(t, false)
	s := Solver{scene: w}
	a := views[0].l.Position
	h, ok := w.Trace(a, vec{0, 0, 1}, 2)
	if !ok || h.Instance != 0 || luminance(s.Direct(h, views[0].l)) <= 0 {
		t.Fatal("unlit hidden wall")
	}
	for i, v := range views {
		var wall, lit, curved, blade int
		for _, p := range referenceGrid27(w, v.c, v.l, 0) {
			h := p.hit
			if h.Instance < 0 {
				t.Fatal("hole in room")
			}
			if luminance(s.Direct(h, v.l)) > 0 {
				lit++
			}
			switch w.Instances[h.Instance].Mesh.Name {
			case "hidden":
				wall++
			case "fluted":
				curved++
			case "louvre":
				if (i == 0) == (h.Side > 0) {
					blade++
				}
			}
		}
		if (i == 0) != (wall == 0) || lit == 0 || lit == 32*18 || curved == 0 || blade == 0 {
			t.Fatalf("%s wall=%d lit=%d curved=%d blade=%d", v.name, wall, lit, curved, blade)
		}
	}
}

type adversaryComponents interface {
	Components(Hit) (first, tail, four vec, ok bool)
}

func adversaryMeasure(t *testing.T, op Operator27, name, view string, step int, points []heldPoint) []scalar {
	t.Helper()
	full, split := op.(adversaryComponents)
	legacy, hasFirst := op.(interface{ LookupFirst(Hit) (vec, bool) })
	output := make([]scalar, len(points))
	var total, first, tail heldMetric
	var mae scalar
	for i, p := range points {
		if p.hit.Instance < 0 {
			t.Fatal("missing blind probe")
		}
		value, miss := probe27(t, op, p.hit)
		output[i] = luminance(value)
		total.add(output[i], luminance(p.total), p.noise, miss != 0)
		mae += difference(value, p.total)
		var f, r vec
		var ok bool
		if split {
			f, r, _, ok = full.Components(p.hit)
			if ok && f.Add(r).Subtract(value).Length() > 1e-5*(1+value.Length()) {
				t.Fatalf("%s: first plus tail differs from full radiance at %d", name, i)
			}
		} else if hasFirst {
			f, ok = legacy.LookupFirst(p.hit)
			r = value.Subtract(f)
		}
		if split || hasFirst {
			if ok != (miss == 0) {
				t.Fatalf("%s: coverage diverged at %d", name, i)
			}
			for k := range 3 {
				if !(f[k] >= 0 && f[k] < matrix.FloatMax && r[k] >= -1e-6 && r[k] < matrix.FloatMax) {
					t.Fatalf("%s: invalid split %v %v", name, f, r)
				}
			}
		}
		first.add(luminance(f), p.first, p.firstNoise, !ok)
		tail.add(luminance(r), luminance(p.total)-p.first, 0, !ok)
	}
	if !(first.ref > 0 && tail.ref > 0 && total.ref > 0) {
		t.Fatal("unlit blind reference")
	}
	fb, fe, tb, te := first.estimate/first.ref, first.err/first.ref, tail.estimate/tail.ref, tail.err/tail.ref
	if !split && !hasFirst {
		fb, fe, tb, te = -1, -1, -1, -1
	}
	// solver,view,step,hits,misses,brightness,error,mae,noise,missing,ref,
	// first_brightness,first_error,tail_brightness,tail_error,first_ref,tail_ref
	t.Logf("SPLITBLIND,%s,%s,%d,%d,%d,%.9g,%.9g,%.9g,%.9g,%.9g,%.9g,%.9g,%.9g,%.9g,%.9g,%.9g,%.9g",
		name, view, step, len(points), total.misses, total.estimate/total.ref, total.err/total.ref,
		mae/scalar(len(points)), total.noise/total.ref, total.missing/total.ref, total.ref, fb, fe, tb, te, first.ref, tail.ref)
	return output
}

// Hold geometry, visibility, camera, source and reference random walks
// fixed while replacing only the hidden reflector with a perfect absorber.
// This isolates the energy carried by paths touching that reflector.
// Use a second solver to avoid assuming material updates are implemented.
func adversaryHidden(t *testing.T, name string, w *Scene, v heldView, on, off []heldPoint, lit []scalar) {
	t.Helper()
	op := NewOperator27(name, w, DefaultConfig())
	for range 64 {
		op.Update(v.c, v.l, Screen{})
	}
	var m heldMetric
	for i, p := range off {
		if p.hit.Instance == 0 || p.hit != on[i].hit {
			t.Fatal("invalid camera or unpaired hidden control")
		}
		value, _ := probe27(t, op, p.hit)
		delta := luminance(on[i].total.Subtract(p.total))
		if delta < 0 {
			t.Fatal("absorber increased reference energy")
		}
		m.add(lit[i]-luminance(value), delta, 0, false)
	}
	if !(m.ref > 0) {
		t.Fatal("no transport from hidden wall")
	}
	// solver,hits,summed reference contribution,signed brightness ratio,normalized L1
	t.Logf("SPLITHIDDEN,%s,%d,%.9g,%.9g,%.9g", name, len(off), m.ref, m.estimate/m.ref, m.err/m.ref)
}

func TestSplitBlind(t *testing.T) {
	if os.Getenv("KAIJU_GI_27") != "1" {
		t.Skip("set KAIJU_GI_27=1 for split transport verification")
	}
	names := os.Getenv("KAIJU_GI_27_MODES")
	if names == "" {
		names = "indexed,fine,surface"
	}
	w, views := adversaryScene(t, false)
	dark, _ := adversaryScene(t, true)
	const walks = 1024
	refs := make([][]heldPoint, len(views))
	for i, v := range views {
		refs[i] = heldReference(w, v, walks)
	}
	off := heldReference(dark, views[0], walks)
	for name := range strings.SplitSeq(names, ",") {
		op := NewOperator27(name, w, DefaultConfig())
		var front []scalar
		for i, v := range views {
			for step := 1; step <= 64; step++ {
				op.Update(v.c, v.l, Screen{})
				if step == 64 || i != 0 && (step == 1 || step == 4) {
					estimates := adversaryMeasure(t, op, name, v.name, step, refs[i])
					if i == 0 {
						front = estimates
					}
				}
			}
		}
		adversaryHidden(t, name, dark, views[0], refs[0], off, front)
	}
}
