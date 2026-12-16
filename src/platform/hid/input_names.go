/******************************************************************************/
/* input_names.go                                                             */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package hid

import (
	"maps"
	"slices"
	"strconv"
	"strings"
)

// Use one vocabulary for gameplay action bindings and automated input.
var keyNames = buildKeyNames()

var gamepadButtons = map[string]GamepadButton{
	"up": GamepadButtonUp, "down": GamepadButtonDown, "left": GamepadButtonLeft, "right": GamepadButtonRight,
	"ex1": GamepadButtonEx1, "ex2": GamepadButtonEx2,
	"start": GamepadButtonStart, "select": GamepadButtonSelect, "left_stick": GamepadButtonLeftStick, "right_stick": GamepadButtonRightStick,
	"left_bumper": GamepadButtonLeftBumper, "right_bumper": GamepadButtonRightBumper,
	"bottom": GamepadButtonActionBottom, "top": GamepadButtonActionTop, "action_left": GamepadButtonActionLeft, "action_right": GamepadButtonActionRight,
}
var gamepadAxes = map[string]int{
	"left_x": GamepadAxisLeftHorizontal, "left_y": GamepadAxisLeftVertical,
	"right_x": GamepadAxisRightHorizontal, "right_y": GamepadAxisRightVertical,
	"left_trigger": GamepadAxisLeftTrigger, "right_trigger": GamepadAxisRightTrigger,
}

// KeyboardNames lists the supported key names, including aliases.
func KeyboardNames() []string { return slices.Sorted(maps.Keys(keyNames)) }

// ButtonNames lists supported gamepad buttons.
func ButtonNames() []string { return slices.Sorted(maps.Keys(gamepadButtons)) }

// AxisNames lists supported gamepad axes.
func AxisNames() []string { return slices.Sorted(maps.Keys(gamepadAxes)) }

// LookupKey accepts case-insensitive key names and trims surrounding spaces.
func LookupKey(name string) (KeyboardKey, bool) {
	key, ok := keyNames[strings.ToLower(strings.TrimSpace(name))]
	return key, ok
}

// LookupGamepadButton resolves a gamepad binding name.
func LookupGamepadButton(name string) (GamepadButton, bool) {
	button, ok := gamepadButtons[strings.ToLower(strings.TrimSpace(name))]
	return button, ok
}

// LookupGamepadAxis resolves a gamepad axis name.
func LookupGamepadAxis(name string) (int, bool) {
	axis, ok := gamepadAxes[strings.ToLower(strings.TrimSpace(name))]
	return axis, ok
}

func buildKeyNames() map[string]KeyboardKey {
	m := map[string]KeyboardKey{
		"escape":       KeyboardKeyEscape,
		"esc":          KeyboardKeyEscape,
		"return":       KeyboardKeyReturn,
		"enter":        KeyboardKeyReturn,
		"numdivide":    KeyboardNumKeyDivide,
		"nummultiply":  KeyboardNumKeyMultiply,
		"numadd":       KeyboardNumKeyAdd,
		"numsubtract":  KeyboardNumKeySubtract,
		"numperiod":    KeyboardNumKeyPeriod,
		"numenter":     KeyboardKeyEnter,
		"space":        KeyboardKeySpace,
		"spacebar":     KeyboardKeySpace,
		"tab":          KeyboardKeyTab,
		"backspace":    KeyboardKeyBackspace,
		"delete":       KeyboardKeyDelete,
		"del":          KeyboardKeyDelete,
		"insert":       KeyboardKeyInsert,
		"home":         KeyboardKeyHome,
		"end":          KeyboardKeyEnd,
		"pageup":       KeyboardKeyPageUp,
		"pagedown":     KeyboardKeyPageDown,
		"left":         KeyboardKeyLeft,
		"right":        KeyboardKeyRight,
		"up":           KeyboardKeyUp,
		"down":         KeyboardKeyDown,
		"capslock":     KeyboardKeyCapsLock,
		"numlock":      KeyboardKeyNumLock,
		"scrolllock":   KeyboardKeyScrollLock,
		"printscreen":  KeyboardKeyPrintScreen,
		"pause":        KeyboardKeyPause,
		"shift":        KeyboardKeyLeftShift,
		"leftshift":    KeyboardKeyLeftShift,
		"rightshift":   KeyboardKeyRightShift,
		"ctrl":         KeyboardKeyLeftCtrl,
		"control":      KeyboardKeyLeftCtrl,
		"leftctrl":     KeyboardKeyLeftCtrl,
		"rightctrl":    KeyboardKeyRightCtrl,
		"alt":          KeyboardKeyLeftAlt,
		"leftalt":      KeyboardKeyLeftAlt,
		"rightalt":     KeyboardKeyRightAlt,
		"meta":         KeyboardKeyLeftMeta,
		"cmd":          KeyboardKeyLeftMeta,
		"command":      KeyboardKeyLeftMeta,
		"super":        KeyboardKeyLeftMeta,
		"win":          KeyboardKeyLeftMeta,
		"leftmeta":     KeyboardKeyLeftMeta,
		"rightmeta":    KeyboardKeyRightMeta,
		"minus":        KeyboardKeyMinus,
		"equal":        KeyboardKeyEqual,
		"comma":        KeyboardKeyComma,
		"period":       KeyboardKeyPeriod,
		"semicolon":    KeyboardKeySemicolon,
		"quote":        KeyboardKeyQuote,
		"backquote":    KeyboardKeyBackQuote,
		"backslash":    KeyboardKeyBackSlash,
		"slash":        KeyboardKeyForwardSlash,
		"forwardslash": KeyboardKeyForwardSlash,
		"openbracket":  KeyboardKeyOpenBracket,
		"closebracket": KeyboardKeyCloseBracket,
	}
	// Letters a..z (contiguous in the enum).
	for i := range 26 {
		m[string(rune('a'+i))] = KeyboardKeyA + KeyboardKey(i)
	}
	// Top-row and numeric pad digits 0..9 (contiguous in the enum).
	for i := range 10 {
		m[strconv.Itoa(i)] = KeyboardKey0 + i
		m["num"+strconv.Itoa(i)] = KeyboardNumKey0 + i
	}
	// Function keys f1..f12 (contiguous in the enum).
	for i := range 12 {
		m["f"+strconv.Itoa(i+1)] = KeyboardKeyF1 + KeyboardKey(i)
	}
	return m
}
