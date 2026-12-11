// LuaPort: resources/lua-5.5.1/src/lobject.c (runtime functions)
//
// 1:1 port of the Lua 5.5.1 generic object functions: arithmetic, string
// <-> number conversions, float-to-string formatting, UTF-8 escaping,
// 'luaO_pushvfstring'/'luaO_pushfstring', and 'luaO_chunkid'.
//
// See PORTING.md for the porting plan and conventions.

package lua

import (
	"math"
	"strconv"
	"strings"
	"unsafe"
)

// luaO_hexavalue returns the value of a hexadecimal digit ('0'-'9','a'-'f').
func luaO_hexavalue(c int) lu_byte {
	lua_assert(lisxdigit(c))
	if lisdigit(c) {
		return lu_byte(c - '0')
	}
	return lu_byte((ltolower(c) - 'a') + 10)
}

// ---- Arithmetic ------------------------------------------------------------

func luaO_intarith(L *State, op int, v1, v2 Integer) Integer {
	switch op {
	case LUA_OPADD:
		return intopAdd(v1, v2)
	case LUA_OPSUB:
		return intopSub(v1, v2)
	case LUA_OPMUL:
		return intopMul(v1, v2)
	case LUA_OPMOD:
		return luaV_mod(L, v1, v2)
	case LUA_OPIDIV:
		return luaV_idiv(L, v1, v2)
	case LUA_OPBAND:
		return intopAnd(v1, v2)
	case LUA_OPBOR:
		return intopOr(v1, v2)
	case LUA_OPBXOR:
		return intopXor(v1, v2)
	case LUA_OPSHL:
		return luaV_shiftl(v1, v2)
	case LUA_OPSHR:
		return luaV_shiftr(v1, v2)
	case LUA_OPUNM:
		return intopSub(0, v1)
	case LUA_OPBNOT:
		return Integer(^Unsigned(v1))
	default:
		lua_assert(false)
		return 0
	}
}

// intop helpers mirror C unsigned wraparound semantics for signed ops.
func intopAdd(v1, v2 Integer) Integer { return Integer(Unsigned(v1) + Unsigned(v2)) }
func intopSub(v1, v2 Integer) Integer { return Integer(Unsigned(v1) - Unsigned(v2)) }
func intopMul(v1, v2 Integer) Integer { return Integer(Unsigned(v1) * Unsigned(v2)) }
func intopAnd(v1, v2 Integer) Integer { return v1 & v2 }
func intopOr(v1, v2 Integer) Integer  { return v1 | v2 }
func intopXor(v1, v2 Integer) Integer { return v1 ^ v2 }

func luaO_numarith(L *State, op int, v1, v2 Number) Number {
	switch op {
	case LUA_OPADD:
		return v1 + v2
	case LUA_OPSUB:
		return v1 - v2
	case LUA_OPMUL:
		return v1 * v2
	case LUA_OPDIV:
		return v1 / v2
	case LUA_OPPOW:
		return powNumber(v1, v2)
	case LUA_OPIDIV:
		return idivNumber(v1, v2)
	case LUA_OPUNM:
		return -v1
	case LUA_OPMOD:
		return luaV_modf(L, v1, v2)
	default:
		lua_assert(false)
		return 0
	}
}

// powNumber is l_mathop(pow).
func powNumber(a, b Number) Number { return Number(math.Pow(float64(a), float64(b))) }

// idivNumber implements luai_numidiv (floor(a/b)).
func idivNumber(a, b Number) Number {
	return Number(math.Floor(float64(a) / float64(b)))
}

// luaO_rawarith performs raw arithmetic, returning success.
// Note: C's luaO_rawarith uses tonumberns (no coercion) but the VM/API
// arithmetic paths coerce numeric strings (Lua expressions like 10/"20"
// yield 0.5), so the API must match: use luaV_tonumber_ (with coercion).
func luaO_rawarith(L *State, op int, p1, p2 *TValue, res *TValue) int {
	switch op {
	case LUA_OPBAND, LUA_OPBOR, LUA_OPBXOR, LUA_OPSHL, LUA_OPSHR, LUA_OPBNOT:
		var i1, i2 Integer
		if tointegernsP(p1, &i1) != 0 && tointegernsP(p2, &i2) != 0 {
			setivalue(res, luaO_intarith(L, op, i1, i2))
			return 1
		}
		return 0
	case LUA_OPDIV, LUA_OPPOW:
		var n1, n2 Number
		if tonumberP(p1, &n1) != 0 && tonumberP(p2, &n2) != 0 {
			setfltvalue(res, luaO_numarith(L, op, n1, n2))
			return 1
		}
		return 0
	default:
		var n1, n2 Number
		if ttisinteger(p1) && ttisinteger(p2) {
			setivalue(res, luaO_intarith(L, op, ivalue(p1), ivalue(p2)))
			return 1
		} else if tonumberP(p1, &n1) != 0 && tonumberP(p2, &n2) != 0 {
			setfltvalue(res, luaO_numarith(L, op, n1, n2))
			return 1
		}
		return 0
	}
}

