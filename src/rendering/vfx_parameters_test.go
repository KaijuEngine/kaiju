package rendering

import (
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/vfx"
)

func TestVFXPackParameters(t *testing.T) {
	l := vfx.Layer{
		Name: "Field", Capacity: 60, Rate: 60, Lifetime: matrix.Vec2{1, 1},
		Appearance: vfx.Appearance{Shape: "spark", Size: []matrix.Float{3}, Color: []string{"#ffffff"}},
		Bindings: []vfx.Binding{
			{Parameter: "gain", Target: "size"}, {Parameter: "gain", Target: "rate"},
			{Parameter: "tint", Target: "color"}, {Parameter: "point", Target: "offset"},
		},
	}
	e := vfx.NewEffect("Control", l, l.Clone("Drift"))
	e.Layers[1].Bindings = append(e.Layers[1].Bindings, vfx.Binding{Parameter: "point", Target: "acceleration"})
	e.Parameters = []vfx.Parameter{
		{Name: "gain", Type: "float", Default: 1, Max: 2},
		{Name: "tint", Type: "color", Color: matrix.ColorWhite()},
		{Name: "point", Type: "vector"},
	}
	plan, err := vfx.Compile(e)
	if err != nil {
		t.Fatal(err)
	}
	pool := plan.NewGPUPool(2, 1)
	a, _ := pool.Acquire()
	b, _ := pool.Acquire()
	a.SetFloat("gain", 2)
	a.SetColor("tint", matrix.Color{.25, .5, .75, 1})
	a.SetVector("point", matrix.Vec3{1, 2, 3})
	a.Step(vfx.Tick, matrix.Vec3{})
	b.Step(vfx.Tick, matrix.Vec3{})
	for i := range 2 {
		s := a.GPUStream(i)
		if s == nil || s.Plan.Analytical != (i == 0) {
			t.Fatalf("wrong backend for layer %d", i)
		}
		g := b.GPUStream(i)
		if g == nil || g.Live != 1 || g.Plan.Curve[0].Width != 3 || g.Plan.Curve[0].Color != matrix.ColorWhite() {
			t.Fatal("override leaked into another lease")
		}
	}
	s := a.GPUStream(1)
	snapshot := packVFX(make([]uint32, 0, vfxInputWords(s)), s, nil)
	a.ResetParameters()
	a.Step(vfx.Tick, matrix.Vec3{})
	if s.Plan.Curve[0].Width != 3 || s.Plan.Curve[0].Color != matrix.ColorWhite() {
		t.Fatal("override survived reset")
	}
	f := floatWord
	if snapshot[0] != 2 || snapshot[48] != f(.25) || snapshot[49] != f(.5) || snapshot[50] != f(.75) || snapshot[52] != f(6) {
		t.Fatalf("packed parameters changed after reset: count %d, style %v", snapshot[0], snapshot[48:54])
	}
	if tick := snapshot[vfxLayerWords:]; tick[0] != f(1) || tick[1] != f(2) || tick[2] != f(3) || tick[4] != f(1) || tick[5] != f(2) || tick[6] != f(3) {
		t.Fatalf("lost origin or acceleration in packed history %v", tick)
	}
	a.SetFloat("gain", 2)
	a.Step(vfx.Tick, matrix.Vec3{})
	a.Release()
	c, ok := pool.Acquire()
	if !ok || c.GPUStream(1).Plan.Curve[0].Width != 3 {
		t.Fatal("previous lease's GPU style visible before first tick")
	}
}
