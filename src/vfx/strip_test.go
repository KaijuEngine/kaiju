package vfx

import (
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func stripFixture(shape string) Effect {
	e := fixture()
	l := &e.Layers[0]
	l.Appearance.Shape = shape
	if shape == "beam" {
		l.Appearance.Target = matrix.Vec3{0, 4, 0}
	}
	l.Capacity, l.Rate = 1, 0
	l.Emission.Bursts = []Burst{{Count: 1}}
	l.Offset = matrix.Vec3{1, 0, 0}
	l.Velocity = matrix.Vec3{}
	return e
}

func checkStrip(t *testing.T, quads []Sprite, start, end matrix.Vec3, count int) {
	t.Helper()
	if len(quads) != count {
		t.Fatalf("got %d segments, want %d", len(quads), count)
	}
	prev := start
	var u matrix.Float
	for i, q := range quads {
		head := q.Position.Subtract(q.Velocity.Scale(.5))
		if head.Subtract(prev).Length() > 1e-5 || q.Phase != u || q.Spin <= u || q.Height < q.Velocity.Length() {
			t.Fatalf("broken join %d: %+v, want %v at %v", i, q, prev, u)
		}
		prev = q.Position.Add(q.Velocity.Scale(.5))
		u = q.Spin
	}
	if prev.Subtract(end).Length() > 1e-5 || u != 1 {
		t.Fatalf("wrong endpoint %v at %v, want %v at 1", prev, u, end)
	}
}

func TestBeamTargetsAndLifetime(t *testing.T) {
	e := stripFixture("beam")
	p := mustCompile(t, e)
	pool := p.NewPool(1)
	h, _ := pool.Acquire()
	start := matrix.Vec3{1, 2, 3}
	origin := start.Subtract(e.Layers[0].Offset)
	authored := start.Add(e.Layers[0].Appearance.Target)
	if !p.FullQuad(0) || cap(h.RenderSprites(0)) != 1 {
		t.Fatal("incorrect beam reservation")
	}
	h.Step(Tick, origin)
	checkStrip(t, h.RenderSprites(0), start, authored, 1)
	target := matrix.Vec3{5, 4, 3}
	if !h.SetTarget(target) || h.SetTarget(matrix.Vec3{matrix.NaN()}) {
		t.Fatal("incorrect target validation")
	}
	checkStrip(t, h.RenderSprites(0), start, target, 1)
	h.Step(Tick, origin.Add(matrix.Vec3Right()))
	checkStrip(t, h.RenderSprites(0), start.Add(matrix.Vec3Right()), target, 1)
	h.Restart()
	h.Step(Tick, origin)
	checkStrip(t, h.RenderSprites(0), start, target, 1)
	h.ClearTarget()
	checkStrip(t, h.RenderSprites(0), start, authored, 1)
	h.SetTarget(start)
	if len(h.RenderSprites(0)) != 0 || len(h.Sprites(0)) != 1 {
		t.Fatal("zero length segment must be skipped without killing the head")
	}
	h.Release()
	next, _ := pool.Acquire()
	if h.SetTarget(target) || h.RenderSprites(0) != nil {
		t.Fatal("expired lease mutated the next player")
	}
	next.Step(Tick, origin)
	checkStrip(t, next.RenderSprites(0), start, authored, 1)
}

func TestHelixBeam(t *testing.T) {
	e := stripFixture("beam")
	a := &e.Layers[0].Appearance
	a.Coil, a.Turns = .25, -2
	p := mustCompile(t, e)
	h, _ := p.NewPool(1).Acquire()
	h.Step(Tick, matrix.Vec3{})
	first := slices.Clone(h.RenderSprites(0))
	start := e.Layers[0].Offset
	checkStrip(t, first, start, start.Add(a.Target), 32)
	mid := first[16].Position.Subtract(first[16].Velocity.Scale(.5))
	if matrix.Abs(mid.Subtract(start.Add(a.Target.Scale(.5))).Length()-.25) > 1e-5 {
		t.Fatal("helix lost its authored radius", mid)
	}
	h.Step(10*Tick, matrix.Vec3{})
	if h.RenderSprites(0)[16].Position == first[16].Position {
		t.Fatal("helix failed to rotate")
	}
	h.Restart()
	h.Step(Tick, matrix.Vec3{})
	if !slices.Equal(first, h.RenderSprites(0)) {
		t.Fatal("helix changed after replay")
	}
}

func TestHelixTracksVerticalTarget(t *testing.T) {
	e := stripFixture("beam")
	l := &e.Layers[0]
	l.Appearance.Coil, l.Appearance.Turns = .24, 3
	h, _ := mustCompile(t, e).NewPool(1).Acquire()
	h.Step(Tick, matrix.Vec3{})
	start := l.Offset
	// Cross the old reference switch on both sides of each vertical pole.
	// Change only the target so age-driven rotation is frozen.
	for _, y := range []matrix.Float{1, -1} {
		var last matrix.Vec3
		for i := -500; i <= 500; i++ {
			target := start.Add(matrix.Vec3{matrix.Float(i) * .0001, y, 0})
			h.SetTarget(target)
			s := h.RenderSprites(0)
			checkStrip(t, s, start, target, 48)
			mid := s[24].Position.Subtract(s[24].Velocity.Scale(.5))
			if d := mid.Subtract(start.Add(target).Scale(.5)).Length(); !finite(d) || matrix.Abs(d-.24) > 1e-5 {
				t.Fatalf("invalid coil radius %v at %v", d, target)
			}
			if i > -500 && mid.Subtract(last).Length() > .0001 {
				t.Fatalf("helix jumped from %v to %v at target %v", last, mid, target)
			}
			last = mid
		}
		h.SetTarget(start)
		if len(h.RenderSprites(0)) != 0 {
			t.Fatal("coincident ends must collapse the helix")
		}
	}
}

func TestHelixReplayWithoutRendering(t *testing.T) {
	e := stripFixture("beam")
	l := &e.Layers[0]
	l.Appearance.Coil, l.Appearance.Turns = .2, 1
	l.Rate, l.Capacity = 360, 128
	l.Spread, l.Lifetime = matrix.Vec3{2, 2, 2}, matrix.Vec2{.1, .3}
	pool := mustCompile(t, e).NewPool(2)
	a, _ := pool.Acquire()
	b, _ := pool.Acquire()
	play := func(h Player, capture bool) []Sprite {
		for i := range 90 {
			angle := matrix.Float(i) * .15
			h.SetTarget(matrix.Vec3{matrix.Sin(angle), 1, matrix.Cos(angle)})
			h.Step(Tick, matrix.Vec3{})
			if capture {
				h.RenderSprites(0)
			}
		}
		return h.RenderSprites(0)
	}
	want := slices.Clone(play(a, true))
	if len(want) == 0 || !slices.Equal(want, play(b, false)) {
		t.Fatal("helix frame depends on render frequency")
	}
	a.Restart()
	if !slices.Equal(want, play(a, false)) {
		t.Fatal("restart retained a previous beam frame")
	}
}

func TestHelixRecompileAtVertical(t *testing.T) {
	midpoint := func(x matrix.Float) matrix.Vec3 {
		e := stripFixture("beam")
		a := &e.Layers[0].Appearance
		a.Coil, a.Turns = .24, 3
		a.Target = matrix.Vec3{x, 1, 0}
		h, _ := mustCompile(t, e).NewPool(1).Acquire()
		h.Step(Tick, matrix.Vec3{})
		return h.RenderSprites(0)[23].Position
	}
	if d := midpoint(.0447).Subtract(midpoint(.0448)).Length(); !finite(d) || d > .0001 {
		t.Fatalf("editing the authored endpoint moved the midpoint by %v", d)
	}
}

func TestHelixAnchorsWhilePaused(t *testing.T) {
	e := stripFixture("beam")
	l := &e.Layers[0]
	l.Space, l.Attach, l.Aim = "local", "anchor:palm", "destination"
	l.Appearance.Coil, l.Appearance.Turns = .24, 3
	h, _ := mustCompile(t, e).NewPool(1).Acquire()
	palm := matrix.Mat4Identity()
	palm.Scale(matrix.Vec3{2, 3, 1})
	palm.Rotate(matrix.Vec3{0, 0, 90})
	palm.SetTranslation(matrix.Vec3{1, 2, 0})
	start := palm.TransformPoint(l.Offset)
	h.SetAnchor("palm", palm)
	h.Step(Tick, matrix.Vec3{})
	checkStrip(t, h.RenderSprites(0), start, palm.TransformPoint(l.Offset.Add(l.Appearance.Target)), 48)

	aim := matrix.Mat4Identity()
	var prev matrix.Vec3
	for _, x := range []matrix.Float{.0447, .0448} {
		end := start.Add(matrix.Vec3{x, 1, 0})
		aim.SetTranslation(end)
		h.SetAnchor("destination", aim)
		s := h.RenderSprites(0)
		checkStrip(t, s, start, end, 48)
		if prev != (matrix.Vec3{}) && s[23].Position.Subtract(prev).Length() > .0001 {
			t.Fatal("paused helix jumped across the vertical threshold")
		}
		prev = s[23].Position
	}
	override := start.Add(matrix.Vec3Up())
	h.SetTarget(override)
	checkStrip(t, h.RenderSprites(0), start, override, 48)
	h.ClearTarget()
	checkStrip(t, h.RenderSprites(0), start, aim.ExtractPosition(), 48)
	if n := testing.AllocsPerRun(100, func() {
		h.SetTarget(override)
		h.RenderSprites(0)
		h.ClearTarget()
		h.RenderSprites(0)
	}); n != 0 {
		t.Fatalf("retargeting a local helix allocated %v times", n)
	}
}

func TestRibbonHistoryFollowsMotion(t *testing.T) {
	e := stripFixture("ribbon")
	e.Layers[0].Appearance.Segments = 3
	p := mustCompile(t, e)
	h, _ := p.NewPool(1).Acquire()
	if !p.FullQuad(0) || p.RenderCapacity() != 3 || cap(h.RenderSprites(0)) != 3 {
		t.Fatal("incorrect ribbon reservation")
	}
	for i := range 6 {
		h.Step(Tick, matrix.Vec3{0, matrix.Float(i), 0})
	}
	q := h.RenderSprites(0)
	checkStrip(t, q, matrix.Vec3{1, 5, 0}, matrix.Vec3{1, 2, 0}, 3)
	if !slices.Equal(slices.Clone(q), h.RenderSprites(0)) {
		t.Fatal("rendering advanced history")
	}
	h.Step(4*Tick, matrix.Vec3{0, 5, 0})
	if len(h.RenderSprites(0)) != 0 {
		t.Fatal("stationary emitter should no longer leave a trail")
	}
	h.Restart()
	h.Step(Tick, matrix.Vec3{})
	if len(h.RenderSprites(0)) != 0 {
		t.Fatal("restart leaked history")
	}
}

func TestRibbonHistorySurvivesCompactionAndRollover(t *testing.T) {
	e := stripFixture("ribbon")
	l := &e.Layers[0]
	l.Capacity, l.Rate = 2*tileSize+1, 100000
	l.Emission = Emission{}
	l.Lifetime = matrix.Vec2{.04, .23}
	l.Spread = matrix.Vec3{5, 4, 3}
	l.Appearance.Segments = 4
	h, _ := mustCompile(t, e).NewPool(1).Acquire()
	s := &h.slot.streams[0]
	s.tickIndex = 1<<32 - 8
	for tick := range 35 {
		if tick == 25 {
			h.Stop()
		}
		h.Step(Tick, matrix.Vec3{})
		quads := h.RenderSprites(0)
		for i, b := range h.Sprites(0) {
			count := min(4, int(uint32(s.tickIndex-1)-s.life[i].born))
			if count == 0 {
				continue
			}
			end := b.Position.Subtract(b.Velocity.Scale(matrix.Float(count) * Tick))
			checkStrip(t, quads[:count], b.Position, end, count)
			quads = quads[count:]
		}
		if len(quads) != 0 {
			t.Fatalf("tick %d leaked %d quads", tick, len(quads))
		}
	}
	h.Step(.25, matrix.Vec3{})
	if !h.Finished() || len(h.RenderSprites(0)) != 0 {
		t.Fatal("stopped trail did not drain")
	}
}

func TestStripValidation(t *testing.T) {
	for _, bad := range []func(*Appearance){
		func(a *Appearance) { a.Shape = "glow" },
		func(a *Appearance) { a.Shape = "ribbon" },
		func(a *Appearance) { a.Segments = -1 },
		func(a *Appearance) { a.Segments = 257 },
		func(a *Appearance) { a.Target = matrix.Vec3{} },
		func(a *Appearance) { a.Target[0] = matrix.NaN() },
		func(a *Appearance) { a.Coil = .3 },
		func(a *Appearance) { a.Turns = -1 },
		func(a *Appearance) { a.Coil, a.Turns = .1, 129 },
		func(a *Appearance) { a.Coil, a.Turns, a.Segments = .1, 3, 1 },
	} {
		e := stripFixture("beam")
		bad(&e.Layers[0].Appearance)
		if _, err := Compile(e); err == nil {
			t.Fatalf("accepted %+v", e.Layers[0].Appearance)
		}
	}
	e := stripFixture("ribbon")
	e.Layers[0].Capacity = MaxParticles / 16
	if p := mustCompile(t, e); p.RenderCapacity() != MaxParticles {
		t.Fatal("default ribbon history should be 16 segments")
	}
	e.Layers = append(e.Layers, fixture().Layers[0].Clone("Glow"))
	if _, err := Compile(e); err == nil {
		t.Fatal("expanded strips exceeded effect budget")
	}
}

func TestStripPoolNoAllocs(t *testing.T) {
	e := stripFixture("beam")
	e.Layers[0].Appearance.Coil, e.Layers[0].Appearance.Turns = .15, 2
	r := stripFixture("ribbon").Layers[0].Clone("Trail")
	r.Velocity = matrix.Vec3Up()
	e.Layers = append(e.Layers, r)
	pool := mustCompile(t, e).NewPool(1)
	if n := testing.AllocsPerRun(20, func() {
		h, _ := pool.Acquire()
		for range 2 {
			h.Restart()
			for range 61 {
				h.SetTarget(matrix.Vec3{3, 0, 0})
				h.Step(Tick, matrix.Vec3{})
				h.RenderSprites(0)
				h.RenderSprites(1)
			}
		}
		h.Release()
	}); n != 0 {
		t.Fatalf("got %v allocations", n)
	}
}

func TestStripReservationsAreIndependent(t *testing.T) {
	e := NewEffect("Pool", Beam("Core"), Ribbon("Trail"), Sparks("Sparks"))
	e.Layers[0].Appearance.Segments = 5
	p := mustCompile(t, e)
	pool := p.NewPool(3)
	a, _ := pool.Acquire()
	b, _ := pool.Acquire()
	for range 25 {
		a.Step(Tick, matrix.Vec3{})
	}
	var before [3][]Sprite
	n := 0
	for i := range p.Layers() {
		q := a.RenderSprites(i)
		if len(q) == 0 {
			t.Fatal("expected visible layer", i)
		}
		n += cap(q)
		before[i] = slices.Clone(q)
	}
	if n != p.RenderCapacity() {
		t.Fatalf("got %d reserved quads, expected %d", n, p.RenderCapacity())
	}
	b.SetTarget(matrix.Vec3{4, 5, -6})
	for range 25 {
		b.Step(Tick, matrix.Vec3{7, 2, -1})
	}
	for i := range p.Layers() {
		q := b.RenderSprites(i)
		orig := a.RenderSprites(i)
		if &q[0] == &orig[0] || !slices.Equal(orig, before[i]) {
			t.Fatal("players share storage", i)
		}
	}
}
