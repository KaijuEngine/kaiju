//go:build js

/******************************************************************************/
/* gamepad_js.go                                                            */
/******************************************************************************/
/* Copyright (c) 2015-present Brent Farris, (John 4:13-14)                    */
/******************************************************************************/

package hid

import "errors"

// ToGamepadButton maps a standard Gamepad API button index to the engine's
// GamepadButton values. The indices follow the W3C Gamepad standard
// (0=ActionBottom, 1=ActionRight, 2=ActionLeft, 3=ActionTop, 4=LB, 5=RB,
// 6=LT, 7=RT, 8=Select, 9=Start, 10=LS, 11=RS, 12=DPadUp, 13=DPadDown,
// 14=DPadLeft, 15=DPadRight).
func ToGamepadButton(nativeButton int) (GamepadButton, error) {
	switch nativeButton {
	case 0:
		return GamepadButtonActionBottom, nil
	case 1:
		return GamepadButtonActionRight, nil
	case 2:
		return GamepadButtonActionLeft, nil
	case 3:
		return GamepadButtonActionTop, nil
	case 4:
		return GamepadButtonLeftBumper, nil
	case 5:
		return GamepadButtonRightBumper, nil
	case 6:
		return GamepadButtonEx1, nil
	case 7:
		return GamepadButtonEx2, nil
	case 8:
		return GamepadButtonSelect, nil
	case 9:
		return GamepadButtonStart, nil
	case 10:
		return GamepadButtonLeftStick, nil
	case 11:
		return GamepadButtonRightStick, nil
	case 12:
		return GamepadButtonUp, nil
	case 13:
		return GamepadButtonDown, nil
	case 14:
		return GamepadButtonLeft, nil
	case 15:
		return GamepadButtonRight, nil
	default:
		return 0, errors.New("invalid gamepad button")
	}
}
