package vfx

import (
	"testing"

	"kaijuengine.com/matrix"
)

func TestLocalDistanceAndVelocityUnderScale(t *testing.T) {
	e := fixture()
	l := &e.Layers[0]
	l.Space, l.Rate, l.RatePerUnit = "local", 0, 2
	l.Velocity, l.InheritVelocity = matrix.Vec3{}, 1
	h, _ := mustCompile(t, e).NewPool(1).Acquire()
	pose := matrix.Mat4Identity()
	pose.Scale(matrix.Vec3{2, 3, 1})
	moved := pose
	moved.SetTranslation(matrix.Vec3{1, 0, 0})
	if n := testing.AllocsPerRun(100, func() {
		h.Restart()
		h.StepTransform(Tick, pose)
		h.StepTransform(Tick, moved)
	}); n != 0 {
		t.Fatalf("scaled distance emission allocated %g times", n)
	}
	// Both the spacing and inherited velocity are measured in world units.
	got := h.Sprites(0)
	if len(got) != 2 {
		t.Fatalf("got %d births over one world unit, want 2", len(got))
	}
	for i, b := range got {
		want := matrix.Vec3{matrix.Float(i+1) * .5, 0, 0}
		if !matrix.Vec3Approx(b.Position, want) || !matrix.Vec3Approx(b.Velocity, matrix.Vec3{60, 0, 0}) {
			t.Fatalf("birth %d at %v moving %v, want %v moving one world unit per tick", i, b.Position, b.Velocity, want)
		}
	}
}

func TestLocalRibbonOffsetAppliedOnce(t *testing.T) {
	e := stripFixture("ribbon")
	l := &e.Layers[0]
	l.Space, l.Velocity = "local", matrix.Vec3{0, 60, 0}
	h, _ := mustCompile(t, e).NewPool(1).Acquire()
	h.StepTransform(Tick, matrix.Mat4Identity())
	// Transform the whole trail, including the sample from the previous tick.
	pose := matrix.Mat4Identity()
	pose.Scale(matrix.Vec3{2, 3, 1})
	pose.SetTranslation(matrix.Vec3{1, 0, 0})
	h.StepTransform(Tick, pose)
	checkStrip(t, h.RenderSprites(0), matrix.Vec3{3, 3, 0}, matrix.Vec3{3, 0, 0}, 1)
}

func TestBeamEndCatchUpVelocity(t *testing.T) {
	e := stripFixture("beam")
	e.Layers[0].Aim = "tip"
	impact := fixture().Layers[0]
	impact.Name, impact.Attach = "Impact", "end:"+e.Layers[0].Name
	impact.Velocity, impact.InheritVelocity = matrix.Vec3{}, 1
	e.Layers = append(e.Layers, impact)
	pool := mustCompile(t, e).NewPool(1)
	for _, target := range []string{"authored", "anchor", "override"} {
		t.Run(target, func(t *testing.T) {
			h, _ := pool.Acquire()
			defer h.Release()
			step := func(dt float64, x matrix.Float) {
				var source matrix.Vec3
				end := matrix.Vec3{x + 1, 4, 0}
				switch target {
				case "authored":
					source[0] = x
				case "anchor":
					pose := matrix.Mat4Identity()
					pose.SetTranslation(end)
					h.SetAnchor("tip", pose)
				case "override":
					h.SetTarget(end)
				}
				h.Step(dt, source)
			}
			step(Tick, 0)
			step(2*Tick, 2)
			// Interpolate an external endpoint once. The authored endpoint
			// already travels with the beam's interpolated frame.
			sprites := h.Sprites(1)
			if len(sprites) != 3 {
				t.Fatalf("got %d impact births, want 3", len(sprites))
			}
			for _, s := range sprites[1:] {
				if s.Velocity != (matrix.Vec3{60, 0, 0}) {
					t.Fatalf("expected one unit of travel per tick, got velocity %v", s.Velocity)
				}
			}
		})
	}
}