// tonumberP converts to a number WITH string coercion (C macro tonumber).
func tonumberP(o *TValue, n *Number) int {
	if ttisfloat(o) {
		*n = fltvalue(o)
		return 1
	}
	return luaV_tonumber_(o, n)
}

// tointegernsP is the C macro tointegerns (no string coercion).
func tointegernsP(o *TValue, p *Integer) int {
	if ttisinteger(o) {
		*p = ivalue(o)
		return 1
	}
	return luaV_tointegerns(o, p, LUA_FLOORN2I)
}

// tonumbernsP is the C macro tonumberns (no string coercion).
func tonumbernsP(o *TValue, n *Number) int {
	if ttisfloat(o) {
		*n = fltvalue(o)
		return 1
	}
	if ttisinteger(o) {
		*n = Number(ivalue(o))
		return 1
	}
	return 0
}

// luaO_arith performs arithmetic, trying a metamethod if raw fails.
func luaO_arith(L *State, op int, p1, p2 *TValue, res *StackValue) {
	if luaO_rawarith(L, op, p1, p2, s2v(res)) == 0 {
		luaT_trybinTM(L, p1, p2, res, (op-LUA_OPADD)+TM_ADD)
	}
}

// ---- String <-> number (C99 strtod semantics) ------------------------------

const L_MAXLENNUM = 200

func isneg(s **byte) int {
	if **s == '-' {
		*s = (*byte)(unsafe.Add(unsafe.Pointer(*s), 1))
		return 1
	} else if **s == '+' {
		*s = (*byte)(unsafe.Add(unsafe.Pointer(*s), 1))
	}
	return 0
}

// lua_strx2number converts a hexadecimal numeral (C99 'strtod' 'p' form).
func lua_strx2number(s *byte, endptr **byte) Number {
	dot := byte('.') // lua_getlocaledecpoint in C locale
	r := Number(0)
	sigdig := 0
	nosigdig := 0
	e := 0
	neg := 0
	hasdot := false
	*endptr = s // nothing is valid yet
	for lisspace(int(*s)) {
		s = (*byte)(unsafe.Add(unsafe.Pointer(s), 1))
	}
	neg = isneg(&s)
	if !(*s == '0' && (byteAt(s, 1) == 'x' || byteAt(s, 1) == 'X')) {
		return 0 // invalid format (no '0x')
	}
	s = (*byte)(unsafe.Add(unsafe.Pointer(s), 2)) // skip '0x'
	for {
		if *s == dot {
			if hasdot {
				break
			}
			hasdot = true
		} else if lisxdigit(int(*s)) {
			if sigdig == 0 && *s == '0' {
				nosigdig++
			} else if sigdig++; sigdig <= 30 {
				r = r*16 + Number(luaO_hexavalue(int(*s)))
			} else {
				e++
			}
			if hasdot {
				e--
			}
		} else {
			break
		}
		s = (*byte)(unsafe.Add(unsafe.Pointer(s), 1))
	}
	if nosigdig+sigdig == 0 {
		return 0 // invalid format
	}
	*endptr = s // valid up to here
	e *= 4
	if *s == 'p' || *s == 'P' {
		exp1 := 0
		neg1 := 0
		s = (*byte)(unsafe.Add(unsafe.Pointer(s), 1))
		neg1 = isneg(&s)
		if !lisdigit(int(*s)) {
			return 0 // invalid; must have at least one digit
		}
		for lisdigit(int(*s)) {
			exp1 = exp1*10 + int(*s) - '0'
			s = (*byte)(unsafe.Add(unsafe.Pointer(s), 1))
		}
		if neg1 != 0 {
			exp1 = -exp1
		}
		e += exp1
		*endptr = s
	}
	if neg != 0 {
		r = -r
	}
	return Number(ldexpNumber(float64(r), e))
}

