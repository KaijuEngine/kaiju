//go:build linux && !android

package windowing

import (
	"slices"
	"testing"
)

func TestXIDirectTouch(t *testing.T) {
	if len(xiMasterEvents(1)) != 0 || !slices.Equal(xiMasterEvents(2), []int{18, 19, 20}) || !slices.Equal(xiMasterEvents(4), []int{18, 19, 20, 27, 28, 29, 30, 31, 32}) {
		t.Fatal("XI event mask")
	}
	x := xiState{devices: map[int32]*xiDeviceAxes{2: {direct: true}, 3: {touchpad: true}, 4: {direct: true}}}
	w := NewHeadless(640, 480)
	for _, source := range []int32{2, 3, 4} {
		x.touch(w, &xiHeader{event: 18, source: source, detail: 7, x: 120, y: 30})
	}
	w.Poll()
	if len(w.Touch.Pointers) != 2 || w.Touch.Pointer(0).Id == w.Touch.Pointer(1).Id {
		t.Fatal("lost device identity or accepted trackpad")
	}
	w.EndUpdate()
	w.cancelTouchSource(2)
	w.EndUpdate()
	if len(w.Touch.Pointers) != 1 || w.Touch.Pointer(0).Id>>32 != 4 {
		t.Fatal("unplug cancelled unrelated contact")
	}
}
