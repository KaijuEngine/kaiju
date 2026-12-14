package effects

import (
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/vfx"
)

func TestPlaybackParameters(t *testing.T) {
	l := vfx.Layer{
		Name: "Pulse", Capacity: 1, Lifetime: matrix.Vec2{1, 1},
		Events:     []vfx.Event{{On: "trigger", Name: "release", Count: 1}},
		Appearance: vfx.Appearance{Shape: "glow", Color: []string{"#ffffff"}, Size: []matrix.Float{1}},
		Bindings:   []vfx.Binding{{Parameter: "power", Target: "emission"}, {Parameter: "tint", Target: "color"}, {Parameter: "point", Target: "offset"}},
	}
	e := vfx.NewEffect("Pulse", l)
	e.Parameters = []vfx.Parameter{
		{Name: "power", Type: "float", Default: 1, Max: 2},
		{Name: "tint", Type: "color", Color: matrix.ColorWhite()},
		{Name: "point", Type: "vector"},
	}
	plan, err := vfx.Compile(e)
	if err != nil {
		t.Fatal(err)
	}
	pool := reserveBindings(plan, 1, 0)
	defer pool.Close()
	if n := testing.AllocsPerRun(100, func() {
		b, ok := pool.Acquire()
		if !ok || !b.SetFloat("power", 2) || !b.SetColor("tint", matrix.ColorBlue()) || !b.SetVector("point", matrix.Vec3Right()) {
			t.Fatal("rejected controls")
		}
		b.Restart()
		if !b.Trigger("release") {
			t.Fatal("lost trigger")
		}
		b.Step(vfx.Tick, matrix.Vec3{})
		batch := &pool.slots[0].batches[0]
		if len(batch.Sprites) != 1 || batch.Sprites[0].Color != (matrix.Color{0, 0, 2, 1}) || batch.Sprites[0].Position != matrix.Vec3Right() {
			t.Fatalf("wrong rendering %+v", batch.Sprites)
		}
		b.ResetParameters()
		b.Step(vfx.Tick, matrix.Vec3{})
		if batch.Sprites[0].Color != matrix.ColorWhite() || batch.Sprites[0].Position != matrix.Vec3Right() {
			t.Fatal("reset must recolor existing sprites without respawning")
		}
		b.Close()
	}); n != 0 {
		t.Fatalf("allocated %g times", n)
	}
}
