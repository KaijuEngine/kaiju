package meshgi

import (
	"fmt"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

// A diagnostic table for the requested receiver addresses, with one set of
// trained unit responses shared by all held-out positions and powers. The
// split case uses a known partition plane, never inferred from test results.
type auditRegionSite struct {
	code          [4][]uint32
	missing, fine bool
}

type auditRegion struct {
	r     *regional
	sites []auditRegionSite
}

func newAuditRegion(w *Scene, hits []Hit, half int, fallback bool) auditRegion {
	r := newRegional(w, Screen{}, 4, 1024)
	f := newRegional(w, Screen{}, 32, 1024)
	lo, hi := r.lo, r.hi
	if half > 0 {
		lo[2] = verifyPlane + .001
	}
	if half < 0 {
		hi[2] = verifyPlane - .001
	}
	if half != 0 {
		r.box(lo, hi, r.dims)
	}
	a := auditRegion{r, make([]auditRegionSite, len(hits))}
	parallel(len(hits), func(i int) {
		h := hits[i]
		id, _ := r.p.address(h)
		site := r.site(id)
		v := &a.sites[i]
		if !r.p.connected(h, site) {
			if !fallback {
				v.missing = true
				return
			}
			v.fine = true
			id, _ = f.p.address(h)
			site = f.site(id)
			if !f.p.connected(h, site) {
				v.missing = true
				return
			}
		}
		values, _ := r.train(site, r.sources)
		for j, n := range []int{16, 32} {
			v.code[2*j] = regionalContinuous(values, r.dims, n)
			v.code[2*j+1] = regionalSparse(values, r.dims, n)
		}
	})
	return a
}

func (a auditRegion) check(t *testing.T, scene, name, policy string, l Light, hits []Hit, ref []areaTruth, bounds []vec) {
	uv, ok := a.r.coord(l)
	if !ok {
		t.Fatal("outside lamp box", name)
	}
	for _, lamp := range a.r.sources {
		if lamp.Position == l.Position {
			t.Fatal("lamp overlap", name)
		}
	}
	blocked := !a.r.clear(l, a.r.stencil(uv))
	for j, codec := range []string{"curve", "tree", "curve", "tree"} {
		var miss, fine, lit, dark, leaks int
		var leakSum, truth, est, err, rgb, noise, linear, black, bound scalar
		for i, h := range hits {
			b := a.sites[i]
			if b.fine {
				fine++
			}
			if b.missing {
				miss++
			}
			query := func(power vec) vec {
				if b.missing || (policy != "raw" && blocked) {
					return vec{}
				}
				var v vec
				if codec == "curve" {
					v = regionalContinuousAt(b.code[j], a.r.dims, uv)
				} else {
					v = regionalSparseAt(b.code[j], a.r.dims, uv)
				}
				return v.Multiply(h.Albedo.Multiply(power))
			}
			v := query(l.Power)
			scale := vec{0, .375, .75}
			scaled, off := query(l.Power.Multiply(scale)), query(vec{})
			for k, x := range v {
				if !(x >= 0 && x < matrix.FloatMax) {
					t.Fatal(scene, name, policy, codec, v)
				}
				linear = max(linear, matrix.Abs(x*scale[k]-scaled[k]))
				black = max(black, off[k])
				if bounds != nil {
					bound = max(bound, x-bounds[i][k])
				}
			}
			if scene == "divider" && (l.Position[2]-verifyPlane)*(h.Position[2]-verifyPlane) < 0 {
				if ref[i].value != (vec{}) {
					t.Fatal("dark reference", i)
				}
				dark++
				if v != (vec{}) {
					leaks++
					leakSum += luminance(v)
				}
				continue
			}
			if v != (vec{}) {
				lit++
			}
			truth += luminance(ref[i].value)
			est += luminance(v)
			err += matrix.Abs(luminance(v) - luminance(ref[i].value))
			rgb += difference(v, ref[i].value)
			noise += ref[i].noise
		}
		if !(truth > 0) {
			t.Fatal("missing positive control", scene, name)
		}
		t.Logf("RAUDIT,%s,%s,%s,%s,%d,%t,%d,%d,%d,%d,%d,%.9g,%.9g,%.9g,%.9g,%.9g,%.9g,%.9g,%.9g,%.9g",
			scene, name, policy, codec, 16*(1+j/2), blocked, miss, fine, lit, dark, leaks, leakSum, truth, est/truth, err/truth, rgb/scalar(len(hits)-dark), noise/truth, linear, black, bound)
	}
}

func TestRegionalAudit(t *testing.T) {
	modes, _, _, _, _ := experiment27(t)
	near := slices.Contains(modes, "near")
	clearance := scalar(.1)
	steps := []scalar{.3, .09, .03, .01, -.01, -.03, -.09, -.3}
	if near {
		// Exercise receiver fallback where even a short displacement across
		// the floor reaches the other side of the wall.
		clearance = .015
		steps = []scalar{.01, -.01}
	}
	w, _ := closure27(t)
	tr := matrix.Mat4Identity()
	tr.Translate(vec{0, 0, verifyPlane})
	if err := w.SetTransform(1, tr); err != nil {
		t.Fatal(err)
	}
	var hits []Hit
	for i := range 60 {
		for _, sign := range []scalar{-1, 1} {
			h, ok := w.Trace(vec{scalar(i)*.09 - 2.65, 1, verifyPlane + sign*clearance}, vec{0, -1, 0}, 2)
			if !ok || h.Instance != 0 {
				t.Fatal("floor")
			}
			hits = append(hits, h)
		}
	}
	all := newAuditRegion(w, hits, 0, false)
	left, right := newAuditRegion(w, hits, -1, true), newAuditRegion(w, hits, 1, true)
	_, lamp := pose(0)
	for _, d := range steps {
		lamp.Position = vec{.23, 1.41, verifyPlane + d}
		ref := areaReference(newAreaField(w, Screen{}, lamp), hits, 16384, 0x8429e, nil)
		name := fmt.Sprintf("%+.2f", d)
		all.check(t, "divider", name, "raw", lamp, hits, ref, nil)
		all.check(t, "divider", name, "reject", lamp, hits, ref, nil)
		split := left
		if d > 0 {
			split = right
		}
		if near {
			side := -1
			if d > 0 {
				side = 1
			}
			coarse := newAuditRegion(w, hits, side, false)
			coarse.check(t, "divider", name, "coarse", lamp, hits, ref, nil)
		}
		split.check(t, "divider", name, "split", lamp, hits, ref, nil)
	}

	if near {
		return
	}
	strip, floor := sharedSlat(t)
	base := newAuditRegion(strip, floor, 0, false)
	fine := newAuditRegion(strip, floor, 0, true)
	for i, l := range sharedShadowLights() {
		ref := make([]areaTruth, len(floor))
		bounds := make([]vec, len(floor))
		for j, h := range floor {
			v := sharedShadowIntegral(h, l, 128)
			ref[j].value, bounds[j] = v.rgb, v.ceiling
		}
		name := fmt.Sprint(i)
		base.check(t, "strip", name, "raw", l, floor, ref, bounds)
		base.check(t, "strip", name, "reject", l, floor, ref, bounds)
		fine.check(t, "strip", name, "fine", l, floor, ref, bounds)
	}
}
