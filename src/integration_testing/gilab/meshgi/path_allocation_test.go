package meshgi

import (
	"kaijuengine.com/matrix"
	"testing"
)

// Trade paths per receiver for receivers per frame. The independent
// reference never participates in selecting a site or direction.
func TestPathAllocation(t *testing.T) {
	_, w, c, l, _ := experiment27(t)
	for _, phase := range []string{"primary", "moved", "reverse"} {
		eye, lamp := c, l
		if phase == "moved" {
			_, lamp = moved27(c, l, "relight", 29)
		}
		if phase == "reverse" {
			eye, _ = moved27(c, l, "orbit", 59)
		}
		ref := referenceGrid27(w, eye, lamp, 2048)
		for _, ratio := range []int{1, 2, 4} {
			width, height := pathWidth*ratio, pathHeight*ratio
			q := Solver{scene: w, cfg: Config{Width: width, Height: height}, view: make([]Hit, width*height)}
			q.discover(eye)
			p := newPathSolver(w, "solo")
			p.seed()
			hits := append([]Hit(nil), p.hidden...)
			slots := make([]int, len(q.view))
			for i, h := range q.view {
				slots[i] = -1
				if h.Instance < 0 {
					continue
				}
				slots[i] = len(hits)
				h.Albedo = vec{1, 1, 1}
				hits = append(hits, h)
			}
			for _, n := range []int{16 / (ratio * ratio), 1024} {
				values := make([]pathValue, len(hits))
				if n == 1024 {
					halves := ceilingWalks(w, hits, lamp, n)
					for i := range values {
						a, b := halves[0][i], halves[1][i]
						values[i].first = a.first.Add(b.first).Scale(.5)
						values[i].tail = a.tail.Add(b.tail).Scale(.5)
					}
				} else {
					k := soloPaths{w: w, samples: n}
					k.Build(hits, Screen{})
					k.Relight(lamp, values)
				}
				for _, kind := range []string{"fast", "verified"} {
					var trace *Scene
					if kind == "verified" {
						trace = w
					}
					var score heldMetric
					count := 0
					for j, r := range ref {
						if r.hit.Instance < 0 {
							continue
						}
						x, ok := blendStencil(hits, values, slots, width, height, r.hit, j, trace)
						score.add(luminance(x), luminance(r.value), r.noise, !ok)
						count++
					}
					t.Logf("PATHALLOC,%s,%s,%d,%d,%d,%d,%d,%d,%d,%.8g,%.8g,%.8g,%.8g", phase, kind, width, height, n, (len(hits)-len(p.hidden))*n, len(p.hidden)*n, count, score.misses, score.estimate/score.ref, score.err/score.ref, score.missing/score.ref, score.ref)
				}
			}
		}
	}
}

// Two points on one floor mesh either side of a black wall. Inject a
// known lit/dark pair to isolate cross-filtering from transport error.
func TestPathStencilDivider(t *testing.T) {
	w, _ := closure27(t)
	if err := w.SetTransform(1, matrix.Mat4Identity()); err != nil {
		t.Fatal(err)
	}
	floor := func(z scalar) Hit {
		h, ok := w.Trace(vec{0, 1, z}, vec{0, -1, 0}, 2)
		if !ok || h.Instance != 0 {
			t.Fatal(h)
		}
		h.Albedo = vec{1, 1, 1}
		return h
	}
	hits := []Hit{floor(-.10), floor(.10)}
	values := []pathValue{{}, {first: vec{1, 1, 1}}}
	blend := func(h Hit, guard *Scene) scalar {
		x, ok := blendStencil(hits, values, []int{0, 1, 0, 1}, 2, 2, h, 8*32+15, guard)
		if !ok {
			t.Fatal("missing floor")
		}
		return x[0]
	}
	fast, guarded, lit := blend(floor(-.05), nil), blend(floor(-.05), w), blend(floor(.05), w)
	t.Log("isolated filter leakage, verified, lit", fast, guarded, lit)
	if !(fast > 0 && guarded == 0 && lit > .999) {
		t.Fatal(fast, guarded, lit)
	}
}
