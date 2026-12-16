/******************************************************************************/
/* keymap.go                                                                  */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package aidriver

import (
	"strings"

	"kaijuengine.com/platform/hid"
)

// buttonNames maps friendly mouse button names onto the engine's mouse button
// index constants.
var buttonNames = map[string]int{
	"left":   hid.MouseButtonLeft,
	"middle": hid.MouseButtonMiddle,
	"right":  hid.MouseButtonRight,
	"x1":     hid.MouseButtonX1,
	"x2":     hid.MouseButtonX2,
}

// lookupKey resolves a friendly key name to its engine key. The match is
// case-insensitive and tolerant of surrounding whitespace.
func lookupKey(name string) (hid.KeyboardKey, bool) {
	return hid.LookupKey(name)
}

// lookupButton resolves a friendly mouse button name to its engine index.
func lookupButton(name string) (int, bool) {
	idx, ok := buttonNames[strings.ToLower(strings.TrimSpace(name))]
	return idx, ok
}

// shiftedRune describes how an ASCII rune is produced on a US-QWERTY layout: the
// engine key to press and whether the shift modifier must be held.
type shiftedRune struct {
	key   hid.KeyboardKey
	shift bool
}

// runeToKey maps an ASCII rune to the key + shift needed to type it on a
// US-QWERTY keyboard. It returns ok=false for anything outside that table
// (callers surface those as warnings and skip them).
func runeToKey(r rune) (hid.KeyboardKey, bool, bool) {
	if sr, ok := runeMap[r]; ok {
		return sr.key, sr.shift, true
	}
	return hid.KeyBoardKeyInvalid, false, false
}

// runeMap is the US-QWERTY rune -> (key, shift) table used by type_text.
var runeMap = buildRuneMap()

func buildRuneMap() map[rune]shiftedRune {
	m := map[rune]shiftedRune{
		' ':  {hid.KeyboardKeySpace, false},
		'\n': {hid.KeyboardKeyReturn, false},
		'\r': {hid.KeyboardKeyReturn, false},
		'\t': {hid.KeyboardKeyTab, false},
		'-':  {hid.KeyboardKeyMinus, false},
		'_':  {hid.KeyboardKeyMinus, true},
		'=':  {hid.KeyboardKeyEqual, false},
		'+':  {hid.KeyboardKeyEqual, true},
		'[':  {hid.KeyboardKeyOpenBracket, false},
		'{':  {hid.KeyboardKeyOpenBracket, true},
		']':  {hid.KeyboardKeyCloseBracket, false},
		'}':  {hid.KeyboardKeyCloseBracket, true},
		'\\': {hid.KeyboardKeyBackSlash, false},
		'|':  {hid.KeyboardKeyBackSlash, true},
		';':  {hid.KeyboardKeySemicolon, false},
		':':  {hid.KeyboardKeySemicolon, true},
		'\'': {hid.KeyboardKeyQuote, false},
		'"':  {hid.KeyboardKeyQuote, true},
		',':  {hid.KeyboardKeyComma, false},
		'<':  {hid.KeyboardKeyComma, true},
		'.':  {hid.KeyboardKeyPeriod, false},
		'>':  {hid.KeyboardKeyPeriod, true},
		'/':  {hid.KeyboardKeyForwardSlash, false},
		'?':  {hid.KeyboardKeyForwardSlash, true},
		'`':  {hid.KeyboardKeyBackQuote, false},
		'~':  {hid.KeyboardKeyBackQuote, true},
	}
	// Lowercase + uppercase letters.
	for i := range 26 {
		key := hid.KeyboardKeyA + hid.KeyboardKey(i)
		m[rune('a'+i)] = shiftedRune{key, false}
		m[rune('A'+i)] = shiftedRune{key, true}
	}
	// Digits and their shifted symbols on the number row.
	shifted := []rune{')', '!', '@', '#', '$', '%', '^', '&', '*', '('}
	for i := range 10 {
		key := hid.KeyboardKey0 + hid.KeyboardKey(i)
		m[rune('0'+i)] = shiftedRune{key, false}
		m[shifted[i]] = shiftedRune{key, true}
	}
	return m
}
