package gilab

import (
	"reflect"
	"slices"
	"testing"
)

// A pipeline change must preserve sampling and lifetime decisions as well
// as visible light. Compare live data only, excluding timing and scratch
// left behind by skipped samples and evicted slots.
func checkPipelineState(t *testing.T, ref, got *surfaceCache) {
	t.Helper()
	if !slices.Equal(ref.lookup, got.lookup) || len(ref.slots) != len(got.slots) ||
		ref.added != got.added || ref.evicted != got.evicted || ref.dropped != got.dropped ||
		ref.gathered != got.gathered {
		t.Fatalf("frame %d: residency changed", ref.frame)
	}
	if ref.traced != got.traced || ref.predictive.predicted != got.predictive.predicted ||
		ref.predictive.fallbacks != got.predictive.fallbacks || ref.adaptive.rejected != got.adaptive.rejected ||
		ref.spatial.reused != got.spatial.reused || ref.direct.active != got.direct.active ||
		ref.directEvaluations() != got.directEvaluations() {
		t.Fatalf("frame %d: transport work changed", ref.frame)
	}
	for i, p := range ref.slots {
		if p != got.slots[i] || ref.adaptive.tiles[i] != got.adaptive.tiles[i] {
			t.Fatalf("frame %d patch %d: fresh light, history or display changed", ref.frame, p.id)
		}
		if ref.predictive.tiles[i] != got.predictive.tiles[i] || ref.spatial.tiles[i] != got.spatial.tiles[i] ||
			ref.direct.blockers[i] != got.direct.blockers[i] {
			t.Fatalf("frame %d patch %d: link window, schedule or blocker changed", ref.frame, p.id)
		}
		if i >= ref.gathered {
			continue
		}
		if ref.direct.active && ref.direct.samples[i] != got.direct.samples[i] {
			t.Fatalf("frame %d patch %d: shared lamp count changed", ref.frame, p.id)
		}
		if ref.diagnostics != nil {
			start := i * ref.rays
			end := start + ref.batchSize(i)
			if !slices.Equal(ref.diagnostics.samples[start:end], got.diagnostics.samples[start:end]) {
				t.Fatalf("frame %d patch %d: sample records changed", ref.frame, p.id)
			}
		}
	}
	if ref.diagnostics != nil {
		a, b := *ref.diagnostics, *got.diagnostics
		if !slices.Equal(a.tiles, b.tiles) {
			t.Fatalf("frame %d: tile statistics changed", ref.frame)
		}
		a.samples, b.samples, a.tiles, b.tiles = nil, nil, nil, nil
		if !reflect.DeepEqual(a, b) {
			t.Fatalf("frame %d: aggregate diagnostics changed", ref.frame)
		}
	}
}

func TestPipelineParity(t *testing.T) {
	// Include a full-size pass, odd-sized worker tails, every supported
	// ceiling, and both the instrumented and the live paths.
	for scene, name := range scenes {
		t.Run(name, func(t *testing.T) {
			rays := [...]int{4, 1, 2, 8, 16, 32, 4}[scene]
			o := settings{scene: scene, size: .75}
			if scene == 0 {
				o.size = .2
			}
			s, c := newSurface(o, rays)
			ref, b := newSurface(o, rays)
			if scene == 6 {
				// Force drops and swap-removal without building a large world.
				c.slots, b.slots = c.slots[:0:67], b.slots[:0:67]
			}
			b.enableDirect(ref)
			c.enablePipeline(s)
			if cacheBytes(s, c)-cacheBytes(ref, b) != storage(c.pipeline.blocks) {
				t.Fatal("pipeline block memory missing from solver total")
			}
			if scene%2 == 0 {
				monitor(ref, b)
				monitor(s, c)
			} else {
				c.bounds, b.bounds = boundsOff, boundsOff
			}
			picked := -1
			var held, predictions, evictions, drops int
			for frame := range 36 {
				switch frame {
				case 0, 14, 33:
					ref.camera = preset(frame % 3)
					if frame == 14 && scene == 6 {
						// Keep the pin while every other patch leaves the view.
						ref.camera.forward = vec{0, 0, -1}
					}
					s.camera = ref.camera
					b.discover(ref, nil, true)
					c.discover(s, nil, true)
					if frame == 0 {
						picked = b.visible[0]
					}
				}
				if frame == 33 {
					picked = -1
				}
				c.raw, b.raw = frame == 12, frame == 12
				if frame >= 14 && frame < 20 {
					o.step = scalar(frame - 16)
				}
				light := o.emitter()
				if frame == 20 || frame == 21 {
					light.power = vec{}
				}
				s.light, s.transport.light, ref.light, ref.transport.light = light, light, light, light
				b.advance(ref, picked)
				c.advance(s, picked)
				b.prepare(ref, frame%(bounces+1), frame%3 == 0, frame%2 == 0)
				c.prepare(s, frame%(bounces+1), frame%3 == 0, frame%2 == 0)
				checkPipelineState(t, b, c)
				if !slices.Equal(ref.values, s.values) {
					t.Fatalf("frame %d: resolved lighting changed", c.frame)
				}
				if picked >= 0 && c.lookup[picked] == 0 {
					t.Fatal("lost pinned patch")
				}
				predictions += c.predictive.predicted
				held += c.spatial.reused
				evictions += c.evicted
				drops += c.dropped
			}
			if scene == 0 && (held == 0 || predictions == 0) {
				t.Fatal("missing sparse or prediction coverage")
			}
			if scene == 6 && (evictions == 0 || drops == 0) {
				t.Fatal("missing capacity pressure")
			}
		})
	}
}
