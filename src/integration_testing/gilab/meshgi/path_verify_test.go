package meshgi

import (
	"math/rand/v2"
	"os"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

// These are interventions at actual receivers, never the display score.
// Kernels get geometry only. Both the reference direction generator and
// its random sequence differ from the independent path-count control.
func TestPathVerify(t *testing.T) {
	names, gallery, c, l, _ := experiment27(t)
	if os.Getenv("KAIJU_GI_27_MODES") == "" {
		names = []string{"solo", "solohq", "swap", "swaphq", "knot", "knothq"}
	}
	w, seed, views := pleatedScene(t)
	checkPleats(t, w, seed, views)
	for _, v := range views {
		pathExact(t, names, w, seed.l, v, 1024, false)
	}
	for _, v := range responseGallery(c) {
		pathExact(t, names, gallery, l, v, 8192, true)
	}
	pathDonor(t, names)
	for _, kind := range []string{"geometry", "screen"} {
		pathDivider(t, names, kind)
	}
}

func pathProbes(points []responsePoint) []Hit {
	hits := make([]Hit, len(points))
	for i, p := range points {
		hits[i] = p.h
	}
	return hits
}

func pathTerms(t *testing.T, x pathValue) [5]vec {
	total := x.first.Add(x.tail)
	terms := [5]vec{x.first, x.tail, x.four, total.Subtract(x.four), total}
	tol := scalar(1e-5) * (1 + total.Length())
	for k := range 3 {
		if !(x.first[k] >= 0 && x.tail[k] >= -tol && x.four[k] >= x.first[k]-tol && terms[3][k] >= -tol && total[k] < matrix.FloatMax) {
			t.Fatalf("invalid path decomposition %+v", x)
		}
	}
	return terms
}

func logPathHits(t *testing.T, name, view string, n int, points []responsePoint, estimates [][5]scalar) {
	var scores [5]heldMetric
	for i, p := range points {
		for k := range scores {
			a, b := luminance(p.halves[0][k]), luminance(p.halves[1][k])
			scores[k].add(estimates[i][k], (a+b)*.5, matrix.Abs(a-b)*.5, false)
		}
	}
	for k, s := range scores {
		if len(points) < 32 || !(s.ref > 0) {
			t.Fatalf("degenerate reference %s %s", view, responseLabels[k])
		}
		// solver,view,samples (0 = kernel),term,hits,brightness,error,noise,ref
		t.Logf("PATHHIT,%s,%s,%d,%s,%d,%.9g,%.9g,%.9g,%.9g", name, view, n, responseLabels[k], len(points), s.estimate/s.ref, s.err/s.ref, s.noise/s.ref, s.ref)
	}
}

// One nested sample sequence at each receiver. Do not interpret a passing
// prefix as a universal minimum sample count or a mobile timing claim.
func pathSensitivity(t *testing.T, w *Scene, v heldView, points []responsePoint) {
	counts := []int{1, 4, 16, 64, 256, 1024, 4096}
	values := make([][][5]scalar, len(counts))
	for j := range counts {
		values[j] = make([][5]scalar, len(points))
	}
	s := Solver{scene: w}
	parallel(len(points), func(i int) {
		rng := rand.New(rand.NewPCG(uint64(i), 0x578db2c1))
		var b [depth]scalar
		prev := 0
		for j, n := range counts {
			for range n - prev {
				walkEnergy(&s, points[i].h, v.l, rng, &b)
			}
			prev = n
			middle := b[1] + b[2] + b[3]
			for k, x := range [5]scalar{b[0], middle + b[4], b[0] + middle, b[4], b[0] + middle + b[4]} {
				values[j][i][k] = x / scalar(n)
			}
		}
	})
	for j, n := range counts {
		logPathHits(t, "iid", v.name, n, points, values[j])
	}
}

// Hold the target points, seed illumination and reference fixed. This
// contrast changes placement, hidden support, kernel neighbourhood and
// reconstruction together. It is not a pure interpolation ablation.
func pathSparse(t *testing.T, name string, w *Scene, seed Light, v heldView, points []responsePoint) {
	p := newPathSolver(w, name)
	p.Update(v.c, seed, Screen{})
	p.Update(v.c, v.l, Screen{})
	var scores [5]heldMetric
	var mae [5]scalar
	for _, target := range points {
		x, ok, _ := p.sample(target.h)
		if !ok {
			x = pathValue{}
		}
		for k, y := range pathTerms(t, x) {
			a, b := target.halves[0][k], target.halves[1][k]
			ref := a.Add(b).Scale(.5)
			mae[k] += difference(y, ref)
			scores[k].add(luminance(y), luminance(ref), matrix.Abs(luminance(a)-luminance(b))*.5, !ok)
		}
	}
	for k, s := range scores {
		t.Logf("PATHSPARSE,%s,%s,%s,%d,%d,%.9g,%.9g,%.9g,%.9g,%.9g,%.9g", name, v.name, responseLabels[k], len(points), s.misses, s.estimate/s.ref, s.err/s.ref, s.noise/s.ref, s.ref, mae[k]/scalar(len(points)), s.missing/s.ref)
	}
}
func pathExact(t *testing.T, names []string, w *Scene, seed Light, v heldView, walks int, sensitivity bool) {
	points := slices.DeleteFunc(responseReference(w, v, walks), func(p responsePoint) bool { return p.h.Instance < 0 })
	if sensitivity {
		pathSensitivity(t, w, v, points)
	}
	hits := pathProbes(points)
	for _, name := range names {
		op := newPathKernel(name, w)
		build := op.Build(hits, Screen{})
		out := make([]pathValue, len(hits))
		op.Relight(seed, out)
		st := op.Relight(v.l, out)
		t.Logf("PATHWORK,%s,%s,%d,%d,%d,%d,%d", name, v.name, len(hits), build.Fresh+st.Fresh, build.Direct+st.Direct, build.RayChecks+st.RayChecks, build.Unmapped+st.Unmapped)
		estimates := make([][5]scalar, len(hits))
		for i, x := range out {
			for k, term := range pathTerms(t, x) {
				estimates[i][k] = luminance(term)
			}
		}
		logPathHits(t, name, v.name, 0, points, estimates)
		pathSparse(t, name, w, seed, v, points)

		// Compare all three stored components including the four-order payload.
		// Reuse an output slice to catch stale, unwritten values after a blackout.
		base := slices.Clone(out)
		check := func(l Light, scale vec) scalar {
			op.Relight(l, out)
			var peak scalar
			for i, x := range out {
				terms := pathTerms(t, x)
				for k, a := range pathTerms(t, base[i]) {
					d := a.Multiply(scale).Subtract(terms[k])
					for _, c := range d {
						peak = max(peak, matrix.Abs(c))
					}
				}
			}
			return peak
		}
		off, tint := v.l, v.l
		scale := vec{0, .375, .75}
		off.Power = vec{}
		tint.Power = tint.Power.Multiply(scale)
		black := check(off, vec{})
		linear := check(tint, scale)
		repeat := check(v.l, vec{1, 1, 1})
		op = newPathKernel(name, w)
		op.Build(hits, Screen{})
		clear(out)
		fresh := check(v.l, vec{1, 1, 1})
		t.Logf("PATHCYCLE,%s,%s,%.9g,%.9g,%.9g,%.9g", name, v.name, black, repeat, fresh, linear)
	}
}

func pathDonor(t *testing.T, names []string) {
	on, views := adversaryScene(t, false)
	off, _ := adversaryScene(t, true)
	a, b := responseReference(on, views[0], 1024), responseReference(off, views[0], 1024)
	hits := pathProbes(a)
	for i, h := range hits {
		if h.Instance <= 0 || h != b[i].h {
			t.Fatal("hidden intervention changed a primary hit or exposed the donor")
		}
	}
	run := func(w *Scene, name string) []pathValue {
		op := newPathKernel(name, w)
		op.Build(hits, Screen{})
		out := make([]pathValue, len(hits))
		op.Relight(views[0].l, out)
		return out
	}
	for _, name := range names {
		lit, dark := run(on, name), run(off, name)
		var score heldMetric
		for i := range hits {
			// Common random numbers in each pair isolate the hidden material.
			da := a[i].halves[0][4].Subtract(b[i].halves[0][4])
			db := a[i].halves[1][4].Subtract(b[i].halves[1][4])
			d := pathTerms(t, lit[i])[4].Subtract(pathTerms(t, dark[i])[4])
			score.add(luminance(d), luminance(da.Add(db))*.5, 0, false)
		}
		if !(score.ref > 0) {
			t.Fatal("no reference contribution from hidden donor")
		}
		t.Logf("PATHDONOR,%s,%d,%.9g,%.9g,%.9g", name, len(hits), score.ref, score.estimate/score.ref, score.err/score.ref)
	}
}

// A black wall bisects pairs of floor samples on the same continuous
// mesh with identical normals. The lamp jumps through this wall and back,
// well inside a typical source interpolation cell. A positive response
// on one side must never illuminate the other, even after relighting.
func pathDivider(t *testing.T, names []string, kind string) {
	const z = scalar(.083)
	w, _ := closure27(t)
	var screen Screen
	if kind == "geometry" {
		m := matrix.Mat4Identity()
		m.Translate(vec{0, 0, z})
		if err := w.SetTransform(1, m); err != nil {
			t.Fatal(err)
		}
	} else {
		screen = Screen{Axis: 2, Plane: z, Width: 8, Low: -1, High: 4}
	}
	var hits []Hit
	for i := range 60 {
		for _, sign := range []scalar{-1, 1} {
			h, ok := w.Trace(vec{scalar(i)*.09 - 2.65, 1, z + sign*.1}, vec{0, -1, 0}, 2)
			if !ok || h.Instance != 0 || h.Normal[1] < .999 {
				t.Fatal("invalid divider hit", h)
			}
			hits = append(hits, h)
		}
	}
	s := Solver{scene: w, Screen: screen}
	_, l := pose(0)
	var lamps []Light
	for _, sign := range []scalar{1, -1, 1} {
		l.Position = vec{.23, 1.41, z + sign*.03}
		lamps = append(lamps, l)
		for _, h := range hits {
			same := (h.Position[2]-z)*sign > 0
			if same != (luminance(s.Direct(h, l)) > 0) {
				t.Fatal("partition does not separate lamp and receivers")
			}
			// The ceiling immediately above each receiver provides an
			// unambiguous witness path for the indirect positive control.
			start := h.Position.Add(h.Normal.Scale(offset))
			ceiling, ok := w.Trace(start, h.Normal, 4)
			if !ok || screen.blocks(start, ceiling.Position) || same != (luminance(s.Direct(ceiling, l).Multiply(h.Albedo)) > 0) {
				t.Fatal("partition has no reliable indirect control")
			}
		}
	}
	for _, name := range names {
		op := newPathKernel(name, w)
		op.Build(hits, screen)
		out := make([]pathValue, len(hits))
		for step, l := range lamps {
			op.Relight(l, out)
			for _, side := range []string{"blocked", "same"} {
				var lit, n int
				var sum, peak scalar
				for i, h := range hits {
					if ((h.Position[2]-z)*(l.Position[2]-z) > 0) != (side == "same") {
						continue
					}
					x := pathTerms(t, out[i])[4]
					n++
					if x != (vec{}) {
						lit++
					}
					sum += luminance(x)
					peak = max(peak, x[0], x[1], x[2])
				}
				t.Logf("PATHDIVIDER,%s,%s,%d,%d,%d,%.9g,%.9g,%s", name, kind, step+1, n, lit, sum/scalar(n), peak, side)
			}
		}
	}
}

func TestPathVerifyControls(t *testing.T) {
	pathDivider(t, nil, "geometry")
	pathDivider(t, nil, "screen")
}