// lua_str2dloc converts string to number in the given mode ('x' hex).
func l_str2dloc(s *byte, result *Number, mode int) *byte {
	var endptr *byte
	if mode == 'x' {
		*result = lua_strx2number(s, &endptr)
	} else {
		*result = strtodGo(s, &endptr)
	}
	if endptr == s {
		return nil
	}
	for lisspace(int(*endptr)) {
		endptr = (*byte)(unsafe.Add(unsafe.Pointer(endptr), 1))
	}
	if *endptr == 0 {
		return endptr
	}
	return nil
}

// l_str2d converts string to number handling locale.
func l_str2d(s *byte, result *Number) *byte {
	var endptr *byte
	pmode := strpbrkGo(s, ".xXnN")
	mode := 0
	if pmode != nil {
		mode = ltolower(int(*pmode))
	}
	if mode == 'n' {
		return nil // reject 'inf' and 'nan'
	}
	endptr = l_str2dloc(s, result, mode)
	if endptr == nil {
		pdot := strchrGo(s, '.')
		if pdot == nil || cstrlen(s) > L_MAXLENNUM {
			return nil
		}
		buff := make([]byte, cstrlen(s)+1)
		copyBytes((*byte)(unsafe.Pointer(&buff[0])), s, cstrlen(s)+1)
		buff[int(uintptr(unsafe.Pointer(pdot))-uintptr(unsafe.Pointer(s)))] = dotByte()
		endptr = l_str2dloc((*byte)(unsafe.Pointer(&buff[0])), result, mode)
		if endptr != nil {
			d := uintptr(unsafe.Pointer(endptr)) - uintptr(unsafe.Pointer(&buff[0]))
			endptr = (*byte)(unsafe.Add(unsafe.Pointer(s), d))
		}
	}
	return endptr
}

// strtodGo parses a C-style floating numeral (no hex, no inf/nan).
// If endptr is nil, parsing is done for value only.
func strtodGo(s *byte, endptr **byte) Number {
	start := s
	for lisspace(int(*s)) {
		s = (*byte)(unsafe.Add(unsafe.Pointer(s), 1))
	}
	neg := false
	if *s == '-' {
		neg = true
		s = (*byte)(unsafe.Add(unsafe.Pointer(s), 1))
	} else if *s == '+' {
		s = (*byte)(unsafe.Add(unsafe.Pointer(s), 1))
	}
	p := s
	seenDigit := false
	for lisdigit(int(*p)) {
		p = (*byte)(unsafe.Add(unsafe.Pointer(p), 1))
		seenDigit = true
	}
	if *p == '.' {
		p = (*byte)(unsafe.Add(unsafe.Pointer(p), 1))
		for lisdigit(int(*p)) {
			p = (*byte)(unsafe.Add(unsafe.Pointer(p), 1))
			seenDigit = true
		}
	}
	if seenDigit && (*p == 'e' || *p == 'E') { // exponent (C strtod)
		q := (*byte)(unsafe.Add(unsafe.Pointer(p), 1))
		if *q == '+' || *q == '-' {
			q = (*byte)(unsafe.Add(unsafe.Pointer(q), 1))
		}
		if lisdigit(int(*q)) {
			for lisdigit(int(*q)) {
				q = (*byte)(unsafe.Add(unsafe.Pointer(q), 1))
			}
			p = q
		}
	}
	if !seenDigit {
		if endptr != nil {
			*endptr = start
		}
		return 0
	}
	text := goBytes(s, int(uintptr(unsafe.Pointer(p))-uintptr(unsafe.Pointer(s))))
	f, err := strconv.ParseFloat(text, 64)
	if err != nil {
		// C strtod returns HUGE_VAL (inf) on overflow, not an error.
		// ParseFloat returns ErrRange but still yields ±Inf on overflow.
		if strings.Contains(err.Error(), "range") {
			if endptr != nil {
				*endptr = p
			}
			if neg {
				return Number(math.Inf(-1))
			}
			return Number(math.Inf(1))
		}
		if endptr != nil {
			*endptr = start
		}
		return 0
	}
	if endptr != nil {
		*endptr = p
	}
	if neg {
		f = -f
	}
	return Number(f)
}

