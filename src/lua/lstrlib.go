// LuaPort: resources/lua-5.5.1/src/lstrlib.c
//
// 1:1 port of the Lua 5.5.1 string library: len, sub, reverse, lower, upper,
// rep, byte, char, dump, format, pattern matching (find/match/gmatch/gsub),
// pack/unpack/packsize, plus the string metatable with arithmetic metamethods.
//
// See PORTING.md for the porting plan and conventions.

package lua

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"
	"unsafe"
)

const LUA_MAXCAPTURES = 32

// str_len is string.len.
func str_len(L *State) int {
	var l uint64
	LuaL_CheckLString(L, 1, &l)
	PushInteger(L, Integer(l))
	return 1
}

// posrelatI translates a relative position (lstrlib.c).
func posrelatI(pos Integer, len uint64) uint64 {
	if pos > 0 {
		return uint64(pos)
	} else if pos == 0 {
		return 1
	} else if pos < -Integer(len) {
		return 1
	}
	return len + uint64(pos) + 1
}

// getendpos gets an optional ending position (lstrlib.c).
func getendpos(L *State, arg int, def Integer, len uint64) uint64 {
	pos := LuaL_OptInteger(L, arg, def)
	if pos > Integer(len) {
		return len
	} else if pos >= 0 {
		return uint64(pos)
	} else if pos < -Integer(len) {
		return 0
	}
	return len + uint64(pos) + 1
}

// str_sub is string.sub.
func str_sub(L *State) int {
	var l uint64
	s := LuaL_CheckLString(L, 1, &l)
	start := posrelatI(LuaL_CheckInteger(L, 2), l)
	end := getendpos(L, 3, -1, l)
	if start <= end {
		PushLString(L, (*byte)(unsafe.Add(unsafe.Pointer(s), int(start-1))), end-start+1)
	} else {
		PushLString(L, bytePtrFromString(""), 0)
	}
	return 1
}

// str_reverse is string.reverse.
func str_reverse(L *State) int {
	var l, i uint64
	var b LuaL_Buffer
	s := LuaL_CheckLString(L, 1, &l)
	p := LuaL_BuffInitSize(L, &b, l)
	for i = 0; i < l; i++ {
		*(*byte)(unsafe.Add(unsafe.Pointer(p), int(i))) = byteAt(s, int(l-i-1))
	}
	LuaL_PushResultSize(&b, l)
	return 1
}

// str_lower is string.lower.
func str_lower(L *State) int {
	var l, i uint64
	var b LuaL_Buffer
	s := LuaL_CheckLString(L, 1, &l)
	p := LuaL_BuffInitSize(L, &b, l)
	for i = 0; i < l; i++ {
		c := byteAt(s, int(i))
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		*(*byte)(unsafe.Add(unsafe.Pointer(p), int(i))) = c
	}
	LuaL_PushResultSize(&b, l)
	return 1
}

// str_upper is string.upper.
func str_upper(L *State) int {
	var l, i uint64
	var b LuaL_Buffer
	s := LuaL_CheckLString(L, 1, &l)
	p := LuaL_BuffInitSize(L, &b, l)
	for i = 0; i < l; i++ {
		c := byteAt(s, int(i))
		if c >= 'a' && c <= 'z' {
			c -= 'a' - 'A'
		}
		*(*byte)(unsafe.Add(unsafe.Pointer(p), int(i))) = c
	}
	LuaL_PushResultSize(&b, l)
	return 1
}

// str_rep is string.rep.
func str_rep(L *State) int {
	var len, lsep uint64
	s := LuaL_CheckLString(L, 1, &len)
	n := LuaL_CheckInteger(L, 2)
	sep := LuaL_OptLString(L, 3, bytePtrFromString(""), &lsep)
	if n <= 0 || (len|lsep) == 0 {
		PushLString(L, bytePtrFromString(""), 0)
	} else if len > uint64(MAX_SIZE)-lsep || Integer(len+lsep) > Integer(uint64(MAX_SIZE))/n {
		return LuaL_Error(L, bytePtrFromString("resulting string too large"))
	} else {
		totalLen := uint64(n)*(len+lsep) - lsep
		var b LuaL_Buffer
		p := LuaL_BuffInitSize(L, &b, totalLen)
		for n > 1 {
			memcpy(p, s, int(len))
			p = (*byte)(unsafe.Add(unsafe.Pointer(p), int(len)))
			if lsep > 0 {
				memcpy(p, sep, int(lsep))
				p = (*byte)(unsafe.Add(unsafe.Pointer(p), int(lsep)))
			}
			n--
		}
		memcpy(p, s, int(len))
		LuaL_PushResultSize(&b, totalLen)
	}
	return 1
}

// str_byte is string.byte.
func str_byte(L *State) int {
	var l uint64
	s := LuaL_CheckLString(L, 1, &l)
	pi := LuaL_OptInteger(L, 2, 1)
	posi := posrelatI(pi, l)
	pose := getendpos(L, 3, pi, l)
	var n, i int
	if posi > pose {
		return 0
	}
	if pose-posi >= uint64(INT_MAX) {
		return LuaL_Error(L, bytePtrFromString("string slice too long"))
	}
	n = int(pose-posi) + 1
	LuaL_CheckStack(L, n, bytePtrFromString("string slice too long"))
	for i = 0; i < n; i++ {
		PushInteger(L, Integer(byteAt(s, int(posi+uint64(i)-1))))
	}
	return n
}

// str_char is string.char.
func str_char(L *State) int {
	n := GetTop(L)
	var i int
	var b LuaL_Buffer
	p := LuaL_BuffInitSize(L, &b, uint64(n))
	for i = 1; i <= n; i++ {
		c := Unsigned(LuaL_CheckInteger(L, i))
		LuaL_ArgCheck(L, c <= 255, i, bytePtrFromString("value out of range"))
		*(*byte)(unsafe.Add(unsafe.Pointer(p), i-1)) = byte(c)
	}
	LuaL_PushResultSize(&b, uint64(n))
	return 1
}

// str_Writer is the writer for string.dump.
type strWriter struct {
	Init int
	B    LuaL_Buffer
}

// writer is the Lua writer for string.dump.
func writer(L *State, p unsafe.Pointer, size uintptr, ud any) int {
	state := ud.(*strWriter)
	if state.Init == 0 {
		state.Init = 1
		LuaL_BuffInit(L, &state.B)
	}
	if p == nil {
		LuaL_PushResult(&state.B)
		Replace(L, 1)
	} else {
		LuaL_AddLString(&state.B, (*byte)(p), uint64(size))
	}
	return 0
}

// str_dump is string.dump.
func str_dump(L *State) int {
	var state strWriter
	strip := ToBoolean(L, 2)
	LuaL_ArgCheck(L, Type(L, 1) == LUA_TFUNCTION && IsCFunction(L, 1) == 0, 1, bytePtrFromString("Lua function expected"))
	PushValue(L, 1)
	state.Init = 0
	Dump(L, writer, &state, strip)
	SetTop(L, 1)
	return 1
}

// ---- Metamethods (string arithmetic) ---------------------------------------

// tonum checks whether arg is a number or numerical string.
func tonum(L *State, arg int) int {
	if Type(L, arg) == LUA_TNUMBER {
		PushValue(L, arg)
		return 1
	}
	var len uint64
	s := ToLString(L, arg, &len)
	return boolToInt(s != nil && StringToNumber(L, s) == len+1)
}

// trymt tries the string metamethod.
func trymt(L *State, mtkey, opname *byte) {
	SetTop(L, 2)
	if Type(L, 2) == LUA_TSTRING || LuaL_GetMetaField(L, 2, goString(mtkey)) == 0 {
		LuaL_Error(L, bytePtrFromString("attempt to %s a '%s' with a '%s'"),
			opname, LuaL_TypeName(L, -2), LuaL_TypeName(L, -1))
	}
	Insert(L, -3)
	Call(L, 2, 1)
}

// arith is the generic arithmetic metamethod for strings.
func arith(L *State, op int, mtname *byte) int {
	if tonum(L, 1) != 0 && tonum(L, 2) != 0 {
		Arith(L, op)
	} else {
		trymt(L, mtname, (*byte)(unsafe.Add(unsafe.Pointer(mtname), 2)))
	}
	return 1
}

func arith_add(L *State) int { return arith(L, LUA_OPADD, bytePtrFromString("__add")) }
func arith_sub(L *State) int { return arith(L, LUA_OPSUB, bytePtrFromString("__sub")) }
func arith_mul(L *State) int { return arith(L, LUA_OPMUL, bytePtrFromString("__mul")) }
func arith_mod(L *State) int { return arith(L, LUA_OPMOD, bytePtrFromString("__mod")) }
func arith_pow(L *State) int { return arith(L, LUA_OPPOW, bytePtrFromString("__pow")) }
func arith_div(L *State) int { return arith(L, LUA_OPDIV, bytePtrFromString("__div")) }
func arith_idiv(L *State) int {
	return arith(L, LUA_OPIDIV, bytePtrFromString("__idiv"))
}
func arith_unm(L *State) int {
	return arith(L, LUA_OPUNM, bytePtrFromString("__unm"))
}

