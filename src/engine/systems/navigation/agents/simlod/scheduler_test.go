package simlod

import "testing"

// Adventure's script scheduler opts specific actors into distance-based
// updates. The callback must still receive every elapsed simulation tick.
func TestSimulationDetailScriptOptIn(t *testing.T) {
	p := Policy{Near: Boundary{16, 20}, Medium: Boundary{48, 52}, MediumInterval: 4, FarInterval: 12}
	var legacy, opted State
	var fullCalls, farCalls, elapsed int
	for tick := uint64(1); tick <= 24; tick++ {
		if p.Step(&legacy, tick, Offset("legacy-npc"), 100*100, true, true) == 1 {
			fullCalls++
		}
		dt := p.Step(&opted, tick, Offset("opted-trigger"), 100*100, true, false)
		if tick > 12 && dt > 0 {
			farCalls++
			elapsed += int(dt)
		}
	}
	if fullCalls != 24 || farCalls != 1 || elapsed != 12 {
		t.Fatalf("full calls %d, distance calls %d, elapsed %d", fullCalls, farCalls, elapsed)
	}
}

func TestCadenceAndTransitions(t *testing.T) {
	p := Policy{Near: Boundary{16, 20}, Medium: Boundary{48, 52}, MediumInterval: 4, FarInterval: 12}
	for _, tc := range []struct {
		distance float32
		want     int
	}{{10, 12}, {30, 3}, {70, 1}} {
		for _, id := range []string{"a", "b", "guard/alpha"} {
			var s State
			offset := Offset(id)
			count, total := 0, 0
			for frame := uint64(0); frame <= 24; frame++ {
				n := p.Step(&s, frame, offset, tc.distance*tc.distance, true, false)
				if frame > 12 && n != 0 {
					count++
					total += int(n)
				}
			}
			if count != tc.want || total != 12 {
				t.Fatalf("%s at %g: %d calls, %d ticks", id, tc.distance, count, total)
			}
		}
	}
	var s State
	for i, tc := range []struct {
		distance float32
		tier     Tier
	}{
		{15, Near}, {20, Near}, {20.1, Medium}, {17, Medium}, {16, Near},
		{53, Far}, {49, Far}, {48, Medium}, {52, Medium}, {55, Far},
	} {
		previous := s.Tier
		n := p.Step(&s, uint64(i), 7, tc.distance*tc.distance, true, false)
		if s.Tier != tc.tier || (s.Tier < previous && n == 0) {
			t.Fatalf("at %g: tier %d, elapsed %d", tc.distance, s.Tier, n)
		}
	}
	if p.Step(&s, 50, 7, 9999, true, true) == 0 || s.Tier != Near {
		t.Fatal("full-rate pin")
	}
	if p.Step(&s, 100, 7, 1, false, true) != 0 || s != (State{}) {
		t.Fatal("inactive pin")
	}
	if p.Step(&s, 900, 7, 9999, true, false) != 1 {
		t.Fatal("waking used dormant time")
	}
	if Offset("a")%12 == Offset("b")%12 {
		t.Fatal("agents share a phase")
	}
}
