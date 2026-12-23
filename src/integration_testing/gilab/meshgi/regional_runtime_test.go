package meshgi

import (
	"slices"
	"sync"
	"testing"
	"unsafe"

	"kaijuengine.com/platform/chrono"
)

// Direct-address resident pool. Refill is synchronous in batches of four,
// prioritizing missing records in a fixed permutation of actual hit indices.
// Missing and disconnected records return black. The Screen is an absorbing
// edit to indirect transport alone. Any change discards all valid codes.
type regionalColdPool struct {
	r               *regional
	data            [][16]uint32
	valid           []byte
	resident        int
	id, jobs, calls [32 * 18]int
	out             [32 * 18]vec
}

func (p *regionalColdPool) fill(n int) int {
	var wg sync.WaitGroup
	workers := min(n, 4)
	for lane := range workers {
		wg.Go(func() {
			for j := lane; j < n; j += workers {
				id := p.jobs[j]
				values, calls := p.r.train(p.r.site(id), p.r.sources)
				copy(p.data[id][:], regionalContinuous(values, p.r.dims, 16))
				p.calls[j] = calls
				p.valid[id] = 1
			}
		})
	}
	wg.Wait()
	total := 0
	for _, v := range p.calls[:n] {
		total += v
	}
	p.resident += n
	return total
}

type regionalColdCapture struct {
	rays, limit, step int
	screen            Screen
	light             Light
	hits              []Hit
	out               []vec
	missing           []bool
}

func TestRegionalIOCold(t *testing.T) {
	_, w, c, l, _ := experiment27(t)
	turn, _ := moved27(c, l, "orbit", 59)
	panel := Screen{Axis: 2, Plane: -.5, Width: 1.65, Low: .05, High: 2.9}
	checks := []int{1, 4, 30, 31, 34, 45, 46, 60, 61, 64, 80, 81, 84, 120, 121, 124}
	var captures []regionalColdCapture
	var tm chrono.HighResolutionTimer
	for _, rays := range []int{16, 128} {
		for _, limit := range []int{4, 0} {
			tm.Start()
			r := newRegional(w, Screen{}, 4, rays)
			p := &regionalColdPool{r: r, data: make([][16]uint32, r.count()), valid: make([]byte, r.count())}
			setup := ms(tm.Elapsed())
			supply := r.p.Stats().Bytes + size(r.sources) + int(unsafe.Sizeof(*r))
			t.Logf("RINIT,%d,%d,%d,%d,%d,%d,%d,%.7f", rays, limit, r.count(), r.bytes(16), len(p.valid), unsafe.Sizeof(*p), supply, setup)
			for step := 1; step <= 124; step++ {
				_, lamp := moved27(c, l, "relight", min(step, 120)-1)
				eye, cut := c, 0
				if step >= 31 && step <= 45 {
					eye, cut = turn, 1
				}
				edit, active := Screen{}, 0
				if step >= 61 && step <= 80 {
					edit, active = panel, 1
				}
				tm.Start()
				invalidated := 0
				if r.p.field.S != edit {
					invalidated = p.resident
					clear(p.valid)
					p.resident = 0
					r.p.field.S = edit
				}
				a := ms(tm.Elapsed())
				hits := areaPack(w, eye, false)
				if cut == 0 && len(hits) != 474 {
					t.Fatal("gallery", len(hits))
				}
				uv, ok := r.coord(lamp)
				if !ok {
					t.Fatal(lamp)
				}
				blocked, n := 0, 0
				for i, h := range hits {
					id, site := r.p.address(h)
					if !r.p.connected(h, site) {
						id = -1
						blocked++
					}
					p.id[i] = id
				}
				// 149 and 576 are coprime. Visit every probe at most once,
				// avoiding a systematic top-row-first presentation.
				for i := range len(p.id) {
					j := (149 * i) % len(p.id)
					if j >= len(hits) {
						continue
					}
					id := p.id[j]
					if id < 0 || p.valid[id] != 0 {
						continue
					}
					p.valid[id] = 2
					p.jobs[n] = id
					n++
					if n == limit {
						break
					}
				}
				b := ms(tm.Elapsed())
				calls := p.fill(n)
				d := ms(tm.Elapsed())
				absent := 0
				var energy scalar
				for i, h := range hits {
					id := p.id[i]
					p.out[i] = vec{}
					if id < 0 {
						continue
					}
					if p.valid[id] != 1 {
						absent++
						continue
					}
					v := regionalContinuousAt(p.data[id][:], r.dims, uv).Multiply(h.Albedo.Multiply(lamp.Power))
					p.out[i] = v
					energy += luminance(v)
				}
				end := ms(tm.Elapsed())
				if !(energy >= 0) || (limit == 0 && absent != 0) || (limit != 0 && n > limit) || (invalidated > 0 && p.resident != n) {
					t.Fatal(step, energy, absent, n, invalidated, p.resident)
				}
				t.Logf("RCOLD,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%.7f,%.7f,%.7f,%.7f,%.7f,%.9g", rays, limit, step, cut, active, invalidated, len(hits), blocked, absent, n, p.resident, calls, a, b-a, d-b, end-d, end, energy)
				if slices.Contains(checks, step) {
					missing := make([]bool, len(hits))
					for i, id := range p.id[:len(hits)] {
						missing[i] = id < 0 || p.valid[id] != 1
					}
					captures = append(captures, regionalColdCapture{rays, limit, step, edit, lamp, hits, slices.Clone(p.out[:len(hits)]), missing})
				}
				if limit == 0 {
					break
				}
			}
		}
	}
	// Hold references out of the timed runs and the refill scheduler.
	refs := map[int][]areaTruth{}
	for _, x := range captures {
		ref := refs[x.step]
		if ref == nil {
			ref = areaReference(newAreaField(w, x.screen, x.light), x.hits, 4096, 0x7b1953, nil)
			refs[x.step] = ref
		}
		var a heldMetric
		var rgb scalar
		for j, v := range x.out {
			h := ref[j]
			a.add(luminance(v), luminance(h.value), h.noise, x.missing[j])
			rgb += difference(v, h.value)
		}
		if !(a.ref > 0) {
			t.Fatal("empty reference", x.step)
		}
		t.Logf("RCHECK,%d,%d,%d,%d,%.9g,%.9g,%.9g,%.9g,%.9g,%.9g", x.rays, x.limit, x.step, len(x.out), a.ref, a.estimate/a.ref, a.err/a.ref, rgb/scalar(len(x.out)), a.noise/a.ref, a.missing/a.ref)
	}
}
