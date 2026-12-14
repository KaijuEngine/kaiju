package vfx

import (
	"slices"
	"strings"
	"testing"

	"kaijuengine.com/matrix"
)

func fixture() Effect {
	return Effect{Version: Version, Name: "Test", Seed: 123, Layers: []Layer{{
		Name: "Ash", Capacity: 60, Rate: 60, Lifetime: matrix.Vec2{1, 1}, Velocity: matrix.Vec3Up(), WindResponse: 1,
		Appearance: Appearance{Shape: "glow", Size: []matrix.Float{1, 2}, Color: []string{"#ffffff", "#000000"}, Opacity: []matrix.Float{1, 0}},
	}}}
}

func mustCompile(t testing.TB, e Effect) *Plan {
	t.Helper()
	plan, err := Compile(e)
	if err != nil {
		t.Fatal(err)
	}
	return plan
}

func TestRejectInvalidAssets(t *testing.T) {
	for _, data := range []string{"[]", "null", string(campfire) + "{}", strings.Replace(string(campfire), "windResponse", "windRespons", 1)} {
		if _, err := Parse([]byte(data)); err == nil {
			t.Error("accepted malformed input")
		}
	}
	for _, bad := range []func(*Effect){
		func(e *Effect) { e.Version++ },
		func(e *Effect) { e.Layers = append(e.Layers, e.Layers[0]) },
		func(e *Effect) { e.Layers[0].Capacity = MaxParticles + 1 },
		func(e *Effect) { e.Layers[0].Lifetime = matrix.Vec2{3, 1} },
		func(e *Effect) { e.Layers[0].Rate = matrix.NaN() },
		func(e *Effect) { e.Layers[0].Spread[0] = -1 },
		func(e *Effect) { e.Layers[0].Appearance.Color[1] = "#ZZabcd" },
		func(e *Effect) { e.Layers[0].Appearance.Size = nil },
		func(e *Effect) { e.Layers[0].Appearance.Texture = "../ash.png" },
		func(e *Effect) { e.Layers[0].Appearance.Shape = "unknown" },
	} {
		e := fixture()
		bad(&e)
		if _, err := Compile(e); err == nil {
			t.Errorf("accepted %+v", e)
		}
	}
}

func TestWorldMotionAndBaking(t *testing.T) {
	e := fixture()
	p := mustCompile(t, e)
	e.Layers[0].Appearance.Size[0] = 100
	h, _ := p.NewPool(1).Acquire()
	origin := matrix.Vec3{1, 2, 3}
	h.Step(Tick, origin)
	if b := h.Sprites(0)[0]; b.Position != origin || b.Width != 1 || b.Color != matrix.ColorWhite() {
		t.Fatal(b)
	}
	h.SetWind(matrix.Vec3{2, 0, 0})
	for range 30 {
		h.Step(Tick, matrix.Vec3Zero())
	}
	b := h.Sprites(0)[0]
	if b.Position.Subtract(matrix.Vec3{1.25, 2.5, 3}).Length() > .0001 || matrix.Abs(b.Width-1.5) > .01 || matrix.Abs(b.Color.A()-.5) > .01 {
		t.Fatal(b)
	}
	for range 120 {
		h.Step(Tick, origin)
	}
	if len(h.Sprites(0)) != 60 || h.Dropped(0) != 0 {
		t.Fatal("birth/death imbalance")
	}
}

func TestBoundedPool(t *testing.T) {
	e := fixture()
	e.Layers[0].Capacity = 2
	pool := mustCompile(t, e).NewPool(1)
	a, ok := pool.Acquire()
	if !ok {
		t.Fatal("empty pool")
	}
	if _, ok = pool.Acquire(); ok {
		t.Fatal("overcommit")
	}
	a.Step(100, matrix.Vec3Zero())
	if len(a.Sprites(0)) != 2 || a.Dropped(0) != 13 {
		t.Fatal(a.Dropped(0))
	}
	a.Release()
	b, _ := pool.Acquire()
	a.Step(Tick, matrix.Vec3Zero())
	a.Release()
	if !b.Valid() || a.Valid() || len(b.Sprites(0)) != 0 || b.Dropped(0) != 0 {
		t.Fatal("stale lease or dirty player")
	}
	if _, ok = pool.Acquire(); ok {
		t.Fatal("double free")
	}
}

func TestCampfireReplay(t *testing.T) {
	p, err := Campfire()
	if err != nil {
		t.Fatal(err)
	}
	pool := p.NewPool(2)
	a, _ := pool.Acquire()
	b, _ := pool.Acquire()
	for range 180 {
		a.Step(Tick, matrix.Vec3Zero())
	}
	for range 2 {
		b.Restart()
		for range 90 {
			b.Step(2*Tick, matrix.Vec3Zero())
		}
		for i := range p.Layers() {
			if len(a.Sprites(i)) == 0 || a.Dropped(i) != 0 || !slices.Equal(a.Sprites(i), b.Sprites(i)) {
				t.Fatal(p.LayerName(i))
			}
		}
	}
}

func TestZeroAllocs(t *testing.T) {
	p, err := Campfire()
	if err != nil {
		t.Fatal(err)
	}
	pool := p.NewPool(1)
	if n := testing.AllocsPerRun(50, func() {
		h, _ := pool.Acquire()
		h.SetWind(matrix.Vec3Right())
		for range 300 {
			h.Step(Tick, matrix.Vec3Zero())
		}
		h.Restart()
		h.Release()
	}); n != 0 {
		t.Fatalf("%v allocations per cycle", n)
	}
}

func BenchmarkCampfire(b *testing.B) {
	p, err := Campfire()
	if err != nil {
		b.Fatal(err)
	}
	h, _ := p.NewPool(1).Acquire()
	for range 300 {
		h.Step(Tick, matrix.Vec3Zero())
	}
	b.ReportAllocs()
	for b.Loop() {
		h.Step(Tick, matrix.Vec3Zero())
	}
}

func BenchmarkLive100K(b *testing.B) { benchmarkLive(b, 100000) }
func BenchmarkLive1M(b *testing.B)   { benchmarkLive(b, 1000000) }

func benchmarkLive(b *testing.B, count int) {
	e := fixture()
	l := &e.Layers[0]
	l.Capacity, l.Rate = count, matrix.Float(count)
	p := mustCompile(b, e)
	h, _ := p.NewPool(1).Acquire()
	for range 60 {
		h.Step(Tick, matrix.Vec3Zero())
	}
	if len(h.Sprites(0)) != count {
		b.Fatal("wrong population")
	}
	b.ReportAllocs()
	for b.Loop() {
		h.Step(Tick, matrix.Vec3Zero())
	}
	if len(h.Sprites(0)) != count || h.Dropped(0) != 0 {
		b.Fatal("birth/death imbalance")
	}
}
