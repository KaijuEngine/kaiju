package meshgi

import (
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/chrono"
	"slices"
	"testing"
	"time"
)

// Isolate throughput on real hits. Generate an independent ray stream per
// frame, move the source and avoid timing allocation of the output arrays.
func TestPathBudget(t *testing.T) {
	start := time.Now()
	_, w, c, l, _ := experiment27(t)
	t.Logf("PATHLOAD,%.6f,%d", ms(time.Since(start)), w.Bytes)
	q := Solver{scene: w, cfg: Config{Width: 28, Height: 16}, view: make([]Hit, 28*16)}
	q.discover(c)
	var hits []Hit
	for _, h := range q.view {
		if h.Instance >= 0 {
			hits = append(hits, h)
		}
	}
	out := make([]vec, 2048)
	for run := range 3 {
		for _, kind := range []string{"camera", "hemisphere", "shadow", "segment"} {
			for _, n := range []int{512, 2048} {
				if kind == "camera" {
					if n == 2048 {
						continue
					}
					n = 28 * 16
				}
				var clock chrono.HighResolutionTimer
				var frames []float64
				var sum float64
				var signal scalar
				for j := -32; j < 120; j++ {
					eye, _ := moved27(c, l, "orbit", j)
					_, light := moved27(c, l, "relight", j)
					clock.Start()
					if kind == "camera" {
						q.discover(eye)
					} else {
						parallel(n, func(i int) {
							h := hits[i%len(hits)]
							p := h.Position.Add(h.Normal.Scale(offset))
							switch kind {
							case "shadow":
								out[i] = q.Direct(h, light)
							case "hemisphere":
								x, _ := w.Trace(p, direction(h.Normal, uint32(i), uint32(j+32)), matrix.FloatMax)
								out[i] = x.Albedo
							case "segment":
								other := hits[(i*71+j+36)%len(hits)]
								d := other.Position.Add(other.Normal.Scale(offset)).Subtract(p)
								out[i] = vec{}
								if !w.Occluded(p, d, .99999) {
									out[i] = other.Albedo
								}
							}
						})
					}
					elapsed := float64(ms(clock.Elapsed()))
					if j >= 0 {
						sum += elapsed
						frames = append(frames, elapsed)
						if kind == "camera" {
							for _, h := range q.view {
								signal += h.T
							}
						} else {
							for _, v := range out[:n] {
								signal += v[0]
							}
						}
					}
				}
				slices.Sort(frames)
				if !(signal > 0) {
					t.Fatal(kind, signal)
				}
				t.Logf("PATHBUDGET,%s,%d,%d,%.8f,%.8f,%.8f,%.8f,%.8g", kind, n, run, sum/120, frames[113], frames[118], frames[119], signal)
			}
		}
	}
}
