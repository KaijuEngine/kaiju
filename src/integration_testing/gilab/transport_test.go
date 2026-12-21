package gilab

import (
	"context"
	"slices"
	"testing"
	"time"

	"kaijuengine.com/matrix"
)

func TestDoorVisibility(t *testing.T) {
	for _, scene := range []int{0, 6} {
		for _, size := range []scalar{.2, .4} {
			for _, state := range []string{"open", "closed", "stale"} {
				o := settings{scene: scene, size: size, samples: 48, closed: state != "open", stale: state == "stale"}
				s := solve(o)
				var direct, indirect scalar
				for i, h := range s.origins {
					if s.faces[h.face].name != "Far wall" {
						continue
					}
					direct += luminance(s.values[i][0])
					indirect += luminance(s.values[i].sum(bounces, false).Subtract(s.values[i][0]))
				}
				if (direct > 0) != (state == "open") || (indirect > 0) != (state != "closed") {
					t.Errorf("scene %d %s %v m: direct=%g bounced=%g", scene, state, size, direct, indirect)
				}
			}
		}
	}
}

func TestSampleReplayAndContribution(t *testing.T) {
	s := solve(settings{size: .2, samples: 192})
	l := Lab{solution: s, picked: s.patch(s.pick(.64, .37))}
	for k, id := range l.links(l.picked) {
		_, q := l.ray(l.picked, k)
		if int(id) != l.patch(q) {
			t.Fatalf("ray %d disagrees with link %d", k, id)
		}
	}
	for b := 1; b <= bounces; b++ {
		l.bounce = b
		for _, only := range []bool{true, false} {
			l.only = only
			donors, misses := l.donors()
			var sum scalar
			count := misses
			for _, e := range donors {
				sum += e.energy
				count += e.count
			}
			target := s.values[l.picked].sum(b, only)
			if !only {
				target = target.Subtract(s.values[l.picked][0])
			}
			if count != l.opts.samples || matrix.Abs(sum-luminance(target)) > 1e-6 {
				t.Fatalf("bounce %d isolated %t: %d rays, energy %g, want %g", b, only, count, sum, luminance(target))
			}
		}
		path := s.lightPath(l.picked, b)
		if len(path) != b+2 || path[b+1].pos != s.origins[l.picked].pos {
			t.Fatalf("missing light path for bounce %d", b)
		}
	}
	before := s.values[l.picked]
	changed := s.opts
	changed.paint = 1
	s.relight(fixture(changed))
	if s.values[l.picked] == before {
		t.Fatal("repainting had no effect")
	}
	fresh := solve(changed)
	if !slices.Equal(s.values, fresh.values) {
		t.Fatal("reused visibility differs from fresh solve")
	}
}

func TestFixtures(t *testing.T) {
	for scene, name := range scenes {
		s := solve(settings{scene: scene, samples: 48, size: .4})
		var peak scalar
		for i, l := range s.values {
			energy := luminance(l.sum(bounces, false))
			if energy < 0 || matrix.IsNaN(energy) || matrix.IsInf(energy, 0) {
				t.Fatalf("%s patch %d invalid", name, i)
			}
			peak = max(peak, energy)
		}
		if peak == 0 {
			t.Errorf("%s has no light", name)
		}
		for y := 0; y < vh; y += 7 {
			for x := 0; x < vw; x += 7 {
				h := s.pick((scalar(x)+.5)/vw, (scalar(y)+.5)/vh)
				if h.face < 0 {
					continue
				}
				u, v := s.project(h.pos)
				if int(u*vw) != x || int(v*vh) != y {
					t.Fatalf("%s projection failed at %d %d", name, x, y)
				}
			}
		}
	}
}

func TestReference(t *testing.T) {
	for _, closed := range []bool{true, false} {
		w := fixture(settings{size: .2, closed: closed, stale: true})
		ch := make(chan reference)
		go w.refine(context.Background(), []hit{w.pick(.64, .37)}, ch)
		for _, n := range []int{4, 16, 64, 256} {
			select {
			case r := <-ch:
				if r.samples != n {
					t.Fatal(r.samples)
				}
				lit := luminance(r.pixels[0].sum(bounces, false)) > 0
				if lit == closed && n == 256 {
					t.Fatalf("continuous paths ignored door, closed=%v", closed)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("reference timeout")
			}
		}
	}
}

func TestLabInteractions(t *testing.T) {
	l := New()
	defer l.Close()
	l.Draw()
	click := func(x, y int) {
		t.Helper()
		if !l.Click(x, y) {
			t.Fatal("missed control", x, y)
		}
		l.Draw()
	}
	click(500, 80)
	click(470, 280)
	click(655, 80)
	l.Step(1)
	if !l.grid || l.overlay != single || l.rayIndex != 1 {
		t.Fatal("sample controls")
	}
	click(1150, 399)
	click(1050, 258)
	click(870, 80)
	if !l.only || l.bounce != 2 || l.overlay != chain {
		t.Fatal("bounce controls")
	}
	click(65, 620)
	if !l.reused || l.opts.paint != 1 {
		t.Fatal("repaint")
	}
	click(370, 620)
	if !l.opts.stale || !l.opts.closed || l.reused {
		t.Fatal("stale links")
	}
	click(295, 620)
	if l.opts.stale || !l.opts.closed {
		t.Fatal("door close")
	}
	click(180, 620)
	if l.opts.closed {
		t.Fatal("door open")
	}
	id, graph, eye := l.picked, l.solution, l.camera
	click(1170, 30)
	if l.camera == eye || l.picked != id || l.solution != graph {
		t.Fatal("camera changed the lighting graph or selection")
	}
	found := false
	for i, covered := range l.covered {
		if covered {
			found = true
			if l.values[i] != (layers{}) {
				t.Fatal("embedded sample emitted light")
			}
		}
	}
	if !found {
		t.Fatal("expected covered floor samples")
	}
}
