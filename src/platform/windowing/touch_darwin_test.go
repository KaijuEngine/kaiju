//go:build darwin && !ios

package windowing

import (
	"testing"

	"kaijuengine.com/platform/hid"
)

func TestAppKitDirectContact(t *testing.T) {
	w := NewHeadless(800, 600)
	for _, phase := range []hid.TouchAction{hid.TouchActionDown, hid.TouchActionMove, hid.TouchActionUp} {
		e := cocoaContact(37, phase, 120.5, 475, 600)
		w.directTouch(e.touchID, e.touchPhase, e.dx, e.dy)
		w.Poll()
		p := w.Touch.Pointer(0)
		if p.Id != 37 || p.SX != 120.5 || p.SY != 125 || p.Y != 475 {
			t.Fatal(p)
		}
		w.EndUpdate()
	}
	if len(w.Touch.Pointers) != 0 {
		t.Fatal("unreleased touch")
	}
}
