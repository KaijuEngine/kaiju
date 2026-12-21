package gilab

import (
	"math"
	"testing"

	"kaijuengine.com/matrix"
)

func TestFlyProjection(t *testing.T) {
	w := fixture(settings{size: .2})
	for _, pos := range []vec{{1.2, 2, 2}, {6, 3, 3}, {-2, 1, 2}, {4, 6, 1}, {3.3, 2, -2}} {
		for _, turn := range []matrix.Vec2{{.1, .3}, {math.Pi, 0}, {-1.4, -.3}, {.45, 1.6}, {.5, -1.6}} {
			c := perspective(pos, vec{0, 0, 1}, turn)
			w.camera = c
			for y := 5; y < vh; y += 19 {
				for x := 5; x < vw; x += 29 {
					u, v := (scalar(x)+.5)/vw, (scalar(y)+.5)/vh
					h := w.pick(u, v)
					if h.face < 0 {
						continue
					}
					px, py := w.project(h.pos)
					if int(px*vw) != x || int(py*vh) != y {
						t.Fatalf("eye %v turn %v hit %v projected to %.5f %.5f, want %.5f %.5f", pos, turn, h, px, py, u, v)
					}
				}
			}
		}
	}
}

func TestClipOverlay(t *testing.T) {
	c := perspective(vec{}, vec{0, 0, 1}, matrix.Vec2{})
	for _, pair := range [][2]vec{
		{{-3, 0, 1}, {3, 0, 1}}, {{0, 0, -1}, {0, 0, 1}}, {{0, 1, 1}, {0, -1, 1}},
		{{0, 0, 0}, {0, 0, 2}}, {{0, 0, 1}, {.5, 0, -1}}, {{1, 0, 1}, {0, 1, 1}},
	} {
		a, b, ok := c.clip(pair[0], pair[1])
		if !ok {
			t.Errorf("discarded visible segment %v", pair)
		}
		for _, p := range []vec{a, b} {
			x, y := c.uv(p)
			if p[2] < near-.00001 || x < -.00001 || x > 1.00001 || y < -.00001 || y > 1.00001 {
				t.Errorf("bad clip %v -> %v", pair, p)
			}
		}
	}
	for _, pair := range [][2]vec{{{0, 0, -1}, {0, 1, -2}}, {{5, 0, 1}, {2, 0, 2}}, {{2, 0, 1}, {0, 2, 1}}} {
		if _, _, ok := c.clip(pair[0], pair[1]); ok {
			t.Errorf("offscreen segment %v survived", pair)
		}
	}
}

func TestFreeInspection(t *testing.T) {
	l := New()
	defer l.Close()
	id, graph, initial := l.picked, l.solution, l.camera
	old := l.values[id]
	_, target := l.ray(id, 10)
	l.Fly(vec{0, 0, .25}, matrix.Vec2{})
	if !l.preview || l.camera.position == initial.position || l.camera.halfHeight != initial.halfHeight {
		t.Fatal("wheel did not dolly with a stable lens")
	}
	l.Fly(vec{.1, .2, .3}, matrix.Vec2{.4, -.2})
	if l.camera.forward == initial.forward {
		t.Fatal("no rotation")
	}
	for _, mode := range []int{rays, connections, single, chain} {
		l.overlay = mode
		l.Draw()
	}
	if !l.Settle() || l.Settle() {
		t.Fatal("settled view should rebuild once")
	}
	if _, q := l.ray(id, 10); q != target || l.solution != graph || l.picked != id || l.values[id] != old {
		t.Fatal("flight changed scene-space lighting")
	}
	l.Focus()
	if !l.Click(vx+vw/2, vy+vh/2) || l.picked != id {
		t.Fatal("focus failed to center the selected patch")
	}
	l.ResetCamera()
	if l.camera != initial || l.free || l.preview {
		t.Fatal("reset did not restore the cutaway")
	}
}

func BenchmarkFlight(b *testing.B) {
	l := New()
	defer l.Close()
	l.overlay = connections
	for b.Loop() {
		l.Fly(vec{}, matrix.Vec2{.002, 0})
		l.Draw()
	}
}
