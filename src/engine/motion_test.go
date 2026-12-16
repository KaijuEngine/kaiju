package engine

import (
	"testing"

	"kaijuengine.com/engine/systems/tweening"
	"kaijuengine.com/matrix"
)

func motionScene() (*Host, *Entity) {
	h := NewHost("motion", nil, nil)
	return h, NewEntity(h.WorkGroup())
}

func TestMotionSequenceAndCallbacks(t *testing.T) {
	h, e := motionScene()
	end := matrix.Vec3{8, 0, 0}
	calls := 0
	p := h.Animate(e, MoveTo(end, 1).Ease(tweening.EasingOutCubic), Delay(.25), RotateTo(matrix.Vec3{0, 360, 0}, 1)).OnComplete(func() {
		calls++
		h.Animate(e, ScaleTo(matrix.Vec3{2, 3, 4}, .5))
	})
	h.updateSimulation(.5)
	if x := e.Transform.Position()[0]; matrix.Abs(x-7) > .0001 {
		t.Fatal(x)
	}
	p.Pause()
	h.updateSimulation(1)
	if p.Playing() || e.Transform.Position()[0] != 7 {
		t.Fatal("advanced while paused")
	}
	p.Resume()
	e.Deactivate()
	h.updateSimulation(1)
	if e.Transform.Position()[0] != 7 {
		t.Fatal("advanced inactive entity")
	}
	e.Activate()
	h.updateSimulation(1.25)
	if e.Transform.Position() != end || e.Transform.Rotation()[1] != 180 {
		t.Fatal("lost time at step boundary", e.Transform.Rotation())
	}
	h.updateSimulation(.5)
	if calls != 1 || p.Playing() || e.Transform.Scale() != matrix.Vec3One() {
		t.Fatal("bad completion or callback motion advanced too soon")
	}
	h.updateSimulation(.5)
	if calls != 1 || e.Transform.Scale() != (matrix.Vec3{2, 3, 4}) {
		t.Fatal("callback sequence failed")
	}
}

func TestMotionLoopAndCancel(t *testing.T) {
	h, e := motionScene()
	p := h.Animate(e, Bob(2, 1)).Loop().OnComplete(func() { t.Error("cancel completed") })
	q := h.Animate(e, Pulse(3, .5)).Loop()
	h.updateSimulation(20.25)
	if matrix.Abs(e.Transform.Position()[1]-2) > .001 || e.Transform.Scale()[0] != 3 {
		t.Fatal("wrong phase", e.Transform.Position(), e.Transform.Scale())
	}
	p.Cancel()
	p.Cancel()
	h.updateSimulation(.25)
	if e.Transform.Position()[1] != 2 || e.Transform.Scale() != matrix.Vec3One() {
		t.Fatal("loop reset another animation's channel")
	}
	h.DestroyEntity(e)
	h.updateSimulation(.1)
	h.updateSimulation(.1)
	if q.Playing() || len(h.animations) != 0 {
		t.Fatal("destroyed target retained")
	}
}

func TestMotionShakeAndTurn(t *testing.T) {
	h, e := motionScene()
	h.Animate(e, Shake(.5, 1), LookAt(matrix.Vec3{1, 0, 0}, 1))
	h.updateSimulation(.125)
	if e.Transform.Position() == matrix.Vec3Zero() {
		t.Error("expected displacement")
	}
	h.updateSimulation(1.875)
	if e.Transform.Position() != matrix.Vec3Zero() {
		t.Fatal("shake drift")
	}
	if f := e.Transform.Forward(); f[0] < .99 {
		t.Fatal("wrong direction", f, e.Transform.Rotation())
	}
}

func TestMotionClipAndInstant(t *testing.T) {
	h, e := motionScene()
	z, one := matrix.Vec3Zero(), matrix.Vec3One()
	clip := tweening.TransformClip{Name: "jump", Speed: 2, Mode: "once", Keyframes: []tweening.TransformKey{
		{Position: &z, Scale: &one, Rotation: &z, Interpolation: "linear"},
		{Time: 2, Position: &one, Interpolation: "linear"},
	}}
	if _, err := ClipMotion(tweening.TransformClip{}); err == nil {
		t.Fatal("invalid clip accepted")
	}
	m, err := ClipMotion(clip)
	if err != nil {
		t.Fatal(err)
	}
	h.Animate(e, m)
	h.updateSimulation(.5)
	if e.Transform.Position() != one.Scale(.5) {
		t.Fatal(e.Transform.Position())
	}
	h.updateSimulation(.5)
	p := h.Animate(e, MoveTo(z, 0), Delay(-1)).Loop()
	h.updateSimulation(1)
	if p.Playing() || e.Transform.Position() != z {
		t.Fatal("instant loop")
	}
}

func TestMotionSteadyState(t *testing.T) {
	h, e := motionScene()
	h.Animate(e, Bob(1, .25), Shake(.2, .25), Pulse(1.5, .5)).Loop()
	if n := testing.AllocsPerRun(100, func() { runAnimationUpdates(&h.animations, .1) }); n != 0 {
		t.Fatalf("%v allocations per update", n)
	}
}
