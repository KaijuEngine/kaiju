//go:build !android

/******************************************************************************/
/* gamepad_linux.go                                                           */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package hid

import "errors"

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
		return GamepadButtonSelect, nil
	case 7:
		return GamepadButtonStart, nil
	case 8:
		return GamepadButtonEx1, nil
	case 9:
		return GamepadButtonLeftStick, nil
	case 10:
		return GamepadButtonRightStick, nil
	case 11:
		return GamepadButtonEx2, nil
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
