package meshgi

import (
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/chrono"
	"runtime"
	"slices"
	"testing"
)

func TestAreaTableQuality(t *testing.T) {
	names, w, c, l, _ := experiment27(t)
	for _, x := range areaSuite(t, w, c, l) {
		hits := areaPack(x.w, x.v.c, x.shifted)
		f := newAreaField(x.w, Screen{}, x.v.l)
		ref := areaReference(f, hits, 4096, 0x728a53, nil)
		out := make([]vec, len(hits))
		for _, m := range names {
			n, pitch := areaLayout(m)
			var tm chrono.HighResolutionTimer
			tm.Start()
			a := compileLayout(m, x.w, Screen{}, hits)
			built := ms(tm.Elapsed())
			tm.Start()
			a.Relight(x.v.l, out)
			elapsed := ms(tm.Elapsed())
			var score heldMetric
			var mae scalar
			for i, r := range ref {
				score.add(luminance(out[i]), luminance(r.value), r.noise, out[i] == (vec{}))
				mae += difference(out[i], r.value)
			}
			t.Logf("AREATABLE,%s,%s,%s,%d,%g,%d,%d,%d,%d,%.9g,%.9g,%.9g,%.9g,%.9g,%.9g,%.7f,%.7f", x.scene, x.v.name, m, n, pitch, len(hits), len(a.Donors)-1, a.Bytes()+size(out), score.misses, score.ref, score.estimate/score.ref, score.err/score.ref, mae/scalar(len(hits)), score.noise/score.ref, score.missing/score.ref, built, elapsed)
		}
	}
	areaTableDivider(t, names)
}

// A continuous donor surface can straddle the partition even if all of
// the original receiver paths were correctly traced on one side.
func areaTableDivider(t *testing.T, names []string) {
	const z = scalar(.083)
	for _, kind := range []string{"screen", "geometry"} {
		w, _ := closure27(t)
		var screen Screen
		if kind == "screen" {
			screen = Screen{Axis: 2, Plane: z, Width: 8, Low: -1, High: 4}
		} else {
			m := matrix.Mat4Identity()
			m.Translate(vec{0, 0, z})
			if err := w.SetTransform(1, m); err != nil {
				t.Fatal(err)
			}
		}
		var hits []Hit
		for i := range 60 {
			for _, sign := range []scalar{-1, 1} {
				h, ok := w.Trace(vec{scalar(i)*.09 - 2.65, 1, z + sign*.1}, vec{0, -1, 0}, 2)
				if !ok || h.Instance != 0 {
					t.Fatal("missing floor")
				}
				hits = append(hits, h)
			}
		}
		out := make([]vec, len(hits))
		for _, mode := range names {
			q := compileLayout(mode, w, screen, hits)
			_, l := pose(0)
			for j, sign := range []scalar{1, -1, 1} {
				l.Position = vec{.23, 1.41, z + sign*.03}
				q.Relight(l, out)
				var leak, peak, lit scalar
				var bad, good int
				for i, h := range hits {
					x := luminance(out[i])
					if (h.Position[2]-z)*sign < 0 {
						leak += x
						peak = max(peak, x)
						if x != 0 {
							bad++
						}
					} else {
						lit += x
						if x > 0 {
							good++
						}
					}
				}
				if !(lit > 0) {
					t.Fatal("unlit control", mode)
				}
				t.Logf("AREAWALL,%s,%s,%d,%d,%d,%.9g,%.9g,%.9g", kind, mode, j+1, good, bad, lit, leak, peak)
			}
		}
	}
}

func TestAreaTableSpeed(t *testing.T) {
	names, w, c, l, _ := experiment27(t)
	hits := areaPack(w, c, false)
	out := make([]vec, len(hits))
	var tm chrono.HighResolutionTimer
	for _, m := range names {
		n, _ := areaLayout(m)
		runtime.GC()
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		tm.Start()
		a := compileLayout(m, w, Screen{}, hits)
		build := ms(tm.Elapsed())
		runtime.ReadMemStats(&after)
		t.Logf("AREAPREP,%s,%d,%d,%d,%d,%d,%.8f", m, n, len(hits), len(a.Donors)-1, a.Bytes()+size(out), after.TotalAlloc-before.TotalAlloc, build)
		for run := 1; run <= 3; run++ {
			var frames [120]float64
			var total, first float64
			var signal scalar
			for i := -32; i < 120; i++ {
				_, lamp := moved27(c, l, "relight", (i+120)%120)
				if i == 0 {
					runtime.ReadMemStats(&before)
				}
				tm.Start()
				a.Relight(lamp, out)
				elapsed := ms(tm.Elapsed())
				if i == -32 {
					first = elapsed
				}
				if i >= 0 {
					total += elapsed
					frames[i] = elapsed
					for _, v := range out {
						signal += luminance(v)
					}
				}
			}
			runtime.ReadMemStats(&after)
			if !(signal > 0 && signal < matrix.FloatMax) {
				t.Fatal(m)
			}
			slices.Sort(frames[:])
			t.Logf("AREARATE,%s,%d,%.7f,%.7f,%.7f,%.7f,%.7f,%d,%.9g", m, run, first, total/120, frames[113], frames[118], frames[119], after.TotalAlloc-before.TotalAlloc, signal)
		}
	}
}
