//go:build darwin

package windowing

import (
	"testing"

	"kaijuengine.com/platform/hid"
)

func TestIOSFingerMotionAndPartialCancellation(t *testing.T) {
	w := NewHeadless(2388, 1668)
	var q iosInput
	q.push(motionPoint{id: 3, state: hid.StylusActionDown, x: .25, y: .75, pressure: 1})
	q.push(motionPoint{id: 4, state: hid.StylusActionDown})
	q.push(motionPoint{id: 3, state: hid.StylusActionMove, x: .5, y: .25, pressure: 1})
	q.drain(w)
	if !w.Touch.Pressed() || len(w.Touch.Pointers) != 2 {
		t.Fatal("lost press")
	}
	p := w.Touch.Pointer(0)
	if p.SX != 597 || p.SY != 1251 || p.Y != 417 || p.Pressure != 1 {
		t.Fatalf("bad drawable conversion: %+v", p)
	}
	w.EndUpdate()
	q.push(motionPoint{id: 4, cancelContact: true})
	q.drain(w)
	if !w.Touch.Moved() || !w.Touch.Held() || p.X != 1194 || p.SY != 417 || w.Touch.Pointer(1).State != hid.TouchActionCancel {
		t.Fatal("bad move or contact cancellation")
	}
	w.EndUpdate()
	if len(w.Touch.Pointers) != 1 || w.Touch.Pointer(0) != p || w.Touch.Moved() {
		t.Fatal("cancel removed unrelated contact or move persisted")
	}
	q.push(motionPoint{id: 3, state: hid.StylusActionUp, x: .5, y: .25})
	q.drain(w)
	if !w.Touch.Released() || p.Pressure != 0 {
		t.Fatal("bad release")
	}
	w.EndUpdate()
	if len(w.Touch.Pointers) != 0 {
		t.Fatal("touch stuck")
	}
}

func TestIOSPencilPressureHoverAndPalm(t *testing.T) {
	w := NewHeadless(800, 600)
	var q iosInput
	q.push(motionPoint{pen: true, state: hid.StylusActionHoverEnter, x: .25, y: .5, distance: .3})
	q.drain(w)
	if w.Stylus.Distance != .3 || w.Stylus.Pressed() || w.Stylus.X != 200 {
		t.Fatal("hover became contact or lost distance")
	}
	w.EndUpdate()
	q.push(motionPoint{pen: true, state: hid.StylusActionDown, pressure: .1})
	q.push(motionPoint{id: 8, state: hid.StylusActionDown})
	q.push(motionPoint{id: 8, cancelContact: true})
	q.drain(w)
	if !w.Stylus.Pressed() || len(w.Touch.Pointers) > 0 || w.Stylus.Cancelled {
		t.Fatal("palm interrupted pencil")
	}
	w.EndUpdate()
	q.push(motionPoint{pen: true, state: hid.StylusActionMove, pressure: .3})
	q.push(motionPoint{pen: true, state: hid.StylusActionMove, x: .5, y: .25, pressure: .75})
	q.drain(w)
	w.Cursor.Poll()
	if !w.Stylus.Moved() || w.Stylus.Pressure != .75 || w.Cursor.ScreenPosition().X() != 400 || w.Stylus.Y != 450 {
		t.Fatalf("bad pencil motion %+v", w.Stylus)
	}
	w.EndUpdate()
	q.push(motionPoint{pen: true, state: hid.StylusActionUp})
	q.cancel()
	q.drain(w)
	if !w.Stylus.Cancelled || w.Stylus.Released() || w.Stylus.Pressure != 0 {
		t.Fatal("app suspension produced a release")
	}
}

func TestIOSRapidPencilTapAndReset(t *testing.T) {
	w := NewHeadless(640, 480)
	var q iosInput
	for _, cancel := range []bool{false, true} {
		q.push(motionPoint{pen: true, state: hid.StylusActionDown})
		q.push(motionPoint{pen: true, state: hid.StylusActionUp})
		q.drain(w)
		if !w.Stylus.Pressed() {
			t.Fatal("batched tap lost press")
		}
		w.EndUpdate()
		if cancel {
			q.cancel()
		}
		q.drain(w)
		if w.Stylus.Cancelled != cancel || w.Stylus.Released() == cancel {
			t.Fatal("wrong deferred tap edge")
		}
		w.EndUpdate()
	}
}
