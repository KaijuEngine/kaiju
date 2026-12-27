package win32

import (
	"testing"

	"kaijuengine.com/platform/hid"
)

func TestTouchCaptureLoss(t *testing.T) {
	s := Window{touches: map[uint16]bool{42: true}}
	if s.touchMessage(wmPointerCaptureChanged, 1, 0) || !s.touchMessage(wmPointerCaptureChanged, 42, 0) || s.touchMessage(wmPointerUp, 42, 0) {
		t.Fatal("capture ownership")
	}
	if len(s.events) != 1 || s.events[0].ContactState != hid.TouchActionCancel || s.events[0].ContactID != 42 {
		t.Fatal(s.events)
	}
	if !touchMouseMessage(0xff515781) || touchMouseMessage(0xff515701) || touchMouseMessage(0) {
		t.Fatal("touch/pen/mouse classification")
	}
}
