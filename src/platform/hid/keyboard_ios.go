package hid

// UIKit does not send macOS virtual key codes to the mobile host.
func ToKeyboardKey(int) KeyboardKey { return KeyBoardKeyInvalid }
