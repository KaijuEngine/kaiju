package gilab

import (
	"os"
	"strings"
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
// correlated in time. All caches receive the same independent targets.
func motionReference(w *world, o settings, salt uint32) [][]probe {
	var points []probe
	r := rng(0xa4d73c59 ^ salt)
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
			seed := rng(uint32(j+1)*0x75ae151b ^ salt)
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

// Keep the solver choice independent of the brightness-bound override.
func enableQualityMode(t *testing.T, s *solution, c *surfaceCache, mode string) {
	t.Helper()
	policy, bounds, _ := strings.Cut(mode, "-")
	switch policy {
	case "adaptive":
		c.enableAdaptive()
	case "spatial":
		c.enableSpatial(s)
	case "predictive":
		c.enablePredictive(s)
	case "selective":
		c.enableSelective(s)
	default:
		t.Fatalf("unknown quality mode %q", mode)
	}
	switch bounds {
	case "":
	case "bounded":
		c.bounds = boundsOn
	case "unbounded":
		c.bounds = boundsOff
	default:
		t.Fatalf("unknown brightness bounds %q", bounds)
	}
}

// TestPredictiveMotion stresses temporal response with the same four-ray
// ceiling as the replay suite. Keep reference work outside all cache timers.
func TestPredictiveMotion(t *testing.T) {
	runMotion(t, false)
}

// Reverse the travel direction and sample different subpixels and paths
// to check whether the result depends on the original benchmark.
func TestSelectiveMotionHoldout(t *testing.T) {
	runMotion(t, true)
}

func runMotion(t *testing.T, reverse bool) {
	if os.Getenv("KAIJU_GI_MOTION") != "1" {
		t.Skip("set KAIJU_GI_MOTION=1 to measure moving lamps against 4096 paths per probe")
	}
	firstPose, lastPose, stride := 0, motionSteps, -1
	var salt uint32
	if reverse {
		firstPose, lastPose, stride = motionSteps, 0, 1
		salt = 0x91875a4b
	}
	for _, scene := range []int{0, 2} {
		o, cam := (studyConfig{scene: scene}).pose(0)
		o = motionPose(o, firstPose)
		w := fixture(o)
		w.camera = cam
		refs := motionReference(w, o, salt)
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
		for _, mode := range []string{
			"spatial", "predictive", "selective",
			"spatial-bounded", "predictive-unbounded", "selective-unbounded",
		} {
			s, c := newSurface(o, 4)
			s.camera = cam
			enableQualityMode(t, s, c, mode)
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
				var fresh, reused, fallbacks int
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
						fallbacks += c.predictive.fallbacks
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
				t.Logf("%s / %s / %s (%d updates) MAE mean %.7f peak %.7f first %.7f last %.7f mean cache %.3f ms, with prepare %.3f ms, hemisphere totals %d fresh %d reused %d fallbacks",
					scenes[scene], mode, name, frames, total/scalar(frames), worst, first, last,
					elapsed.Seconds()*ms, prepared.Seconds()*ms, fresh, reused, fallbacks)
			}
			for range 96 {
				advance(firstPose)
			}
			phase("jump", lastPose, 0, 16)
			// Let the new pose warm for 96 total updates before sweeping.
			for range 80 {
				advance(lastPose)
			}
			c.sweep = scalar(stride * 2)
			phase("sweep", lastPose+stride, stride, motionSteps)
			c.sweep = 0
			phase("stopped", firstPose, 0, 16)
		}
	}
}

// TestPredictiveClipping isolates the direct estimator from feedback through
// history, scheduling and residency. Apply both choices to the same samples
// at every uncovered patch during the sweep. The second probe per patch uses
// an independent R2 direction to sample the single-ray correction distribution.
// Totals are unweighted sample luminance, not a measure of image error.
func TestPredictiveClipping(t *testing.T) {
	if os.Getenv("KAIJU_GI_MOTION") != "1" {
		t.Skip("set KAIJU_GI_MOTION=1 to measure direct-light clipping")
	}
	type stats struct {
		samples, clipped int
		total, removed   scalar
	}
	for _, scene := range []int{0, 2} {
		o, _ := (studyConfig{scene: scene}).pose(0)
		s, _ := newSurface(motionPose(o, 0), 4)
		w := s.transport
		var center, correction stats
		record := func(a *stats, h hit, raw vec) {
			bounded := w.boundDirect(h, raw)
			a.samples++
			a.total += luminance(raw)
			if raw != bounded {
				a.clipped++
				a.removed += luminance(raw.Subtract(bounded))
			}
		}
		for step := range motionSteps {
			w.light = motionPose(o, motionSteps-1-step).emitter()
			frame := uint32(96 + 96 + 1 + step) // same seed as the sweep prepass
			for id, h := range s.origins {
				if s.covered[id] {
					continue
				}
				seed := uint32(id+1)*2654435769 + frame
				record(&center, h, w.area(h, 4, seed))
				f := w.faces[h.face]
				q := w.trace(f.offset(h.pos), spatialDirection(f, id, frame), 100)
				if q.face >= 0 {
					r := rng((seed ^ 0x3bb2ee25) | 1)
					record(&correction, q, w.direct(q, r.next(), r.next()))
				}
			}
		}
		log := func(label string, a stats) {
			if !(a.total > 0 && a.removed >= 0 && a.removed <= a.total) || matrix.IsInf(a.total, 0) {
				t.Fatalf("%s %s invalid direct-light measurements %+v", scenes[scene], label, a)
			}
			t.Logf("%s / %s clipped %d of %d (%.6f%%), removed Y %.7f of %.7f (%.6f%%)",
				scenes[scene], label, a.clipped, a.samples, 100*scalar(a.clipped)/scalar(a.samples),
				a.removed, a.total, 100*a.removed/a.total)
		}
		log("patch centers", center)
		log("correction hits", correction)
	}
}
