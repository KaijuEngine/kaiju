//go:build !darwin || ios

/******************************************************************************/
/* window_resize_test.go                                                      */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package windowing

import (
	"testing"
	"time"
)

func TestNativeResizeSettlesDespiteDuplicateEvents(t *testing.T) {
	w := &Window{}
	if w.IsInLiveResize() {
		t.Fatal("new window should render immediately")
	}
	event := &WindowResizeEvent{width: 800, height: 600}
	w.processWindowResizeEvent(event)
	if w.Width() != 800 || w.Height() != 600 || !w.IsInLiveResize() {
		t.Fatal("native resize did not update client size and pause rendering")
	}
	past := time.Now().Add(-time.Second)
	w.lastResize.Store(&past)
	w.processWindowResizeEvent(event)
	if w.IsInLiveResize() {
		t.Fatal("duplicate size restarted the resize pause")
	}
}
