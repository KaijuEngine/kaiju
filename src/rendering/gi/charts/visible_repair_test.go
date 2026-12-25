// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"math/rand/v2"
	"os"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/chartref"
	"kaijuengine.com/rendering/gi/incident"
)

// Quality and workload test only. The exhaustive arm is computed for
// every query to check error. Charge it to the candidate only if the first
// independent estimate found no positive sample. In particular a sealed
// room is a workload test even if the image itself is exactly correct.
type sourceRepair struct {
	tree                                                          *sourceTree
	queries, pilot, refined, scored, segments, extra, nodeWeights int
}

func beginSourceRepair(w *areaWorld, pool []areaSample, l incident.Source) *sourceRepair {
	if os.Getenv("KAIJU_GI_SOURCE_TREE") != "1" {
		return nil
	}
	return &sourceRepair{tree: buildSourceTree(w, pool, l)}
}

func (a *sourceRepair) report(t *testing.T) {
	if a == nil || a.queries == 0 {
		return
	}
	q := float64(a.queries)
	t.Logf("tree queries %d pilot %d refined %d node weights/site %.1f exact segments/site %.2f extra segments %d additional term evaluations %d estimated extra over 32768 %.0f exceeds screen %t",
		a.queries, a.pilot, a.refined, float64(a.nodeWeights)/q, float64(a.segments)/q, a.extra, a.scored, float64(a.extra)*32768/q, a.extra > 4*a.queries)
}

func (a *sourceRepair) gather(t *testing.T, w *areaWorld, l incident.Source, q chartref.Query, pool []areaSample, work *sourceWork) [2]matrix.Vec3 {
	x, n := q.Position.Add(w.lifts[q.Face]), w.normals[q.Face]
	cosine := sourceCosine(t, w, x, n, l, work)
	a.queries++
	const half = sourceDraws / 2
	// Stratify across the path distribution. Each half is an independent
	// estimate of the full sum conditional on the same lamp sample set.
	estimate := func(stream uint64) contactPoint {
		rng := rand.NewPCG(areaSeed, stream)
		var result contactPoint
		for j := range half {
			jitter := (float64(uint32(rng.Uint64())) + .5) / 4294967296.
			u := (float64(j) + jitter) / half
			i, p, count := a.tree.draw(x, n, u)
			a.nodeWeights += count
			if i < 0 {
				if work.lit != 0 || p != 0 {
					t.Fatal("missing tree support", work.lit, p)
				}
				return contactPoint{}
			}
			if i >= len(pool) || !(p > 0 && p <= 1) || pool[i].light == (matrix.Vec3{}) {
				t.Fatal("invalid tree leaf", i, p)
			}
			h := sourceTerm(w, x, n, l, pool[i], true)
			if h == (contactPoint{}) {
				continue
			}
			a.segments++
			work.selected++
			if sourceNearest(w, x, pool[i]) {
				work.accepted++
				result = result.Add(h.Scale(1. / (half * p)))
			}
		}
		return result
	}
	first := estimate(0x9135dba1)
	if first != (contactPoint{}) {
		a.pilot++
	}
	repair := first == (contactPoint{}) && cosine == (contactPoint{}) && work.lit != 0
	if repair {
		a.refined++
		a.scored += len(pool)
	}
	var exact contactPoint
	for _, s := range pool {
		if s.light == (matrix.Vec3{}) {
			continue
		}
		h := sourceTerm(w, x, n, l, s, true)
		if h == (contactPoint{}) {
			continue
		}
		work.candidates++
		if repair {
			a.extra++
			a.segments++
		}
		if sourceNearest(w, x, s) {
			work.visible++
			exact = exact.Add(h)
		}
	}
	// Replacing a failed estimate itself with a positive exact sum
	// would inflate energy. Only choose how to compute the second one.
	second := exact
	if !repair {
		second = estimate(0x75f8a6eb)
	}
	values := [2]contactPoint{cosine.Add(first.Add(second).Scale(.5)), cosine.Add(exact)}
	var out [2]matrix.Vec3
	for i, v := range values {
		for _, c := range v {
			if !(c >= 0 && c <= 65504) {
				t.Fatal("invalid estimated light", v)
			}
		}
		out[i] = matrix.NewVec3(v[0], v[1], v[2])
	}
	if (out[0] == (matrix.Vec3{})) != (out[1] == (matrix.Vec3{})) {
		t.Fatal("support differs from all lamp paths")
	}
	return out
}
