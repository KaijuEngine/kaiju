package gilab

import (
	"os"
	"testing"
	"time"

	"kaijuengine.com/matrix"
)

const (
	motionSteps = 32
	motionPaths = 4096
)

// Index zero and motionSteps are the opposite limits of the live sweep.
// The camera and geometry stay fixed, including during the abrupt move.
func motionPose(o settings, i int) settings {
	o.step = -4 + 8*scalar(i)/motionSteps
	return o
}

// Brute-force paths at subpixel points outside the discovery and standard
// study grids. Reuse each point's seed across poses so reference noise is
// correlated in time. Both caches receive the same independent targets.
func motionReference(w *world, o settings) [][]probe {
	var points []probe
	r := rng(0xa4d73c59)
	for y := 0; y < vh; y += 64 {
		for x := 0; x < vw; x += 64 {
			u := scalar(x+int(64*r.next())) + .25
			v := scalar(y+int(64*r.next())) + .25
			if h := w.pick(u/vw, v/vh); h.face >= 0 {
				points = append(points, probe{h: h})
			}
		}
	}
	refs := make([][]probe, motionSteps+1)
	for i := range refs {
		view := *w
		view.light = motionPose(o, i).emitter()
		refs[i] = make([]probe, len(points))
		parallel(len(points), func(j int) {
			p := points[j]
			seed := rng(uint32(j+1) * 0x75ae151b)
			for range motionPaths {
				path := view.path(p.h, &seed)
				p.ref = p.ref.Add(path.sum(bounces, false).Subtract(path[0]))
			}
			p.ref = p.ref.Scale(1.0 / motionPaths)
			refs[i][j] = p
		})
	}
	return refs
}

// TestPredictiveMotion stresses temporal response with the same four-ray
// ceiling as the replay suite. Keep reference work outside all cache timers.
func TestPredictiveMotion(t *testing.T) {
	if os.Getenv("KAIJU_GI_MOTION") != "1" {
		t.Skip("set KAIJU_GI_MOTION=1 to measure moving lamps against 4096 paths per probe")
	}
	for _, scene := range []int{0, 2} {
		o, cam := (studyConfig{scene: scene}).pose(0)
		o = motionPose(o, 0)
		w := fixture(o)
		w.camera = cam
		refs := motionReference(w, o)
		if len(refs[0]) == 0 {
			t.Fatalf("%s has no visible probes", scenes[scene])
		}
		t.Logf("%s: %d visible probes, %d paths each at %d poses", scenes[scene], len(refs[0]), motionPaths, len(refs))
		hits := make([]hit, vw*vh)
		parallel(vh, func(y int) {
			for x := range vw {
				hits[y*vw+x] = w.pick((scalar(x)+.5)/vw, (scalar(y)+.5)/vh)
			}
		})
		for _, mode := range []string{"spatial", "predictive"} {
			s, c := newSurface(o, 4)
			s.camera = cam
			if mode == "spatial" {
				c.enableSpatial(s)
			} else {
				c.enablePredictive(s)
			}
			c.discover(s, hits, false)
			advance := func(pose int) {
				s.opts = motionPose(o, pose)
				s.light = s.opts.emitter()
				s.transport.light = s.light
				c.advance(s, -1)
			}
			phase := func(name string, start, stride, frames int) {
				var total, first, worst, last scalar
				var elapsed, prepared time.Duration
				var fresh, reused int
				for i := range frames {
					pose := start + i*stride
					begin := time.Now()
					advance(pose)
					c.prepare(s, bounces, false, false)
					prepared += time.Since(begin)
					elapsed += c.elapsed
					fresh += c.traced
					if c.predictive != nil {
						reused += c.predictive.predicted
					}
					last, _ = probeError(refs[pose], false, func(h hit) vec { return c.estimate(s, h) })
					if matrix.IsNaN(last) || matrix.IsInf(last, 0) {
						t.Fatalf("%s %s %s update %d has invalid error", scenes[scene], mode, name, i+1)
					}
					if i == 0 {
						first = last
					}
					worst = max(worst, last)
					total += last
				}
				ms := 1000 / float64(frames)
				t.Logf("%s / %s / %s (%d updates) MAE mean %.7f peak %.7f first %.7f last %.7f mean cache %.3f ms, with prepare %.3f ms, hemisphere totals %d fresh %d reused",
					scenes[scene], mode, name, frames, total/scalar(frames), worst, first, last,
					elapsed.Seconds()*ms, prepared.Seconds()*ms, fresh, reused)
			}
			for range 96 {
				advance(0)
			}
			phase("jump", motionSteps, 0, 16)
			// Let the new pose warm for 96 total updates before sweeping.
			for range 80 {
				advance(motionSteps)
			}
			c.sweep = -2
			phase("sweep", motionSteps-1, -1, motionSteps)
			c.sweep = 0
			phase("stopped", 0, 0, 16)
		}
	}
}
