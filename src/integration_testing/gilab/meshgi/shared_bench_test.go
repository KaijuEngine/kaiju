package meshgi

import (
	"runtime"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/chrono"
)

func TestSharedQuality(t *testing.T) { sharedStudy(t, 4096, 0x728a53) }
func TestSharedRepeat(t *testing.T)  { sharedStudy(t, 8192, 0x6423dd) }

type sharedView struct {
	areaTestView
	hits []Hit
	ref  []areaTruth
}

func sharedStudy(t *testing.T, n int, seed uint64) {
	names, w, c, l, _ := experiment27(t)
	var views []sharedView
	for _, x := range areaSuite(t, w, c, l) {
		h := areaPack(x.w, x.v.c, x.shifted)
		ref := areaReference(newAreaField(x.w, Screen{}, x.v.l), h, n, seed, nil)
		views = append(views, sharedView{x, h, ref})
	}
	for _, m := range names {
		var q sharedWorld
		var scene *Scene
		var lit []vec
		var tm chrono.HighResolutionTimer
		for _, x := range views {
			var build float64
			if scene != x.w {
				scene = x.w
				tm.Start()
				q = newSharedWorld(m, scene, Screen{})
				build = ms(tm.Elapsed())
			}
			tm.Start()
			q.Relight(x.v.l)
			light := ms(tm.Elapsed())
			out := make([]vec, len(x.hits))
			checks := make([]int, len(out))
			tm.Start()
			sharedGather(q, x.hits, out, checks)
			query := ms(tm.Elapsed())
			if p, ok := q.(interface{ QueryDetail(Hit) (vec, int, int) }); ok && x.scene == "gallery" && x.v.name == "gallery" {
				var fall, shadows int
				for i, h := range x.hits {
					v, c, d := p.QueryDetail(h)
					if v != out[i] {
						t.Fatal("hybrid disagreement")
					}
					fall += c
					shadows += d
				}
				t.Logf("SHYBRID,%s,%d,%d,%d", m, len(out), fall, shadows)
			}
			var calls int
			for _, k := range checks {
				calls += k
			}
			a := q.Stats()
			t.Logf("SWORK,%s,%s,%s,%d,%d,%d,%d,%d,%d,%d,%.7f,%.7f,%.7f", m, x.scene, x.v.name, a.Bytes, a.Sites, a.Links, a.Traces, a.Shadows, a.Checks, calls, build, light, query)
			sharedScore(t, m, x.scene, x.v.name, n, x.ref, out)
			if x.scene == "fluted" && x.v.name == "front" {
				lit = out
			}
		}
		off, v := adversaryScene(t, true)
		on := views[len(views)-3]
		hits := areaPack(off, v[0].c, true)
		if !slices.Equal(hits, on.hits) || len(lit) != len(hits) {
			t.Fatal("hidden pair")
		}
		for _, h := range hits {
			if h.Instance <= 0 {
				t.Fatal("visible donor")
			}
		}
		offRef := areaReference(newAreaField(off, Screen{}, v[0].l), hits, n, seed, nil)
		dark := newSharedWorld(m, off, Screen{})
		dark.Relight(v[0].l)
		var ref, est, err, mae scalar
		for i, h := range hits {
			a, b := on.ref[i].value.Subtract(offRef[i].value), lit[i].Subtract(dark.Query(h))
			ref += luminance(a)
			est += luminance(b)
			err += matrix.Abs(luminance(a) - luminance(b))
			mae += difference(a, b)
		}
		if !(ref > 0) {
			t.Fatal("hidden control")
		}
		t.Logf("SHIDDEN,%s,%d,%d,%.9g,%.9g,%.9g,%.9g", m, n, len(hits), ref, est/ref, err/ref, mae/scalar(len(hits)))
	}
}

func sharedGather(q sharedWorld, hits []Hit, out []vec, checks []int) {
	if checks != nil {
		if p, ok := q.(interface{ QueryWork(Hit) (vec, int) }); ok {
			parallel(len(hits), func(i int) { out[i], checks[i] = p.QueryWork(hits[i]) })
			return
		}
		if p, ok := q.(interface{ QueryCost(Hit) (vec, int) }); ok {
			parallel(len(hits), func(i int) { out[i], checks[i] = p.QueryCost(hits[i]) })
			return
		}
	}
	parallel(len(hits), func(i int) { out[i] = q.Query(hits[i]) })
}

