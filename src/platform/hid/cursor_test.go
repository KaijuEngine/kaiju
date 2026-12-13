/******************************************************************************/
/* cursor_test.go                                                             */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package hid

import "testing"

func TestCursorMovedOnlyWhenPositionChanges(t *testing.T) {
	mouse, touch, stylus := NewMouse(), NewTouch(), NewStylus()
	c := NewCursor(&mouse, &touch, &stylus)
	mouse.MoveTo(100, 100, 800, 600)
	c.Poll()
	mouse.EndUpdate()
	c.Poll()
	if c.Moved() {
		t.Fatal("a still cursor reported movement")
	}
	// A warp moves the cursor without a mouse move event.
	mouse.TeleportTo(300, 200, 800, 600)
	c.Poll()
	if mouse.Moved() || !c.Moved() {
		t.Fatalf("warp: mouse.Moved() = %v, cursor.Moved() = %v; want false, true", mouse.Moved(), c.Moved())
	}
	c.Poll()
	if c.Moved() {
		t.Fatal("cursor still reported movement after settling at the warped position")
	}
}