// l_str2int converts a decimal/hex integer string.
func l_str2int(s *byte, result *Integer) *byte {
	var a Unsigned = 0
	empty := true
	neg := 0
	for lisspace(int(*s)) {
		s = (*byte)(unsafe.Add(unsafe.Pointer(s), 1))
	}
	neg = isneg(&s)
	if *s == '0' && (byteAt(s, 1) == 'x' || byteAt(s, 1) == 'X') {
		s = (*byte)(unsafe.Add(unsafe.Pointer(s), 2))
		for lisxdigit(int(*s)) {
			a = a*16 + Unsigned(luaO_hexavalue(int(*s)))
			empty = false
			s = (*byte)(unsafe.Add(unsafe.Pointer(s), 1))
		}
	} else {
		maxBy10 := Unsigned(LUA_MAXINTEGER / 10)
		maxLastD := int(LUA_MAXINTEGER % 10)
		for lisdigit(int(*s)) {
			d := int(*s) - '0'
			if a >= maxBy10 && (a > maxBy10 || d > maxLastD+neg) {
				return nil // overflow; do not accept it (as integer)
			}
			a = a*10 + Unsigned(d)
			empty = false
			s = (*byte)(unsafe.Add(unsafe.Pointer(s), 1))
		}
	}
	for lisspace(int(*s)) {
		s = (*byte)(unsafe.Add(unsafe.Pointer(s), 1))
	}
	if empty || *s != 0 {
		return nil
	}
	if neg != 0 {
		*result = Integer(0 - a)
	} else {
		*result = Integer(a)
	}
	return s
}

// luaO_str2num converts a numeral string to a number value.
func luaO_str2num(s *byte, o *TValue) uint64 {
	var i Integer
	var n Number
	var e *byte
	if e = l_str2int(s, &i); e != nil {
		setivalue(o, i)
	} else if e = l_str2d(s, &n); e != nil {
		setfltvalue(o, n)
	} else {
		return 0
	}
	return uint64(uintptr(unsafe.Pointer(e))-uintptr(unsafe.Pointer(s))) + 1
}

// ---- UTF-8 -------------------------------------------------------------------

const UTF8BUFFSZ = 8

// luaO_utf8esc writes a UTF-8 encoding of x into buff (backwards).
func luaO_utf8esc(buff *byte, x l_uint32) int {
	b := unsafe.Slice(buff, UTF8BUFFSZ)
	n := 1
	if x < 0x80 {
		b[UTF8BUFFSZ-1] = byte(x)
	} else {
		mfb := uint32(0x3f)
		for {
			b[UTF8BUFFSZ-n] = byte(0x80 | (x & 0x3f))
			n++
			x >>= 6
			mfb >>= 1
			if x <= mfb {
				break
			}
		}
		b[UTF8BUFFSZ-n] = byte((^mfb << 1) | x)
	}
	return n
}

// ---- Number -> string ---------------------------------------------------------

// luaO_tostringbuff converts a number object to chars in buff; returns length.
func luaO_tostringbuff(obj *TValue, buff *byte) uint {
	var len int
	if ttisinteger(obj) {
		len = intWriteInt64(buff, ivalue(obj))
	} else {
		len = tostringbuffFloat(fltvalue(obj), buff)
	}
	return uint(len)
}

// tostringbuffFloat formats a float (%.15g then %.17g if needed; adds '.0').
func tostringbuffFloat(n Number, buff *byte) int {
	b := unsafe.Slice(buff, LUA_N2SBUFFSZ)
	len := sprintfGo(buff, "%.15g", n)
	check := strtodGo(buff, nil)
	if check != n { // not enough precision?
		len = sprintfGo(buff, "%.17g", n)
	}
	// looks like an integer?
	if buffStrspn(buff, "-0123456789") == cstrlen(buff) {
		if len < LUA_N2SBUFFSZ-2 {
			b[len] = '.'
			b[len+1] = '0'
			len += 2
		}
	}
	return len
}

// luaO_tostring converts a number object to a Lua string, replacing the value.
func luaO_tostring(L *State, obj *TValue) {
	var buff [LUA_N2SBUFFSZ]byte
	len := luaO_tostringbuff(obj, (*byte)(unsafe.Pointer(&buff[0])))
	setsvalue(L, obj, luaS_newlstr(L, (*byte)(unsafe.Pointer(&buff[0])), uint64(len)))
}

