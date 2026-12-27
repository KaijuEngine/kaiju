package win32

import (
	"runtime"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
)

func TestNativeTouchpadViewport(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	s, err := New("Touchpad", 320, 240, 10, 10)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Destroy()
	s.initPad()
	if s.pad.viewport == 0 {
		t.Skip("Direct Manipulation unavailable")
	}
	if !s.resizePad() || s.contact(0) {
		t.Fatal("viewport must resize and reject invalid pointer IDs")
	}
	s.closePad()
	if s.pad.manager != 0 || s.pad.apartment {
		t.Fatal("native state survived teardown")
	}
}

func TestTransformDelta(t *testing.T) {
	d := manipulation{anchor: point{100, 150}, last: [6]float32{1, 0, 0, 1, 0, 0}}
	e := d.delta([6]float32{2, 0, 0, 2, -100, -150})
	if e.Scale != 2 || e.Fields&hid.GesturePan != 0 {
		t.Fatal("pinch caused translation", e)
	}
	e = d.delta([6]float32{2, 0, 0, 2, -95, -159})
	if e.Pan != (matrix.Vec2{5, -9}) || e.Scale != 1 {
		t.Fatal(e)
	}
}