var stringMetaMethods = []LuaL_Reg{
	{"__add", arith_add},
	{"__sub", arith_sub},
	{"__mul", arith_mul},
	{"__mod", arith_mod},
	{"__pow", arith_pow},
	{"__div", arith_div},
	{"__idiv", arith_idiv},
	{"__unm", arith_unm},
	{"__index", nil},
	{"", nil},
}

// ---- Pattern matching -------------------------------------------------------

const (
	CAP_UNFINISHED = -1
	CAP_POSITION   = -2
)

// MatchState is the pattern matching state.
type MatchState struct {
	SrcInit   *byte
	SrcEnd    *byte
	PEnd      *byte
	L         *State
	Matchdepth int
	Level     int
	Capture   [LUA_MAXCAPTURES]Capture
}

// Capture is a single capture (init + len).
type Capture struct {
	Init *byte
	Len  int64
}

const MAXCCALLS = 200

const L_ESC = '%'
const SPECIALS = "^$*+?.([%-"

// check_capture checks a capture index.
func check_capture(ms *MatchState, l int) int {
	l -= '1'
	if l < 0 || l >= ms.Level || ms.Capture[l].Len == CAP_UNFINISHED {
		LuaL_Error(ms.L, bytePtrFromString("invalid capture index %%%d"), Integer(l+1))
	}
	return l
}

// capture_to_close finds an unfinished capture.
func capture_to_close(ms *MatchState) int {
	level := ms.Level
	for level--; level >= 0; level-- {
		if ms.Capture[level].Len == CAP_UNFINISHED {
			return level
		}
	}
	LuaL_Error(ms.L, bytePtrFromString("invalid pattern capture"))
	return 0
}

// classend returns the end of a pattern class.
func classend(ms *MatchState, p *byte) *byte {
	c := byteAt(p, 0)
	p = (*byte)(unsafe.Add(unsafe.Pointer(p), 1))
	switch c {
	case L_ESC:
		if uintptr(unsafe.Pointer(p)) >= uintptr(unsafe.Pointer(ms.PEnd)) {
			LuaL_Error(ms.L, bytePtrFromString("malformed pattern (ends with '%%')"))
		}
		return (*byte)(unsafe.Add(unsafe.Pointer(p), 1))
	case '[':
		if byteAt(p, 0) == '^' {
			p = (*byte)(unsafe.Add(unsafe.Pointer(p), 1))
		}
		for {
			if uintptr(unsafe.Pointer(p)) >= uintptr(unsafe.Pointer(ms.PEnd)) {
				LuaL_Error(ms.L, bytePtrFromString("malformed pattern (missing ']')"))
			}
			c := byteAt(p, 0)
			p = (*byte)(unsafe.Add(unsafe.Pointer(p), 1))
			if c == L_ESC && uintptr(unsafe.Pointer(p)) < uintptr(unsafe.Pointer(ms.PEnd)) {
				p = (*byte)(unsafe.Add(unsafe.Pointer(p), 1))
			}
			if byteAt(p, 0) == ']' {
				break
			}
		}
		return (*byte)(unsafe.Add(unsafe.Pointer(p), 1))
	default:
		return p
	}
}

// matchClass tests a character against a pattern class.
func matchClass(c, cl int) int {
	var res bool
	switch lower(byte(cl)) {
	case 'a':
		res = isAlpha(byte(c))
	case 'c':
		res = isCntrl(byte(c))
	case 'd':
		res = isDigit(byte(c))
	case 'g':
		res = isGraph(byte(c))
	case 'l':
		res = isLower(byte(c))
	case 'p':
		res = isPunct(byte(c))
	case 's':
		res = isSpace(byte(c))
	case 'u':
		res = isUpper(byte(c))
	case 'w':
		res = isAlnum(byte(c))
	case 'x':
		res = isXDigit(byte(c))
	case 'z':
		res = c == 0
	default:
		if cl == c {
			return 1
		}
		return 0
	}
	if isLower(byte(cl)) {
		return boolToInt(res)
	}
	return boolToInt(!res)
}

// ---- Character classification helpers (C ctype on unsigned char) -----------

func lower(c byte) byte {
	if c >= 'A' && c <= 'Z' {
		return c + ('a' - 'A')
	}
	return c
}

