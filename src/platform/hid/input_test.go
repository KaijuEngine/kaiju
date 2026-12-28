package hid

import (
	"slices"
	"testing"
)

func TestKeyTapPolling(t *testing.T) {
	k := NewKeyboard()
	var states []KeyState
	k.AddKeyCallback(func(key int, state KeyState) {
		states = append(states, state)
	})
	const key = KeyboardKeyEscape
	k.SetKeyDown(key)
	k.SetKeyUp(key)
	if !k.KeyDown(key) || !k.KeyUp(key) || k.KeyHeld(key) ||
		!slices.Equal(states, []KeyState{KeyStateDown, KeyStateUp}) {
		t.Fatalf("tap lost an edge or changed callback order: %v", states)
	}
	k.SetKeyUp(key)
	if !k.KeyDown(key) {
		t.Fatal("duplicate release erased the press")
	}
	k.EndUpdate()
	if k.KeyDown(key) || k.KeyUp(key) {
		t.Fatal("tap persisted across frames")
	}
	k.SetKeyDownUp(key)
	if !k.KeyDown(key) || !k.KeyUp(key) {
		t.Fatal("synthetic tap lost an edge")
	}
}

func TestResetCancelsPendingTaps(t *testing.T) {
	k := NewKeyboard()
	k.SetKeyDown(KeyboardKeyLeftCtrl)
	k.SetKeyUp(KeyboardKeyLeftCtrl)
	k.SetKeyDownUp(KeyboardKeyS)
	m := NewMouse()
	m.SetDown(MouseButtonLeft)
	m.SetUp(MouseButtonLeft)
	k.Reset()
	m.Reset()
	if k.KeyDown(KeyboardKeyLeftCtrl) || k.KeyDown(KeyboardKeyS) ||
		k.KeyHeld(KeyboardKeyS) || len(k.KeyPresses()) != 0 || m.Pressed(MouseButtonLeft) {
		t.Fatal("pending input survived focus loss")
	}
}

func TestKeyPressModifiers(t *testing.T) {
	k := NewKeyboard()
	k.SetKeyDown(KeyboardKeyLeftCtrl)
	k.SetKeyDown(KeyboardKeyA)
	k.SetKeyDown(KeyboardKeyA)
	k.SetKeyUp(KeyboardKeyA)
	k.SetKeyUp(KeyboardKeyLeftCtrl)
	k.SetKeyDownUp(KeyboardKeyB)
	if !k.KeyDown(KeyboardKeyLeftCtrl) || !k.KeyDown(KeyboardKeyA) || k.HasCtrl() {
		t.Fatal("lost a press or applied a released modifier to the next key")
	}
	presses := k.KeyPresses()
	if len(presses) != 3 || presses[1] != (KeyPress{Key: KeyboardKeyA, Ctrl: true}) || presses[2] != (KeyPress{Key: KeyboardKeyB}) {
		t.Fatalf("presses: %+v", presses)
	}
	k.EndUpdate()
	if len(k.KeyPresses()) != 0 {
		t.Fatal("presses persisted across frames")
	}
}

func TestTouchRetapBeforeEndUpdate(t *testing.T) {
	touch := NewTouch()
	touch.SetDown(0, 1, 2, 100)
	touch.SetUp(0, 1, 2, 100)
	// A move can be the first event for a new contact.
	touch.SetMoved(0, 3, 4, 100)
	touch.EndUpdate()
	if len(touch.Pointers) != 1 || touch.Pointer(0).X != 3 {
		t.Fatal("lost second tap")
	}
	touch.SetUp(0, 3, 4, 100)
	touch.EndUpdate()
	if len(touch.Pointers) != 0 {
		t.Fatal("released pointer remained active")
	}
}
