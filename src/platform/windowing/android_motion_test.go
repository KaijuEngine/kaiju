package windowing

import (
	"testing"

	"kaijuengine.com/platform/hid"
)

func motionWindow() *Window {
	w := &Window{Touch: hid.NewTouch(), Stylus: hid.NewStylus()}
	w.Cursor = hid.NewCursor(&w.Mouse, &w.Touch, &w.Stylus)
	return w
}

func TestAndroidFingerIDsAndRapidTap(t *testing.T) {
	w := motionWindow()
	m := androidMotion{queue: []motionPoint{
		{id: 7, state: hid.StylusActionDown, x: 15},
		{id: 2, state: hid.StylusActionDown, x: 55},
		{id: 7, state: hid.StylusActionUp, x: 25},
		{id: 2, state: hid.StylusActionMove, x: 65},
	}}
	m.flush(w)
	if len(w.Touch.Pointers) != 2 || !w.Touch.Pressed() || w.Touch.Pointer(0).X != 15 {
		t.Fatal("pointer down lost when events were batched")
	}
	w.Touch.EndUpdate()
	m.flush(w)
	w.Touch.EndUpdate()
	if len(w.Touch.Pointers) != 1 || w.Touch.Pointer(0).Id != 2 || w.Touch.Pointer(0).X != 65 || w.Touch.Pressed() {
		t.Fatal("lifting first finger incorrectly reassigned remaining pointer")
	}
	m.queue = []motionPoint{{id: 2, state: hid.StylusActionUp}, {id: 2, state: hid.StylusActionDown}, {id: 2, state: hid.StylusActionUp}}
	for _, want := range []int{hid.TouchActionUp, hid.TouchActionDown, hid.TouchActionUp} {
		m.flush(w)
		if len(w.Touch.Pointers) != 1 || w.Touch.Pointer(0).State != want {
			t.Fatalf("lost edge %d", want)
		}
		w.Touch.EndUpdate()
	}
}

func TestAndroidPenAndPalm(t *testing.T) {
	w := motionWindow()
	m := androidMotion{queue: []motionPoint{
		{id: 1, state: hid.StylusActionDown},
		{id: 9, state: hid.StylusActionDown, pen: true, eraser: true, x: 41},
		{id: 1, state: hid.StylusActionMove, x: 200},
		{id: 9, state: hid.StylusActionMove, pen: true, pressure: 0.75, x: 44},
		{id: 9, state: hid.StylusActionUp, pen: true, x: 48},
		{id: 1, state: hid.StylusActionMove, x: 222},
	}}
	m.flush(w)
	if !w.Touch.Cancelled() {
		t.Fatal("palm retained on pen takeover")
	}
	w.Touch.EndUpdate()
	m.flush(w)
	if !w.Stylus.Pressed() || w.Stylus.X != 41 || !w.Stylus.Eraser || len(w.Touch.Pointers) != 0 {
		t.Fatal("wrong pen start")
	}
	w.Stylus.EndUpdate()
	m.flush(w)
	if !w.Stylus.Released() || w.Stylus.X != 48 || !w.Stylus.Eraser {
		t.Fatal("lost pen release")
	}
	w.Stylus.EndUpdate()
	m.flush(w)
	if len(w.Touch.Pointers) != 0 || len(m.queue) > 0 {
		t.Fatal("palm resumed as new touch")
	}
	m.queue = []motionPoint{
		{pen: true, state: hid.StylusActionDown},
		{rejectTouch: true},
		{pen: true, state: hid.StylusActionMove, pressure: 0.75},
	}
	m.flush(w)
	w.Stylus.EndUpdate()
	m.flush(w)
	if !w.Stylus.Held() || w.Stylus.Pressure != 0.75 || w.Stylus.Eraser || w.Stylus.Cancelled {
		t.Fatal("rejected palm interrupted fresh pen stroke")
	}
	m.queue = []motionPoint{{state: hid.StylusActionNone}}
	m.flush(w)
	if w.Stylus.IsActive() || !w.Stylus.Cancelled {
		t.Fatal("pen stuck on cancellation")
	}
	w.Stylus.EndUpdate()
	m.flush(w)
	if w.Stylus.Cancelled {
		t.Fatal("cancellation leaked into next frame")
	}
}

func TestAndroidPenButtonAndCancellation(t *testing.T) {
	w := motionWindow()
	m := &w.androidMotion
	m.enqueue(motionPoint{pen: true, primary: true, state: hid.StylusActionDown})
	m.enqueue(motionPoint{pen: true, state: hid.StylusActionUp})
	m.flush(w)
	if !w.Stylus.PrimaryButton || w.Stylus.Eraser {
		t.Fatal("barrel button must be distinct from an eraser tool")
	}
	w.EndUpdate()
	m.flush(w)
	if !w.Stylus.PrimaryButton || !w.Stylus.Released() {
		t.Fatal("button did not stay latched")
	}
	w.EndUpdate()
	if w.Stylus.PrimaryButton {
		t.Fatal("button stayed latched after release")
	}
	m.enqueue(motionPoint{state: hid.StylusActionDown})
	m.flush(w)
	w.EndUpdate()
	m.enqueue(motionPoint{state: hid.StylusActionUp})
	m.cancel()
	m.flush(w)
	if !w.Touch.Cancelled() || w.Touch.Released() {
		t.Fatal("cancellation synthesized a tap")
	}
	w.EndUpdate()
	w.EnableScriptedInput()
	m.enqueue(motionPoint{state: hid.StylusActionDown})
	m.flush(w)
	if len(w.Touch.Pointers) != 0 || len(m.queue) != 0 {
		t.Fatal("native touch leaked into scripted input")
	}
}
