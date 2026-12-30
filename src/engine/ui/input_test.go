/******************************************************************************/
/* input_test.go                                                              */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package ui

import (
	"testing"

	"kaijuengine.com/platform/hid"
)

func testInput(inputType InputType, text string, required bool) *Input {
	input := (*Input)(&UI{})
	input.elmData = &inputData{
		inputType: inputType,
		text:      text,
		required:  required,
	}
	return input
}

func TestInputTypeValidation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		inputType InputType
		text      string
		required  bool
		want      bool
	}{
		{name: "optional empty email", inputType: InputTypeEmail, text: "", want: true},
		{name: "required empty email", inputType: InputTypeEmail, text: "", required: true, want: false},
		{name: "valid email", inputType: InputTypeEmail, text: "dev@example.com", want: true},
		{name: "email missing at", inputType: InputTypeEmail, text: "dev.example.com", want: false},
		{name: "email with space", inputType: InputTypeEmail, text: "dev @example.com", want: false},
		{name: "valid number", inputType: InputTypeNumber, text: "-12.5", want: true},
		{name: "valid exponent number", inputType: InputTypeNumber, text: "1e3", want: true},
		{name: "invalid number", inputType: InputTypeNumber, text: "12abc", want: false},
		{name: "valid tel", inputType: InputTypePhone, text: "+1 (555) 010-1234", want: true},
		{name: "tel needs a digit", inputType: InputTypePhone, text: "+ --", want: false},
		{name: "tel rejects letters", inputType: InputTypePhone, text: "555-CALL", want: false},
		{name: "password has no format validation", inputType: InputTypePassword, text: "secret phrase", want: true},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			input := testInput(tt.inputType, tt.text, tt.required)
			if got := input.IsValid(); got != tt.want {
				t.Fatalf("IsValid() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestInputTypeSanitizesInsertedText(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		inputType InputType
		text      string
		want      string
	}{
		{name: "email removes whitespace", inputType: InputTypeEmail, text: "dev @example.com\n", want: "dev@example.com"},
		{name: "number keeps numeric characters", inputType: InputTypeNumber, text: "a-12.5e3b", want: "-12.5e3"},
		{name: "tel keeps phone characters", inputType: InputTypePhone, text: "call +1 (555) 010-1234", want: " +1 (555) 010-1234"},
		{name: "password preserves text", inputType: InputTypePassword, text: "secret phrase!", want: "secret phrase!"},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			input := testInput(tt.inputType, "", false)
			if got := input.sanitizeText(tt.text); got != tt.want {
				t.Fatalf("sanitizeText(%q) = %q, want %q", tt.text, got, tt.want)
			}
		})
	}
}

func TestPasswordInputMasksDisplayText(t *testing.T) {
	t.Parallel()

	input := testInput(InputTypePassword, "", false)
	if got := input.displayText("secret"); got != "******" {
		t.Fatalf("displayText() = %q, want %q", got, "******")
	}

	text := testInput(InputTypeText, "", false)
	if got := text.displayText("secret"); got != "secret" {
		t.Fatalf("text input displayText() = %q, want %q", got, "secret")
	}
}

func TestInputLineBoundaries(t *testing.T) {
	host := newHeadlessUIHost(t)
	man := &Manager{}
	man.Init(host)
	t.Cleanup(man.Group.ClearFocus)
	field := man.Add().ToInput()
	field.Init("")
	field.SetText("café猫")
	field.Focus()
	kb := &host.Window.Keyboard
	press := func(key hid.KeyboardKey) {
		kb.SetKeyDownUp(key)
		host.Update(uiPerfFrameDelta)
	}
	field.SetCursorOffset(2)
	press(hid.KeyboardKeyHome)
	if got := field.InputData().cursorOffset; got != 0 {
		t.Fatalf("Home left the cursor at %d", got)
	}
	press(hid.KeyboardKeyEnd)
	if got := field.InputData().cursorOffset; got != 5 {
		t.Fatalf("End left the cursor at rune %d", got)
	}
	field.SetCursorOffset(2)
	kb.SetKeyDown(hid.KeyboardKeyLeftShift)
	press(hid.KeyboardKeyHome)
	if got := field.InputData(); got.selectStart != 0 || got.selectEnd != 2 {
		t.Fatalf("Shift+Home selected %d:%d", got.selectStart, got.selectEnd)
	}
	press(hid.KeyboardKeyEnd)
	kb.SetKeyUp(hid.KeyboardKeyLeftShift)
	field.InsertText("t")
	if got := field.Text(); got != "cat" {
		t.Fatalf("moving past the starting point lost the selection anchor: %q", got)
	}
}

// Tab moves the focus a frame after the press. The focused field, or the one
// that would get the focus, can be destroyed in between.
func TestTabWithDestroyedField(t *testing.T) {
	addInput := func(man *Manager) (*UI, func(*UI)) {
		input := man.Add().ToInput()
		input.Init("")
		return input.Base(), input.SetNextFocusedElement
	}
	addTextArea := func(man *Manager) (*UI, func(*UI)) {
		textarea := man.Add().ToTextArea()
		textarea.Init("")
		return textarea.Base(), textarea.SetNextFocusedElement
	}
	tests := []struct {
		name            string
		add             func(man *Manager) (*UI, func(*UI))
		shift           bool
		destroyNeighbor bool
	}{
		{name: "input", add: addInput},
		{name: "input backwards", add: addInput, shift: true},
		{name: "input neighbor", add: addInput, destroyNeighbor: true},
		{name: "textarea", add: addTextArea},
		{name: "textarea backwards", add: addTextArea, shift: true},
		{name: "textarea neighbor", add: addTextArea, destroyNeighbor: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			host := newHeadlessUIHost(t)
			man := &Manager{}
			man.Init(host)
			t.Cleanup(man.Group.ClearFocus)
			field, linkField := tt.add(man)
			neighbor, linkNeighbor := tt.add(man)
			linkField(neighbor)
			linkNeighbor(field)
			man.Group.Focus(field)
			destroyed, wantFocus := field, (*UI)(nil)
			if tt.destroyNeighbor {
				destroyed, wantFocus = neighbor, field
			}
			kb := &host.Window.Keyboard
			if tt.shift {
				kb.SetKeyDown(hid.KeyboardKeyLeftShift)
			}
			kb.SetKeyDownUp(hid.KeyboardKeyTab)
			host.DestroyEntity(destroyed.Entity())
			host.Update(uiPerfFrameDelta)
			if got := man.Group.Focused(); got != wantFocus {
				t.Fatalf("focus is on %p, want %p", got, wantFocus)
			}
		})
	}
}
