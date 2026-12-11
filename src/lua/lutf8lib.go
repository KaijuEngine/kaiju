// LuaPort: resources/lua-5.5.1/src/lutf8lib.c
//
// 1:1 port of the Lua 5.5.1 UTF-8 library: char, charpattern, codepoint,
// codes, len, offset.
//
// See PORTING.md for the porting plan and conventions.

package lua

import "unsafe"

const MAXUNICODE = 0x10FFFF
const MAXUTF = 0x7FFFFFFF

const MSGInvalid = "invalid UTF-8 code"

// iscont reports whether c is a UTF-8 continuation byte.
func iscont(c byte) bool { return (c & 0xC0) == 0x80 }

// u_posrelat translates a relative string position.
func u_posrelat(pos Integer, len uint64) Integer {
	if pos >= 0 {
		return pos
	}
	if 0-uint64(pos) > len {
		return 0
	}
	return Integer(len) + pos + 1
}

var utf8Limits = []uint32{^uint32(0), 0x80, 0x800, 0x10000, 0x200000, 0x4000000}

// utf8_decode decodes one UTF-8 sequence.
func utf8_decode(s *byte, val *uint32, strict bool) *byte {
	var res uint32
	count := 0
	c := byteAt(s, 0)
	if c < 0x80 {
		res = uint32(c)
	} else if c >= 0xfe {
		return nil
	} else {
		cc := c
		for cc&0x40 != 0 { // while it needs continuation bytes: c <<= 1 in C
			count++
			cb := byteAt(s, count) // read next byte (s[++count])
			if !iscont(cb) {
				return nil
			}
			res = (res << 6) | uint32(cb&0x3F) // add lower 6 bits
		cc <<= 1
	}
	// C uses the SHIFTED c after the loop: res |= (c & 0x7F) << (count*5)
	res |= uint32(cc&0x7F) << (count * 5)
		if res > MAXUTF || res < utf8Limits[count] {
			return nil
		}
	}
	if strict {
		if res > MAXUNICODE || (0xD800 <= res && res <= 0xDFFF) {
			return nil
		}
	}
	if val != nil {
		*val = res
	}
	return (*byte)(unsafe.Add(unsafe.Pointer(s), count+1))
}

// utflen is utf8.len.
func utflen(L *State) int {
	var n Integer
	var len uint64
	s := LuaL_CheckLString(L, 1, &len)
	posi := u_posrelat(LuaL_OptInteger(L, 2, 1), len)
	posj := u_posrelat(LuaL_OptInteger(L, 3, -1), len)
	lax := ToBoolean(L, 4)
	LuaL_ArgCheck(L, 1 <= posi && posi-1 <= Integer(len), 2, bytePtrFromString("initial position out of bounds"))
	LuaL_ArgCheck(L, posj-1 < Integer(len), 3, bytePtrFromString("final position out of bounds"))
	posi--
	posj--
	for posi <= posj {
		s1 := utf8_decode((*byte)(unsafe.Add(unsafe.Pointer(s), int(posi))), nil, lax == 0)
		if s1 == nil {
			LuaL_PushFail(L)
			PushInteger(L, posi+1)
			return 2
		}
		posi = Integer(uintptr(unsafe.Pointer(s1)) - uintptr(unsafe.Pointer(s)))
		n++
	}
	PushInteger(L, n)
	return 1
}

// codepoint is utf8.codepoint.
func codepoint(L *State) int {
	var len uint64
	s := LuaL_CheckLString(L, 1, &len)
	posi := u_posrelat(LuaL_OptInteger(L, 2, 1), len)
	pose := u_posrelat(LuaL_OptInteger(L, 3, posi), len)
	lax := ToBoolean(L, 4)
	var n int
	var se *byte
	LuaL_ArgCheck(L, posi >= 1, 2, bytePtrFromString("out of bounds"))
	LuaL_ArgCheck(L, pose <= Integer(len), 3, bytePtrFromString("out of bounds"))
	if posi > pose {
		return 0
	}
	if pose-posi >= INT_MAX {
		return LuaL_Error(L, bytePtrFromString("string slice too long"))
	}
	n = int(pose-posi) + 1
	LuaL_CheckStack(L, n, bytePtrFromString("string slice too long"))
	n = 0
	se = (*byte)(unsafe.Add(unsafe.Pointer(s), int(pose)))
	for ss := (*byte)(unsafe.Add(unsafe.Pointer(s), int(posi-1))); uintptr(unsafe.Pointer(ss)) < uintptr(unsafe.Pointer(se)); {
		var code uint32
		ss = utf8_decode(ss, &code, lax == 0)
		if ss == nil {
			return LuaL_Error(L, bytePtrFromString(MSGInvalid))
		}
		PushInteger(L, Integer(code))
		n++
	}
	return n
}

