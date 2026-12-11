package hid

import "testing"

func TestKeyPressModifiers(t *testing.T) {
	k := NewKeyboard()
	k.SetKeyDown(KeyboardKeyLeftCtrl)
	k.SetKeyDown(KeyboardKeyA)
	k.SetKeyDown(KeyboardKeyA)
	k.SetKeyUp(KeyboardKeyA)
	k.SetKeyUp(KeyboardKeyLeftCtrl)
	k.SetKeyDownUp(KeyboardKeyB)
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
