package ui

import (
	"kaijuengine.com/platform/hid"
	"testing"
)

func TestDesktopTextFocus(t *testing.T) {
	sc := newPointerScene(t, false)
	input := sc.elems["inputA"].ToInput()
	area := sc.man.Add().ToTextArea()
	area.Init("")
	sc.place(sc.root, area.Base(), 470, 680, 240, 80)
	sc.step(nil)
	input.SetText("old")
	input.Focus()
	input.SelectAll()
	k := &sc.host.Window.Keyboard
	k.NativeKeyDown(hid.KeyboardKeyA)
	k.CommitText("ã")
	k.CommitText("ã")
	k.SetKeyUp(hid.KeyboardKeyA)
	if input.Text() != "ãã" {
		t.Fatal(input.Text())
	}
	area.Focus()
	k.CommitText("Niño Français Straße Città")
	area.SetReadOnly(true)
	k.CommitText("ignored")
	if input.Text() != "ãã" || area.Text() != "Niño Français Straße Città" {
		t.Fatal(input.Text(), area.Text())
	}
}

func TestDecimalInputScope(t *testing.T) {
	sc := newPointerScene(t, false)
	input := sc.elems["inputA"].ToInput()
	sc.host.NormalizeDecimalInput = true
	input.SetText("São João, 1,5")
	if input.Text() != "São João, 1,5" {
		t.Fatal(input.Text())
	}
	input.SetType(InputTypeNumber)
	for _, tc := range []struct {
		src, want string
		valid     bool
	}{{"-1,5e2", "-1.5e2", true}, {"1,5.2", "1.5.2", false}, {"1,,2", "1..2", false}} {
		input.SetText("")
		input.InsertText(tc.src)
		if input.Text() != tc.want || input.IsValid() != tc.valid {
			t.Fatal(input.Text())
		}
	}
	sc.host.NormalizeDecimalInput = false
	if got := input.sanitizeText("1,2"); got != "12" {
		t.Fatal(got)
	}
}
