package meshgi

import (
	"fmt"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

// This oracle has no receiver replacement, storage budget or camera cache.
// All source variants see exactly the same ordered set of physical donors
// from each true receiver. Compute only grid corners used by the stencil.
// Neither the independent reference nor the exact lamp enters a grid value.
type verifyStencil struct {
	policy             string
	nx, level, blocked int
	index              [8]int
	weight             [8]scalar
}

func verifyStencils(t *testing.T, w *Scene, p vec, widths []int) ([]Light, []verifyStencil) {
	lo, hi := vec{-3.6, .8, -3.4}, vec{3.6, 2.8, 1.6}
	lamps := []Light{{Position: p, Power: vec{1, 1, 1}}}
	stencils := []verifyStencil{{policy: "exact", weight: [8]scalar{1}}}
	for _, nx := range widths {
		for level := 0; ; level++ {
			if level > 12 {
				t.Fatal("unresolved connection", nx, p)
			}
			a := verifyStencil{policy: "raw", nx: nx, level: level}
			var blocked [8]bool
			for i := range 8 {
				pos, weight := lo, scalar(1)
				for k, n := range [3]int{nx, 3 * nx / 8, 6 * nx / 8} {
					if p[k] < lo[k] || p[k] > hi[k] {
						t.Fatal("lamp outside study volume", p)
					}
					intervals := (n - 1) << level
					u := (p[k] - lo[k]) * scalar(intervals) / (hi[k] - lo[k])
					base := min(intervals-1, int(u))
					f := u - scalar(base)
					if i&(1<<k) != 0 {
						base++
						weight *= f
					} else {
						weight *= 1 - f
					}
					pos[k] += (hi[k] - lo[k]) * scalar(base) / scalar(intervals)
				}
				if pos == p {
					t.Fatal("lamp on grid", p)
				}
				blocked[i] = w.Occluded(p, pos.Subtract(p), 1)
				if blocked[i] {
					a.blocked++
				}
				a.weight[i] = weight
				a.index[i] = len(lamps)
				lamps = append(lamps, Light{Position: pos, Power: vec{1, 1, 1}})
			}
			if level == 0 {
				stencils = append(stencils, a)
				mask := a
				mask.policy = "mask"
				for i, v := range blocked {
					if v {
						mask.weight[i] = 0
					}
				}
				stencils = append(stencils, mask)
			}
			if a.blocked == 0 {
				a.policy = "refine"
				stencils = append(stencils, a)
				break
			}
			if level > 0 {
				lamps = lamps[:len(lamps)-8]
			}
		}
	}
	return lamps, stencils
}

const verifyPlane = scalar(.083)

func verifySource(t *testing.T, w *Scene, scene, name string, l Light, hits []Hit, ref []areaTruth, rays int) {
	widths := []int{8, 16, 32}
	if rays > 1024 {
		widths = append(widths, 64, 128)
	}
	lamps, stencils := verifyStencils(t, w, l.Position, widths)
	d := areaDirectionGrid(newAreaField(w, Screen{}, Light{}), rays, false)
	s := Solver{scene: w}
	samples := make([][]vec, len(hits))
	parallel(len(hits), func(i int) {
		sums := make([]vec, len(lamps))
		d.integrate(hits[i], func(_ int, b Hit, a scalar) {
			if b.Side == 0 {
				return
			}
			for j, light := range lamps {
				sums[j].AddAssign(s.Direct(b, light).Scale(a))
			}
		})
		for j, v := range sums {
			sums[j] = sharedUnpack(sharedPack(v))
		}
		samples[i] = sums
	})
	for _, st := range stencils {
		var weight, leak, truth, est, abs, rgb, noise, vsExact, exact scalar
		var dark, leaks, positive int
		for _, a := range st.weight {
			weight += a
		}
		if !(weight >= 0 && weight < 1.00001) || st.policy != "mask" && weight < .99999 {
			t.Fatal("invalid stencil", st)
		}
		for i, h := range hits {
			var v vec
			for k, a := range st.weight {
				v.AddAssign(samples[i][st.index[k]].Scale(a))
			}
			gain := h.Albedo.Multiply(l.Power)
			v = v.Multiply(gain)
			for _, x := range v {
				if !(x >= 0 && x < matrix.FloatMax) {
					t.Fatal("non-finite", st, v)
				}
			}
			if scene == "divider" && (l.Position[2]-verifyPlane)*(h.Position[2]-verifyPlane) < 0 {
				if ref[i].value != (vec{}) {
					t.Fatal("reference leak", i)
				}
				dark++
				if v != (vec{}) {
					leaks++
					leak += luminance(v)
				}
				continue
			}
			if v != (vec{}) {
				positive++
			}
			r, y, x := luminance(ref[i].value), luminance(v), luminance(samples[i][0].Multiply(gain))
			truth += r
			est += y
			abs += matrix.Abs(y - r)
			noise += ref[i].noise
			rgb += difference(v, ref[i].value)
			exact += x
			vsExact += matrix.Abs(y - x)
		}
		if scene == "black" {
			t.Logf("RBLACK,%d,%s,%d,%d,%.9g,%d,%d,%.9g,%.9g,%.9g,%.9g", st.nx, st.policy, st.level, st.blocked, weight, len(hits), positive, truth, est, abs, rgb/scalar(len(hits)))
			continue
		}
		if !(truth > 0 && exact > 0) {
			t.Fatal("bad signal", scene, name)
		}
		t.Logf("RVERIFY,%s,%s,%d,%s,%d,%d,%.9g,%d,%d,%d,%d,%.9g,%.9g,%.9g,%.9g,%.9g,%.9g,%.9g", scene, name, st.nx, st.policy, st.level, st.blocked, weight, len(hits), positive, dark, leaks, leak, truth, est/truth, abs/truth, rgb/scalar(len(hits)-dark), noise/truth, vsExact/exact)
	}
}

func TestRegionalVerify(t *testing.T) {
	names, w, c, l, _ := experiment27(t)
	if slices.Contains(names, "verifyblack") {
		// Original velvet0 placed the light inside a prop's bounds and
		// invalidated the relative scores. Measure the absolute signal too.
		eye := c
		eye.Eye, eye.Target = vec{3.32, 1.17, 2.93}, vec{1.32, .82, -.63}
		lamp := l
		lamp.Position = vec{2.23, .94, .63}
		hits := areaPack(w, eye, true)
		if len(hits) == 0 {
			t.Fatal("empty camera")
		}
		ref := areaReference(newAreaField(w, Screen{}, lamp), hits, 8192, 0x489ced, nil)
		verifySource(t, w, "black", "velvet0", lamp, hits, ref, 1024)
		return
	}
	deep := slices.Contains(names, "verifydeep")
	run := func(mode string) bool { return slices.Contains(names, "verify") || slices.Contains(names, mode) }
	if !deep && !run("verifygallery") && !run("verifywall") {
		t.Fatal("use verify, verifygallery, verifywall, verifyblack or verifydeep")
	}
	if deep || run("verifygallery") {
		views := areaSuite(t, w, c, l)[:8:8]
		rays, n, seed := 1024, 8192, uint64(0x489ced)
		if deep {
			views = nil
			rays, n, seed = 4096, 32768, 0xa47372
		}
		// Same fresh view across a short lamp displacement at the velvet prop.
		eye := c
		eye.Eye, eye.Target = vec{3.32, 1.17, 2.93}, vec{1.32, .82, -.63}
		for i, x := range []scalar{2.23, 2.87} {
			lamp := l
			lamp.Position = vec{x, .94, 1.27}
			views = append(views, areaTestView{"gallery", w, heldView{fmt.Sprintf("velvet%d", i), eye, lamp}, true})
		}
		for _, x := range views {
			if x.w != w {
				t.Fatal("expected gallery")
			}
			hits := areaPack(w, x.v.c, x.shifted)
			ref := areaReference(newAreaField(w, Screen{}, x.v.l), hits, n, seed, nil)
			verifySource(t, w, x.scene, x.v.name, x.v.l, hits, ref, rays)
		}
	}
	if run("verifywall") {
		wall, _ := closure27(t)
		tr := matrix.Mat4Identity()
		tr.Translate(vec{0, 0, verifyPlane})
		if err := wall.SetTransform(1, tr); err != nil {
			t.Fatal(err)
		}
		var hits []Hit
		for i := range 60 {
			for _, sign := range []scalar{-1, 1} {
				h, ok := wall.Trace(vec{scalar(i)*.09 - 2.65, 1, verifyPlane + sign*.1}, vec{0, -1, 0}, 2)
				if !ok || h.Instance != 0 {
					t.Fatal("floor")
				}
				hits = append(hits, h)
			}
		}
		_, lamp := pose(0)
		for _, d := range []scalar{.3, .09, .03, .01, -.01, -.03, -.09, -.3} {
			lamp.Position = vec{.23, 1.41, verifyPlane + d}
			ref := areaReference(newAreaField(wall, Screen{}, lamp), hits, 16384, 0x8429e, nil)
			verifySource(t, wall, "divider", fmt.Sprintf("%+.2f", d), lamp, hits, ref, 1024)
		}
	}
	if deep || run("verifywall") {
		strip, floor := sharedSlat(t)
		lights := sharedShadowLights()
		for i, light := range lights[:3] {
			rays := 1024
			if deep {
				if i != 1 {
					continue
				}
				rays = 4096
			}
			ref := make([]areaTruth, len(floor))
			for j, h := range floor {
				ref[j].value = sharedShadowIntegral(h, light, 128).rgb
			}
			verifySource(t, strip, "strip", fmt.Sprint(i), light, floor, ref, rays)
		}
	}
}
