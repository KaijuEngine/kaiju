package meshgi

import (
	"testing"

	"kaijuengine.com/matrix"
)

func TestPersistentRestriction(t *testing.T) {
	s := NewSolver(nil, Config{Persistent: true, Pages: 1, Width: 1, Height: 1})
	g := s.graph
	s.frame = 1
	h := Hit{Position: vec{.1, 0, .1}, Normal: vec{0, 1, 0}}
	source := g.donor(h, true)
	id := g.touch(h)
	g.nodes[id].history[0] = vec{1, 0, 0}
	g.nodes[id].age = 8
	for j := 1; j < len(g.nodes)-g.split; j++ {
		other := h
		other.Instance = j
		if g.touch(other) < 0 {
			t.Fatal("unable to fill camera pool")
		}
	}
	s.frame++
	other := h
	other.Instance = 100
	if g.touch(other) != id || g.donor(h, false) != source {
		t.Fatal("camera displaced persistent cell")
	}
	if g.nodes[source].history[0][0] <= 0 {
		t.Fatal("eviction lost all child energy")
	}
	s.frame++
	i := g.touch(h)
	if i < 0 || g.nodes[i].history != g.nodes[source].history {
		t.Fatal("return did not recover restricted history")
	}
}

func TestPersistentMove(t *testing.T) {
	scene, _ := makeRooms(t, 1, 2)
	s := NewSolver(scene, Config{Persistent: true, Pages: 128, Spacing: .3, Width: 40, Height: 24})
	c, l := pose(0)
	for range 10 {
		s.Update(c, l)
	}
	tr := matrix.Mat4Identity()
	tr.Translate(vec{12, 0, 0})
	if err := scene.SetTransform(1, tr); err != nil {
		t.Fatal(err)
	}
	r := s.Update(c, l)
	if r.Replayed == 0 || r.LightDiscovery != 0 || r.Discovery == 0 {
		t.Fatal("unrelated motion reset entire cache", r)
	}
	for i := range 5 {
		tr = matrix.Mat4Identity()
		tr.Translate(vec{.1 * scalar(i+1), 0, 0})
		if err := scene.SetTransform(0, tr); err != nil {
			t.Fatal(err)
		}
		r = s.Update(c, l)
		if r.Invalidated == 0 || r.Resident > 128*cells {
			t.Fatal("motion did not invalidate", r)
		}
		for _, v := range s.Samples(nil) {
			if v.Instance == 0 && v.Position[0] < -3+.1*scalar(i+1)-.001 {
				t.Fatal("stale detail", v.Position)
			}
		}
	}
	if err := scene.SetTransform(0, matrix.Mat4Identity()); err != nil {
		t.Fatal(err)
	}
	if err := scene.SetTransform(1, matrix.Mat4Identity()); err != nil {
		t.Fatal(err)
	}
	if r = s.Update(c, l); r.Replayed != 0 || r.LightDiscovery == 0 {
		t.Fatal("multiple changes reused stale links", r)
	}
}
func TestPersistentBudget(t *testing.T) {
	scene, _ := makeRooms(t, 2, 1)
	c, l := pose(0)
	s := NewSolver(scene, Config{Persistent: true, Pages: 512})
	for range 20 {
		s.Update(c, l)
	}
	for j := range 12 {
		b := Budget{Total: 1300 + j*5, Fresh: 160 + j}
		r := s.UpdateBudget(c, l, b)
		if r.Fresh != b.Fresh || r.Fresh+r.Replayed != b.Total || r.LightDiscovery != 0 {
			t.Fatal("incorrect work", r)
		}
	}
}