// pushutfchar pushes a UTF-8 char for the codepoint at arg.
func pushutfchar(L *State, arg int) {
	code := Unsigned(LuaL_CheckInteger(L, arg))
	LuaL_ArgCheck(L, code <= MAXUTF, arg, bytePtrFromString("value out of range"))
	PushFString(L, bytePtrFromString("%U"), Integer(code))
}

// utfchar is utf8.char.
func utfchar(L *State) int {
	n := GetTop(L)
	if n == 1 {
		pushutfchar(L, 1)
	} else {
		var b LuaL_Buffer
		LuaL_BuffInit(L, &b)
		for i := 1; i <= n; i++ {
			pushutfchar(L, i)
			LuaL_AddValue(&b)
		}
		LuaL_PushResult(&b)
	}
	return 1
}

// byteoffset is utf8.offset.
func byteoffset(L *State) int {
	var len uint64
	s := LuaL_CheckLString(L, 1, &len)
	n := LuaL_CheckInteger(L, 2)
	posi := Integer(1)
	if n < 0 {
		posi = Integer(len) + 1
	}
	posi = u_posrelat(LuaL_OptInteger(L, 3, posi), len)
	LuaL_ArgCheck(L, 1 <= posi && posi-1 <= Integer(len), 3, bytePtrFromString("position out of bounds"))
	posi--
	if n == 0 {
		for posi > 0 && iscont(byteAt(s, int(posi))) {
			posi--
		}
	} else {
		if iscont(byteAt(s, int(posi))) {
			return LuaL_Error(L, bytePtrFromString("initial position is a continuation byte"))
		}
		if n < 0 {
			for n < 0 && posi > 0 {
				for {
					posi--
					if posi <= 0 || !iscont(byteAt(s, int(posi))) {
						break
					}
				}
				n++
			}
		} else {
			n--
			for n > 0 && posi < Integer(len) {
				for {
					posi++
					if !iscont(byteAt(s, int(posi))) {
						break
					}
				}
				n--
			}
		}
	}
	if n != 0 {
		LuaL_PushFail(L)
		return 1
	}
	PushInteger(L, posi+1)
	if byteAt(s, int(posi))&0x80 != 0 {
		if iscont(byteAt(s, int(posi))) {
			return LuaL_Error(L, bytePtrFromString("initial position is a continuation byte"))
		}
		for iscont(byteAt(s, int(posi+1))) {
			posi++
		}
	}
	PushInteger(L, posi+1)
	return 2
}

// iter_aux is the aux function for utf8.codes.
func iter_aux(L *State, strict bool) int {
	var len uint64
	s := LuaL_CheckLString(L, 1, &len)
	n := Unsigned(ToIntegerX(L, 2, nil))
	if n < Unsigned(len) {
		for iscont(byteAt(s, int(n))) {
			n++
		}
	}
	if n >= Unsigned(len) {
		return 0
	}
	var code uint32
	next := utf8_decode((*byte)(unsafe.Add(unsafe.Pointer(s), int(n))), &code, strict)
	if next == nil || iscont(byteAt(next, 0)) {
		return LuaL_Error(L, bytePtrFromString(MSGInvalid))
	}
	PushInteger(L, Integer(n+1))
	PushInteger(L, Integer(code))
	return 2
}

// iter_auxstrict / iter_auxlax are the strict/lax variants.
func iter_auxstrict(L *State) int { return iter_aux(L, true) }
func iter_auxlax(L *State) int    { return iter_aux(L, false) }

// iter_codes is utf8.codes.
func iter_codes(L *State) int {
	lax := ToBoolean(L, 2)
	s := LuaL_CheckString(L, 1)
	LuaL_ArgCheck(L, !iscont(byteAt(s, 0)), 1, bytePtrFromString(MSGInvalid))
	if lax != 0 {
		PushCClosure(L, iter_auxlax, 0)
	} else {
		PushCClosure(L, iter_auxstrict, 0)
	}
	PushValue(L, 1)
	PushInteger(L, 0)
	return 3
}

// UTF8PATT is the pattern for a single UTF-8 character.
const UTF8PATT = "[\x00-\x7F\xC2-\xFD][\x80-\xBF]*"

var utf8Funcs = []LuaL_Reg{
	{"offset", byteoffset},
	{"codepoint", codepoint},
	{"char", utfchar},
	{"len", utflen},
	{"codes", iter_codes},
	{"charpattern", nil},
	{"", nil},
}

// luaopen_utf8 opens the UTF-8 library.
func luaopen_utf8(L *State) int {
	LuaL_NewLib(L, utf8Funcs)
	PushLString(L, bytePtrFromString(UTF8PATT), uint64(len(UTF8PATT)))
	SetField(L, -2, bytePtrFromString("charpattern"))
	return 1
}
