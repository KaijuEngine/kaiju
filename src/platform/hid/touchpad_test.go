package hid

import (
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func TestGestureFrames(t *testing.T) {
	var p Touchpad
	if p.Pinch() != 1 || p.Pan() != (matrix.Vec2{}) {
		t.Fatal("non-neutral initial sample")
	}
	for _, s := range []matrix.Float{0, -1, matrix.Inf(1), matrix.NaN()} {
		if p.Push(GestureEvent{Fields: GesturePinch, Scale: s}, matrix.Vec2{}) {
			t.Fatal("accepted invalid scale", s)
		}
	}
	g := GestureEvent{ID: 8, Phase: GestureBegin, Fields: GesturePan | GesturePinch | GestureRotate, Pan: matrix.Vec2{5, -4}, Scale: 1.25, Rotation: .5}
	p.Push(g, matrix.Vec2{0, 1})
	g.Scale = .8
	g.Phase = GestureUpdate
	p.Push(g, matrix.Vec2{0, .5})
	m := Mouse{ScrollY: 3.5}
	if !slices.Equal(slices.Collect(p.Events()), slices.Collect(p.Events())) || p.Pinch() != 1 || p.Pan() != (matrix.Vec2{10, -8}) || p.Rotation() != 1 || p.Wheel(&m)[1] != 2 {
		t.Fatal("bad composite gesture", p)
	}
	p.EndUpdate()
	if p.Pinch() != 1 || p.Pan() != (matrix.Vec2{}) || p.Rotation() != 0 || len(slices.Collect(p.Events())) != 0 {
		t.Fatal("replayed input")
	}
	p.Reset()
	events := slices.Collect(p.Events())
	if len(events) != 1 || events[0].ID != 8 || events[0].Phase != GestureCancel {
		t.Fatal(events)
	}
}

func TestTouchpadActions(t *testing.T) {
	cfg, err := ParseActionConfig([]byte(`[{"name":"zoom","bindings":[{"gesture":"pinch","scale":2}]},{"name":"move","bindings":[{"gesture":"pan_x","momentum":true}]},{"name":"next","bindings":[{"gesture":"swipe_right"}]}]`))
	if err != nil {
		t.Fatal(err)
	}
	m, err := NewActionMap(cfg)
	if err != nil {
		t.Fatal(err)
	}
	var p Touchpad
	push := func(e GestureEvent) { p.Push(e, matrix.Vec2{}) }
	push(GestureEvent{Fields: GesturePinch, Scale: 1.1})
	push(GestureEvent{Fields: GesturePan | GesturePinch, Pan: matrix.Vec2{300, 0}, Scale: 2, Momentum: true})
	push(GestureEvent{Fields: GestureSwipe, Swipe: matrix.Vec2{1, .1}})
	m.UpdateWithTouchpad(nil, nil, &p, .016)
	if matrix.Abs(m.Value("zoom")-.275007) < .0001 && m.Pressed("zoom") && m.Value("move") == 1 && m.Pressed("next") && m.Released("next") && p.Pinch() == 2.2 {
		p.EndUpdate()
		m.UpdateWithTouchpad(nil, nil, &p, .016)
		if !m.Released("zoom") || m.Pressed("next") {
			t.Fatal("bad idle edges")
		}
	} else {
		t.Fatal(m.State("zoom"), m.State("move"), m.State("next"), p.Pinch())
	}
	for _, b := range []Binding{{Gesture: "invalid"}, {Key: "a", Gesture: "rotate"}, {Gesture: "rotate", Device: 1}, {Gesture: "pinch", Deadzone: .1}, {Gesture: "swipe_up", Momentum: true}, {Axis: "left_x", Momentum: true}} {
		if _, err := b.compile(); err == nil {
			t.Errorf("accepted %+v", b)
		}
	}
}