func isAlpha(c byte) bool  { return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') }
func isDigit(c byte) bool  { return c >= '0' && c <= '9' }
func isXDigit(c byte) bool { return isDigit(c) || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F') }
func isCntrl(c byte) bool  { return c < 0x20 || c == 0x7f }
func isGraph(c byte) bool  { return c > 0x20 && c < 0x7f }
func isLower(c byte) bool  { return c >= 'a' && c <= 'z' }
func isUpper(c byte) bool  { return c >= 'A' && c <= 'Z' }
func isPunct(c byte) bool {
	return (c >= '!' && c <= '/') || (c >= ':' && c <= '@') || (c >= '[' && c <= '`') || (c >= '{' && c <= '~')
}
func isSpace(c byte) bool  { return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' || c == '\v' }

// matchbracketclass tests a character against a bracket class.
func matchbracketclass(c int, p *byte, ec *byte) int {
	sig := 1
	if byteAt(p, 1) == '^' {
		sig = 0
		p = (*byte)(unsafe.Add(unsafe.Pointer(p), 1))
	}
	for {
		p = (*byte)(unsafe.Add(unsafe.Pointer(p), 1))
		if uintptr(unsafe.Pointer(p)) >= uintptr(unsafe.Pointer(ec)) {
			break
		}
		if byteAt(p, 0) == L_ESC {
			p = (*byte)(unsafe.Add(unsafe.Pointer(p), 1))
			if matchClass(c, int(byteAt(p, 0))) != 0 {
				return sig
			}
		} else if byteAt(p, 1) == '-' && uintptr(unsafe.Pointer((*byte)(unsafe.Add(unsafe.Pointer(p), 2)))) < uintptr(unsafe.Pointer(ec)) {
			p = (*byte)(unsafe.Add(unsafe.Pointer(p), 2))
			// C: p += 2; then range is cast_uchar(*(p-2)) <= c <= cast_uchar(*p)
			if int(byteAt(p, -2)) <= c && c <= int(byteAt(p, 0)) {
				return sig
			}
		} else if int(byteAt(p, 0)) == c {
			return sig
		}
	}
	if sig != 0 {
		return 0
	}
	return 1
}

// byteDiff2 is a helper returning the byte at (p + offset).
func byteDiff2(p *byte, off int) int {
	return int(byteAt(p, off))
}

// singlematch tests a single character match.
func singlematch(ms *MatchState, s, p, ep *byte) int {
	if uintptr(unsafe.Pointer(s)) >= uintptr(unsafe.Pointer(ms.SrcEnd)) {
		return 0
	}
	c := int(byteAt(s, 0))
	switch byteAt(p, 0) {
	case '.':
		return 1
	case L_ESC:
		return matchClass(c, int(byteAt(p, 1)))
	case '[':
		return matchbracketclass(c, p, (*byte)(unsafe.Add(unsafe.Pointer(ep), -1)))
	default:
		return boolToInt(int(byteAt(p, 0)) == c)
	}
}

// matchbalance matches a balanced string (%b).
func matchbalance(ms *MatchState, s, p *byte) *byte {
	if uintptr(unsafe.Pointer(p)) >= uintptr(unsafe.Pointer((*byte)(unsafe.Add(unsafe.Pointer(ms.PEnd), -1)))) {
		LuaL_Error(ms.L, bytePtrFromString("malformed pattern (missing arguments to '%%b')"))
	}
	if byteAt(s, 0) != byteAt(p, 0) {
		return nil
	}
	b := byteAt(p, 0)
	e := byteAt(p, 1)
	cont := 1
	for {
		s = (*byte)(unsafe.Add(unsafe.Pointer(s), 1))
		if uintptr(unsafe.Pointer(s)) >= uintptr(unsafe.Pointer(ms.SrcEnd)) {
			break
		}
		if byteAt(s, 0) == e {
			cont--
			if cont == 0 {
				return (*byte)(unsafe.Add(unsafe.Pointer(s), 1))
			}
		} else if byteAt(s, 0) == b {
			cont++
		}
	}
	return nil
}

// maxExpand matches with maximum repetitions.
func maxExpand(ms *MatchState, s, p, ep *byte) *byte {
	i := int64(0)
	for singlematch(ms, (*byte)(unsafe.Add(unsafe.Pointer(s), int(i))), p, ep) != 0 {
		i++
	}
	for i >= 0 {
		res := match(ms, (*byte)(unsafe.Add(unsafe.Pointer(s), int(i))), (*byte)(unsafe.Add(unsafe.Pointer(ep), 1)))
		if res != nil {
			return res
		}
		i--
	}
	return nil
}

// minExpand matches with minimum repetitions.
func minExpand(ms *MatchState, s, p, ep *byte) *byte {
	for {
		res := match(ms, s, (*byte)(unsafe.Add(unsafe.Pointer(ep), 1)))
		if res != nil {
			return res
		}
		if singlematch(ms, s, p, ep) != 0 {
			s = (*byte)(unsafe.Add(unsafe.Pointer(s), 1))
		} else {
			return nil
		}
	}
}

// startCapture starts a capture.
func startCapture(ms *MatchState, s, p *byte, what int) *byte {
	level := ms.Level
	if level >= LUA_MAXCAPTURES {
		LuaL_Error(ms.L, bytePtrFromString("too many captures"))
	}
	ms.Capture[level].Init = s
	ms.Capture[level].Len = int64(what)
	ms.Level = level + 1
	res := match(ms, s, p)
	if res == nil {
		ms.Level--
	}
	return res
}

// endCapture ends a capture.
func endCapture(ms *MatchState, s, p *byte) *byte {
	l := capture_to_close(ms)
	ms.Capture[l].Len = int64(uintptr(unsafe.Pointer(s)) - uintptr(unsafe.Pointer(ms.Capture[l].Init)))
	res := match(ms, s, p)
	if res == nil {
		ms.Capture[l].Len = CAP_UNFINISHED
	}
	return res
}

// matchCapture matches a previous capture.
func matchCapture(ms *MatchState, s *byte, l int) *byte {
	l = check_capture(ms, l)
	len := uint64(ms.Capture[l].Len)
	if uint64(uintptr(unsafe.Pointer(ms.SrcEnd))-uintptr(unsafe.Pointer(s))) >= len &&
		memeq(ms.Capture[l].Init, s, int(len)) {
		return (*byte)(unsafe.Add(unsafe.Pointer(s), int(len)))
	}
	return nil
}

// match is the recursive pattern matcher (lstrlib.c match).
// The C version uses goto init as a tail-call optimization; in Go we use
// a loop where the cases that would 'goto init' set cont=true and
// 'continue', while all other cases fall out and return the result.
func match(ms *MatchState, s, p *byte) *byte {
	if ms.Matchdepth == 0 {
		LuaL_Error(ms.L, bytePtrFromString("pattern too complex"))
	}
	ms.Matchdepth--
	for {
		if uintptr(unsafe.Pointer(p)) == uintptr(unsafe.Pointer(ms.PEnd)) {
			break
		}
		cont := false
		switch byteAt(p, 0) {
		case '(':
			if byteAt(p, 1) == ')' {
				s = startCapture(ms, s, (*byte)(unsafe.Add(unsafe.Pointer(p), 2)), CAP_POSITION)
			} else {
				s = startCapture(ms, s, (*byte)(unsafe.Add(unsafe.Pointer(p), 1)), CAP_UNFINISHED)
			}
		case ')':
			s = endCapture(ms, s, (*byte)(unsafe.Add(unsafe.Pointer(p), 1)))
		case '$':
			if uintptr(unsafe.Pointer((*byte)(unsafe.Add(unsafe.Pointer(p), 1)))) != uintptr(unsafe.Pointer(ms.PEnd)) {
				// fall through to dflt
				var ep *byte
				_ = ep
				// handled by dfltFlag below
				cont = dfltMatch(ms, &s, &p)
				break
			}
			if uintptr(unsafe.Pointer(s)) != uintptr(unsafe.Pointer(ms.SrcEnd)) {
				s = nil
			}
		case L_ESC:
			switch byteAt(p, 1) {
			case 'b':
				s = matchbalance(ms, s, (*byte)(unsafe.Add(unsafe.Pointer(p), 2)))
				if s != nil {
					p = (*byte)(unsafe.Add(unsafe.Pointer(p), 4))
					cont = true
				}
			case 'f':
				p = (*byte)(unsafe.Add(unsafe.Pointer(p), 2))
			if byteAt(p, 0) != '[' {
				LuaL_Error(ms.L, bytePtrFromString("missing '[' after '%%f' in pattern"))
			}
				ep := classend(ms, p)
				var previous byte
				if uintptr(unsafe.Pointer(s)) == uintptr(unsafe.Pointer(ms.SrcInit)) {
					previous = 0
				} else {
					previous = byteAt((*byte)(unsafe.Add(unsafe.Pointer(s), -1)), 0)
				}
				if matchbracketclass(int(previous), p, (*byte)(unsafe.Add(unsafe.Pointer(ep), -1))) == 0 &&
					matchbracketclass(int(byteAt(s, 0)), p, (*byte)(unsafe.Add(unsafe.Pointer(ep), -1))) != 0 {
					p = ep
					cont = true
				} else {
					s = nil
				}
			case '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
				s = matchCapture(ms, s, int(byteAt(p, 1)))
				if s != nil {
					p = (*byte)(unsafe.Add(unsafe.Pointer(p), 2))
					cont = true
				}
			default:
				cont = dfltMatch(ms, &s, &p)
			}
		default:
			cont = dfltMatch(ms, &s, &p)
		}
		if cont {
			continue
		}
		break
	}
	ms.Matchdepth++
	return s
}

// dfltMatch handles the default pattern class case (C label dflt).
// It updates s/p and returns true if the caller must continue the loop.
func dfltMatch(ms *MatchState, s **byte, p **byte) bool {
	ep := classend(ms, *p)
	if singlematch(ms, *s, *p, ep) == 0 {
		if byteAt(ep, 0) == '*' || byteAt(ep, 0) == '?' || byteAt(ep, 0) == '-' {
			*p = (*byte)(unsafe.Add(unsafe.Pointer(ep), 1))
			return true
		}
		*s = nil
		return false
	}
	switch byteAt(ep, 0) {
	case '?':
		res := match(ms, (*byte)(unsafe.Add(unsafe.Pointer(*s), 1)), (*byte)(unsafe.Add(unsafe.Pointer(ep), 1)))
		if res != nil {
			*s = res
		} else {
			*p = (*byte)(unsafe.Add(unsafe.Pointer(ep), 1))
			return true
		}
	case '+':
		*s = (*byte)(unsafe.Add(unsafe.Pointer(*s), 1))
		*s = maxExpand(ms, *s, *p, ep)
	case '*':
		*s = maxExpand(ms, *s, *p, ep)
	case '-':
		*s = minExpand(ms, *s, *p, ep)
	default:
		*s = (*byte)(unsafe.Add(unsafe.Pointer(*s), 1))
		*p = ep
		return true
	}
	return false
}

// lmemfind finds a substring (lstrlib.c).
func lmemfind(s1 *byte, l1 uint64, s2 *byte, l2 uint64) *byte {
	if l2 == 0 {
		return s1
	} else if l2 > l1 {
		return nil
	}
	var init *byte
	l2--
	l1 = l1 - l2
	for l1 > 0 {
		init = findByte(s1, byteAt(s2, 0), l1)
		if init == nil {
			break
		}
		init = (*byte)(unsafe.Add(unsafe.Pointer(init), 1))
		if memeq(init, (*byte)(unsafe.Add(unsafe.Pointer(s2), 1)), int(l2)) {
			return (*byte)(unsafe.Add(unsafe.Pointer(init), -1))
		}
		l1 -= uint64(uintptr(unsafe.Pointer(init)) - uintptr(unsafe.Pointer(s1)))
		s1 = init
	}
	return nil
}

// findByte is memchr.
func findByte(s *byte, c byte, n uint64) *byte {
	for i := uint64(0); i < n; i++ {
		if byteAt(s, int(i)) == c {
			return (*byte)(unsafe.Add(unsafe.Pointer(s), int(i)))
		}
	}
	return nil
}

// get_onecapture gets information about the i-th capture.
func get_onecapture(ms *MatchState, i int, s, e *byte, cap **byte) int64 {
	if i >= ms.Level {
		if i != 0 {
			LuaL_Error(ms.L, bytePtrFromString("invalid capture index %%%d"), Integer(i+1))
		}
		*cap = s
		return int64(uintptr(unsafe.Pointer(e)) - uintptr(unsafe.Pointer(s)))
	}
	capl := ms.Capture[i].Len
	*cap = ms.Capture[i].Init
	if capl == CAP_UNFINISHED {
		LuaL_Error(ms.L, bytePtrFromString("unfinished capture"))
	} else if capl == CAP_POSITION {
		PushInteger(ms.L, Integer(uintptr(unsafe.Pointer(ms.Capture[i].Init))-uintptr(unsafe.Pointer(ms.SrcInit)))+1)
	}
	return capl
}

// push_onecapture pushes the i-th capture.
func push_onecapture(ms *MatchState, i int, s, e *byte) {
	var cap *byte
	l := get_onecapture(ms, i, s, e, &cap)
	if l != CAP_POSITION {
		PushLString(ms.L, cap, uint64(l))
	}
}

// push_captures pushes all captures.
func push_captures(ms *MatchState, s, e *byte) int {
	nlevels := ms.Level
	if ms.Level == 0 && s != nil {
		nlevels = 1
	}
	LuaL_CheckStack(ms.L, nlevels, bytePtrFromString("too many captures"))
	for i := 0; i < nlevels; i++ {
		push_onecapture(ms, i, s, e)
	}
	return nlevels
}

// nospecials checks whether pattern has no special characters.
func nospecials(p *byte, l uint64) int {
	upto := uint64(0)
	for {
		if strpbrkGo((*byte)(unsafe.Add(unsafe.Pointer(p), int(upto))), SPECIALS) != nil {
			return 0
		}
		upto += cstrlen((*byte)(unsafe.Add(unsafe.Pointer(p), int(upto)))) + 1
		if upto > l {
			break
		}
	}
	return 1
}

// prepstate prepares state for matches.
func prepstate(ms *MatchState, L *State, s *byte, ls uint64, p *byte, lp uint64) {
	ms.L = L
	ms.SrcInit = s
	ms.SrcEnd = (*byte)(unsafe.Add(unsafe.Pointer(s), int(ls)))
	ms.PEnd = (*byte)(unsafe.Add(unsafe.Pointer(p), int(lp)))
}

// reprepstate resets the match state.
func reprepstate(ms *MatchState) {
	ms.Matchdepth = MAXCCALLS
	ms.Level = 0
}

// str_find_aux is the core of find/match.
func str_find_aux(L *State, find int) int {
	var ls, lp uint64
	s := LuaL_CheckLString(L, 1, &ls)
	p := LuaL_CheckLString(L, 2, &lp)
	init := posrelatI(LuaL_OptInteger(L, 3, 1), ls) - 1
	if init > ls {
		LuaL_PushFail(L)
		return 1
	}
	if find != 0 && (ToBoolean(L, 4) != 0 || nospecials(p, lp) != 0) {
		s2 := lmemfind((*byte)(unsafe.Add(unsafe.Pointer(s), int(init))), ls-init, p, lp)
		if s2 != nil {
			PushInteger(L, Integer(uintptr(unsafe.Pointer(s2))-uintptr(unsafe.Pointer(s)))+1)
			PushInteger(L, Integer(uintptr(unsafe.Pointer(s2))-uintptr(unsafe.Pointer(s))+uintptr(lp)))
			return 2
		}
	} else {
		var ms MatchState
		s1 := (*byte)(unsafe.Add(unsafe.Pointer(s), int(init)))
		anchor := int(0)
		if byteAt(p, 0) == '^' {
			anchor = 1
			p = (*byte)(unsafe.Add(unsafe.Pointer(p), 1))
			lp--
		}
		prepstate(&ms, L, s, ls, p, lp)
		for {
			reprepstate(&ms)
			res := match(&ms, s1, p)
			if res != nil {
				if find != 0 {
					PushInteger(L, Integer(uintptr(unsafe.Pointer(s1))-uintptr(unsafe.Pointer(s)))+1)
					PushInteger(L, Integer(uintptr(unsafe.Pointer(res))-uintptr(unsafe.Pointer(s))))
					return push_captures(&ms, nil, nil) + 2
				}
				return push_captures(&ms, s1, res)
			}
			s1 = (*byte)(unsafe.Add(unsafe.Pointer(s1), 1))
			if uintptr(unsafe.Pointer(s1)) > uintptr(unsafe.Pointer(ms.SrcEnd)) || anchor != 0 {
				break
			}
		}
	}
	LuaL_PushFail(L)
	return 1
}

// str_find is string.find.
func str_find(L *State) int {
	return str_find_aux(L, 1)
}

// str_match is string.match.
func str_match(L *State) int {
	return str_find_aux(L, 0)
}

// GMatchState is the state for gmatch.
type GMatchState struct {
	Src       *byte
	Pattern   *byte
	LastMatch *byte
	Ms        MatchState
}

// gmatch_aux is the aux function for gmatch.
func gmatch_aux(L *State) int {
	gm := (*GMatchState)(ToUserdata(L, luaUpvalueIndex(3)))
	gm.Ms.L = L
	for src := gm.Src; uintptr(unsafe.Pointer(src)) <= uintptr(unsafe.Pointer(gm.Ms.SrcEnd)); src = (*byte)(unsafe.Add(unsafe.Pointer(src), 1)) {
		reprepstate(&gm.Ms)
		e := match(&gm.Ms, src, gm.Pattern)
		if e != nil && e != gm.LastMatch {
			gm.Src = e
			gm.LastMatch = e
			return push_captures(&gm.Ms, src, e)
		}
	}
	return 0
}

// gmatch is string.gmatch.
func gmatch(L *State) int {
	var ls, lp uint64
	s := LuaL_CheckLString(L, 1, &ls)
	p := LuaL_CheckLString(L, 2, &lp)
	init := posrelatI(LuaL_OptInteger(L, 3, 1), ls) - 1
	var gm *GMatchState
	SetTop(L, 2)
	gm = (*GMatchState)(NewUserdataUV(L, uint64(unsafe.Sizeof(GMatchState{})), 0))
	if init > ls {
		init = ls + 1
	}
	prepstate(&gm.Ms, L, s, ls, p, lp)
	gm.Src = (*byte)(unsafe.Add(unsafe.Pointer(s), int(init)))
	gm.Pattern = p
	gm.LastMatch = nil
	PushCClosure(L, gmatch_aux, 3)
	return 1
}

// add_s adds a replacement string (with % escapes).
func add_s(ms *MatchState, b *LuaL_Buffer, s, e *byte) {
	var l uint64
	L := ms.L
	news := ToLString(L, 3, &l)
	for {
		p := findByte(news, L_ESC, l)
		if p == nil {
			break
		}
		LuaL_AddLString(b, news, uint64(uintptr(unsafe.Pointer(p))-uintptr(unsafe.Pointer(news))))
		p = (*byte)(unsafe.Add(unsafe.Pointer(p), 1))
		if byteAt(p, 0) == L_ESC {
			LuaL_AddChar(b, byteAt(p, 0))
		} else if byteAt(p, 0) == '0' {
			LuaL_AddLString(b, s, uint64(uintptr(unsafe.Pointer(e))-uintptr(unsafe.Pointer(s))))
		} else if isDigit(byteAt(p, 0)) {
			var cap *byte
			resl := get_onecapture(ms, int(byteAt(p, 0)-'1'), s, e, &cap)
			if resl == CAP_POSITION {
				LuaL_AddValue(b)
			} else {
				LuaL_AddLString(b, cap, uint64(resl))
			}
		} else {
			LuaL_Error(L, bytePtrFromString("invalid use of '%c' in replacement string"), Integer(L_ESC))
		}
		l -= uint64(uintptr(unsafe.Pointer((*byte)(unsafe.Add(unsafe.Pointer(p), 1)))) - uintptr(unsafe.Pointer(news)))
		news = (*byte)(unsafe.Add(unsafe.Pointer(p), 1))
	}
	LuaL_AddLString(b, news, l)
}

// add_value adds the replacement value to the buffer.
func add_value(ms *MatchState, b *LuaL_Buffer, s, e *byte, tr int) int {
	L := ms.L
	switch tr {
	case LUA_TFUNCTION:
		var n int
		PushValue(L, 3)
		n = push_captures(ms, s, e)
		Call(L, n, 1)
	case LUA_TTABLE:
		push_onecapture(ms, 0, s, e)
		GetTable(L, 3)
	default:
		add_s(ms, b, s, e)
		return 1
	}
	if ToBoolean(L, -1) == 0 {
		Pop(L, 1)
		LuaL_AddLString(b, s, uint64(uintptr(unsafe.Pointer(e))-uintptr(unsafe.Pointer(s))))
		return 0
	} else if IsString(L, -1) == 0 {
		LuaL_Error(L, bytePtrFromString("invalid replacement value (a %s)"), LuaL_TypeName(L, -1))
	}
	LuaL_AddValue(b)
	return 1
}

// str_gsub is string.gsub.
func str_gsub(L *State) int {
	var srcl, lp uint64
	src := LuaL_CheckLString(L, 1, &srcl)
	p := LuaL_CheckLString(L, 2, &lp)
	var lastmatch *byte
	tr := Type(L, 3)
	max_s := LuaL_OptInteger(L, 4, Integer(srcl)+1)
	anchor := int(0)
	var n Integer
	changed := 0
	var ms MatchState
	var b LuaL_Buffer
	if byteAt(p, 0) == '^' {
		anchor = 1
		p = (*byte)(unsafe.Add(unsafe.Pointer(p), 1))
		lp--
	}
	LuaL_ArgExpected(L, tr == LUA_TNUMBER || tr == LUA_TSTRING || tr == LUA_TFUNCTION || tr == LUA_TTABLE, 3, bytePtrFromString("string/function/table"))
	LuaL_BuffInit(L, &b)
	prepstate(&ms, L, src, srcl, p, lp)
	for n < max_s {
		reprepstate(&ms)
		e := match(&ms, src, p)
		if e != nil && e != lastmatch {
			n++
			changed = add_value(&ms, &b, src, e, tr) | changed
			src = e
			lastmatch = e
		} else if uintptr(unsafe.Pointer(src)) < uintptr(unsafe.Pointer(ms.SrcEnd)) {
			LuaL_AddChar(&b, byteAt(src, 0))
			src = (*byte)(unsafe.Add(unsafe.Pointer(src), 1))
		} else {
			break
		}
		if anchor != 0 {
			break
		}
	}
	if changed == 0 {
		PushValue(L, 1)
	} else {
		LuaL_AddLString(&b, src, uint64(uintptr(unsafe.Pointer(ms.SrcEnd))-uintptr(unsafe.Pointer(src))))
		LuaL_PushResult(&b)
	}
	PushInteger(L, n)
	return 2
}

// ---- String format ----------------------------------------------------------

// num2straux is the hex float formatter helper.
func num2straux(buff *byte, sz uint64, x Number) int {
	if x != x {
		writeCString(buff, sz, "nan")
		return 3
	} else if x == Number(infVal()) {
		writeCString(buff, sz, "inf")
		return 3
	} else if x == -Number(infVal()) {
		writeCString(buff, sz, "-inf")
		return 4
	} else if x == 0 {
		s := strconv.FormatFloat(x, 'g', 15, 64) + "x0p+0"
		writeCString(buff, sz, s)
		return len(s)
	}
	var eint int
	m := frexp(x, &eint)
	n := 0
	if m < 0 {
		setByteAt(buff, n, '-')
		n++
		m = -m
	}
	setByteAt(buff, n, '0')
	n++
	setByteAt(buff, n, 'x')
	n++
	m = adddigit(buff, n, m*(1<<L_NBFD))
	n++
	e := eint - L_NBFD
	if m > 0 {
		setByteAt(buff, n, '.')
		n++
		for m > 0 {
			m = adddigit(buff, n, m*16)
			n++
		}
	}
	expStr := fmt.Sprintf("p%+d", e)
	writeCString((*byte)(unsafe.Add(unsafe.Pointer(buff), n)), sz-uint64(n), expStr)
	n += len(expStr)
	return n
}

const L_NBFD = (53 - 1)%4 + 1

// adddigit adds the integer part of x to the buffer.
func adddigit(buff *byte, n int, x Number) Number {
	dd := mathFloor(x)
	d := int(dd)
	if d < 10 {
		setByteAt(buff, n, byte(d+'0'))
	} else {
		setByteAt(buff, n, byte(d-10+'a'))
	}
	return x - dd
}

// frexp is math.Frexp for float64 (uses the existing ltable.go frexp).
// This alias keeps the lstrlib code readable.

// mathFloor wraps math.Floor.
func mathFloor(x float64) float64 {
	return math.Floor(x)
}

// infVal returns positive infinity.
func infVal() float64 {
	return math.Inf(1)
}

// writeCString writes s into a buffer.
func writeCString(buf *byte, sz uint64, s string) {
	if uint64(len(s)) >= sz {
		s = s[:sz-1]
	}
	memcpy(buf, bytePtrFromString(s), len(s))
	if uint64(len(s)) < sz {
		setByteAt(buf, len(s), 0)
	}
}

// lua_number2strx formats a float in hex (lua_number2strx).
func lua_number2strx(L *State, buff *byte, sz uint32, fmt *byte, x Number) int {
	n := num2straux(buff, uint64(sz), x)
	f := goString(fmt)
	// C: fmt[SIZELENMOD] with SIZELENMOD = sizeof(LUA_NUMBER_FRMLEN) = 1
	// for the default config, i.e. the char right after '%' is 'a'/'A'.
	if len(f) > 1 && f[1] == 'A' {
		for i := 0; i < n; i++ {
			c := byteAt(buff, i)
			if c >= 'a' && c <= 'z' {
				setByteAt(buff, i, c-('a'-'A'))
			}
		}
	} else if len(f) <= 1 || f[1] != 'a' {
		LuaL_Error(L, bytePtrFromString("modifiers for format '%a'/'%A' not implemented"))
	}
	return n
}

// MAX_ITEMF is the maximum size for '%f'.
const MAX_ITEMF = 110 + 308

const MAX_ITEM = 120

const (
	L_FMTFLAGSF = "-+#0 "
	L_FMTFLAGSX = "-#0"
	L_FMTFLAGSI = "-+0 "
	L_FMTFLAGSU = "-0"
	L_FMTFLAGSC = "-"
)

const MAX_FORMAT = 32

// addquoted adds a quoted string to the buffer.
func addquoted(b *LuaL_Buffer, s *byte, l uint64) {
	LuaL_AddChar(b, '"')
	for l > 0 {
		c := byteAt(s, 0)
		if c == '"' || c == '\\' || c == '\n' {
			LuaL_AddChar(b, '\\')
			LuaL_AddChar(b, c)
		} else if isCntrl(c) {
			var buff [10]byte
			if !isDigit(byteAt((*byte)(unsafe.Add(unsafe.Pointer(s), 1)), 0)) {
				n := fmt.Sprintf("\\%d", int(c))
				writeCString(&buff[0], uint64(len(buff)), n)
				LuaL_AddString(b, &buff[0])
			} else {
				n := fmt.Sprintf("\\%03d", int(c))
				writeCString(&buff[0], uint64(len(buff)), n)
				LuaL_AddString(b, &buff[0])
			}
		} else {
			LuaL_AddChar(b, c)
		}
		s = (*byte)(unsafe.Add(unsafe.Pointer(s), 1))
		l--
	}
	LuaL_AddChar(b, '"')
}

// quotefloat serializes a float for %q.
func quotefloat(L *State, buff *byte, n Number) int {
	if n == Number(infVal()) {
		writeCString(buff, MAX_ITEM, "1e9999")
		return 6
	} else if n == -Number(infVal()) {
		writeCString(buff, MAX_ITEM, "-1e9999")
		return 7
	} else if n != n {
		writeCString(buff, MAX_ITEM, "(0/0)")
		return 5
	}
	nb := lua_number2strx(L, buff, MAX_ITEM, bytePtrFromString("%a"), n)
	b := unsafe.Slice(buff, nb)
	if findBytes(b, '.') == -1 {
		// try locale point; Go port always uses '.'
	}
	return nb
}

// findBytes finds a byte in a slice.
func findBytes(b []byte, c byte) int {
	for i, x := range b {
		if x == c {
			return i
		}
	}
	return -1
}

// addliteral adds a literal representation of a value.
func addliteral(L *State, b *LuaL_Buffer, arg int) {
	switch Type(L, arg) {
	case LUA_TSTRING:
		var len uint64
		s := ToLString(L, arg, &len)
		addquoted(b, s, len)
	case LUA_TNUMBER:
		buff := LuaL_PrepBuffSize(b, MAX_ITEM)
		var nb int
		if IsInteger(L, arg) == 0 {
			nb = quotefloat(L, buff, ToNumberX(L, arg, nil))
		} else {
			n := ToIntegerX(L, arg, nil)
			var format string
			if n == LUA_MININTEGER {
				// C: (LUAI_UACINT)n — cast to unsigned for the hex format
				format = "0x%x"
				s := fmt.Sprintf(format, uint64(n))
				writeCString(buff, MAX_ITEM, s)
				nb = len(s)
			} else {
				format = "%d"
				s := fmt.Sprintf(format, n)
				writeCString(buff, MAX_ITEM, s)
				nb = len(s)
			}
		}
		LuaL_AddSize(b, uint64(nb))
	case LUA_TNIL, LUA_TBOOLEAN:
		LuaL_TolString(L, arg, nil)
		LuaL_AddValue(b)
	default:
		LuaL_ArgError(L, arg, bytePtrFromString("value has no literal form"))
	}
}

// get2digits skips up to 2 digits.
func get2digits(s *byte) *byte {
	if isDigit(byteAt(s, 0)) {
		s = (*byte)(unsafe.Add(unsafe.Pointer(s), 1))
		if isDigit(byteAt(s, 0)) {
			s = (*byte)(unsafe.Add(unsafe.Pointer(s), 1))
		}
	}
	return s
}

// checkformat checks a conversion specification.
func checkformat(L *State, form *byte, flags string, precision bool) {
	spec := (*byte)(unsafe.Add(unsafe.Pointer(form), 1))
	fb := bytePtrFromString(flags)
	// skip flags
	for {
		c := byteAt(spec, 0)
		if c == 0 || strchrGo(fb, c) == nil {
			break
		}
		spec = (*byte)(unsafe.Add(unsafe.Pointer(spec), 1))
	}
	if byteAt(spec, 0) != '0' {
		spec = get2digits(spec)
		if byteAt(spec, 0) == '.' && precision {
			spec = (*byte)(unsafe.Add(unsafe.Pointer(spec), 1))
			spec = get2digits(spec)
		}
	}
	if !isAlpha(byteAt(spec, 0)) {
		LuaL_Error(L, bytePtrFromString("invalid conversion specification: '%s'"), form)
	}
}

// getformat gets a conversion specification.
func getformat(L *State, strfrmt, form *byte) *byte {
	// spans flags, width, precision
	l := uint64(0)
	flags := bytePtrFromString(L_FMTFLAGSF + "123456789.")
	for {
		c := byteAt(strfrmt, int(l))
		if c == 0 || strchrGo(flags, c) == nil {
			break
		}
		l++
	}
	l++
	if l >= MAX_FORMAT-10 {
		LuaL_Error(L, bytePtrFromString("invalid format (too long)"))
	}
	setByteAt(form, 0, '%')
	memcpy((*byte)(unsafe.Add(unsafe.Pointer(form), 1)), strfrmt, int(l))
	setByteAt((*byte)(unsafe.Add(unsafe.Pointer(form), 1+l)), 0, 0)
	return (*byte)(unsafe.Add(unsafe.Pointer(strfrmt), int(l-1)))
}

// addlenmod adds a length modifier into a format.
func addlenmod(form *byte, lenmod *byte) {
	l := int(cstrlen(form))
	lm := int(cstrlen(lenmod))
	spec := byteAt(form, l-1)
	memcpy((*byte)(unsafe.Add(unsafe.Pointer(form), l-1)), lenmod, lm)
	setByteAt((*byte)(unsafe.Add(unsafe.Pointer(form), l+lm-1)), 0, spec)
	setByteAt((*byte)(unsafe.Add(unsafe.Pointer(form), l+lm)), 0, 0)
}

// str_format is string.format.
func str_format(L *State) int {
	top := GetTop(L)
	arg := 1
	var sfl uint64
	strfrmt := LuaL_CheckLString(L, arg, &sfl)
	strfrmtEnd := (*byte)(unsafe.Add(unsafe.Pointer(strfrmt), int(sfl)))
	var flags string
	var b LuaL_Buffer
	LuaL_BuffInit(L, &b)
	for uintptr(unsafe.Pointer(strfrmt)) < uintptr(unsafe.Pointer(strfrmtEnd)) {
		if byteAt(strfrmt, 0) != L_ESC {
			LuaL_AddChar(&b, byteAt(strfrmt, 0))
			strfrmt = (*byte)(unsafe.Add(unsafe.Pointer(strfrmt), 1))
		} else if byteAt((*byte)(unsafe.Add(unsafe.Pointer(strfrmt), 1)), 0) == L_ESC {
			LuaL_AddChar(&b, byteAt((*byte)(unsafe.Add(unsafe.Pointer(strfrmt), 1)), 0))
			strfrmt = (*byte)(unsafe.Add(unsafe.Pointer(strfrmt), 2))
		} else {
			var form [MAX_FORMAT]byte
			maxitem := uint32(MAX_ITEM)
			buff := LuaL_PrepBuffSize(&b, uint64(maxitem))
			nb := 0
			arg++
			if arg > top {
				return LuaL_ArgError(L, arg, bytePtrFromString("no value"))
			}
			strfrmt = getformat(L, (*byte)(unsafe.Add(unsafe.Pointer(strfrmt), 1)), &form[0])
			switch byteAt(strfrmt, 0) {
			case 'c':
				checkformat(L, &form[0], L_FMTFLAGSC, false)
				// C: l_sprintf(buff, maxitem, form, (int)luaL_checkinteger(...))
				// with %c → a single byte, not a UTF-8 rune. Go's %c takes a
				// rune, so build the byte + padding ourselves.
				n := LuaL_CheckInteger(L, arg)
				ch := string([]byte{byte(n)})
				sf := goString(&form[0])
				width := 0
				left := false
				// parse width: after '%' and optional '-'
				i := 1
				if i < len(sf) && sf[i] == '-' {
					left = true
					i++
				}
				for i < len(sf) && sf[i] >= '0' && sf[i] <= '9' {
					width = width*10 + int(sf[i]-'0')
					i++
				}
				if width > len(ch) {
					if left {
						ch = ch + strings.Repeat(" ", width-len(ch))
					} else {
						ch = strings.Repeat(" ", width-len(ch)) + ch
					}
				}
				writeCString(buff, uint64(maxitem), ch)
				nb = len(ch)
			case 'd', 'i', 'u':
				flags = L_FMTFLAGSI
				if byteAt(strfrmt, 0) == 'u' {
					flags = L_FMTFLAGSU
				}
				n := LuaL_CheckInteger(L, arg)
				checkformat(L, &form[0], flags, true)
				var val any
				if byteAt(strfrmt, 0) == 'u' {
					// C: (LUAI_UACINT)n — unsigned cast for %u
					val = uint64(n)
				} else {
					val = n
				}
				s := fmt.Sprintf(stripMod(goString(&form[0])), val)
				writeCString(buff, uint64(maxitem), s)
				nb = len(s)
			case 'o', 'x', 'X':
				flags = L_FMTFLAGSX
				n := LuaL_CheckInteger(L, arg)
				checkformat(L, &form[0], flags, true)
				// C: (LUAI_UACINT)n — unsigned cast for hex/octal
				s := fmt.Sprintf(stripMod(goString(&form[0])), uint64(n))
				writeCString(buff, uint64(maxitem), s)
				nb = len(s)
			case 'a', 'A':
				checkformat(L, &form[0], L_FMTFLAGSF, true)
				nb = lua_number2strx(L, buff, maxitem, &form[0], LuaL_CheckNumber(L, arg))
			case 'f':
				maxitem = MAX_ITEMF
				buff = LuaL_PrepBuffSize(&b, uint64(maxitem))
				fallthrough
			case 'e', 'E', 'g', 'G':
				n := LuaL_CheckNumber(L, arg)
				checkformat(L, &form[0], L_FMTFLAGSF, true)
				s := fmt.Sprintf(stripMod(goString(&form[0])), n)
				writeCString(buff, uint64(maxitem), s)
				nb = len(s)
			case 'p':
				checkformat(L, &form[0], L_FMTFLAGSC, false)
				p := ToPointer(L, arg)
				if p == nil {
					// C: avoid 'printf' with NULL — replace '%p' with '%s'
					// and format "(null)"; width/'-' from 'form' still apply.
					setByteAt(&form[0], int(cstrlen(&form[0]))-1, 's')
					s := fmt.Sprintf(goString(&form[0]), "(null)")
					writeCString(buff, uint64(maxitem), s)
					nb = len(s)
				} else {
					s := fmt.Sprintf(goString(&form[0]), p)
					writeCString(buff, uint64(maxitem), s)
					nb = len(s)
				}
			case 'q':
				if byteAt(&form[2], 0) != 0 {
					return LuaL_Error(L, bytePtrFromString("specifier '%q' cannot have modifiers"))
				}
				addliteral(L, &b, arg)
			case 's':
				var l uint64
				s := LuaL_TolString(L, arg, &l)
				if byteAt(&form[2], 0) == 0 {
					LuaL_AddValue(&b)
				} else {
					LuaL_ArgCheck(L, l == cstrlen(s), arg, bytePtrFromString("string contains zeros"))
					checkformat(L, &form[0], L_FMTFLAGSC, true)
					if strchrGo(&form[0], '.') == nil && l >= 100 {
						LuaL_AddValue(&b)
					} else {
						s2 := goString(s)
						sfmt := stripMod(goString(&form[0]))
						// The format is a Go-compatible subset; do NOT escape
						// '%' here — 'sfmt' IS the format (C passes 'form'
						// directly to sprintf). Only the user's *string* data
						// may contain '%', which is handled by Sprintf's
						// verb semantics (no escaping needed for %s args).
						out := fmt.Sprintf(sfmt, s2)
						writeCString(buff, uint64(maxitem), out)
						nb = len(out)
						Pop(L, 1)
					}
				}
			default:
				return LuaL_Error(L, bytePtrFromString("invalid conversion '%s' to 'format'"), &form[0])
			}
			lua_assert(uint32(nb) < maxitem)
			LuaL_AddSize(&b, uint64(nb))
			strfrmt = (*byte)(unsafe.Add(unsafe.Pointer(strfrmt), 1))
		}
	}
	LuaL_PushResult(&b)
	return 1
}

// stripMod removes a trailing length modifier from a format.
func stripMod(f string) string {
	// Go's fmt doesn't use Lua's length modifiers (ll etc.); leave as-is.
	// Go has no '%u'/'%i' verbs: rewrite the trailing specifier:
	//   %...u -> %...d with an unsigned value (handled by caller),
	//   %...i -> %...d with a signed value.
	if len(f) >= 2 && f[len(f)-1] == 'u' && isDigitOrFlagBefore(f) {
		return f[:len(f)-1] + "d"
	}
	if len(f) >= 2 && f[len(f)-1] == 'i' && isDigitOrFlagBefore(f) {
		return f[:len(f)-1] + "d"
	}
	return f
}

// isDigitOrFlagBefore reports whether the char before the final specifier
// looks like a Go-valid format (flags/digits/'%') rather than a plain '%'.
func isDigitOrFlagBefore(f string) bool {
	if len(f) < 2 {
		return false
	}
	c := f[len(f)-2]
	return c == '%' || c == '.' || c == '-' || c == '+' || c == '0' || c == '#' || c == ' ' ||
		(c >= '0' && c <= '9') || c == 'l' || c == 'h'
}

// ---- Pack / unpack ----------------------------------------------------------

const LUAL_PACKPADBYTE = 0x00
const MAXINTSIZE = 16
const NB = 8
const MC = 255
const SZINT = 8

type KOption int

const (
	Kint KOption = iota
	Kuint
	Kfloat
	Knumber
	Kdouble
	Kchar
	Kstring
	Kzstr
	Kpadding
	Kpaddalign
	Knop
)

// Header is pack/unpack state.
type Header struct {
	L         *State
	IsLittle  int
	MaxAlign  uint
}

// initheader initializes a Header.
func initheader(L *State, h *Header) {
	h.L = L
	h.IsLittle = nativeLittle
	h.MaxAlign = 1
}

var nativeLittle int = func() int {
	var i int = 1
	if *(*byte)(unsafe.Pointer(&i)) == 1 {
		return 1
	}
	return 0
}()

// getnum reads an integer numeral.
func getnum(fmt **byte, df uint64) uint64 {
	if !isDigit(byteAt(*fmt, 0)) {
		return df
	}
	a := uint64(0)
	for isDigit(byteAt(*fmt, 0)) {
		a = a*10 + uint64(byteAt(*fmt, 0)-'0')
		*fmt = (*byte)(unsafe.Add(unsafe.Pointer(*fmt), 1))
		if !isDigit(byteAt(*fmt, 0)) || a > (uint64(MAX_SIZE)-9)/10 {
			break
		}
	}
	return a
}

// getnumlimit reads a numeral and checks limits.
func getnumlimit(h *Header, fmt **byte, df uint64) uint {
	sz := getnum(fmt, df)
	if sz-1 >= MAXINTSIZE {
		LuaL_Error(h.L, bytePtrFromString("integral size (%d) out of limits [1,%d]"), Integer(sz), MAXINTSIZE)
	}
	return uint(sz)
}

// getoption reads and classifies the next option.
func getoption(h *Header, fmt **byte, size *uint64) KOption {
	opt := byteAt(*fmt, 0)
	*fmt = (*byte)(unsafe.Add(unsafe.Pointer(*fmt), 1))
	*size = 0
	switch opt {
	case 'b':
		*size = 1
		return Kint
	case 'B':
		*size = 1
		return Kuint
	case 'h':
		*size = 2
		return Kint
	case 'H':
		*size = 2
		return Kuint
	case 'l':
		*size = 8
		return Kint
	case 'L':
		*size = 8
		return Kuint
	case 'j':
		*size = 8
		return Kint
	case 'J':
		*size = 8
		return Kuint
	case 'T':
		*size = 8
		return Kuint
	case 'f':
		*size = 4
		return Kfloat
	case 'n':
		*size = 8
		return Knumber
	case 'd':
		*size = 8
		return Kdouble
	case 'i':
		*size = uint64(getnumlimit(h, fmt, 4))
		return Kint
	case 'I':
		*size = uint64(getnumlimit(h, fmt, 4))
		return Kuint
	case 's':
		*size = uint64(getnumlimit(h, fmt, 8))
		return Kstring
	case 'c':
		*size = getnum(fmt, ^uint64(0))
		if *size == ^uint64(0) {
			LuaL_Error(h.L, bytePtrFromString("missing size for format option 'c'"))
		}
		return Kchar
	case 'z':
		return Kzstr
	case 'x':
		*size = 1
		return Kpadding
	case 'X':
		return Kpaddalign
	case ' ':
		return Knop
	case '<':
		h.IsLittle = 1
		return Knop
	case '>':
		h.IsLittle = 0
		return Knop
	case '=':
		h.IsLittle = nativeLittle
		return Knop
	case '!':
		h.MaxAlign = getnumlimit(h, fmt, 16)
		return Knop
	default:
		LuaL_Error(h.L, bytePtrFromString("invalid format option '%c'"), Integer(opt))
	}
	return Knop
}

// getdetails reads details about the next option.
func getdetails(h *Header, totalsize uint64, fmt **byte, psize *uint64, ntoalign *uint) KOption {
	opt := getoption(h, fmt, psize)
	align := *psize
	if opt == Kpaddalign {
		if byteAt(*fmt, 0) == 0 || getoption(h, fmt, &align) == Kchar || align == 0 {
			LuaL_ArgError(h.L, 1, bytePtrFromString("invalid next option for option 'X'"))
		}
	}
	if align <= 1 || opt == Kchar {
		*ntoalign = 0
	} else {
		if align > uint64(h.MaxAlign) {
			align = uint64(h.MaxAlign)
		}
		if align&(align-1) != 0 {
			*ntoalign = 0
			LuaL_ArgError(h.L, 1, bytePtrFromString("format asks for alignment not power of 2"))
		} else {
			szmoda := uint(totalsize & (align - 1))
			*ntoalign = uint((uint64(align) - uint64(szmoda)) & (uint64(align) - 1))
		}
	}
	return opt
}

// packint packs an integer with size bytes.
func packint(b *LuaL_Buffer, n Unsigned, islittle int, size uint32, neg bool) {
	buff := LuaL_PrepBuffSize(b, uint64(size))
	var i uint32
	idx := 0
	if islittle != 0 {
		idx = 0
	} else {
		idx = int(size) - 1
	}
	*(*byte)(unsafe.Add(unsafe.Pointer(buff), idx)) = byte(n & MC)
	for i = 1; i < size; i++ {
		n >>= NB
		idx := 0
		if islittle != 0 {
			idx = int(i)
		} else {
			idx = int(size) - 1 - int(i)
		}
		*(*byte)(unsafe.Add(unsafe.Pointer(buff), idx)) = byte(n & MC)
	}
	if neg && size > SZINT {
		for i := SZINT; i < int(size); i++ {
			idx := 0
			if islittle != 0 {
				idx = i
			} else {
				idx = int(size) - 1 - i
			}
			*(*byte)(unsafe.Add(unsafe.Pointer(buff), idx)) = byte(MC)
		}
	}
	LuaL_AddSize(b, uint64(size))
}

// copywithendian copies bytes correcting endianness.
func copywithendian(dest, src *byte, size uint32, islittle int) {
	if islittle == nativeLittle {
		memcpy(dest, src, int(size))
		return
	}
	for i := uint32(0); i < size; i++ {
		*(*byte)(unsafe.Add(unsafe.Pointer(dest), int(size-1-i))) = byteAt(src, int(i))
	}
}

// str_pack is string.pack.
func str_pack(L *State) int {
	var b LuaL_Buffer
	var h Header
	fmtStr := LuaL_CheckString(L, 1)
	arg := 1
	var totalsize uint64
	initheader(L, &h)
	PushNil(L)
	LuaL_BuffInit(L, &b)
	for {
		var ntoalign uint
		var size uint64
		opt := getdetails(&h, totalsize, &fmtStr, &size, &ntoalign)
		LuaL_ArgCheck(L, size+uint64(ntoalign) <= MAX_SIZE-totalsize, arg, bytePtrFromString("result too long"))
		totalsize += uint64(ntoalign) + size
		for ntoalign > 0 {
			LuaL_AddChar(&b, LUAL_PACKPADBYTE)
			ntoalign--
		}
		arg++
		switch opt {
		case Kint:
			n := LuaL_CheckInteger(L, arg)
			if size < SZINT {
				lim := Integer(1) << (int(size*NB) - 1)
				LuaL_ArgCheck(L, -lim <= n && n < lim, arg, bytePtrFromString("integer overflow"))
			}
			packint(&b, Unsigned(n), h.IsLittle, uint32(size), n < 0)
		case Kuint:
			n := LuaL_CheckInteger(L, arg)
			if size < SZINT {
				LuaL_ArgCheck(L, Unsigned(n) < Unsigned(1)<<(size*NB), arg, bytePtrFromString("unsigned overflow"))
			}
			packint(&b, Unsigned(n), h.IsLittle, uint32(size), false)
		case Kfloat:
			f := float32(LuaL_CheckNumber(L, arg))
			buff := LuaL_PrepBuffSize(&b, 4)
			copywithendian(buff, (*byte)(unsafe.Pointer(&f)), 4, h.IsLittle)
			LuaL_AddSize(&b, size)
		case Knumber:
			f := LuaL_CheckNumber(L, arg)
			buff := LuaL_PrepBuffSize(&b, 8)
			copywithendian(buff, (*byte)(unsafe.Pointer(&f)), 8, h.IsLittle)
			LuaL_AddSize(&b, size)
		case Kdouble:
			f := LuaL_CheckNumber(L, arg)
			buff := LuaL_PrepBuffSize(&b, uint64(size))
			copywithendian(buff, (*byte)(unsafe.Pointer(&f)), uint32(size), h.IsLittle)
			LuaL_AddSize(&b, size)
		case Kchar:
			var len uint64
			s := LuaL_CheckLString(L, arg, &len)
			LuaL_ArgCheck(L, len <= size, arg, bytePtrFromString("string longer than given size"))
			LuaL_AddLString(&b, s, len)
			if len < size {
				psize := size - len
				buff := LuaL_PrepBuffSize(&b, psize)
				for i := uint64(0); i < psize; i++ {
					setByteAt(buff, int(i), LUAL_PACKPADBYTE)
				}
				LuaL_AddSize(&b, psize)
			}
		case Kstring:
			var len uint64
			s := LuaL_CheckLString(L, arg, &len)
			LuaL_ArgCheck(L, size >= 8 || len < Unsigned(1)<<(size*NB), arg, bytePtrFromString("string length does not fit in given size"))
			packint(&b, Unsigned(len), h.IsLittle, uint32(size), false)
			LuaL_AddLString(&b, s, len)
			totalsize += len
		case Kzstr:
			var len uint64
			s := LuaL_CheckLString(L, arg, &len)
			LuaL_ArgCheck(L, cstrlen(s) == len, arg, bytePtrFromString("string contains zeros"))
			LuaL_AddLString(&b, s, len)
			LuaL_AddChar(&b, 0)
			totalsize += len + 1
		case Kpadding:
			LuaL_AddChar(&b, LUAL_PACKPADBYTE)
			arg--
		case Kpaddalign, Knop:
			arg--
		}
		if byteAt(fmtStr, 0) == 0 {
			break
		}
	}
	LuaL_PushResult(&b)
	return 1
}

// str_packsize is string.packsize.
func str_packsize(L *State) int {
	var h Header
	fmtStr := LuaL_CheckString(L, 1)
	var totalsize uint64
	initheader(L, &h)
	for byteAt(fmtStr, 0) != 0 {
		var ntoalign uint
		var size uint64
		opt := getdetails(&h, totalsize, &fmtStr, &size, &ntoalign)
		LuaL_ArgCheck(L, opt != Kstring && opt != Kzstr, 1, bytePtrFromString("variable-length format"))
		size += uint64(ntoalign)
		LuaL_ArgCheck(L, totalsize <= MAX_SIZE-size, 1, bytePtrFromString("format result too large"))
		totalsize += size
	}
	PushInteger(L, Integer(totalsize))
	return 1
}

// unpackint unpacks an integer.
func unpackint(L *State, str *byte, islittle, size, issigned int) Integer {
	var res Unsigned
	limit := size
	if limit > SZINT {
		limit = SZINT
	}
	for i := limit - 1; i >= 0; i-- {
		res <<= NB
		var c byte
		if islittle != 0 {
			c = byteAt(str, i)
		} else {
			c = byteAt(str, size-1-i)
		}
		res |= Unsigned(c)
	}
	if size < SZINT {
		if issigned != 0 {
			mask := Unsigned(1) << (size*NB - 1)
			res = (res ^ mask) - mask
		}
	} else if size > SZINT {
		mask := 0
		if issigned == 0 || Integer(res) >= 0 {
			mask = 0
		} else {
			mask = MC
		}
		for i := limit; i < size; i++ {
			var c byte
			if islittle != 0 {
				c = byteAt(str, i)
			} else {
				c = byteAt(str, size-1-i)
			}
			if int(c) != mask {
				LuaL_Error(L, bytePtrFromString("%d-byte integer does not fit into Lua Integer"), Integer(size))
			}
		}
	}
	return Integer(res)
}

// str_unpack is string.unpack.
func str_unpack(L *State) int {
	var h Header
	fmtStr := LuaL_CheckString(L, 1)
	var ld uint64
	data := LuaL_CheckLString(L, 2, &ld)
	pos := posrelatI(LuaL_OptInteger(L, 3, 1), ld) - 1
	n := 0
	LuaL_ArgCheck(L, pos <= ld, 3, bytePtrFromString("initial position out of string"))
	initheader(L, &h)
	for byteAt(fmtStr, 0) != 0 {
		var ntoalign uint
		var size uint64
		opt := getdetails(&h, pos, &fmtStr, &size, &ntoalign)
		LuaL_ArgCheck(L, uint64(ntoalign)+size <= ld-pos, 2, bytePtrFromString("data string too short"))
		pos += uint64(ntoalign)
		LuaL_CheckStack(L, 2, bytePtrFromString("too many results"))
		n++
		switch opt {
		case Kint, Kuint:
			res := unpackint(L, (*byte)(unsafe.Add(unsafe.Pointer(data), int(pos))), h.IsLittle, int(size), boolToInt(opt == Kint))
			PushInteger(L, res)
		case Kfloat:
			var f float32
			copywithendian((*byte)(unsafe.Pointer(&f)), (*byte)(unsafe.Add(unsafe.Pointer(data), int(pos))), 4, h.IsLittle)
			PushNumber(L, Number(f))
		case Knumber:
			var f Number
			copywithendian((*byte)(unsafe.Pointer(&f)), (*byte)(unsafe.Add(unsafe.Pointer(data), int(pos))), 8, h.IsLittle)
			PushNumber(L, f)
		case Kdouble:
			var f float64
			copywithendian((*byte)(unsafe.Pointer(&f)), (*byte)(unsafe.Add(unsafe.Pointer(data), int(pos))), 8, h.IsLittle)
			PushNumber(L, f)
		case Kchar:
			PushLString(L, (*byte)(unsafe.Add(unsafe.Pointer(data), int(pos))), size)
		case Kstring:
			len := Unsigned(unpackint(L, (*byte)(unsafe.Add(unsafe.Pointer(data), int(pos))), h.IsLittle, int(size), 0))
			LuaL_ArgCheck(L, len <= ld-pos-size, 2, bytePtrFromString("data string too short"))
			PushLString(L, (*byte)(unsafe.Add(unsafe.Pointer(data), int(pos+size))), uint64(len))
			pos += uint64(len)
		case Kzstr:
			len := cstrlen((*byte)(unsafe.Add(unsafe.Pointer(data), int(pos))))
			LuaL_ArgCheck(L, pos+len < ld, 2, bytePtrFromString("unfinished string for format 'z'"))
			PushLString(L, (*byte)(unsafe.Add(unsafe.Pointer(data), int(pos))), len)
			pos += len + 1
		case Kpaddalign, Kpadding, Knop:
			n--
		}
		pos += size
	}
	PushInteger(L, Integer(pos)+1)
	return n + 1
}

// ---- Register ---------------------------------------------------------------

var strlib = []LuaL_Reg{
	{"byte", str_byte},
	{"char", str_char},
	{"dump", str_dump},
	{"find", str_find},
	{"format", str_format},
	{"gmatch", gmatch},
	{"gsub", str_gsub},
	{"len", str_len},
	{"lower", str_lower},
	{"match", str_match},
	{"rep", str_rep},
	{"reverse", str_reverse},
	{"sub", str_sub},
	{"upper", str_upper},
	{"pack", str_pack},
	{"packsize", str_packsize},
	{"unpack", str_unpack},
	{"", nil},
}

// createmetatable creates the string metatable.
func createmetatable(L *State) {
	LuaL_NewLibTable(L, stringMetaMethods)
	LuaL_SetFuncs(L, stringMetaMethods, 0)
	PushLString(L, bytePtrFromString(""), 0)
	PushValue(L, -2)
	SetMetatable(L, -2)
	Pop(L, 1)
	PushValue(L, -2)
	SetField(L, -2, bytePtrFromString("__index"))
	Pop(L, 1)
}

// luaopen_string opens the string library.
func luaopen_string(L *State) int {
	LuaL_NewLib(L, strlib)
	createmetatable(L)
	return 1
}

// ---- Unused helpers (kept for compile completeness) -------------------------

var _ = utf8.RuneLen
var _ = strings.ReplaceAll

