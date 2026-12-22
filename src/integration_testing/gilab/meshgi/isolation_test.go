package meshgi

import "testing"

// Two independent rooms with a sealed front. The camera and all light
// receivers are inside the left room. The lamp starts in the right room.
func TestSealedRooms(t *testing.T) {
	m := room(1)
	start := uint32(len(m.Positions))
	m.Positions = append(m.Positions, vec{-3, 0, 2}, vec{3, 0, 2}, vec{-3, 3, 2}, vec{3, 3, 2})
	m.Indices = append(m.Indices, start, start+1, start+2, start+2, start+1, start+3)
	world, err := NewScene([]Instance{placed(m, 0), placed(m, 6.2)})
	if err != nil {
		t.Fatal(err)
	}
	s := NewSolver(world, Config{Pages: 200, Width: 32, Height: 18, Spacing: .32, Persistent: persistentRun(), Energy: energyRun()})
	c, l := pose(0)
	c.Eye[2] = 1.8
	l.Position[0] += 6.2
	var samples []Sample
	checks := 0
	for range 16 {
		s.Update(c, l)
		samples = s.Samples(samples)
		for _, p := range samples {
			if p.Instance != 0 {
				continue
			}
			checks++
			if p.Direct != (vec{}) || p.Indirect != (vec{}) {
				t.Fatal("light leaked into a sealed room", p)
			}
		}
	}
	if checks == 0 {
		t.Fatal("no samples in sealed room")
	}
	l.Position[0] -= 6.2
	for range 8 {
		s.Update(c, l)
	}
	for _, p := range s.Samples(samples) {
		if p.Instance == 0 && reflectedIndirect(s, p) > 0 {
			t.Logf("SEALED,%t,%d,%.9f", persistentRun(), checks, reflectedIndirect(s, p))
			return
		}
	}
	t.Fatal("positive control did not light the room")
}
func TestCutFillsPool(t *testing.T) {
	s := NewSolver(nil, Config{Pages: 3, Width: 1, Height: 1})
	for j := range 4 {
		s.frame = 1 + j/2
		if s.request(Hit{Instance: j, Normal: vec{0, 1, 0}}, true) < 0 {
			t.Fatal("cut failed to reuse hidden page", j)
		}
	}
	if s.stats.Evicted != 1 {
		t.Fatal("expected one eviction")
	}
}
