package gilab

import "testing"

func TestVisibilitySegmentEdges(t *testing.T) {
	for _, axis := range []uint8{1, 2} {
		a := shutter{true, axis, 1, 2, 2, 0, 3}
		b := shutter{true, axis, 1, 3.5, 1, 1, 4}
		f := face{axis: int(axis)}
		f.origin[axis] = 2
		for _, x := range []scalar{.9999, 1, 2, 3, 3.0001, 4, 4.0001} {
			for _, y := range []scalar{-.001, 0, 1, 3, 4, 4.001} {
				for _, z := range []scalar{0, 1, 2, 3} {
					for _, dz := range []scalar{-1, 0, 1} {
						var p, d vec
						p[0], p[3-axis], p[axis], d[axis] = x, y, z, dz
						got, old := coplanarHits(&a, &b, p, d, &f)
						if got != a.blocksHit(p, d, &f) || old != b.blocksHit(p, d, &f) {
							t.Fatalf("axis %d p %v d %v returned %t/%t", axis, p, d, got, old)
						}
					}
				}
			}
		}
	}
}

type visibilitySegment struct {
	receiver, donor, k int
}

// Replay four actual directions straddling the ring boundary.
func visibilitySegments(scene int) (*solution, *surfaceCache, []visibilitySegment) {
	s, c := newSurface(settings{scene: scene, size: .4}, 4)
	c.enablePredictive(s)
	var segments []visibilitySegment
	for id := range s.origins {
		if s.covered[id] {
			continue
		}
		c.request(id)
		tile := &c.predictive.tiles[c.lookup[id]-1]
		tile.reused, tile.replay = 4, transportWindow-2
		for k := range 4 {
			p, d := c.direction(s, id, k, 4)
			donor := s.patch(s.trace(p, d, 100))
			if donor >= 0 {
				segments = append(segments, visibilitySegment{id, donor, k})
			}
		}
	}
	return s, c, segments
}

// Independent per-pose classification used before the shared-plane shortcut.
func separateReplay(c *surfaceCache, s *solution, receiver, donor, k, count int, paired bool) (bool, bool) {
	h := s.origins[receiver]
	p := s.faces[h.face].offset(h.pos)
	f := &s.faces[s.origins[donor].face]
	now := s.shutter.mayCross(p, f)
	old := paired && c.previousShutter.mayCross(p, f)
	if !now && !old {
		return false, false
	}
	_, d := c.direction(s, receiver, k, count)
	return now && s.shutter.blocksHit(p, d, f), old && c.previousShutter.blocksHit(p, d, f)
}

func TestVisibilitySegmentReplay(t *testing.T) {
	for _, scene := range []int{0, 2} {
		s, c, rays := visibilitySegments(scene)
		a, b := movingShutter(scene, .25), movingShutter(scene, -.25)
		deeper := b
		deeper.plane += .125
		var opened, closed bool
		for _, pair := range [][2]shutter{{a, b}, {a, a}, {a, deeper}, {a, movingShutter(2-scene, 0)}, {a, {}}, {{}, b}, {}} {
			s.shutter, c.previousShutter = pair[0], pair[1]
			for _, paired := range []bool{true, false} {
				for _, r := range rays {
					now, old := c.blockedReplay(s, r.receiver, r.donor, r.k, 4, paired)
					want, prev := separateReplay(c, s, r.receiver, r.donor, r.k, 4, paired)
					if now != want || old != prev {
						t.Fatalf("scene %d ray %+v poses %v paired %t got %t/%t, want %t/%t", scene, r, pair, paired, now, old, want, prev)
					}
					if paired && pair[0] == a && pair[1] == b {
						opened = opened || old && !now
						closed = closed || now && !old
					}
				}
			}
		}
		if !opened || !closed {
			t.Fatalf("scene %d missing both kinds of visibility transition", scene)
		}
	}
}

func BenchmarkVisibilitySegment(b *testing.B) {
	for _, scene := range []int{0, 2} {
		s, c, rays := visibilitySegments(scene)
		s.shutter, c.previousShutter = movingShutter(scene, .125), movingShutter(scene, 0)
		for _, impl := range []struct {
			name string
			run  func(*surfaceCache, *solution, int, int, int, int, bool) (bool, bool)
		}{{"Separate", separateReplay}, {"Shared", (*surfaceCache).blockedReplay}} {
			b.Run(scenes[scene]+"/"+impl.name, func(b *testing.B) {
				i := 0
				for b.Loop() {
					r := rays[i]
					impl.run(c, s, r.receiver, r.donor, r.k, 4, true)
					i++
					if i == len(rays) {
						i = 0
					}
				}
			})
		}
	}
}
