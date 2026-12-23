package meshgi

import (
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

// Offline intervention. Keep the actual sparse placement, hidden pins and
// interpolation fixed while replacing just the incoming light estimates.
// Use the same independent, shifted reference grid as TestPathVerify.
// Also evaluate at the exact hits, bypassing all spatial reconstruction.
func TestPathCeiling(t *testing.T) {
	_, gallery, c, _, _ := experiment27(t)
	run := func(scene string, w *Scene, views []heldView, samples, refWalks int) {
		for _, v := range views {
			points := slices.DeleteFunc(responseReference(w, v, refWalks), func(p responsePoint) bool { return p.h.Instance < 0 })
			if len(points) < 32 {
				t.Fatalf("insufficient %s %s targets", scene, v.name)
			}
			// Update solely to reproduce real placement. Overwrite the entire
			// payload with each high-sample half before doing any lookups.
			p := newPathSolver(w, "solo")
			p.Update(v.c, v.l, Screen{})
			exact := ceilingWalks(w, pathProbes(points), v.l, samples)
			slots := ceilingWalks(w, p.hits, v.l, samples)
			ceilingScore(t, scene, v.name, samples, points, exact, nil)
			ceilingScore(t, scene, v.name, samples, points, slots, p)
		}
	}
	run("gallery", gallery, responseGallery(c), 4096, 8192)
	pleats, seed, pv := pleatedScene(t)
	checkPleats(t, pleats, seed, pv)
	run("pleats", pleats, pv, 1024, 1024)
	room, rv := heldFixture(t)
	run("held", room, rv, 1024, 1024)
	fluted, fv := adversaryScene(t, false)
	run("adversary", fluted, fv, 1024, 1024)
}

// Stream the solo estimator in two contiguous blocks without allocating
// millions of cached vertices. The first 16 directions at every sparse
// slot are those used by solohq. The exact list has its own site indices.
// Split disagreement measures sensitivity, not a confidence interval.
func ceilingWalks(w *Scene, hits []Hit, l Light, samples int) [2][]pathValue {
	s := Solver{scene: w}
	out := [2][]pathValue{make([]pathValue, len(hits)), make([]pathValue, len(hits))}
	parallel(len(hits), func(i int) {
		for half := range out {
			var order [depth]vec
			for j := range samples / 2 {
				h := hits[i]
				weight := h.Albedo
				for bounce := range depth {
					start := h.Position.Add(h.Normal.Scale(offset))
					d := pairedDirection(h.Normal, i, half*(samples/2)+j, bounce)
					next, ok := w.Trace(start, d, matrix.FloatMax)
					if !ok {
						break
					}
					order[bounce].AddAssign(weight.Multiply(s.Direct(next, l)))
					weight.MultiplyAssign(next.Albedo)
					h = next
				}
			}
			scale := 2 / scalar(samples)
			middle := order[1].Add(order[2]).Add(order[3])
			out[half][i] = pathValue{order[0].Scale(scale), middle.Add(order[4]).Scale(scale), order[0].Add(middle).Scale(scale)}
		}
	})
	return out
}

func ceilingScore(t *testing.T, scene, view string, samples int, points []responsePoint, halves [2][]pathValue, p *pathSolver) {
	kind, visible, pins := "exact", len(points), 0
	var other pathSolver
	if p != nil {
		kind, visible, pins = "sparse", p.visible, len(p.hidden)
		other = *p
		p.values, other.values = halves[0], halves[1]
	}
	var scores [5]heldMetric
	var slotNoise, mae [5]scalar
	checks := 0
	for i, q := range points {
		var a, b pathValue
		covered := true
		if p == nil {
			a, b = halves[0][i], halves[1][i]
		} else {
			var same bool
			var n int
			a, covered, n = p.sample(q.h)
			checks += n
			b, same, _ = other.sample(q.h)
			if same != covered {
				t.Fatal("lookup support changed with payload")
			}
			if !covered {
				a, b = pathValue{}, pathValue{}
			}
		}
		x, y := pathTerms(t, a), pathTerms(t, b)
		for k := range responseLabels {
			u, v := q.halves[0][k], q.halves[1][k]
			ref, estimate := u.Add(v).Scale(.5), x[k].Add(y[k]).Scale(.5)
			scores[k].add(luminance(estimate), luminance(ref), matrix.Abs(luminance(u)-luminance(v))*.5, !covered)
			slotNoise[k] += matrix.Abs(luminance(x[k])-luminance(y[k])) * .5
			mae[k] += difference(estimate, ref)
		}
	}
	for k, s := range scores {
		if !(s.ref > 0) {
			t.Fatalf("empty %s %s %s reference", scene, view, responseLabels[k])
		}
		// kind,scene,view,samples,term,hits,misses,brightness,error,refnoise,
		// ref,rgbmae,missing,slotnoise,visible,pins,checks (one lookup per hit)
		t.Logf("PATHCEILING,%s,%s,%s,%d,%s,%d,%d,%.9g,%.9g,%.9g,%.9g,%.9g,%.9g,%.9g,%d,%d,%d", kind, scene, view, samples, responseLabels[k], len(points), s.misses, s.estimate/s.ref, s.err/s.ref, s.noise/s.ref, s.ref, mae[k]/scalar(len(points)), s.missing/s.ref, slotNoise[k]/s.ref, visible, pins, checks)
	}
}
