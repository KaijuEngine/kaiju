package windowing

import (
	"testing"
	"time"

	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
)

func TestNavigationCapture(t *testing.T) {
	var w Window
	n := &w.Navigation
	n.Mode = func() ScrollMode { return ScrollAutomatic }
	now := time.Now()
	gesture := hid.GestureEvent{ID: 1, Phase: hid.GestureBegin, Fields: hid.GesturePan, Pan: matrix.Vec2{3, -5}, Modifiers: hid.GestureModifiers{Alt: true}}
	sample := func() {
		w.Touchpad.Push(gesture, matrix.Vec2{0, -1})
		w.Mouse.SetScroll(0, -1)
		n.prepare(&w, now)
		if w.Mouse.Scrolled() {
			t.Error("duplicated wheel")
		}
		w.Touchpad.EndUpdate()
		now = now.Add(16 * time.Millisecond)
	}
	sample()
	if g, ok := n.Take("panel", true); !ok || !g.Alt || g.Pan != gesture.Pan {
		t.Fatal(g)
	}
	gesture.Modifiers.Alt = false
	gesture.Phase = hid.GestureUpdate
	gesture.Momentum = true
	sample()
	if _, ok := n.Take("stage", true); ok {
		t.Fatal("inertia changed targets")
	}
	if g, ok := n.Take("panel", false); !ok || !g.Alt {
		t.Fatal("lost capture")
	}
	sample() // closed panel
	sample()
	if _, ok := n.Take("stage", true); ok {
		t.Fatal("inertia leaked after removal")
	}
	gesture.Phase = hid.GestureBegin
	gesture.Momentum = false
	sample()
	if g, ok := n.Take("stage", true); !ok || g.Alt {
		t.Fatal("new target blocked")
	}
}

func TestAmbiguousScroll(t *testing.T) {
	for _, prefer := range []bool{false, true} {
		var w Window
		w.Navigation.Mode = func() ScrollMode {
			if prefer {
				return PreferTouchpad
			}
			return ScrollAutomatic
		}
		w.Mouse.SetScroll(0, 1)
		w.PrepareNavigation()
		g, ok := w.Navigation.Take("canvas", true)
		if ok != prefer || w.Mouse.Scrolled() == prefer || prefer && g.Pan[1] != 40 {
			t.Fatal(prefer, g, ok)
		}
	}
}

func TestPreciseScrollPreference(t *testing.T) {
	for _, mode := range []ScrollMode{ScrollAutomatic, PreferMouse, PreferTouchpad} {
		var w Window
		w.Navigation.Mode = func() ScrollMode { return mode }
		w.Mouse.SetScroll(0, 2)
		w.Touchpad.Push(hid.GestureEvent{Source: hid.SourceUnknown, Fields: hid.GesturePan, Pan: matrix.Vec2{0, 2}}, matrix.Vec2{0, 2})
		w.PrepareNavigation()
		if w.Navigation.Pending() != (mode != PreferMouse) || w.Mouse.Scrolled() != (mode == PreferMouse) {
			t.Fatal("ambiguous precise scroll", mode)
		}
		if w.Touchpad.Pan()[1] != 2 {
			t.Fatal("editor preference changed gesture snapshot")
		}
	}
}
