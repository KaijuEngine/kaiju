package windowing

import (
	"errors"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/platform/windowing/internal/win32"
)

func TestWin32DirectContacts(t *testing.T) {
	w := NewHeadless(640, 480)
	for _, id := range []uint16{42, 81} {
		w.processWin32Event(win32.Event{Kind: win32.Touch, ContactID: id, ContactState: hid.TouchActionDown, X: 50, Y: 75})
	}
	w.Poll()
	if len(w.Touch.Pointers) != 2 || w.Touch.Pointer(0).Y != 405 || w.Mouse.Pressed(hid.MouseButtonLeft) {
		t.Fatal("direct contacts did not reach the window independently")
	}
	w.EndUpdate()
	w.processWin32Event(win32.Event{Kind: win32.Touch, ContactID: 81, ContactState: hid.TouchActionCancel})
	w.Poll()
	if !w.Touch.Held() || w.Touch.Pointer(1).State != hid.TouchActionCancel {
		t.Fatal("partial cancellation")
	}
	w.EndUpdate()
	w.processWin32Event(win32.Event{Kind: win32.Blur})
	if !w.Cursor.Cancelled() || w.Cursor.Released() {
		t.Fatal("blur synthesized a click")
	}
}

func TestScriptedInputSurvivesBlur(t *testing.T) {
	w := Window{Mouse: hid.NewMouse(), Keyboard: hid.NewKeyboard(), width: 800, height: 600}
	w.processWin32Event(win32.Event{Kind: win32.Focus})
	w.Keyboard.SetKeyDown(hid.KeyboardKeyA)
	w.processWin32Event(win32.Event{Kind: win32.Blur})
	if w.Keyboard.KeyHeld(hid.KeyboardKeyA) {
		t.Fatal("interactive mode retained a key across focus loss")
	}
	w.EndUpdate()
	w.EnableScriptedInput()
	w.processWin32Event(win32.Event{Kind: win32.Focus})
	w.Keyboard.SetKeyDown(hid.KeyboardKeyA)
	w.Mouse.MoveTo(120, 90, 800, 600)
	w.EndUpdate()
	w.processWin32Event(win32.Event{Kind: win32.Blur})
	w.processWin32Event(win32.Event{Kind: win32.MouseMove, X: 210, Y: 10})
	w.processWin32Event(win32.Event{Kind: win32.MouseButton, X: 10, Y: 30})
	w.processWin32Event(win32.Event{Kind: win32.MouseScroll, DeltaY: 1})
	if w.IsFocused() || !w.Keyboard.KeyHeld(hid.KeyboardKeyA) ||
		w.Mouse.ScreenPosition() != matrix.NewVec2(120, 90) || w.Mouse.ScrollY != 0 {
		t.Fatal("window events disrupted a scripted input sequence")
	}
	w.processWin32Event(win32.Event{Kind: win32.Close})
	if !w.isClosed {
		t.Fatal("scripted mode swallowed the close request")
	}
}

func TestWin32MouseCaptureTransitions(t *testing.T) {
	// No native handle. Feed the same events that the Win32 backend emits.
	w := Window{Mouse: hid.NewMouse(), Keyboard: hid.NewKeyboard(), width: 800, height: 600}
	w.processWin32Event(win32.Event{Kind: win32.Focus})
	w.SetCursorPosition(111, 222)
	w.processWin32Event(win32.Event{Kind: win32.MouseMove, X: 112, Y: 219})
	if got := w.Mouse.Delta(); got != matrix.NewVec2(1, 3) {
		t.Fatalf("travel after placement = %v", got)
	}
	w.LockCursorHere()
	for _, raw := range []bool{false, true, false} {
		if raw {
			w.EnableRawMouseInput()
		} else {
			w.DisableRawMouseInput()
		}
		if !w.cursorLocked || !w.IsCursorLocked() || w.IsRawMouseEnabled() != raw || w.Mouse.Moved() {
			t.Fatalf("incorrect capture after selecting raw = %v", raw)
		}
		w.processWin32Event(win32.Event{Kind: win32.MouseDelta, X: 5, Y: 2})
		if w.Mouse.Delta() != matrix.NewVec2(5, -2) || w.Mouse.ScreenPosition() != matrix.NewVec2(112, 219) {
			t.Fatalf("locked travel = %v at %v", w.Mouse.Delta(), w.Mouse.ScreenPosition())
		}
	}
	w.processWin32Event(win32.Event{Kind: win32.Blur})
	if w.IsFocused() || w.cursorLocked || !w.IsCursorLocked() || w.Mouse.Moved() {
		t.Fatal("blur did not suspend capture")
	}
	w.LockCursorCenter()
	w.processWin32Event(win32.Event{Kind: win32.Focus})
	if !w.IsFocused() || !w.cursorLocked || w.IsRawMouseEnabled() || w.Mouse.ScreenPosition() != matrix.NewVec2(400, 300) {
		t.Fatal("focus did not restore the requested lock and input mode")
	}
	dialogError := errors.New("dialog failed")
	err := w.withMouseSuspended(func() error {
		w.becameInactive()
		w.becameActive()
		if w.cursorLocked {
			t.Fatal("dialog recaptured the mouse")
		}
		return dialogError
	})
	if err != dialogError || !w.cursorLocked || w.IsRawMouseEnabled() {
		t.Fatal("dialog failure did not restore input mode")
	}
	w.UnlockCursor()
	w.processWin32Event(win32.Event{Kind: win32.MouseMove, X: 400, Y: 300})
	if w.IsCursorLocked() || w.cursorLocked || w.Mouse.Moved() || w.Mouse.Delta() != matrix.Vec2Zero() {
		t.Fatal("unlock generated motion")
	}
	w.LockCursorCenter()
	w.updateClientSize(0, 0)
	if w.cursorLocked || !w.IsCursorLocked() {
		t.Fatal("minimize should suspend the lock")
	}
	w.updateClientSize(200, 150)
	if !w.cursorLocked || w.Mouse.ScreenPosition() != matrix.NewVec2(199, 149) || w.Mouse.Moved() {
		t.Fatal("restore should keep the lock inside the client area without adding travel")
	}
	w.becameInactive()
	w.UnlockCursor()
	w.becameActive()
	if w.cursorLocked || w.IsCursorLocked() {
		t.Fatal("unlock during blur was lost")
	}
}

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