// ---- luaO_pushvfstring / luaO_pushfstring --------------------------------------

const BUFVFS = uint(uintptr(LUA_IDSIZE) + uintptr(LUA_N2SBUFFSZ) + 95)

type BuffFS struct {
	L        *State
	B        *byte
	Buffsize uint64
	Blen     uint64
	Err      int
	Space    [BUFVFS]byte
}

func initbuff(L *State, buff *BuffFS) {
	buff.L = L
	buff.B = (*byte)(unsafe.Pointer(&buff.Space[0]))
	buff.Buffsize = uint64(BUFVFS)
	buff.Blen = 0
	buff.Err = 0
}

func pushbuff(L *State, buff *BuffFS) {
	switch buff.Err {
	case 1: // memory error
		luaD_throw(L, LUA_ERRMEM)
	case 2: // length overflow: Add "..." at the end of result
		if buff.Buffsize-buff.Blen < 3 {
			copyStrToByte(buff.B, buff.Blen-3, "...")
		} else {
			copyStrToByte(buff.B, buff.Blen, "...")
			buff.Blen += 3
		}
		fallthrough
	default: // no errors, but it can raise one creating the new string
		ts := luaS_newlstr(L, buff.B, buff.Blen)
		setsvalue2s(L, L.Top.P, ts)
		L.Top.P = stackAdvance(L.Top.P, 1)
	}
}

func clearbuff(buff *BuffFS) *byte {
	L := buff.L
	var res *byte
	if luaD_rawrunprotected(L, pushbuff, buff) != LUA_OK {
		res = nil // error message is on the top of the stack
	} else {
		res = getstr(tsvalue(s2v(stackPrev(L.Top.P))))
	}
	if buff.B != (*byte)(unsafe.Pointer(&buff.Space[0])) { // using dynamic buffer?
		luaM_freearray[byte](L, buff.B, int(buff.Buffsize)) // free it
	}
	return res
}

func addstr2buff(buff *BuffFS, str *byte, slen uint64) {
	left := buff.Buffsize - buff.Blen // space left in the buffer
	if buff.Err != 0 {
		return // do nothing else after an error
	}
	if slen > left { // new string doesn't fit into current buffer?
		if slen > (MAX_SIZE/2 - buff.Blen) { // overflow?
			copyBytes(buff.B, str, left)
			buff.Blen = buff.Buffsize
			buff.Err = 2
			return
		}
		newsize := buff.Buffsize + slen // limited to MAX_SIZE/2
		var newb *byte
		if buff.B == (*byte)(unsafe.Pointer(&buff.Space[0])) {
			newb = luaM_reallocvector[byte](buff.L, nil, 0, int(newsize))
		} else {
			newb = luaM_reallocvector[byte](buff.L, buff.B, int(buff.Buffsize), int(newsize))
		}
		if newb == nil { // allocation error?
			buff.Err = 1
			return
		}
		if buff.B == (*byte)(unsafe.Pointer(&buff.Space[0])) {
			copyBytes(newb, buff.B, buff.Blen)
		}
		buff.B = newb
		buff.Buffsize = newsize
	}
	// Write at the current write cursor (C: buff->b + buff->blen).
	copyBytes((*byte)(unsafe.Add(unsafe.Pointer(buff.B), buff.Blen)), str, slen)
	buff.Blen += slen
}

func addnum2buff(buff *BuffFS, num *TValue) {
	var numbuff [LUA_N2SBUFFSZ]byte
	len := luaO_tostringbuff(num, (*byte)(unsafe.Pointer(&numbuff[0])))
	addstr2buff(buff, (*byte)(unsafe.Pointer(&numbuff[0])), uint64(len))
}

