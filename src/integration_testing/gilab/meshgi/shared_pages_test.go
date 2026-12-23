package meshgi

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/chrono"
)

// Count distinct triangle microcells rather than extrapolating from a sparse
// grid. Group contiguous records into 4 KiB pages of 128 8-corner RGB words.
// This is a demand trace with no cost for lookup, guards, storage or IO.
func TestSharedPages(t *testing.T) {
	names, w, c, l, _ := experiment27(t)
	plans := make([]*sharedPage, len(names))
	for j, m := range names {
		n, err := strconv.Atoi(strings.TrimPrefix(m, "page"))
		if err != nil {
			t.Fatal(err)
		}
		plans[j] = newSharedPage(w, Screen{}, n).(*sharedPage)
	}
	for _, width := range []int{320, 1280} {
		h := width * 9 / 16
		s := Solver{scene: w, cfg: Config{Width: width, Height: h}, view: make([]Hit, width*h)}
		prev := make([][]int, len(names))
		for frame, step := range []int{-1, 0, 1, 29, 59, -1} {
			eye := c
			if step >= 0 {
				eye, _ = moved27(c, l, "orbit", step)
			}
			s.discover(eye)
			for j, p := range plans {
				ids := make([]int, 0, len(s.view))
				for _, hit := range s.view {
					if hit.Instance >= 0 {
						id, _ := p.address(hit)
						ids = append(ids, id)
					}
				}
				hits := len(ids)
				slices.Sort(ids)
				ids = slices.Compact(ids)
				sites := len(ids)
				for i := range ids {
					ids[i] /= 128
				}
				ids = slices.Compact(ids)
				missing, k := 0, 0
				for _, id := range ids {
					for k < len(prev[j]) && prev[j][k] < id {
						k++
					}
					if k == len(prev[j]) || prev[j][k] != id {
						missing++
					}
				}
				prev[j] = slices.Clone(ids)
				t.Logf("SPAGE,%s,%d,%d,%d,%d,%d,%d,%d,%d", names[j], width, frame, hits, p.Stats().Sites, sites, len(ids), missing, missing*4096)
			}
		}
	}
	sharedResident(t, w, c, l)
}

// Favour the resident case: direct indices, just one lamp cell and the
// records requested by the gallery. A miss, page IO and display cost extra.
func sharedResident(t *testing.T, w *Scene, c Camera, l Light) {
	hits := areaPack(w, c, false)
	b := newSharedBrick(w, Screen{}, 8).(*sharedBrick)
	b.Relight(l)
	var tm chrono.HighResolutionTimer
	tm.Start()
	slots := make(map[int]int)
	remap := make([]int, len(hits))
	var sites []Hit
	for i, h := range hits {
		id, site := b.p.address(h)
		if !b.p.connected(h, site) {
			remap[i] = -1
			continue
		}
		idx, ok := slots[id]
		if !ok {
			idx = len(sites)
			slots[id] = idx
			sites = append(sites, site)
		}
		remap[i] = idx
	}
	index := ms(tm.Elapsed())
	data := make([][8]uint32, len(sites))
	tm.Start()
	parallel(len(sites), func(i int) {
		values, _ := b.fill(sites[i])
		for j, v := range values {
			data[i][j] = sharedPack(v)
		}
	})
	fill := ms(tm.Elapsed())
	out := make([]vec, len(hits))
	evaluate := func(lamp Light) {
		b.Relight(lamp)
		parallel(len(hits), func(i int) {
			var v vec
			if remap[i] >= 0 {
				for j, x := range data[remap[i]] {
					v.AddAssign(sharedUnpack(x).Scale(b.weights[j]))
				}
			}
			out[i] = v.Multiply(hits[i].Albedo)
		})
	}
	evaluate(l)
	ref := areaReference(newAreaField(w, Screen{}, l), hits, 4096, 0x728a53, nil)
	var metric heldMetric
	for i, r := range ref {
		metric.add(luminance(out[i]), luminance(r.value), r.noise, out[i] == (vec{}))
	}
	t.Logf("SRESIDENT,%d,%d,%d,%.7f,%.7f,%.9g,%.9g", len(hits), len(sites), size(data), index, fill, metric.estimate/metric.ref, metric.err/metric.ref)
	corners := b.lamps
	for run := 1; run <= 3; run++ {
		var total float64
		var frames [120]float64
		for i := -32; i < 120; i++ {
			lamp := l
			lamp.Position[0] = corners[0].Position[0] + (.5+.49*matrix.Sin(scalar(i)*2*math.Pi/120))/8
			tm.Start()
			evaluate(lamp)
			elapsed := ms(tm.Elapsed())
			if b.lamps != corners {
				t.Fatal("unpaid light-cell replacement")
			}
			if i >= 0 {
				total += elapsed
				frames[i] = elapsed
			}
		}
		slices.Sort(frames[:])
		t.Logf("SBLEND,%d,%.7f,%.7f,%.7f,%.7f", run, total/120, frames[113], frames[118], frames[119])
	}
}
func TestSharedPacking(t *testing.T) {
	for _, x := range []vec{{}, {.002, .0001, .0004}, {1, 2, 3}, {.9999, .5, .3}, {4, 0, 0}} {
		y := sharedUnpack(sharedPack(x))
		for j := range 3 {
			if matrix.Abs(x[j]-y[j]) > max(x[0], x[1], x[2])/500 {
				t.Fatal(x, y)
			}
		}
	}
}
