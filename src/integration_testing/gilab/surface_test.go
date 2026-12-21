package gilab

import (
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func TestSurfaceBVH(t *testing.T) {
	for scene, name := range scenes {
		for _, closed := range []bool{true, false} {
			w := fixture(settings{scene: scene, size: .2, closed: closed})
			b := buildBVH(w)
			r := rng(314159)
			for i := range 5000 {
				p := vec{8 * r.next(), 4 * r.next(), 4 * r.next()}
				d := vec{2*r.next() - 1, 2*r.next() - 1, 2*r.next() - 1}
				limit := scalar(100)
				if i%2 == 0 {
					limit = 1
				}
				if i%3 == 0 {
					d[i%2] = 0
				}
				if i%5 == 0 {
					d[2] = 0
				}
				a, got := w.trace(p, d, limit), b.trace(w.faces, p, d, limit)
				if a != got {
					t.Fatalf("%s closed=%t, ray %v %v: brute %v BVH %v", name, closed, p, d, a, got)
				}
			}
		}
	}
}

func TestSurfaceDemand(t *testing.T) {
	s, a := newSurface(settings{size: .2}, 4)
	id := s.patch(s.pick(.64, .37))
	a.visible = []int{id}
	a.seen[id] = true
	a.advance(s, id)
	if len(a.slots) < 2 || len(a.slots) >= s.count || a.traced != 4 || a.age(id) != 1 || len(s.targets) != 0 {
		t.Fatal("expected on-demand allocation and no fixed links")
	}
	if s.values[id][2] != (vec{}) {
		t.Fatal("second bounce arrived in one update")
	}
	for i := range 12 {
		a.advance(s, id)
		if a.age(id) != i+2 {
			t.Fatal("history lost")
		}
	}
	if len(a.slots) > 1+keepFrames*maxGather+maxGather {
		t.Fatal("off-screen requests expanded without bound")
	}
	clear(a.seen)
	a.visible = nil
	for range keepFrames + 1 {
		a.advance(s, -1)
	}
	if len(a.slots) != 0 || a.age(id) != 0 || s.values[id] != (layers{}) {
		t.Fatal("undemanded history survived eviction")
	}
}

func TestSurfaceDoor(t *testing.T) {
	for _, scene := range []int{0, 6} {
		for _, closed := range []bool{false, true} {
			s, a := newSurface(settings{scene: scene, size: .2, closed: closed}, 4)
			a.discover(s, nil, true)
			id := s.patch(s.pick(.64, .37))
			for range 20 {
				a.advance(s, id)
			}
			var energy layers
			for i, h := range s.origins {
				if s.faces[h.face].name == "Far wall" {
					for n, v := range s.values[i] {
						energy[n] = energy[n].Add(v)
					}
				}
			}
			for n, v := range energy {
				if (luminance(v) > 0) == closed {
					t.Errorf("scene %d closed=%t bounce %d = %v", scene, closed, n, v)
				}
			}
		}
	}
}

func TestSurfaceControls(t *testing.T) {
	l := NewSurfaceLab()
	defer l.Close()
	click := func(x, y int) {
		t.Helper()
		l.Draw()
		if !l.Click(x, y) {
			t.Fatalf("missing control %d,%d", x, y)
		}
	}
	click(990, 550)
	click(870, 80)
	if l.Poll() || l.cache.frame != 1 {
		t.Fatal("paused restart must stop after one frame")
	}
	click(1160, 550)
	if l.cache.frame != 2 || !l.cache.paused {
		t.Fatal("single step")
	}
	click(650, 80)
	click(560, 80)
	click(745, 80)
	if !l.cache.raw || l.overlay != rays || !l.cache.residency {
		t.Fatal("diagnostics")
	}
	click(852, 620)
	if l.cache.rays != 8 || l.cache.frame != 1 {
		t.Fatal("ray count change")
	}
	click(990, 550)
	l.Poll()
	id := l.picked
	before := l.cache.age(id)
	l.Fly(vec{0, 0, .1}, matrix.Vec2{})
	l.Poll()
	l.Settle()
	if l.cache.age(id) != before+1 {
		t.Fatal("camera discarded history")
	}
	click(286, 620)
	if !l.opts.closed || l.cache.frame != 1 || l.values[id] != (layers{}) {
		t.Fatal("door did not invalidate lighting")
	}
	click(60, 30)
	if l.cache != nil || len(l.targets) == 0 || !l.opts.closed {
		t.Fatal("fixed graph switch")
	}
	click(152, 30)
	if l.cache == nil || len(l.targets) != 0 || !l.opts.closed {
		t.Fatal("cache switch")
	}
}

func TestSurfaceSweep(t *testing.T) {
	l := NewSurfaceLab()
	defer l.Close()
	l.view = referenceView
	l.ensureReference()
	old := l.world
	light := l.light
	l.startSweep()
	for range 12 {
		l.Tick(.05)
	}
	if l.world == old || old.light != light || l.light == light || l.light != l.transport.light || l.results != nil || l.cache.historyLimit() != 4 {
		t.Fatal("moving lamp lost isolation or retained stale lighting")
	}
	l.view = difference
	l.ensureReference()
	if l.sweeping() || l.results == nil {
		t.Fatal("comparison must stop motion")
	}
	for i := 0; i < len(l.hits); i += 503 {
		h := l.hits[i]
		if h.face >= 0 && l.area(h, 32, uint32(i+1)) != l.directLight[i] {
			t.Fatalf("stale shadow at pixel %d", i)
		}
	}
	ref := l.results
	l.switchSolver()
	l.switchSolver()
	if l.results != ref || l.light != l.opts.emitter() {
		t.Fatal("solver comparison lost reference or changed source")
	}
}

func TestSurfaceReference(t *testing.T) {
	// Compare indirect only, in linear RGB, on fixed visible points. Do not
	// dilute transport error with the common per-pixel direct illumination.
	var initial, filtered, raw, baseline scalar
	for scene, name := range scenes {
		o := settings{scene: scene, size: .2, samples: 192}
		s, a := newSurface(o, 4)
		hits := make([]hit, vw*vh)
		for i := range hits {
			hits[i] = s.pick((scalar(i%vw)+.5)/vw, (scalar(i/vw)+.5)/vh)
		}
		a.discover(s, hits, false)
		// Zero direct light so the standard display interpolation returns
		// only the graph's indirect term at each continuous test point.
		graph := Lab{solution: solve(o), bounce: bounces, directLight: []vec{{}}}
		type sample struct {
			h   hit
			ref vec
		}
		var points []sample
		r := rng(123456)
		for y := 8; y < vh; y += 32 {
			for x := 8; x < vw; x += 32 {
				h := s.pick(scalar(x)/vw, scalar(y)/vh)
				if h.face < 0 {
					continue
				}
				var avg vec
				for range 256 {
					p := s.path(h, &r)
					avg = avg.Add(p.sum(bounces, false).Subtract(p[0]))
				}
				points = append(points, sample{h, avg.Scale(1.0 / 256)})
			}
		}
		err := func(fixed bool) scalar {
			a.prepare(s, bounces, false, false)
			var mae scalar
			for _, p := range points {
				result := a.estimate(s, p.h)
				if fixed {
					result = graph.estimate(0, p.h)
				}
				diff := result.Subtract(p.ref)
				for _, v := range diff {
					mae += matrix.Abs(v)
				}
			}
			return mae / scalar(3*len(points))
		}
		a.advance(s, -1)
		first := err(false)
		for range 31 {
			a.advance(s, -1)
		}
		last := err(false)
		fixed := err(true)
		saved := slices.Clone(s.values)
		a.raw = true
		a.resolve(s)
		noisy := err(false)
		a.raw = false
		a.resolve(s)
		if !slices.Equal(saved, s.values) {
			t.Fatal("filter mutated the history")
		}
		if matrix.IsNaN(last) || matrix.IsInf(last, 0) || last >= first {
			t.Errorf("%s failed to converge: %g -> %g", name, first, last)
		}
		t.Logf("%s indirect MAE, first %.5f, frame 32 %.5f, raw %.5f, graph %.5f", name, first, last, noisy, fixed)
		baseline += fixed
		initial += first
		filtered += last
		raw += noisy
	}
	n := scalar(len(scenes))
	t.Logf("Mean across fixtures, first %.6f, frame 32 %.6f, raw %.6f, graph %.6f", initial/n, filtered/n, raw/n, baseline/n)
	if filtered >= initial || filtered >= raw {
		t.Fatal("filter did not reduce error")
	}
}

func TestCacheDisplayTransfer(t *testing.T) {
	for i := range 65537 {
		x := scalar(i) / 65536
		v := vec{x * x, x, 16 * x}
		for _, g := range gains {
			got, want := cacheTone(v, g), tone(v, g)
			if matrix.Abs(scalar(got.R)-scalar(want.R)) > 1 || matrix.Abs(scalar(got.G)-scalar(want.G)) > 1 || matrix.Abs(scalar(got.B)-scalar(want.B)) > 1 {
				t.Fatalf("gamma mismatch %v %v", got, want)
			}
		}
	}
}

func BenchmarkSurfaceUpdate(b *testing.B) {
	s, a := newSurface(settings{size: .2}, 4)
	a.discover(s, nil, true)
	for range 32 {
		a.advance(s, -1)
	}
	b.ReportAllocs()
	for b.Loop() {
		a.advance(s, -1)
	}
	b.ReportMetric(float64(len(a.slots)), "resident")
	b.ReportMetric(float64(a.traced), "rays/update")
}

func BenchmarkSurfaceFrame(b *testing.B) {
	l := NewSurfaceLab()
	defer l.Close()
	for range 32 {
		l.Poll()
	}
	b.ReportAllocs()
	for b.Loop() {
		l.Poll()
		l.Draw()
	}
}
