//go:build js

/******************************************************************************/
/* keyboard_js.go                                                             */
/******************************************************************************/
/* Copyright (c) 2015-present Brent Farris, (John 4:13-14)                    */
/******************************************************************************/

package hid

// KeyboardEvent.code identifies the physical key, independent of keyboard
// layout. The window encodes the translated value directly in its event.
var browserKeys = map[string]KeyboardKey{
	"AltLeft":        KeyboardKeyLeftAlt,
	"AltRight":       KeyboardKeyRightAlt,
	"ControlLeft":    KeyboardKeyLeftCtrl,
	"ControlRight":   KeyboardKeyRightCtrl,
	"ShiftLeft":      KeyboardKeyLeftShift,
	"ShiftRight":     KeyboardKeyRightShift,
	"MetaLeft":       KeyboardKeyLeftMeta,
	"MetaRight":      KeyboardKeyRightMeta,
	"KeyA":           KeyboardKeyA,
	"KeyB":           KeyboardKeyB,
	"KeyC":           KeyboardKeyC,
	"KeyD":           KeyboardKeyD,
	"KeyE":           KeyboardKeyE,
	"KeyF":           KeyboardKeyF,
	"KeyG":           KeyboardKeyG,
	"KeyH":           KeyboardKeyH,
	"KeyI":           KeyboardKeyI,
	"KeyJ":           KeyboardKeyJ,
	"KeyK":           KeyboardKeyK,
	"KeyL":           KeyboardKeyL,
	"KeyM":           KeyboardKeyM,
	"KeyN":           KeyboardKeyN,
	"KeyO":           KeyboardKeyO,
	"KeyP":           KeyboardKeyP,
	"KeyQ":           KeyboardKeyQ,
	"KeyR":           KeyboardKeyR,
	"KeyS":           KeyboardKeyS,
	"KeyT":           KeyboardKeyT,
	"KeyU":           KeyboardKeyU,
	"KeyV":           KeyboardKeyV,
	"KeyW":           KeyboardKeyW,
	"KeyX":           KeyboardKeyX,
	"KeyY":           KeyboardKeyY,
	"KeyZ":           KeyboardKeyZ,
	"ArrowLeft":      KeyboardKeyLeft,
	"ArrowUp":        KeyboardKeyUp,
	"ArrowRight":     KeyboardKeyRight,
	"ArrowDown":      KeyboardKeyDown,
	"Escape":         KeyboardKeyEscape,
	"Tab":            KeyboardKeyTab,
	"Space":          KeyboardKeySpace,
	"Backspace":      KeyboardKeyBackspace,
	"Backquote":      KeyboardKeyBackQuote,
	"Delete":         KeyboardKeyDelete,
	"Enter":          KeyboardKeyReturn,
	"Numpad0":        KeyboardNumKey0,
	"Numpad1":        KeyboardNumKey1,
	"Numpad2":        KeyboardNumKey2,
	"Numpad3":        KeyboardNumKey3,
	"Numpad4":        KeyboardNumKey4,
	"Numpad5":        KeyboardNumKey5,
	"Numpad6":        KeyboardNumKey6,
	"Numpad7":        KeyboardNumKey7,
	"Numpad8":        KeyboardNumKey8,
	"Numpad9":        KeyboardNumKey9,
	"NumpadDecimal":  KeyboardNumKeyPeriod,
	"NumpadDivide":   KeyboardNumKeyDivide,
	"NumpadMultiply": KeyboardNumKeyMultiply,
	"NumpadSubtract": KeyboardNumKeySubtract,
	"NumpadAdd":      KeyboardNumKeyAdd,
	"NumpadEnter":    KeyboardKeyEnter,
	"Comma":          KeyboardKeyComma,
	"Period":         KeyboardKeyPeriod,
	"Backslash":      KeyboardKeyBackSlash,
	"Slash":          KeyboardKeyForwardSlash,
	"BracketLeft":    KeyboardKeyOpenBracket,
	"BracketRight":   KeyboardKeyCloseBracket,
	"Semicolon":      KeyboardKeySemicolon,
	"Quote":          KeyboardKeyQuote,
	"Equal":          KeyboardKeyEqual,
	"Minus":          KeyboardKeyMinus,
	"Digit0":         KeyboardKey0,
	"Digit1":         KeyboardKey1,
	"Digit2":         KeyboardKey2,
	"Digit3":         KeyboardKey3,
	"Digit4":         KeyboardKey4,
	"Digit5":         KeyboardKey5,
	"Digit6":         KeyboardKey6,
	"Digit7":         KeyboardKey7,
	"Digit8":         KeyboardKey8,
	"Digit9":         KeyboardKey9,
	"F1":             KeyboardKeyF1,
	"F2":             KeyboardKeyF2,
	"F3":             KeyboardKeyF3,
	"F4":             KeyboardKeyF4,
	"F5":             KeyboardKeyF5,
	"F6":             KeyboardKeyF6,
	"F7":             KeyboardKeyF7,
	"F8":             KeyboardKeyF8,
	"F9":             KeyboardKeyF9,
	"F10":            KeyboardKeyF10,
	"F11":            KeyboardKeyF11,
	"F12":            KeyboardKeyF12,
	"CapsLock":       KeyboardKeyCapsLock,
	"ScrollLock":     KeyboardKeyScrollLock,
	"NumLock":        KeyboardKeyNumLock,
	"PrintScreen":    KeyboardKeyPrintScreen,
	"Pause":          KeyboardKeyPause,
	"Insert":         KeyboardKeyInsert,
	"Home":           KeyboardKeyHome,
	"PageUp":         KeyboardKeyPageUp,
	"PageDown":       KeyboardKeyPageDown,
	"End":            KeyboardKeyEnd,
}

func BrowserKey(code string) KeyboardKey {
	if key, ok := browserKeys[code]; ok {
		return key
	}
	return KeyBoardKeyInvalid
}

func ToKeyboardKey(key int) KeyboardKey {
	if key < 0 || key >= KeyboardKeyMaximum {
		return KeyBoardKeyInvalid
	}
	return key
}
