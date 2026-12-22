package meshgi

import (
	"testing"

	"kaijuengine.com/matrix"
)

func TestCompressed27RejectsBlockedSourceSubstitution(t *testing.T) {
	scene, err := NewScene([]Instance{placed(auditPanel(), 0)})
	if err != nil {
		t.Fatal(err)
	}
	h := Hit{Position: vec{0, 1, -.7}, Normal: vec{0, 1, 0}}
	key := chartKey27(h)
	b := tree27{
		roots:  map[chart27]int{key: 0},
		ranges: map[chart27][2]int{key: {1, 3}},
		nodes:  []split27{{id: 1}},
	}
	op := &compressed27{scene: scene, pitch: .5, source: []source27{
		{}, {p: vec{0, 1, .2}, n: h.Normal}, {p: vec{0, 1, -.6}, n: h.Normal},
	}}
	var checks int
	if id := b.connect(op, h, Screen{}, &checks); id != 2 || checks != 2 {
		t.Fatalf("expected visible alternative after geometry blocked first source, got %d (%d checks)", id, checks)
	}
	screen := Screen{Axis: 2, Width: 8, Low: -1, High: 4}
	shift := matrix.Mat4Identity()
	shift.Translate(vec{0, 0, 4})
	if err := scene.SetTransform(0, shift); err != nil {
		t.Fatal(err)
	}
	if id := b.connect(op, h, screen, &checks); id != 2 {
		t.Fatal("screen failed to block substitution")
	}
	if id := b.connect(op, h, Screen{}, &checks); id != 1 {
		t.Fatal("visible substitution rejected")
	}
}

func TestCompressed27StaticReuseAndRevision(t *testing.T) {
	world, err := NewScene([]Instance{placed(room(1), 0), placed(auditPanel(), -1)})
	if err != nil {
		t.Fatal(err)
	}
	c, l := pose(0)
	cfg := Config{Pages: 64, Spacing: .38, Width: 24, Height: 13}
	op := newCompressed27(world, cfg)
	h, ok := world.Trace(vec{0, 1.5, 0}, vec{0, -1, 0}, 2)
	if !ok {
		t.Fatal("missing wall")
	}
	if _, ok := op.Lookup(h); ok {
		t.Fatal("lookup before build succeeded")
	}
	cold := op.Update(c, l, Screen{})
	v, ok := op.Lookup(h)
	if cold.Fresh == 0 || cold.Direct == 0 || cold.Rebuilt != 1 || cold.Bytes == 0 || !ok || !(luminance(v) > 0) {
		t.Fatalf("cold %+v %v", cold, v)
	}
	c.Eye[0] += .1
	still := op.Update(c, l, Screen{})
	if still.Rebuilt != 0 || still.Fresh != 0 || still.Direct != 0 || still.TransferEdges != 0 || still.Bytes != cold.Bytes {
		t.Fatalf("unnecessary update %+v", still)
	}
	l.Power = vec{}
	off := op.Update(c, l, Screen{})
	v, ok = op.Lookup(h)
	if off.Fresh != 0 || off.Rebuilt != 0 || !ok || v != (vec{}) {
		t.Fatalf("stale blackout %+v %v", off, v)
	}
	_, l = pose(0)
	screen := Screen{Axis: 2, Width: .5, Low: 0, High: 3}
	if r := op.Update(c, l, screen); r.Rebuilt != 1 || r.Fresh == 0 {
		t.Fatal("screen was ignored")
	}
	moved := matrix.Mat4Identity()
	moved.Translate(vec{1, 0, 0})
	if err := world.SetTransform(1, moved); err != nil {
		t.Fatal(err)
	}
	if r := op.Update(c, l, screen); r.Rebuilt != 1 || r.Fresh == 0 {
		t.Fatal("pose was ignored")
	}
	// A replacement must be independent of all pre-edit samples.
	fresh := newCompressed27(world, cfg)
	fresh.Update(c, l, screen)
	a, have := op.Lookup(h)
	b, want := fresh.Lookup(h)
	if !have || !want || a != b {
		t.Fatalf("updated=%v fresh=%v", a, b)
	}
}

func TestCompressed27SinglePlaneEscapes(t *testing.T) {
	scene, err := NewScene([]Instance{placed(auditPanel(), 0)})
	if err != nil {
		t.Fatal(err)
	}
	c, l := pose(0)
	op := newCompressed27(scene, Config{Pages: 8, Spacing: .5, Width: 8, Height: 8})
	op.Update(c, l, Screen{})
	h, hit := scene.Trace(vec{0, 1, 1}, vec{0, 0, -1}, 2)
	value, ok := op.Lookup(h)
	if !hit || !ok || value != (vec{}) {
		t.Fatalf("unoccluded plane registered self-bounce: hit %v ok %v value %v", hit, ok, value)
	}
}