// luaO_pushvfstring builds a formatted string (Go port of the C va_list).
func luaO_pushvfstring(L *State, fmt *byte, args []any) *byte {
	var buff BuffFS
	var e *byte // points to next '%'
	initbuff(L, &buff)
	argi := 0
	e = strchrGo(fmt, '%')
	for e != nil {
		addstr2buff(&buff, fmt, uint64(uintptr(unsafe.Pointer(e))-uintptr(unsafe.Pointer(fmt))))
		switch byteAt(e, 1) {
		case 's':
			var s *byte
			empty := false
			switch a := args[argi].(type) {
			case *byte:
				s = a
			case string:
				if a == "" {
					empty = true
				}
				s = bytePtrFromString(a)
			default:
				panic("luaO_pushvfstring: %s argument is neither *byte nor string")
			}
			argi++
			if s == nil && !empty {
				s = bytePtrFromString("(null)")
			}
			if s != nil {
				addstr2buff(&buff, s, cstrlen(s))
			}
		case 'c':
			var c byte
			switch a := args[argi].(type) {
			case int:
				c = byte(a)
			case Integer:
				c = byte(a)
			default:
				panic("luaO_pushvfstring: %c argument is not an integer")
			}
			argi++
			addstr2buff(&buff, &c, 1)
		case 'd':
			var num TValue
			switch a := args[argi].(type) {
			case int:
				setivalue(&num, Integer(a))
			case Integer:
				setivalue(&num, a)
			default:
				panic("luaO_pushvfstring: %d argument is not an integer")
			}
			argi++
			addnum2buff(&buff, &num)
		case 'I':
			var num TValue
			setivalue(&num, args[argi].(Integer))
			argi++
			addnum2buff(&buff, &num)
		case 'f':
			var num TValue
			setfltvalue(&num, args[argi].(Number))
			argi++
			addnum2buff(&buff, &num)
		case 'p':
			var bf [LUA_N2SBUFFSZ]byte
			p := args[argi].(unsafe.Pointer)
			argi++
			len := sprintfGo((*byte)(unsafe.Pointer(&bf[0])), "%p", p)
			addstr2buff(&buff, (*byte)(unsafe.Pointer(&bf[0])), uint64(len))
		case 'U':
			var bf [UTF8BUFFSZ]byte
			var arg uint32
			switch a := args[argi].(type) {
			case uint32:
				arg = a
			case Integer:
				arg = uint32(a)
			case int:
				arg = uint32(a)
			default:
				panic("luaO_pushvfstring: %U argument is not an integer")
			}
			argi++
			len := luaO_utf8esc((*byte)(unsafe.Pointer(&bf[0])), arg)
			addstr2buff(&buff, (*byte)(unsafe.Add(unsafe.Pointer(&bf[0]), UTF8BUFFSZ-len)), uint64(len))
		case '%':
			addstr2buff(&buff, bytePtrFromString("%"), 1)
		default:
			addstr2buff(&buff, e, 2) // keep unknown format in the result
		}
		fmt = (*byte)(unsafe.Add(unsafe.Pointer(e), 2)) // skip '%' and the specifier
		e = strchrGo(fmt, '%')
	}
	addstr2buff(&buff, fmt, cstrlen(fmt)) // rest of 'fmt'
	return clearbuff(&buff)
}

// luaO_pushfstring is the varargs convenience wrapper.
func luaO_pushfstring(L *State, fmt *byte, args ...any) *byte {
	msg := luaO_pushvfstring(L, fmt, args)
	if msg == nil {
		luaD_throw(L, LUA_ERRMEM)
	}
	return msg
}

// ---- luaO_chunkid --------------------------------------------------------------

const (
	RETS = "..."
	PRE  = "[string \""
	POS  = "\"]"
)

