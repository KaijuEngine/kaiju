//go:build windows || (linux && !android) || (darwin && !ios)

package windowing

import (
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
)

func TestDesktopTouchQueue(t *testing.T) {
	w := NewHeadless(800, 600)
	// Tap and reuse the same ID before polling.
	w.directTouch(9, hid.TouchActionDown, 12, 20)
	w.directTouch(9, hid.TouchActionUp, 14, 25)
	w.directTouch(9, hid.TouchActionDown, 18, 30)
	w.Poll()
	if !w.Cursor.Pressed() || w.Cursor.Position() != (matrix.Vec2{12, 580}) {
		t.Fatal("lost down position")
	}
	w.EndUpdate()
	w.Poll()
	if !w.Cursor.Released() || w.Cursor.ScreenPosition() != (matrix.Vec2{14, 25}) {
		t.Fatal("lost release")
	}
	w.EndUpdate()
	w.Poll()
	if !w.Cursor.Pressed() || w.Touch.Pointer(0).SX != 18 {
		t.Fatal("lost reused ID")
	}
	w.EndUpdate()
	w.directTouch(9, hid.TouchActionUp, 18, 30)
	w.becameInactive()
	w.Poll()
	if !w.Cursor.Cancelled() || w.Cursor.Released() {
		t.Fatal("blur clicked")
	}
	w.EndUpdate()
	w.EnableScriptedInput()
	w.directTouch(2, hid.TouchActionDown, 22, 30)
	w.Poll()
	if len(w.Touch.Pointers) != 0 {
		t.Fatal("native input reached scripted window")
	}
}

func TestDirectNavigation(t *testing.T) {
	w := NewHeadless(800, 600)
	w.Navigation.Mode = func() ScrollMode { return ScrollAutomatic }
	w.Mouse.SetPosition(41, 35, 800, 600)
	poll := func() { w.Poll(); w.PrepareNavigation() }
	w.directTouch(1, hid.TouchActionDown, 300, 100)
	poll()
	if !w.Cursor.Pressed() {
		t.Fatal("first touch did not press")
	}
	w.EndUpdate()
	w.Keyboard.SetKeyDown(hid.KeyboardKeyLeftAlt)
	w.directTouch(2, hid.TouchActionDown, 400, 100)
	poll()
	g, ok := w.Navigation.Take("view", true)
	if !ok || !g.Alt || !g.Direct || g.Anchor != (matrix.Vec2{350, 100}) || g.Scale != 1 || !w.Cursor.Cancelled() || w.Touch.Cancelled() {
		t.Fatal("takeover", g)
	}
	w.EndUpdate()
	w.Keyboard.SetKeyUp(hid.KeyboardKeyLeftAlt)
	w.directTouch(1, hid.TouchActionMove, 320, 110)
	w.directTouch(2, hid.TouchActionMove, 520, 110)
	poll()
	if _, ok = w.Navigation.Take("other", true); ok {
		t.Fatal("gesture leaked across panels")
	}
	g, ok = w.Navigation.Take("view", false)
	if !ok || !g.Alt || g.Scale != 2 || g.Pan != (matrix.Vec2{70, 10}) || g.BeforePan(g.Anchor) != (matrix.Vec2{350, 100}) || w.Cursor.ScreenPosition() != g.Anchor || w.Cursor.Cancelled() {
		t.Fatal("moving pinch", g)
	}
	if len(w.Touch.Pointers) != 2 || w.Mouse.SX != 41 || w.Mouse.Scrolled() || w.Touchpad.Pan() != (matrix.Vec2{}) {
		t.Fatal("gesture altered device input")
	}
	w.EndUpdate()
	w.directTouch(2, hid.TouchActionUp, 520, 110)
	poll()
	if w.Cursor.Held() || w.Cursor.Released() || w.Navigation.Owner() != nil {
		t.Fatal("one finger inherited gesture")
	}
	w.EndUpdate()
	w.directTouch(1, hid.TouchActionUp, 320, 110)
	poll()
	if w.Cursor.Released() {
		t.Fatal("gesture clicked")
	}
	w.EndUpdate()
	w.directTouch(3, hid.TouchActionDown, 30, 40)
	poll()
	if !w.Cursor.Pressed() {
		t.Fatal("could not tap after gesture")
	}
}

type desktopDrag struct{ moves int }

func (d *desktopDrag) DragUpdate() { d.moves++ }

func TestDirectDragCancellation(t *testing.T) {
	w := NewHeadless(640, 480)
	w.Navigation.Mode = func() ScrollMode { return ScrollAutomatic }
	w.directTouch(1, hid.TouchActionDown, 50, 20)
	w.Poll()
	w.CaptureTouchDrag()
	d := new(desktopDrag)
	SetDragData(d)
	defer SetDragData(nil)
	stopped := 0
	OnDragStop.Add(func() {
		stopped++
		if !w.Cursor.Cancelled() || w.NavigationPosition() != (matrix.Vec2{75, 40}) {
			t.Error("lost drag position or cancellation")
		}
	})
	w.EndUpdate()
	w.directTouch(1, hid.TouchActionMove, 75, 40)
	w.directTouch(2, hid.TouchActionDown, 120, 40)
	w.Poll()
	w.PrepareNavigation()
	if d.moves != 1 || w.Navigation.Pending() {
		t.Fatal("lost drag")
	}
	w.EndUpdate()
	w.becameInactive()
	w.Poll()
	w.PrepareNavigation()
	w.EndUpdate()
	if stopped != 1 || HasDragData() {
		t.Fatal("blur left drag active")
	}
}

func TestSimultaneousContacts(t *testing.T) {
	for _, editor := range []bool{false, true} {
		w := NewHeadless(640, 480)
		if editor {
			w.Navigation.Mode = func() ScrollMode { return ScrollAutomatic }
		}
		w.directTouch(1, hid.TouchActionDown, 80, 20)
		w.directTouch(2, hid.TouchActionDown, 80, 20)
		w.Poll()
		w.PrepareNavigation()
		if !w.Touch.Pressed() || len(w.Touch.Pointers) != 2 || w.Cursor.Pressed() == editor || w.Cursor.Cancelled() || w.Navigation.Pending() != editor {
			t.Fatalf("invalid simultaneous contacts, editor=%v", editor)
		}
		if editor {
			w.Navigation.Take("view", true)
			w.EndUpdate()
			w.directTouch(2, hid.TouchActionMove, 100, 20)
			w.Poll()
			w.PrepareNavigation()
			if g, ok := w.Navigation.Take("view", true); !ok || g.Scale != 1 {
				t.Fatal("zero separation", g)
			}
		}
	}
}
