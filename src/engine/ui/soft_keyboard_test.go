package ui

import (
	"testing"

	"kaijuengine.com/platform/hid"
	"kaijuengine.com/platform/windowing"
)

func TestSoftKeyboardInput(t *testing.T) {
	sc := newPointerScene(t, false)
	field := sc.elems["inputA"]
	input := field.ToInput()
	submits := 0
	field.AddEvent(EventTypeSubmit, func() { submits++ })
	input.SetTextWithoutEvent("old")
	input.Focus()
	input.SelectAll()
	field.ApplyTextEdit(windowing.TextInsert, "é\n水")
	field.ApplyTextEdit(windowing.TextBackspace, "")
	if input.Text() != "é" {
		t.Fatal(input.Text())
	}
	field.ApplyTextEdit(windowing.TextDone, "")
	field.ApplyTextEdit(windowing.TextInsert, "late")
	sc.step(nil)
	if input.IsFocused() || input.Text() != "é" || submits != 1 {
		t.Fatal("expected one submit and blur", input.Text(), submits)
	}
	input.SetType(InputTypeNumber)
	input.SetInputMode("numeric")
	input.Focus()
	field.ApplyTextEdit(windowing.TextInsert, "1a2")
	if input.Text() != "12" || input.InputData().keyboardMode() != "numeric" {
		t.Fatal(input.Text())
	}
	input.SetDisabled(true)
	field.ApplyTextEdit(windowing.TextBackspace, "")
	if input.Text() != "12" {
		t.Fatal("edited disabled input")
	}
}

func TestSoftKeyboardTextArea(t *testing.T) {
	sc := newPointerScene(t, false)
	area := sc.man.Add().ToTextArea()
	area.Init("")
	sc.place(sc.root, area.Base(), 470, 680, 240, 80)
	sc.step(nil)
	area.Focus()
	area.Base().ApplyTextEdit(windowing.TextInsert, "a\nb")
	area.Base().ApplyTextEdit(windowing.TextBackspace, "")
	area.SetReadOnly(true)
	area.Base().ApplyTextEdit(windowing.TextInsert, "ignored")
	if area.Text() != "a\n" || !area.IsFocused() {
		t.Fatal(area.Text())
	}
	area.SetReadOnly(false)
	area.Base().ApplyTextEdit(windowing.TextDismiss, "")
	if area.IsFocused() {
		t.Fatal("dismiss kept focus")
	}
}

// A docked keyboard resizes the drawable while a tap can still be down.
// UIKit cancels the contact. The cursor then returns to the mouse position.
func TestSoftKeyboardReplaceSelectionAfterTouchCancel(t *testing.T) {
	t.Run("finger", func(t *testing.T) { checkSelectionAfterCancel(t, false) })
	t.Run("pencil", func(t *testing.T) { checkSelectionAfterCancel(t, true) })
}

func checkSelectionAfterCancel(t *testing.T, pencil bool) {
	sc := newPointerScene(t, false)
	field := sc.elems["inputA"]
	input := field.ToInput()
	input.SetTextWithoutEvent("old")
	sc.step(nil)
	w := sc.host.Window
	pos := field.entity.Transform.WorldPosition()
	x, y := float32(pos.X())+uiPerfWindowWidth/2, uiPerfWindowHeight/2-float32(pos.Y())
	if pencil {
		w.Stylus.Set(x, y, 1, 0, uiPerfWindowHeight)
		w.Stylus.SetActionState(hid.StylusActionDown)
	} else {
		w.Touch.SetDown(1, x, y, uiPerfWindowHeight)
	}
	sc.step(nil)
	if !input.IsFocused() {
		t.Fatal("touch did not focus input")
	}
	field.AddEvent(EventTypeClick, func() { t.Error("cancellation produced a click") })
	if pencil {
		w.Stylus.EndUpdate()
		w.Stylus.Cancel()
	} else {
		w.Touch.EndUpdate()
		w.Touch.Cancel()
	}
	sc.step(nil)
	w.Touch.EndUpdate()
	w.Stylus.EndUpdate()
	sc.step(nil)
	input.SelectAll()
	for _, ch := range "abc" {
		field.ApplyTextEdit(windowing.TextInsert, string(ch))
		sc.step(nil)
	}
	if input.Text() != "abc" || input.InputData().highlight.entity.IsActive() || field.flags.isDown() || field.flags.drag() {
		t.Fatalf("got %q, selection %d..%d, down=%t drag=%t", input.Text(), input.InputData().selectStart, input.InputData().selectEnd, field.flags.isDown(), field.flags.drag())
	}
}
