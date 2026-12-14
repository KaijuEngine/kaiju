package rendering

import (
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/vfx"
)

func TestVFXCollisionReadback(t *testing.T) {
	spv := vfxModule(t, "vfx_collision")
	layer := vfx.Layer{
		Name: "Drops", Capacity: 251, Rate: 2400, Lifetime: matrix.Vec2{.11, .11},
		Velocity: matrix.Vec3{1, -105, 0}, Acceleration: matrix.Vec3{0, -6},
		Motion:     []vfx.Motion{{Type: "drag", Strength: .5}},
		Appearance: vfx.Appearance{Shape: "spark", Color: []string{"#ff0080"}, Size: []matrix.Float{.1}},
	}
	// A single tick spans the entire sphere or box. Moving spawns also
	// exercise misses, sliding under gravity and recovery after culling.
	for _, c := range []vfx.Collision{
		{Shape: "plane", Response: "bounce", Restitution: .5, Friction: .1},
		{Shape: "plane", Response: "slide", Normal: matrix.Vec3{0, 1, .5}, Friction: .25},
		{Shape: "sphere", Response: "bounce", Center: matrix.Vec3{2}, Radius: .3, Restitution: .7},
		{Shape: "box", Response: "slide", Center: matrix.Vec3{2}, HalfExtents: matrix.Vec3{.5, .3, .5}},
	} {
		layer.Collision = c
		t.Run(c.Shape+"/"+c.Response, func(t *testing.T) { checkVFXDispatch(t, spv, layer) })
	}
}

func TestVFXCollisionCameraIsolation(t *testing.T) {
	for _, shape := range []string{"plane", "depth"} {
		l := vfx.Sparks("Drops")
		l.Collision = vfx.Collision{Shape: shape, Response: "slide"}
		l.Lifetime = matrix.Vec2{1, 1}
		l.Emission = vfx.Emission{Bursts: []vfx.Burst{{Count: 30}}}
		p, err := vfx.Compile(vfx.NewEffect("Contacts", l))
		if err != nil {
			t.Fatal(err)
		}
		h, _ := p.NewGPUPool(1, 1).Acquire()
		h.Step(vfx.Tick, matrix.Vec3{})
		b := &SpriteBatch{GPU: h.GPUStream(0)}
		g := NewDrawInstanceGroup(nil, b.Size(), nil)
		g.MaterialInstance = &Material{}
		g.AddInstance(b)
		a, z := newRenderViewFrame(newRenderView(RenderViewOptions{}, 1)), newRenderViewFrame(newRenderView(RenderViewOptions{}, 2))
		capture := func() {
			g.beginCaptureRound()
			g.CaptureDataForView(LightsForRender{}, a)
			g.CaptureDataForView(LightsForRender{}, z)
			g.endCaptureRound()
		}
		if n := testing.AllocsPerRun(100, capture); n != 0 {
			t.Fatalf("%s capture allocated %g times", shape, n)
		}
		x, y := g.viewStates[a.Key()].vfx, g.viewStates[z.Key()].vfx
		if (x.vfxStorage != y.vfxStorage) != (shape == "depth") {
			t.Fatalf("%s camera storage sharing policy", shape)
		}
	}
}
