package meshgi

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"kaijuengine.com/matrix"
)

func regionFixture(w *Scene, density, rays int, scene string) *regional {
	r := newRegional(w, Screen{}, density, rays)
	if scene != "gallery" {
		// Closed fixtures have a different envelope. Keep knots inside the walls.
		lo, hi := vec{-2.7, .8, -2.2}, vec{2.7, 2.8, 2.2}
		if scene == "fluted" {
			lo, hi = vec{-3.6, .8, -2.8}, vec{3.6, 2.8, 2.8}
		}
		r.box(lo, hi, r.dims)
	}
	return r
}

func TestRegional(t *testing.T) {
	names, w, c, l, _ := experiment27(t)
	rays := 128
	n, seed := 4096, uint64(0x728a53)
	if slices.Contains(names, "deep") {
		rays, n, seed = 512, 8192, 0x6423dd
	}
	views := areaSuite(t, w, c, l)
	off, v := adversaryScene(t, true)
	views = append(views, areaTestView{"fluted", off, heldView{"dark", v[0].c, v[0].l}, true})
	if slices.Contains(names, "motion") {
		views = nil
		for j, k := range []int{0, 15, 30, 45, 60, 75, 90, 105, 120, 0} {
			lamp := l
			if k != 0 {
				_, lamp = moved27(c, l, "relight", k-1)
			}
			views = append(views, areaTestView{"gallery", w, heldView{fmt.Sprint(j), c, lamp}, false})
		}
	}
	var on [][]vec
	var onRef []areaTruth
	for _, x := range views {
		hits := areaPack(x.w, x.v.c, x.shifted)
		lamp := x.v.l
		ref := areaReference(newAreaField(x.w, Screen{}, lamp), hits, n, seed, nil)
		r := regionFixture(x.w, 4, rays, x.scene)
		u, ok := r.coord(lamp)
		if !ok {
			t.Fatal(x.scene, x.v.name, lamp)
		}
		st := r.stencil(u)
		clear := r.clear(lamp, st)
		list := []string{"site", "grid", "curve16", "tree16", "curve32", "tree32", "guard16", "joint"}
		out := make([][]vec, len(list))
		for j := range out {
			out[j] = make([]vec, len(hits))
		}
		work := make([]int, len(hits))
		unitLight := lamp
		unitLight.Power = vec{1, 1, 1}
		sources := append(slices.Clone(r.sources), unitLight) // extra sample is a diagnostic only
		for _, sl := range r.sources {
			if sl.Position == lamp.Position {
				t.Fatal("training lamp")
			}
		}
		start := time.Now()
		parallel(len(hits), func(i int) {
			h := hits[i]
			id, _ := r.p.address(h)
			site := r.site(id)
			if !r.p.connected(h, site) {
				return
			}
			all, calls := r.train(site, sources)
			work[i] = calls
			a := all[:len(r.sources):len(r.sources)]
			gain := h.Albedo.Multiply(lamp.Power)
			out[0][i] = all[len(a)].Multiply(gain)
			out[1][i] = regLerp(st, a).Multiply(gain)
			for j, b := range []int{16, 32} {
				p := regionalContinuous(a, r.dims, b)
				z := regionalSparse(a, r.dims, b)
				out[2+j*2][i] = regionalContinuousAt(p, r.dims, u).Multiply(gain)
				out[3+j*2][i] = regionalSparseAt(z, r.dims, u).Multiply(gain)
				if j == 0 {
					if clear {
						out[6][i] = out[2][i]
					}
					// Choose one code per site using only the training knots.
					var loss [2]scalar
					for k := range r.sources {
						var uv vec
						index := k
						for ax, n := range r.dims {
							uv[ax] = scalar(index%n) / scalar(n-1)
							index /= n
						}
						loss[0] += difference(regionalContinuousAt(p, r.dims, uv), a[k])
						loss[1] += difference(regionalSparseAt(z, r.dims, uv), a[k])
					}
					out[7][i] = out[2][i]
					if loss[1] < loss[0] {
						out[7][i] = out[3][i]
					}
				}
			}
		})
		var calls int
		for _, x := range work {
			calls += x
		}
		t.Logf("RWORK,%s,%s,%d,%d,%d,%d,%d,%d,%t,%.6f", x.scene, x.v.name, rays, r.count(), r.bytes(16), r.bytes(32), r.bytes(144), calls, clear, ms(time.Since(start)))
		for j, name := range list {
			sharedScore(t, name, x.scene, x.v.name, n, ref, out[j])
			if x.v.name == "dark" {
				var truth, est, err scalar
				for i, a := range out[j] {
					y := luminance(onRef[i].value.Subtract(ref[i].value))
					z := luminance(on[j][i].Subtract(a))
					truth += y
					est += z
					err += matrix.Abs(y - z)
				}
				t.Logf("RHIDDEN,%s,%d,%.9g,%.9g", name, rays, est/truth, err/truth)
			}
		}
		if x.scene == "fluted" && x.v.name == "front" {
			on, onRef = out, ref
		}
	}
}
