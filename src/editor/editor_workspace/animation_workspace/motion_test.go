package animation_workspace

import (
	"math"
	"slices"
	"testing"

	"kaijuengine.com/editor/authoring/animationdoc"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/systems/animation"
	"kaijuengine.com/matrix"
)

func TestMotionArcUsesAncestorsAndEnabledKeys(t *testing.T) {
	channels := []animation.Track{
		{Property: "position", Axis: "x", Keys: []animation.Key{{Time: 0}, {Time: .31, Value: 3}, {Time: 1, Value: 4}}},
		{Target: "tip", Property: "rotation", Axis: "y", Keys: []animation.Key{{Time: .1}}},
		{Target: "tip", Property: "rotation", Axis: "x", Keys: []animation.Key{{Time: .7}}},
		{Target: "other", Property: "scale", Axis: "x", Keys: []animation.Key{{Time: .9}}},
	}
	model, err := animationdoc.NewDraft(animation.Clip{Name: "arc", Duration: 1, FPS: 60, Tracks: channels})
	if err != nil {
		t.Fatal(err)
	}
	if err := model.Apply(animationdoc.Op{Op: "state", Track: 1, State: animationdoc.State{Muted: true}}); err != nil {
		t.Fatal(err)
	}
	sample := func(at float64) matrix.Mat4 {
		world := matrix.Mat4Identity()
		world.Scale(matrix.Vec3{2, 2, 2})
		world.Translate(matrix.Vec3{matrix.Float(at * 4), 0, 0})
		return world
	}
	off := matrix.Vec3{0, 2, 0}
	arc := buildArc(model, map[string]bool{"": true, "tip": true}, off, sample)
	if !slices.Equal(arc.keys, []float64{0, .31, .7, 1}) {
		t.Fatalf("unexpected ghost times %v", arc.keys)
	}
	if arc.neighbors(.31) != [2]float64{0, .7} || arc.neighbors(.6) != [2]float64{.31, .7} || arc.neighbors(0) != [2]float64{-1, .31} {
		t.Fatal("incorrect neighboring poses")
	}
	tickCount := 0
	for _, p := range arc.samples {
		if p.world.Y() != 4 {
			t.Fatal("lost tracked local point")
		}
		if p.tick {
			tickCount++
		}
	}
	if tickCount != 25 {
		t.Fatalf("tick count %d", tickCount)
	}
	m := motionView{point: off, sample: sample}
	for _, at := range []float64{0, .5, 1} {
		if v := m.speed(at, 1, 60); math.Abs(float64(v)-4) > .001 {
			t.Fatalf("speed at %v: %v", at, v)
		}
	}
}

func TestMotionDragMatchesProjectedDisplacement(t *testing.T) {
	pos := matrix.Vec3{3, 4, 8}
	for _, cam := range []cameras.Camera{
		cameras.NewStandardCamera(960, 540, 960, 540, pos),
		cameras.NewStandardCameraOrthographic(960, 540, 24, 13.5, pos),
	} {
		cam.SetLookAt(matrix.Vec3Zero())
		frame := motionFrame{size: matrix.Vec2{960, 540}, view: cam.View(), projection: cam.Projection()}
		p := matrix.Vec3{.25, .4, .2}
		initial, ok := frame.project(p)
		if !ok {
			t.Fatal("invisible point")
		}
		d := frame.beginDrag(cam, p, 0)
		if !d.active {
			t.Fatal("drag did not start")
		}
		end, ok := frame.project(p.Add(d.right.Scale(27)).Add(d.up.Scale(18)))
		if !ok || end.Subtract(initial).Subtract(matrix.Vec2{27, 18}).Length() > .01 {
			t.Fatalf("orthographic %t projected %v", cam.IsOrthographic(), end.Subtract(initial))
		}
	}
}

func TestMotionDragKeysLocalPositionAtomically(t *testing.T) {
	w := keyTestWorkspace(t)
	var parent, child matrix.Transform
	parent.SetupRawTransform()
	child.SetupRawTransform()
	parent.SetLocalPosition(matrix.Vec3{4, 5, 6})
	parent.SetScale(matrix.Vec3{2, 3, 4})
	parent.SetRotation(matrix.Vec3{0, 25, 0})
	child.SetParent(&parent)
	child.SetLocalPosition(matrix.Vec3Zero())
	child.SetScale(matrix.Vec3One())
	initial := child.WorldPosition()
	delta := matrix.Vec3{3, 0, 1}
	target := Target{Slot: "handle"}
	for _, axis := range "xyz" {
		target.Fields = append(target.Fields, Field{Channel: animation.Track{Target: "handle", Property: "position", Axis: string(axis)}})
	}
	w.preview.motion.drag = motionDrag{active: true, moved: true, release: true, at: w.time, delta: delta}
	w.applyMotionDrag(target, &child)
	if w.preview.motion.drag.active || child.WorldPosition().Subtract(initial.Add(delta)).Length() > .001 {
		t.Fatalf("wrong target pose %v", child.WorldPosition())
	}
	if len(w.model.Clip().Tracks) != 2 {
		t.Fatalf("keyed unchanged axis: %#v", w.model.Clip().Tracks)
	}
	for i, f := range target.Fields {
		if math.Abs(w.sampledValue(f)-float64(child.LocalPosition()[i])) > .001 {
			t.Fatalf("bad local key on %v", f.Channel.Axis)
		}
	}
	if !w.model.Undo() || len(w.model.Clip().Tracks) > 0 {
		t.Fatal("a drag must undo together")
	}
}

func TestMotionPickCoincidentKeys(t *testing.T) {
	f := motionFrame{cursor: matrix.Vec2{10, 12}}
	for current, want := range map[float64]float64{0: .5, .5: 1, 1: 0} {
		var p motionPick
		for _, at := range []float64{0, .5, 1} {
			p.consider(f, f.cursor, at, current, 2, 7)
		}
		p.consider(f, f.cursor, .3, current, 1, 7)
		if p.at != want {
			t.Fatalf("current %v, picked %v", current, p.at)
		}
	}
}
