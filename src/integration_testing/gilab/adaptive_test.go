package gilab

import (
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func TestAdaptiveBudgetAndDiagnostics(t *testing.T) {
	for _, limit := range []int{1, 2, 4, 8, 16, 32} {
		o := settings{scene: 1, size: .4}
		s, c := newSurface(o, limit)
		control, plain := newSurface(o, limit)
		c.enableAdaptive()
		plain.enableAdaptive()
		d := monitor(s, c)
		c.discover(s, nil, true)
		plain.discover(control, nil, true)
		reduced := false
		for frame := 1; frame <= 36; frame++ {
			c.advance(s, -1)
			plain.advance(control, -1)
			if !slices.Equal(s.values, control.values) {
				t.Fatal("diagnostics changed adaptive solve")
			}
			count := 0
			for i := range c.gathered {
				p := &c.slots[i]
				n := c.batchSize(i)
				if n < 1 || n > limit || p.age <= 8 && n != limit {
					t.Fatalf("age %d, invalid budget %d / %d", p.age, n, limit)
				}
				count += n
				reduced = reduced || n < limit
				fresh := luminance(p.fresh.sum(bounces, false).Subtract(p.fresh[0]))
				if matrix.Abs(d.tiles[p.id].received-fresh) > 2e-6 {
					t.Fatalf("invalid batch energy, %d rays", n)
				}
				for k := range n {
					start, dir := c.direction(s, p.id, k, n)
					hit := s.trace(start, dir, 100)
					if d.samples[i*limit+k].donor != 1+s.patch(hit) {
						t.Fatal("ray did not reproduce its actual donor")
					}
				}
			}
			if c.traced != count || d.positive+d.escapes > count || d.lookups > count {
				t.Fatal("unused sample slots counted")
			}
		}
		if limit > 1 && !reduced {
			t.Fatalf("never reduced a %d-ray budget", limit)
		}
	}
}

func TestAdaptiveSwitch(t *testing.T) {
	m := newStudy(studyConfig{kind: response, adaptive: true, rays: 4})
	for len(m.series) < warmup {
		m.next()
	}
	if m.target <= 0 {
		t.Fatal("warm scene should be lit")
	}
	c := m.c
	for i := range transition {
		m.next()
		r := m.series[len(m.series)-1]
		if r.mae != 0 || r.traced != 0 || r.positive != 0 || r.misses != 0 || r.brightness != 0 || i == 0 && r.rejected == 0 {
			t.Fatalf("dark update %d retained light or traced samples: %+v", i, r)
		}
	}
	for range 32 {
		m.next()
	}
	if m.c != c || m.crossings[0] != [3]int{1, 1, 1} || m.crossings[1][1] == 0 {
		t.Fatalf("unexpected switch response %v", m.crossings)
	}
}

func TestAdaptiveSelectiveHistory(t *testing.T) {
	m := newStudy(studyConfig{kind: replay, adaptive: true, rays: 4})
	c := m.c
	for len(m.series) < shotFrames*2+1 {
		m.next()
		if c != m.c {
			t.Fatal("camera or lamp move recreated cache")
		}
		if len(m.series) <= shotFrames*2 && c.adaptive.rejected != 0 {
			t.Fatal("rejected history without an emitter change")
		}
	}
	if c.adaptive.rejected == 0 || c.adaptive.rejected >= c.gathered {
		t.Fatal("expected local rejection on motion")
	}
	for i := range c.gathered {
		tile := c.adaptive.tiles[i]
		if tile.change >= .5 && tile.weight[1] != scalar(tile.rays) {
			t.Fatal("rejected batch retained old first bounce")
		}
	}
	for len(m.series) <= shotFrames*3 {
		m.next()
	}
	if m.c == c || m.c.adaptive == nil {
		t.Fatal("door change must rebuild the adaptive cache")
	}
	for id, h := range m.s.origins {
		if m.s.faces[h.face].name == "Far wall" && m.s.values[id] != (layers{}) {
			t.Fatal("light leaked into sealed room")
		}
	}
}

func TestAdaptiveLab(t *testing.T) {
	l := NewSurfaceLab()
	defer l.Close()
	click := func(x, y int) {
		t.Helper()
		l.Draw()
		if !l.Click(x, y) {
			t.Fatalf("missed %d,%d", x, y)
		}
	}
	click(680, 680)
	if l.cache.adaptive == nil {
		t.Fatal("missing adaptive solver")
	}
	c := l.cache
	for range 12 {
		l.Poll()
	}
	click(612, 619)
	if l.cache != c || !c.adaptive.moving {
		t.Fatal("manual change lost history")
	}
	click(840, 680)
	if !l.study.adaptive {
		t.Fatal("study did not inherit solver")
	}
	for range 12 {
		l.Poll()
	}
	click(555, 80)
	if l.study.mode != budgetMap {
		t.Fatal("missing budget overlay")
	}
	click(670, 80)
	if l.study.adaptive || len(l.study.previous) != 13 || !l.study.previousConfig.adaptive {
		t.Fatal("missing comparison curve")
	}
	click(70, 30)
	if l.cache != c {
		t.Fatal("study changed the live solver")
	}
	click(680, 680)
	if c.adaptive != nil || c.traced != c.gathered*c.rays {
		t.Fatal("failed to restore fixed sampling")
	}
}
