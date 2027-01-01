package hid

import (
	"strings"
	"unicode"
	"unicode/utf16"

	"golang.org/x/text/unicode/norm"
)

// NativeText is true only during native key callbacks. Scripted keys still
// take the keyboard-to-rune path even on a desktop with a native layout.
func (k *Keyboard) NativeText() bool { return k.nativeText }
func (k *Keyboard) NativeKeyDown(key KeyboardKey) {
	k.nativeText = true
	defer func() { k.nativeText = false }()
	k.SetKeyDown(key)
}

func (k *Keyboard) CommitUTF16(unit uint16) {
	high := k.surrogate
	k.surrogate = 0
	if unit >= 0xd800 && unit <= 0xdbff {
		k.surrogate = unit
		return
	}
	if unit >= 0xdc00 && unit <= 0xdfff {
		if high != 0 {
			k.CommitText(string(utf16.DecodeRune(rune(high), rune(unit))))
		}
		return
	}
	k.CommitText(string(rune(unit)))
}

// CommitKeysym handles the active XKB group and level, including Latin-1
// dead keys. Nonprinting keysyms stay on the physical input path.
func (k *Keyboard) CommitKeysym(sym uintptr) {
	var r rune
	switch {
	case sym >= 0xfe50 && sym <= 0xfe5b:
		k.pendingAccent = []rune{0x300, 0x301, 0x302, 0x303, 0x304, 0x306, 0x307, 0x308, 0x30a, 0x30b, 0x30c, 0x327}[sym-0xfe50]
		return
	case sym == 0xff1b || sym == 0xff08:
		k.pendingAccent = 0
		return
	case sym <= 255:
		r = rune(sym)
	case sym >= 0x1000100 && sym <= 0x110ffff:
		r = rune(sym & 0xffffff)
	case sym >= 0xffaa && sym <= 0xffb9:
		r = rune(sym - 0xff80)
	case sym == 0x20ac:
		r = '€'
	case sym == 0x13bc:
		r = 'Œ'
	case sym == 0x13bd:
		r = 'œ'
	default:
		return
	}
	if accent := k.pendingAccent; accent != 0 {
		k.pendingAccent = 0
		if r == ' ' {
			if spacing, ok := map[rune]rune{0x300: 96, 0x301: '´', 0x302: '^', 0x303: '~', 0x308: '¨', 0x327: '¸'}[accent]; ok {
				k.CommitText(string(spacing))
				return
			}
		}
		k.CommitText(string([]rune{r, accent}))
		return
	}
	k.CommitText(string(r))
}

func (k *Keyboard) CommitText(text string) {
	text = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r >= 0xf700 && r <= 0xf8ff {
			return -1
		}
		return r
	}, text)
	if text == "" {
		return
	}
	text = norm.NFC.String(text)
	for _, cb := range k.keyCallbacks {
		if cb.text != nil {
			cb.text(text)
		}
	}
}