func luaO_chunkid(out *byte, source *byte, srclen uint64) {
	ob := unsafe.Slice(out, LUA_IDSIZE+1)
	bufflen := uint64(LUA_IDSIZE) // free space in buffer
	var pos uint64                // write cursor (C uses pointer arithmetic)
	if source == nil {
		source = bytePtrFromString("=?")
	}
	if *source == '=' { // 'literal' source
		if srclen <= bufflen {
			copyBytes(out, (*byte)(unsafe.Add(unsafe.Pointer(source), 1)), srclen)
			ob[srclen] = 0
		} else { // truncate it
			copyBytes(out, (*byte)(unsafe.Add(unsafe.Pointer(source), 1)), bufflen-1)
			ob[bufflen-1] = 0
		}
	} else if *source == '@' { // file name
		if srclen <= bufflen {
			copyBytes(out, (*byte)(unsafe.Add(unsafe.Pointer(source), 1)), srclen)
			ob[srclen] = 0
		} else {
			copyStrToByte(out, 0, RETS)
			pos += uint64(len(RETS))
			bufflen -= uint64(len(RETS))
			// C: memcpy(out, source + 1 + srclen - bufflen, bufflen); out
			// still points after the RETS (addstr advanced it), so write at
			// 'pos', NOT at the start (old bug overwrote the "...").
			copyBytes((*byte)(unsafe.Add(unsafe.Pointer(out), pos)), (*byte)(unsafe.Add(unsafe.Pointer(source), 1+srclen-bufflen)), bufflen)
			pos += bufflen
			ob[pos] = 0
		}
	} else { // string; format as [string "source"]
		nl := strchrGo(source, '\n')
		copyStrToByte(out, pos, PRE)
		pos += uint64(len(PRE))
		bufflen -= uint64(len(PRE)+len(RETS)+len(POS)) + 1
		if srclen < bufflen && nl == nil { // small one-line source?
			copyBytes((*byte)(unsafe.Add(unsafe.Pointer(out), pos)), source, srclen)
			pos += srclen
			ob[pos] = 0
		} else {
			if nl != nil {
				srclen = uint64(uintptr(unsafe.Pointer(nl)) - uintptr(unsafe.Pointer(source)))
			}
			if srclen > bufflen {
				srclen = bufflen
			}
			copyBytes((*byte)(unsafe.Add(unsafe.Pointer(out), pos)), source, srclen)
			pos += srclen
			copyStrToByte(out, pos, RETS)
			pos += uint64(len(RETS))
		}
		copyStrToByte(out, pos, POS)
		pos += uint64(len(POS))
		ob[pos] = 0
	}
}

// ---- small byte-slice helpers ---------------------------------------------------

func copyBytes(dst *byte, src *byte, n uint64) {
	if n == 0 {
		return
	}
	copy(unsafe.Slice(dst, n), unsafe.Slice(src, n))
}

func copyStrToByte(dst *byte, at uint64, s string) {
	if len(s) == 0 {
		return
	}
	copy(unsafe.Slice((*byte)(unsafe.Add(unsafe.Pointer(dst), at)), uint64(len(s))), s)
}

func strchrGo(s *byte, c byte) *byte {
	return strchrGoImpl(s, c)
}

func strpbrkGo(s *byte, accept string) *byte {
	if s == nil {
		return nil
	}
	for i := 0; byteAt(s, i) != 0; i++ {
		if strings.IndexByte(accept, byteAt(s, i)) >= 0 {
			return (*byte)(unsafe.Add(unsafe.Pointer(s), i))
		}
	}
	return nil
}

func strchrGoImpl(s *byte, c byte) *byte {
	if s == nil {
		return nil
	}
	for i := 0; byteAt(s, i) != 0; i++ {
		if byteAt(s, i) == c {
			return (*byte)(unsafe.Add(unsafe.Pointer(s), i))
		}
	}
	return nil
}

func dotByte() byte { return '.' }

func buffStrspn(buff *byte, set string) uint64 {
	var i int
	for byteAt(buff, i) != 0 {
		if strings.IndexByte(set, byteAt(buff, i)) < 0 {
			break
		}
		i++
	}
	return uint64(i)
}

// sprintfGo formats into a byte buffer (C sprintf semantics: the result is
// NUL-terminated so string scans like buffStrspn/strtod stop correctly).
func sprintfGo(buff *byte, format string, v any) int {
	var s string
	switch x := v.(type) {
	case Number:
		s = strconv.FormatFloat(float64(x), 'g', -1, 64)
		if format == "%.15g" {
			s = strconv.FormatFloat(float64(x), 'g', 15, 64)
		} else if format == "%.17g" {
			s = strconv.FormatFloat(float64(x), 'g', 17, 64)
		}
	case unsafe.Pointer:
		s = strconv.FormatUint(uint64(uintptr(x)), 16)
		s = "0x" + s
	}
	copyStrToByte(buff, 0, s)
	setByteAt(buff, len(s), 0) // NUL-terminate (C sprintf)
	return len(s)
}

// intWriteInt64 writes an integer into a buffer (like sprintf %lld).
func intWriteInt64(buff *byte, v Integer) int {
	s := strconv.FormatInt(int64(v), 10)
	copyStrToByte(buff, 0, s)
	return len(s)
}

// ldexpNumber computes v * 2^e (C ldexp semantics).
func ldexpNumber(v float64, e int) float64 { return v * math.Pow(2, float64(e)) }
