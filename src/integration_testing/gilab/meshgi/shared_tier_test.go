package meshgi

import (
	"kaijuengine.com/platform/chrono"
	"slices"
	"testing"
)

func TestSharedTierDemand(t *testing.T) {
	names, w, c, l, _ := experiment27(t)
	const width = 1280
	s := Solver{scene: w, cfg: Config{Width: width, Height: 720}, view: make([]Hit, width*720)}
	plans := make([]*sharedTier, len(names))
	prev := make([][]int, len(names))
	for i, m := range names {
		plans[i] = newSharedWorld(m, w, Screen{}).(*sharedTier)
	}
	for i, step := range []int{-1, 0, 1, 29, 59, -1} {
		eye := c
		if step >= 0 {
			eye, _ = moved27(c, l, "orbit", step)
		}
		s.discover(eye)
		hits := slices.DeleteFunc(slices.Clone(s.view), func(h Hit) bool { return h.Instance < 0 })
		ids := make([]int, len(hits))
		for j, q := range plans {
			var tm chrono.HighResolutionTimer
			tm.Start()
			parallel(len(hits), func(k int) { ids[k], _, _ = q.address(hits[k]) })
			classify := ms(tm.Elapsed())
			slices.Sort(ids)
			start := 0
			for start < len(ids) && ids[start] < 0 {
				start++
			}
			unique := slices.Compact(ids[start:])
			fine := 0
			for _, id := range unique {
				if id >= q.coarse.base[len(q.coarse.cuts)] {
					fine++
				}
			}
			k, fresh := 0, 0
			for _, id := range unique {
				for k < len(prev[j]) && prev[j][k] < id {
					k++
				}
				if k == len(prev[j]) || prev[j][k] != id {
					fresh++
				}
			}
			prev[j] = slices.Clone(unique)
			pages, last := 0, -1
			for _, id := range unique {
				if id/128 != last {
					pages++
					last = id / 128
				}
			}
			t.Logf("STIER,%s,%d,%d,%d,%d,%d,%d,%d,%.7f", names[j], i, len(hits), start, len(unique), fine, fresh, pages, classify)
		}
	}
}

func TestSharedStream(t *testing.T) {
	names, w, c, l, _ := experiment27(t)
	hits := areaPack(w, c, false)
	for _, name := range names {
		q := newSharedWorld(name, w, Screen{}).(*sharedTier)
		var sites []Hit
		slots := make(map[int]int)
		mapping := make([]int, len(hits))
		var tm chrono.HighResolutionTimer
		tm.Start()
		for i, h := range hits {
			id, site, _ := q.address(h)
			if id < 0 {
				mapping[i] = -1
				continue
			}
			slot, ok := slots[id]
			if !ok {
				slot = len(sites)
				slots[id] = slot
				sites = append(sites, site)
			}
			mapping[i] = slot
		}
		index := ms(tm.Elapsed())
		values := make([][8]uint32, len(sites))
		out := make([]vec, len(hits))
		var old [8]Light
		for step := -1; step < 120; step++ {
			lamp := l
			if step >= 0 {
				_, lamp = moved27(c, l, "relight", step)
			}
			tm.Start()
			q.Relight(lamp)
			var from [8]int
			changed := 0
			for i, v := range q.lamps {
				from[i] = slices.Index(old[:], v)
				if from[i] < 0 {
					changed++
				}
			}
			if changed > 0 {
				parallel(len(sites), func(i int) {
					prev := values[i]
					var sums [8]vec
					solver := Solver{scene: w}
					q.p.dir.integrate(sites[i], func(_ int, h Hit, a scalar) {
						if h.Side == 0 {
							return
						}
						for j, k := range from {
							if k < 0 {
								sums[j].AddAssign(solver.Direct(h, q.lamps[j]).Scale(a))
							}
						}
					})
					for j, k := range from {
						if k < 0 {
							values[i][j] = sharedPack(sums[j])
						} else {
							values[i][j] = prev[k]
						}
					}
				})
			}
			old = q.lamps
			fill := ms(tm.Elapsed())
			parallel(len(hits), func(i int) {
				var v vec
				if slot := mapping[i]; slot >= 0 {
					for j, r := range values[slot] {
						v.AddAssign(sharedUnpack(r).Scale(q.weights[j]))
					}
				}
				out[i] = hits[i].Albedo.Multiply(v)
			})
			elapsed := ms(tm.Elapsed())
			var total scalar
			for _, v := range out {
				total += luminance(v)
			}
			if !(total > 0) {
				t.Fatal("empty lighting")
			}
			t.Logf("SSTREAM,%s,%d,%d,%d,%d,%.7f,%.7f,%.7f,%.9g", name, step, len(sites), changed, size(values), index, fill, elapsed, total)
			if step == -1 || step%15 == 14 {
				ref := areaReference(newAreaField(w, Screen{}, lamp), hits, 4096, 0x6523dd+uint64(step+1), nil)
				var a heldMetric
				for i, r := range ref {
					a.add(luminance(out[i]), luminance(r.value), r.noise, out[i] == (vec{}))
				}
				t.Logf("SSTREAMCHECK,%s,%d,%.9g,%.9g,%.9g", name, step, a.ref, a.estimate/a.ref, a.err/a.ref)
				for i := 0; i < len(hits); i += 61 {
					if out[i] != q.Query(hits[i]) {
						t.Fatal("stale corner", step, i)
					}
				}
			}
		}
	}
}
