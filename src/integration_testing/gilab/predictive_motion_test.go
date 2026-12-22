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
	var poses [motionSteps + 1]settings
	for i := range poses {
		poses[i] = motionPose(o, i)
	}
	return motionReferencePoses(w, poses[:], salt)
}

func motionReferencePoses(w *world, poses []settings, salt uint32) [][]probe {
	return motionReferenceWithShutters(w, poses, nil, salt)
}

// Keep the same surface probes across frames. A moving black shutter
// affects the path tracer's visibility queries, not the camera samples.
func motionReferenceWithShutters(w *world, poses []settings, shutters []shutter, salt uint32) [][]probe {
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
	refs := make([][]probe, len(poses))
	for i := range refs {
		view := *w
		view.light = poses[i].emitter()
		if shutters != nil {
			view.shutter = shutters[i]
		}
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
	case "direct":
		c.enableDirect(s)
	case "pipeline":
		c.enablePipeline(s)
	case "hold":
		c.enableHold(s)
	case "events":
		c.enableEvents(s)
	case "uniform":
		c.enableUniform(s)
	case "ranked":
		c.enableRanked(s)
	case "speed":
		c.enableSpeed(s)
	case "temporal":
		c.enableTemporal(s)
	case "confidence":
		c.enableConfidence(s)
	case "localized":
		c.enableLocalized(s)
	case "guided":
		c.enableGuided(s)
	case "visibility":
		c.enableVisibility(s)
	case "correction":
		c.enableCorrection(s)
	case "recovery":
		c.enableRecovery(s)
	case "simplified":
		c.enableSimplified(s)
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

func motionHits(w *world) []hit {
	hits := make([]hit, vw*vh)
	parallel(vh, func(y int) {
		for x := range vw {
			hits[y*vw+x] = w.pick((scalar(x)+.5)/vw, (scalar(y)+.5)/vh)
		}
	})
	return hits
}

func advanceMotion(s *solution, c *surfaceCache, o settings, pose int) {
	advanceMotionPose(s, c, motionPose(o, pose))
}

func advanceMotionPose(s *solution, c *surfaceCache, o settings) {
	s.opts = o
	s.light = s.opts.emitter()
	s.transport.light = s.light
	c.advance(s, -1)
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
		hits := motionHits(w)
		for _, mode := range []string{
			"spatial", "predictive", "selective", "direct", "pipeline", "hold", "events", "uniform", "ranked", "speed", "temporal", "confidence", "localized", "guided", "visibility", "correction", "recovery", "simplified",
			"spatial-bounded", "predictive-unbounded", "selective-unbounded", "direct-unbounded", "pipeline-unbounded", "hold-unbounded", "events-unbounded", "uniform-unbounded", "ranked-unbounded", "speed-unbounded", "temporal-unbounded", "confidence-unbounded", "localized-unbounded", "guided-unbounded", "visibility-unbounded", "correction-unbounded", "recovery-unbounded", "simplified-unbounded",
		} {
			s, c := newSurface(o, 4)
			s.camera = cam
			enableQualityMode(t, s, c, mode)
			c.discover(s, hits, false)
			phase := func(name string, start, stride, frames int) {
				var total, first, worst, last scalar
				var elapsed, prepared time.Duration
				var fresh, reused, fallbacks, direct int
				var held, sent, woken int
				for i := range frames {
					pose := start + i*stride
					begin := time.Now()
					advanceMotion(s, c, o, pose)
					c.prepare(s, bounces, false, false)
					prepared += time.Since(begin)
					elapsed += c.elapsed
					fresh += c.traced
					direct += c.directEvaluations()
					if c.hold != nil {
						held += c.hold.held
					}
					if c.events != nil {
						sent += c.events.sent
						woken += c.events.woken
					}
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
				t.Logf("%s / %s / %s (%d updates) MAE mean %.7f peak %.7f first %.7f last %.7f mean cache %.3f ms, with prepare %.3f ms, hemisphere totals %d fresh %d reused %d fallbacks %d direct",
					scenes[scene], mode, name, frames, total/scalar(frames), worst, first, last,
					elapsed.Seconds()*ms, prepared.Seconds()*ms, fresh, reused, fallbacks, direct)
				if c.hold != nil {
					t.Logf("EVENT,%s,%s,%s,%d,%d,%d,%d", scenes[scene], mode, name, frames, held, sent, woken)
				}
			}
			for range 96 {
				advanceMotion(s, c, o, firstPose)
			}
			phase("jump", lastPose, 0, 16)
			// Let the new pose warm for 96 total updates before sweeping.
			for range 80 {
				advanceMotion(s, c, o, lastPose)
			}
			c.sweep = scalar(stride * 2)
			phase("sweep", lastPose+stride, stride, motionSteps)
			c.sweep = 0
			phase("stopped", firstPose, 0, 16)
		}
	}
}

// TestDirectMotionQuality measures the raw direct field before filtering
// or transport. Every visible patch center has equal weight. The reference
// uses brute-force visibility and an independent 2D jittered emitter grid.
func TestDirectMotionQuality(t *testing.T) {
	if os.Getenv("KAIJU_GI_MOTION") != "1" {
		t.Skip("set KAIJU_GI_MOTION=1 to check direct lighting at patch centers")
	}
	const side = 32
	for _, scene := range []int{0, 2} {
		o, cam := (studyConfig{scene: scene}).pose(0)
		o = motionPose(o, 0)
		base, discovery := newSurface(o, 4)
		base.camera = cam
		hits := motionHits(base.world)
		discovery.discover(base, hits, false)
		ids := discovery.visible
		if len(ids) == 0 {
			t.Fatalf("%s has no visible tiles", scenes[scene])
		}
		refs := make([]vec, motionSteps*len(ids))
		parallel(len(refs), func(i int) {
			step, id := i/len(ids), ids[i%len(ids)]
			w := *base.world
			w.light = motionPose(o, motionSteps-1-step).emitter()
			h := base.origins[id]
			r := rng(uint32(id+1)*0x7c059b67 | 1)
			var sum vec
			for y := range side {
				for x := range side {
					sum = sum.Add(w.direct(h, (scalar(x)+r.next())/side, (scalar(y)+r.next())/side))
				}
			}
			refs[i] = sum.Scale(1.0 / (side * side))
		})
		t.Logf("%s: %d visible centers, %d area samples each at %d sweep poses", scenes[scene], len(ids), side*side, motionSteps)
		for _, mode := range []string{"spatial", "predictive", "selective", "direct", "pipeline", "hold", "events", "uniform", "ranked", "speed", "temporal", "confidence", "localized", "guided", "visibility", "correction", "recovery", "simplified"} {
			s, c := newSurface(o, 4)
			s.camera = cam
			enableQualityMode(t, s, c, mode)
			c.discover(s, hits, false)
			// Match the 96 warmup and 16+80 post-jump updates of runMotion.
			for _, pose := range []int{0, motionSteps} {
				for range 96 {
					advanceMotion(s, c, o, pose)
				}
			}
			c.sweep = -2
			var total, peak, bias scalar
			for step := range motionSteps {
				advanceMotion(s, c, o, motionSteps-1-step)
				var mae scalar
				for j, id := range ids {
					k := c.lookup[id]
					// A sleeping receiver can still have a fresh direct estimate
					// from the shared field, independent of its indirect batch.
					shared := c.events != nil && c.direct.active
					if k == 0 || k > c.gathered || (!shared && c.batchSize(k-1) == 0) {
						t.Fatalf("%s / %s: missing direct estimate for tile %d at sweep step %d", scenes[scene], mode, id, step)
					}
					delta := c.slots[k-1].fresh[0].Subtract(refs[step*len(ids)+j])
					bias += luminance(delta)
					for _, ch := range delta {
						mae += matrix.Abs(ch)
					}
				}
				mae /= scalar(3 * len(ids))
				peak = max(peak, mae)
				total += mae
			}
			if matrix.IsNaN(total) || matrix.IsInf(total, 0) {
				t.Fatalf("%s / %s: nonfinite direct error", scenes[scene], mode)
			}
			t.Logf("%s / %s direct RGB MAE mean %.7f peak %.7f Y bias %+.7f",
				scenes[scene], mode, total/motionSteps, peak, bias/scalar(len(refs)))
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