func sharedScore(t *testing.T, m, scene, view string, n int, ref []areaTruth, out []vec) {
	var a heldMetric
	var mae scalar
	for i, r := range ref {
		v := out[i]
		for _, c := range v {
			if !(c >= 0 && c < matrix.FloatMax) {
				t.Fatal(m, scene, view, v)
			}
		}
		a.add(luminance(v), luminance(r.value), r.noise, v == (vec{}))
		mae += difference(v, r.value)
	}
	if !(a.ref > 0) {
		t.Fatal("empty signal")
	}
	t.Logf("SSCORE,%s,%s,%s,%d,%d,%d,%.9g,%.9g,%.9g,%.9g,%.9g,%.9g", m, scene, view, n, len(out), a.misses, a.ref, a.estimate/a.ref, a.err/a.ref, mae/scalar(len(out)), a.noise/a.ref, a.missing/a.ref)
}

func TestSharedMotion(t *testing.T) {
	names, w, c, l, _ := experiment27(t)
	hits := areaPack(w, c, false)
	models := make([]sharedWorld, len(names))
	first := make([][]vec, len(names))
	for i, m := range names {
		models[i] = newSharedWorld(m, w, Screen{})
	}
	for j, step := range []int{0, 15, 30, 45, 60, 75, 90, 105, 120, 0} {
		lamp := l
		if step > 0 {
			_, lamp = moved27(c, l, "relight", step-1)
		}
		ref := areaReference(newAreaField(w, Screen{}, lamp), hits, 4096, 0x6523dd+uint64(step), nil)
		for i, m := range names {
			q := models[i]
			q.Relight(lamp)
			out := make([]vec, len(hits))
			sharedGather(q, hits, out, nil)
			var s heldMetric
			var drift scalar
			if j == 0 {
				first[i] = out
			}
			for k, r := range ref {
				s.add(luminance(out[k]), luminance(r.value), r.noise, out[k] == (vec{}))
				if j == 9 {
					drift = max(drift, difference(first[i][k], out[k]))
				}
			}
			t.Logf("SMOVE,%s,%d,%d,%.9g,%.9g,%.9g,%.9g,%.9g", m, j, step, s.ref, s.estimate/s.ref, s.err/s.ref, s.noise/s.ref, drift)
		}
	}
}

func TestSharedCost(t *testing.T) { sharedTime(t, false) }
func TestSharedCut(t *testing.T)  { sharedTime(t, true) }

func sharedTime(t *testing.T, cut bool) {
	var tm chrono.HighResolutionTimer
	tm.Start()
	names, w, c, l, _ := experiment27(t)
	load := ms(tm.Elapsed())
	primary := areaPack(w, c, false)
	if len(primary) != 474 {
		t.Fatal(len(primary))
	}
	out := make([]vec, 32*18)
	for _, m := range names {
		runtime.GC()
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		tm.Start()
		q := newSharedWorld(m, w, Screen{})
		build := ms(tm.Elapsed())
		tm.Start()
		q.Relight(l)
		firstLight := ms(tm.Elapsed())
		tm.Start()
		sharedGather(q, primary, out[:len(primary)], nil)
		firstQuery := ms(tm.Elapsed())
		runtime.ReadMemStats(&after)
		a := q.Stats()
		t.Logf("SCOLD,%s,%d,%d,%d,%d,%.7f,%.7f,%.7f,%.7f", m, a.Bytes, a.Sites, a.Links, after.TotalAlloc-before.TotalAlloc, load, build, firstLight, firstQuery)
		for run := 1; run <= 3; run++ {
			var frames [120]float64
			var first, total, update, discover, query float64
			var energy scalar
			var count int
			for i := -32; i < 120; i++ {
				step := (i + 120) % 120
				_, lamp := moved27(c, l, "relight", step)
				eye, _ := moved27(c, l, "orbit", step)
				if cut && step%30 == 0 {
					eye = c
				}
				if i == 0 {
					runtime.ReadMemStats(&before)
				}
				tm.Start()
				if !cut {
					q.Relight(lamp)
				}
				a := ms(tm.Elapsed())
				hits := primary
				if cut {
					hits = areaPack(w, eye, false)
				}
				b := ms(tm.Elapsed())
				sharedGather(q, hits, out[:len(hits)], nil)
				elapsed := ms(tm.Elapsed())
				if i == -32 {
					first = elapsed
				}
				if i >= 0 {
					frames[i] = elapsed
					total += elapsed
					update += a
					discover += b - a
					query += elapsed - b
					count += len(hits)
					for _, v := range out[:len(hits)] {
						energy += luminance(v)
					}
				}
			}
			runtime.ReadMemStats(&after)
			if !(energy >= 0 && energy < matrix.FloatMax) {
				t.Fatal(m)
			}
			slices.Sort(frames[:])
			t.Logf("STIME,%s,%d,%d,%.7f,%.7f,%.7f,%.7f,%.7f,%.7f,%.7f,%.7f,%d,%.9g", m, run, count, first, update/120, discover/120, query/120, total/120, frames[113], frames[118], frames[119], after.TotalAlloc-before.TotalAlloc, energy)
		}
	}
}
