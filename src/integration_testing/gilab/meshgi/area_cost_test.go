package meshgi

import (
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/chrono"
	"runtime"
	"slices"
	"testing"
)

func areaReceivers(w *Scene, c Camera, shift bool) []Hit {
	if shift {
		return responseHits(w, c)
	}
	q := Solver{scene: w, cfg: Config{Width: 32, Height: 18}, view: make([]Hit, 32*18)}
	q.discover(c)
	return q.view
}

func areaPack(w *Scene, c Camera, shift bool) []Hit {
	return slices.DeleteFunc(areaReceivers(w, c, shift), func(h Hit) bool { return h.Instance < 0 })
}

// Isolate the marginal cost of a read-only receiver pass. Hold inputs
// fixed to favor cache locality. Deliberately exclude all frame preparation.
func TestAreaCost(t *testing.T) {
	var clock chrono.HighResolutionTimer
	clock.Start()
	names, w, c, l, _ := experiment27(t)
	scene := ms(clock.Elapsed())
	hits := areaPack(w, c, false)
	clock.Start()
	f := newAreaField(w, Screen{}, l)
	setup := ms(clock.Elapsed())
	clock.Start()
	f.Illuminate(16)
	light := ms(clock.Elapsed())
	t.Logf("AREACOLD,%d,%d,%d,%.7f,%.7f,%.7f", len(hits), w.Bytes, f.Bytes(), scene, setup, light)
	out := make([]vec, len(hits))
	for run := 1; run <= 3; run++ {
		if run > 1 {
			slices.Reverse(names)
		}
		for _, name := range names {
			for _, exact := range []bool{true, false} {
				kind := "face"
				if exact {
					kind = "exact"
				}
				f.Exact = exact
				runtime.GC()
				var before, after runtime.MemStats
				runtime.ReadMemStats(&before)
				clock.Start()
				q := newAreaQuery(name, f)
				build := ms(clock.Elapsed())
				runtime.ReadMemStats(&after)
				alloc := after.TotalAlloc - before.TotalAlloc
				var frames [120]float64
				var sum, first float64
				var check scalar
				for i := -32; i < 120; i++ {
					if i == 0 {
						runtime.ReadMemStats(&before)
					}
					clock.Start()
					parallel(len(hits), func(j int) { out[j], _ = q.Query(hits[j]) })
					elapsed := ms(clock.Elapsed())
					if i == -32 {
						first = elapsed
					}
					if i >= 0 {
						frames[i] = elapsed
						sum += elapsed
						for _, x := range out {
							check += luminance(x)
						}
					}
				}
				runtime.ReadMemStats(&after)
				slices.Sort(frames[:])
				if !(check > 0 && check < matrix.FloatMax) {
					t.Fatal(name, kind, check)
				}
				t.Logf("AREATIME,%s,%s,%d,%d,%d,%d,%.7f,%.7f,%.7f,%.7f,%.7f,%.7f,%.9g", name, kind, run, q.Bytes(), alloc, after.TotalAlloc-before.TotalAlloc, build, first, sum/120, frames[113], frames[118], frames[119], check)
			}
		}
	}
}
