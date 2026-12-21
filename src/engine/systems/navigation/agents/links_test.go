package agents

import (
	"testing"

	nav "kaijuengine.com/engine/systems/navigation"
)

func TestAgentStartsOnVerticalLink(t *testing.T) {
	src := nav.Source{Faces: append(floor(0, 0, 5, 5, 0, 0), floor(0, 0, 5, 5, 3, 3)...), Links: []nav.Link{{Start: nav.Position{2, 0, 2}, End: nav.Position{2, 3, 2}, Radius: .5}}}
	w := testWorld(t, src, Options{})
	move(t, w, nav.Position{2, 0, 2}, nav.Position{4, 3, 2})
	if a := step(t, w, 300); a.Status != nav.Arrived || a.Position[1] < 3 {
		t.Fatalf("agent failed to cross vertical link: %+v", a)
	}
}

func TestAgentTraversesLink(t *testing.T) {
	src := nav.Source{Faces: append(floor(0, 0, 5, 5, 0, 0), floor(9, 0, 15, 5, 2, 2)...), Links: []nav.Link{{Start: nav.Position{4, 0, 2}, End: nav.Position{10, 2, 2}, Radius: .5}}}
	w := testWorld(t, src, Options{})
	move(t, w, nav.Position{1, 0, 2}, nav.Position{14, 2, 2})
	if a := step(t, w, 500); a.Status != nav.Arrived || a.Position[1] < 2 {
		t.Fatalf("agent failed to cross link: %+v", a)
	}
}
