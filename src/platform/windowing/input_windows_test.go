package windowing

import (
	"testing"

	"kaijuengine.com/platform/hid"
	"kaijuengine.com/platform/windowing/internal/win32"
)

func TestWin32LockedEventsDoNotTreatScreenCoordinatesAsTravel(t *testing.T) {
	w := Window{Mouse: hid.NewMouse(), width: 800, height: 600, cursorLocked: true}
	w.Mouse.SetPosition(400, 300, 800, 600)
	w.Mouse.EndUpdate()
	w.processWin32Event(win32.Event{Kind: win32.MouseMove, X: 581, Y: 431})
	w.processWin32Event(win32.Event{Kind: win32.MouseButton, X: 518, Y: 413})
	if w.Mouse.Moved() || w.Mouse.RelativeMotion().Length() != 0 {
		t.Fatal("locked position drifted on release")
	}
	w.processWin32Event(win32.Event{Kind: win32.MouseDelta, X: 3, Y: -7})
	if d := w.Mouse.RelativeMotion(); d[0] != 3 || d[1] != 7 {
		t.Fatalf("raw delta = %v", d)
	}
	w.Mouse.EndUpdate()
	if w.Mouse.RelativeMotion().Length() != 0 {
		t.Fatal("replayed last frame")
	}
	w.cursorLocked = false
	w.processWin32Event(win32.Event{Kind: win32.MouseButton, X: 518, Y: 413})
	if w.Mouse.SX != 518 || w.Mouse.SY != 413 {
		t.Fatal("missing drag release position")
	}
}

func TestWin32Gamepad(t *testing.T) {
	w := Window{Gamepad: hid.NewGamepad()}
	for i, button := range []hid.GamepadButton{hid.GamepadButtonActionBottom, hid.GamepadButtonActionRight, hid.GamepadButtonActionLeft, hid.GamepadButtonActionTop} {
		w.processWin32Event(win32.Event{Kind: win32.Gamepad, Gamepad: win32.GamepadState{ID: 1, Connected: true, Buttons: 1 << (12 + i), RightTrigger: 255}})
		if !w.Gamepad.Available(1) || !w.Gamepad.IsButtonDown(1, button) || w.Gamepad.Axis(1, hid.GamepadAxisRightTrigger) != 1 {
			t.Fatalf("lost XInput mapping for button %d", button)
		}
		w.Gamepad.EndUpdate()
		if !w.Gamepad.IsButtonHeld(1, button) {
			t.Fatal("button was not held")
		}
	}
	w.processWin32Event(win32.Event{Kind: win32.Gamepad, Gamepad: win32.GamepadState{ID: 1}})
	if w.Gamepad.Available(1) || w.Gamepad.Axis(1, hid.GamepadAxisRightTrigger) != 0 {
		t.Fatal("gamepad still active after disconnect")
	}
	w.Gamepad.EndUpdate()
	if w.Gamepad.IsButtonUp(1, hid.GamepadButtonActionTop) {
		t.Fatal("disconnect replayed a release")
	}
}

func TestWin32ScrollAccumulation(t *testing.T) {
	w := Window{Mouse: hid.NewMouse()}
	for _, e := range []win32.Event{{Kind: win32.MouseScroll, DeltaY: 1}, {Kind: win32.MouseScroll, DeltaY: -0.5}, {Kind: win32.MouseScroll, DeltaX: -0.25}} {
		w.processWin32Event(e)
	}
	if w.Mouse.ScrollX != -0.25 || w.Mouse.ScrollY != 0.5 {
		t.Fatalf("accumulated wheel = %v", w.Mouse.Scroll())
	}
}
