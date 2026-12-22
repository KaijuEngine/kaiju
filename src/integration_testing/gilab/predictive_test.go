package gilab

import (
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func TestPredictiveWindow(t *testing.T) {
	for _, limit := range []int{1, 2, 4, 8, 16, 32} {
		var p predictiveTile
		for frame := 1; frame <= 100; frame++ {
			p.plan(17, frame, limit)
			if p.reused > int(p.stored) || p.reused > limit || p.replay < p.next-uint32(p.stored) || p.replay+uint32(p.reused) > p.next {
				t.Fatal("selected directions outside learned window")
			}
			for i := range p.reused {
				at := p.replay + uint32(i)
				if int(p.links[at%transportWindow])-1 != int(at) {
					t.Fatal("link overwritten before use")
				}
			}
			for i := p.reused; i < limit; i++ {
				p.remember(int(p.next))
			}
		}
		p.remember(65535)
		if p.stored != 0 {
			t.Fatal("virtual address overflow aliased a donor")
		}
		p.remember(-1)
		if p.links[(p.next-1)%transportWindow] != 0 {
			t.Fatal("lost escape")
		}
	}
}

func TestPredictiveTransport(t *testing.T) {
	o := settings{scene: 1, size: .4}
	s, c := newSurface(o, 4)
	c.enablePredictive(s)
	d := monitor(s, c)
	plain, baseline := newSurface(o, 4)
	baseline.enableSpatial(plain)
	c.discover(s, nil, true)
	baseline.discover(plain, nil, true)
	for range 24 {
		baseline.advance(plain, -1)
		c.advance(s, -1)
		if c.predictive.predicted != 0 || c.traced != baseline.traced || !slices.Equal(s.values, plain.values) {
			t.Fatal("stationary training changed the spatial solution")
		}
	}
	// Change the view so some previously shared donors become individual.
	s.camera = preset(1)
	c.discover(s, nil, true)
	for frame := range 16 {
		if frame < 10 {
			s.opts.step += .25
			s.light = s.opts.emitter()
			s.transport.light = s.light
		}
		c.advance(s, -1)
		reused, total, shared := 0, 0, 0
		for i := range c.gathered {
			p := &c.slots[i]
			n := c.batchSize(i)
			if n == 0 {
				continue
			}
			cached := c.predictive.tiles[i].reused
			if cached > n || cached < 0 {
				t.Fatal("invalid sample count")
			}
			reused += cached
			total += n
			var sum scalar
			for j, r := range d.samples[i*c.rays : i*c.rays+n] {
				start, dir := c.direction(s, p.id, j, n)
				q := s.trace(start, dir, 100)
				id := s.patch(q)
				if r.donor != id+1 {
					t.Fatalf("frame %d slot %d ray %d/%d: donor %d, expected %d", frame, i, j, n, r.donor-1, id)
				}
				if r.shared {
					shared++
					if j >= cached || id < 0 {
						t.Fatal("invalid shared radiance lookup")
					}
				}
				sum += r.energy
			}
			expected := luminance(p.fresh.sum(bounces, false).Subtract(p.fresh[0]))
			if matrix.Abs(sum-expected) > 2e-6 {
				t.Fatal("diagnostics disagree with combined batch")
			}
		}
		if total != c.traced+reused || reused != c.predictive.predicted || d.positive+d.escapes > total {
			t.Fatal("incorrect fresh/reused accounting")
		}
		if frame < 10 {
			if reused == 0 || shared == 0 || d.directSamples != 4*c.gathered+total-d.escapes-shared {
				t.Fatal("lighting was not shared correctly")
			}
		}
		if frame >= 10+bounces-1 && reused != 0 {
			t.Fatal("failed to resume independent sampling")
		}
	}
}

func TestPredictiveInvalidation(t *testing.T) {
	m := newStudy(studyConfig{kind: replay, predictive: true, rays: 4})
	for len(m.series) < shotFrames*2+1 {
		m.next()
	}
	old := m.c
	if old.predictive.predicted == 0 {
		t.Fatal("no transport reuse after lamp move")
	}
	for len(m.series) < shotFrames*3+1 {
		m.next()
	}
	if m.c == old || m.c.predictive == nil || m.c.predictive.predicted != 0 {
		t.Fatal("door change must replace the entire link cache")
	}
	for range 10 {
		m.next()
	}
	for id, h := range m.s.origins {
		if m.s.faces[h.face].name == "Far wall" && m.s.values[id] != (layers{}) {
			t.Fatal("old light crossed a closed door")
		}
	}
	s, c := m.s, m.c
	lit := s.light
	s.light.power, s.transport.light.power = vec{}, vec{}
	c.advance(s, -1)
	if c.traced+c.predictive.predicted != 0 || c.diagnostics.directSamples != 0 {
		t.Fatal("unexpected work in darkness")
	}
	for _, v := range s.values {
		if v != (layers{}) {
			t.Fatal("retained radiance in darkness")
		}
	}
	s.light, s.transport.light = lit, lit
	c.advance(s, -1)
	if c.predictive.predicted == 0 {
		t.Fatal("power switch unnecessarily discarded geometry")
	}
}
