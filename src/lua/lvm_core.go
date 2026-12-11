// LuaPort: resources/lua-5.5.1/src/lvm.c (core operations, no execute loop)
//
// 1:1 port of the Lua 5.5.1 virtual machine operations: conversions,
// comparisons, table finish operations (metamethod paths), concatenation,
// length, and the arithmetic helpers already in lvm.go.
//
// See PORTING.md for the porting plan and conventions.

package lua

import (
	"math"
	"unsafe"
)

// MAXTAGLOOP limits table tag-method chains (avoids infinite loops).
const MAXTAGLOOP = 2000

// NBM is the number of bits in the mantissa of a float (double: 53).
const NBM = 53

// MAXINTFITSF is 2^NBM: the limit for integers that fit exactly in a float.
const MAXINTFITSF Unsigned = 1 << NBM

// l_intfitsf tests whether integer i has an exact float representation.
func l_intfitsf(i Integer) bool {
	// C: (MAXINTFITSF + l_castS2U(i)) <= (2 * MAXINTFITSF)
	return (MAXINTFITSF + Unsigned(i)) <= (2 * MAXINTFITSF)
}

// l_strton tries to convert a string to a number value.
// Returns 1 if 'obj' is a string representing a number (and sets 'result').
func l_strton(obj *TValue, result *TValue) int {
	lua_assert(obj != result)
	if !cvt2num(obj) { // is object not a string?
		return 0
	}
	st := tsvalue(obj)
	stlen := uint64(0)
	s := getlstr(st, &stlen)
	return boolToInt(luaO_str2num(s, result) == stlen+1)
}

// luaV_tonumber_ tries to convert a value to a float (string coercion).
func luaV_tonumber_(obj *TValue, n *Number) int {
	var v TValue
	if ttisinteger(obj) {
		*n = Number(ivalue(obj))
		return 1
	}
	if l_strton(obj, &v) != 0 { // string coercible to number?
		*n = nvalue(&v)
		return 1
	}
	return 0
}

// luaV_tointeger converts a value to an integer (string coercion allowed).
func luaV_tointeger(obj *TValue, p *Integer, mode int) int {
	var v TValue
	if l_strton(obj, &v) != 0 { // does 'obj' point to a numerical string?
		obj = &v // change it to point to its corresponding number
	}
	return luaV_tointegerns(obj, p, mode)
}

// tonumber is the C macro tonumber (float conversion with string coercion).
func tonumber(o *TValue, n *Number) int {
	if ttisfloat(o) {
		*n = fltvalue(o)
		return 1
	}
	return luaV_tonumber_(o, n)
}

// tonumberns is the C macro tonumberns (float conversion, no coercion).
func tonumberns(o *TValue, n *Number) int {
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

// tointegerGo is the C macro tointeger (with string coercion).
func tointegerGo(o *TValue, i *Integer) int {
	if ttisinteger(o) {
		*i = ivalue(o)
		return 1
	}
	return luaV_tointeger(o, i, LUA_FLOORN2I)
}

// tointegerns is the C macro tointegerns (no string coercion).
func tointegerns(o *TValue, i *Integer) int {
	if ttisinteger(o) {
		*i = ivalue(o)
		return 1
	}
	return luaV_tointegerns(o, i, LUA_FLOORN2I)
}

// l_castS2U converts a signed integer to unsigned (macro).
func l_castS2U(i Integer) Unsigned { return Unsigned(i) }

// l_castU2S converts an unsigned integer to signed (macro).
func l_castU2S(i Unsigned) Integer { return Integer(i) }

// ---- Comparisons ----------------------------------------------------------

// l_strcmp compares two strings, handling embedded NULs via segments.
func l_strcmp(ts1, ts2 *TString) int {
	rl1 := uint64(0)
	s1 := getlstr(ts1, &rl1)
	rl2 := uint64(0)
	s2 := getlstr(ts2, &rl2)
	for {
		temp := l_strcoll(s1, s2)
		if temp != 0 {
			return temp
		}
		// strings are equal up to a '\0'
		zl1 := uint64(cstrlenInt(s1)) // first '\0' in s1
		zl2 := uint64(cstrlenInt(s2)) // first '\0' in s2
		if zl2 == rl2 { // 's2' is finished?
			if zl1 == rl1 {
				return 0
			}
			return 1 // check 's1'
		}
		if zl1 == rl1 { // 's1' is finished?
			return -1 // 's1' is less than 's2' ('s2' is not finished)
		}
		// both strings longer than 'zl'; go on comparing after the '\0'
		zl1++
		zl2++
		s1 = (*byte)(unsafe.Add(unsafe.Pointer(s1), int(zl1)))
		rl1 -= zl1
		s2 = (*byte)(unsafe.Add(unsafe.Pointer(s2), int(zl2)))
		rl2 -= zl2
	}
}

// l_strcoll is strcoll for Go strings (byte-wise comparison; no locale in Go).
func l_strcoll(s1, s2 *byte) int {
	a := string(unsafe.Slice(s1, cstrlenInt(s1)))
	b := string(unsafe.Slice(s2, cstrlenInt(s2)))
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}

// LTintfloat: i < f, for integer i and float f.
func LTintfloat(i Integer, f Number) int {
	if l_intfitsf(i) {
		return boolToInt(Number(i) < f) // compare as floats
	}
	var fi Integer
	if luaV_flttointeger(f, &fi, F2Iceil) != 0 {
		return boolToInt(i < fi)
	}
	return boolToInt(f > 0) // greater than all integers?
}

// LEintfloat: i <= f.
func LEintfloat(i Integer, f Number) int {
	if l_intfitsf(i) {
		return boolToInt(Number(i) <= f)
	}
	var fi Integer
	if luaV_flttointeger(f, &fi, F2Ifloor) != 0 {
		return boolToInt(i <= fi)
	}
	return boolToInt(f > 0)
}

// LTfloatint: f < i.
func LTfloatint(f Number, i Integer) int {
	if l_intfitsf(i) {
		return boolToInt(f < Number(i))
	}
	var fi Integer
	if luaV_flttointeger(f, &fi, F2Ifloor) != 0 {
		return boolToInt(fi < i)
	}
	return boolToInt(f < 0)
}

// LEfloatint: f <= i.
func LEfloatint(f Number, i Integer) int {
	if l_intfitsf(i) {
		return boolToInt(f <= Number(i))
	}
	var fi Integer
	if luaV_flttointeger(f, &fi, F2Iceil) != 0 {
		return boolToInt(fi <= i)
	}
	return boolToInt(f < 0)
}

// LTnum: l < r for numbers.
func LTnum(l, r *TValue) int {
	lua_assert(ttisnumber(l) && ttisnumber(r))
	if ttisinteger(l) {
		li := ivalue(l)
		if ttisinteger(r) {
			return boolToInt(li < ivalue(r))
		}
		return LTintfloat(li, fltvalue(r))
	}
	lf := fltvalue(l)
	if ttisfloat(r) {
		return boolToInt(lf < fltvalue(r))
	}
	return LTfloatint(lf, ivalue(r))
}

// LEnum: l <= r for numbers.
func LEnum(l, r *TValue) int {
	lua_assert(ttisnumber(l) && ttisnumber(r))
	if ttisinteger(l) {
		li := ivalue(l)
		if ttisinteger(r) {
			return boolToInt(li <= ivalue(r))
		}
		return LEintfloat(li, fltvalue(r))
	}
	lf := fltvalue(l)
	if ttisfloat(r) {
		return boolToInt(lf <= fltvalue(r))
	}
	return LEfloatint(lf, ivalue(r))
}

// lessthanothers: l < r for non-numbers.
func lessthanothers(L *State, l, r *TValue) int {
	lua_assert(!ttisnumber(l) || !ttisnumber(r))
	if ttisstring(l) && ttisstring(r) {
		return boolToInt(l_strcmp(tsvalue(l), tsvalue(r)) < 0)
	}
	return luaT_callorderTM(L, l, r, TM_LT)
}

// luaV_lessthan: l < r.
func luaV_lessthan(L *State, l, r *TValue) int {
	if ttisnumber(l) && ttisnumber(r) {
		return LTnum(l, r)
	}
	return lessthanothers(L, l, r)
}

// lessequalothers: l <= r for non-numbers.
func lessequalothers(L *State, l, r *TValue) int {
	lua_assert(!ttisnumber(l) || !ttisnumber(r))
	if ttisstring(l) && ttisstring(r) {
		return boolToInt(l_strcmp(tsvalue(l), tsvalue(r)) <= 0)
	}
	return luaT_callorderTM(L, l, r, TM_LE)
}

// luaV_lessequal: l <= r.
func luaV_lessequal(L *State, l, r *TValue) int {
	if ttisnumber(l) && ttisnumber(r) {
		return LEnum(l, r)
	}
	return lessequalothers(L, l, r)
}

// ---- Equality (full, with metamethods) -------------------------------------

// luaV_equalobj full path: raw equality plus __eq metamethod for tables/userdata.
func luaV_equalobj_full(L *State, t1, t2 *TValue) int {
	if ttype(t1) != ttype(t2) {
		return 0
	}
	if ttypetag(t1) != ttypetag(t2) {
		switch ttypetag(t1) {
		case LUA_VNUMINT:
			var i2 Integer
			if luaV_flttointeger(fltvalue(t2), &i2, F2Ieq) != 0 && ivalue(t1) == i2 {
				return 1
			}
			return 0
		case LUA_VNUMFLT:
			var i1 Integer
			if luaV_flttointeger(fltvalue(t1), &i1, F2Ieq) != 0 && i1 == ivalue(t2) {
				return 1
			}
			return 0
		case LUA_VSHRSTR, LUA_VLNGSTR:
			return boolToInt(luaS_eqstr(tsvalue(t1), tsvalue(t2)))
		default:
			return 0
		}
	}
	// equal variants
	switch ttypetag(t1) {
	case LUA_VNIL, LUA_VFALSE, LUA_VTRUE:
		return 1
	case LUA_VNUMINT:
		return boolToInt(ivalue(t1) == ivalue(t2))
	case LUA_VNUMFLT:
		return boolToInt(fltvalue(t1) == fltvalue(t2))
	case LUA_VLIGHTUSERDATA:
		return boolToInt(pvalue(t1) == pvalue(t2))
	case LUA_VSHRSTR:
		return boolToInt(eqshrstr(tsvalue(t1), tsvalue(t2)))
	case LUA_VLNGSTR:
		return boolToInt(luaS_eqstr(tsvalue(t1), tsvalue(t2)))
	case LUA_VUSERDATA:
		if uvalue(t1) == uvalue(t2) {
			return 1
		}
		if L == nil {
			return 0
		}
		tm := fasttm(L, uvalue(t1).Metatable, TM_EQ)
		if tm == nil {
			tm = fasttm(L, uvalue(t2).Metatable, TM_EQ)
		}
		return luaV_equalobj_tm(L, tm, t1, t2)
	case LUA_VTABLE:
		if hvalue(t1) == hvalue(t2) {
			return 1
		}
		if L == nil {
			return 0
		}
		tm := fasttm(L, hvalue(t1).Metatable, TM_EQ)
		if tm == nil {
			tm = fasttm(L, hvalue(t2).Metatable, TM_EQ)
		}
		return luaV_equalobj_tm(L, tm, t1, t2)
	case LUA_VLCF:
		return boolToInt(cfuncID(fvalue(t1)) == cfuncID(fvalue(t2)))
	default:
		return boolToInt(gcvalue(t1) == gcvalue(t2))
	}
}

// luaV_equalobj_tm calls the __eq metamethod if present.
func luaV_equalobj_tm(L *State, tm *TValue, t1, t2 *TValue) int {
	if tm == nil { // no TM?
		return 0 // objects are different
	}
	tag := luaT_callTMres(L, tm, t1, t2, L.Top.P) // call TM
	return boolToInt(!tagisfalse(int(tag)))
}

// ---- Table finish operations (metamethod paths) ----------------------------

// luaV_fastget is the C macro luaV_fastget, generic key version.
// f must be luaH_get (signature func(*Table, *TValue, *TValue) lu_byte).
func luaV_fastget(t, k, res *TValue, f func(t *Table, k *TValue, res *TValue) lu_byte, tag *lu_byte) {
	if !ttistable(t) {
		*tag = lu_byte(LUA_VNOTABLE)
	} else {
		*tag = f(hvalue(t), k, res)
	}
}

// luaV_fastgetstr is the C macro luaV_fastget with a string key path
// (f = luaH_getshortstr).
func luaV_fastgetstr(t *TValue, key *TString, res *TValue, tag *lu_byte) {
	if !ttistable(t) {
		*tag = lu_byte(LUA_VNOTABLE)
	} else {
		*tag = luaH_getshortstr(hvalue(t), key, res)
	}
}

// luaV_fastgeti is the C macro luaV_fastgeti (integer fast track).
// In Go this is a statement (returns tag via pointer).
func luaV_fastgeti(t *TValue, k Integer, res *TValue, tag *lu_byte) {
	if !ttistable(t) {
		*tag = lu_byte(LUA_VNOTABLE)
	} else {
		*tag = luaH_getint(hvalue(t), k, res)
	}
}

// luaV_fastset is the C macro luaV_fastset, generic key version.
// f must be luaH_pset (signature func(*Table, *TValue, *TValue) int).
func luaV_fastset(t, k, val *TValue, hres *int, f func(t *Table, k *TValue, val *TValue) int) {
	if !ttistable(t) {
		*hres = HNOTATABLE
	} else {
		*hres = f(hvalue(t), k, val)
	}
}

// luaV_fastsetstr is the C macro luaV_fastset with a string key path
// (f = luaH_psetshortstr).
func luaV_fastsetstr(t *TValue, key *TString, val *TValue, hres *int) {
	if !ttistable(t) {
		*hres = HNOTATABLE
	} else {
		*hres = luaH_psetshortstr(hvalue(t), key, val)
	}
}

// luaV_fastseti is the C macro luaV_fastseti (integer fast track).
func luaV_fastseti(t *TValue, k Integer, val *TValue, hres *int) {
	if !ttistable(t) {
		*hres = HNOTATABLE
	} else {
		*hres = luaH_fastseti(hvalue(t), k, val)
	}
}

// luaV_finishfastset is the C macro luaV_finishfastset.
func luaV_finishfastset(L *State, t, v *TValue) {
	luaC_barrierback(L, gcvalue(t), v)
}

// luaV_finishget finishes a table get after the fast path failed.
func luaV_finishget(L *State, t, key *TValue, val *StackValue, tag lu_byte) lu_byte {
	loop := 0
	for loop < MAXTAGLOOP {
		var tm *TValue
		if tag == LUA_VNOTABLE { // 't' is not a table?
			lua_assert(!ttistable(t))
			tm = luaT_gettmbyobj(L, t, TM_INDEX)
			if notm(tm) {
				luaG_typeerror(L, t, bytePtrFromString("index")) // no metamethod
			}
		} else { // 't' is a table
			tm = fasttm(L, hvalue(t).Metatable, TM_INDEX)
			if tm == nil { // no metamethod?
				setnilvalue2s(val) // result is nil
				return lu_byte(LUA_VNIL)
			}
		}
		if ttisfunction(tm) { // is metamethod a function?
			tag = luaT_callTMres(L, tm, t, key, val)
			return tag
		}
		t = tm // else try to access 'tm[key]'
		luaV_fastget(t, key, s2v(val), luaH_get, &tag)
		if !tagisempty(tag) {
			return tag
		}
		loop++
	}
	luaG_runerror(L, "'__index' chain too long; possible loop")
	return 0
}

// luaV_finishset finishes a table set after the fast path failed.
func luaV_finishset(L *State, t, key, val *TValue, hres int) {
	loop := 0
	for loop < MAXTAGLOOP {
		var tm *TValue
		if hres != HNOTATABLE { // is 't' a table?
			h := hvalue(t)
			tm = fasttm(L, h.Metatable, TM_NEWINDEX)
			if tm == nil { // no metamethod?
				sethvalue2s(L, L.Top.P, h) // anchor 't'
				L.Top.P = stackAdvance(L.Top.P, 1)
				luaH_finishset(L, h, key, val, hres)
				L.Top.P = stackPrev(L.Top.P)
				invalidateTMcache(h)
				luaC_barrierback(L, &h.GCObject, val)
				return
			}
		} else { // not a table; check metamethod
			tm = luaT_gettmbyobj(L, t, TM_NEWINDEX)
			if notm(tm) {
				luaG_typeerror(L, t, bytePtrFromString("index"))
			}
		}
		if ttisfunction(tm) {
			luaT_callTM(L, tm, t, key, val)
			return
		}
		t = tm
		if !ttistable(t) {
			hres = HNOTATABLE
		} else {
			h := hvalue(t)
			hres = luaH_pset(h, key, val)
			if hres == HOK {
				luaC_barrierback(L, &h.GCObject, val)
				return
			}
		}
		loop++
	}
	luaG_runerror(L, "'__newindex' chain too long; possible loop")
}

// ---- Concatenation ----------------------------------------------------------

// tostring converts an object to a string if possible (macro).
// Returns 1 if object is a string (possibly after conversion).
func tostringStr(L *State, o *TValue) int {
	if ttisstring(o) {
		return 1
	}
	if cvt2str(o) {
		luaO_tostring(L, o)
		return 1
	}
	return 0
}

// isemptystr tests whether an object is a short empty string.
func isemptystr(o *TValue) bool {
	return ttisshrstring(o) && tsvalue(o).Shrlen == 0
}

// copy2buff copies strings in stack from top-n up to top-1 to buff.
func copy2buff(top *StackValue, n int, buff *byte) {
	tl := uint64(0)
	for n > 0 {
		st := tsvalue(s2v(stackAdvance(top, -n)))
		l := uint64(0)
		s := getlstr(st, &l)
		copy(unsafe.Slice((*byte)(unsafe.Add(unsafe.Pointer(buff), int(tl))), int(l)), unsafe.Slice(s, int(l)))
		tl += l
		n--
	}
}

// luaV_concat concatenates 'total' values in the stack.
func luaV_concat(L *State, total int) {
	if total == 1 {
		return // "all" values already concatenated
	}
	for {
		top := L.Top.P
		n := 2 // number of elements handled in this pass (at least 2)
		if !(ttisstring(s2v(stackAdvance(top, -2))) || cvt2str(s2v(stackAdvance(top, -2)))) ||
			tostringStr(L, s2v(stackAdvance(top, -1))) == 0 {
			luaT_tryconcatTM(L) // may invalidate 'top'
		} else if isemptystr(s2v(stackAdvance(top, -1))) {
			tostringStr(L, s2v(stackAdvance(top, -2))) // result is first operand
		} else if isemptystr(s2v(stackAdvance(top, -2))) {
			setobjs2s(L, stackAdvance(top, -2), stackAdvance(top, -1)) // result is second op.
		} else {
			// at least two string values; get as many as possible
			tl := tsslen(tsvalue(s2v(stackAdvance(top, -1))))
			for n = 1; n < total && tostringStr(L, s2v(stackAdvance(top, -n-1))) != 0; n++ {
				l := tsslen(tsvalue(s2v(stackAdvance(top, -n-1))))
				if l >= uint64(MAX_SIZE)-uint64(unsafe.Sizeof(TString{}))-tl {
					L.Top.P = stackAdvance(top, -total)
					luaG_runerror(L, "string length overflow")
				}
				tl += l
			}
			var ts *TString
			if tl <= uint64(LUAI_MAXSHORTLEN) {
				var buff [LUAI_MAXSHORTLEN]byte
				copy2buff(top, n, (*byte)(unsafe.Pointer(&buff[0])))
				ts = luaS_newlstr(L, (*byte)(unsafe.Pointer(&buff[0])), tl)
			} else {
				ts = luaS_createlngstrobj(L, tl)
				copy2buff(top, n, getlngstr(ts))
			}
			setsvalue2s(L, stackAdvance(top, -n), ts)
		}
		total -= n - 1
		L.Top.P = stackAdvance(L.Top.P, -(n - 1))
		if total <= 1 {
			break
		}
	}
}

// ---- Length -----------------------------------------------------------------

// luaV_objlen computes 'ra = #rb'.
func luaV_objlen(L *State, ra *StackValue, rb *TValue) {
	var tm *TValue
	switch ttypetag(rb) {
	case LUA_VTABLE:
		h := hvalue(rb)
		tm = fasttm(L, h.Metatable, TM_LEN)
		if tm != nil {
			break // metamethod? break switch to call it
		}
		setivalue(s2v(ra), l_castU2S(Unsigned(luaH_getn(L, h)))) // else primitive len
		return
	case LUA_VSHRSTR:
		setivalue(s2v(ra), Integer(tsvalue(rb).Shrlen))
		return
	case LUA_VLNGSTR:
		setivalue(s2v(ra), Integer(tsvalue(rb).U.Lnglen))
		return
	default:
		tm = luaT_gettmbyobj(L, rb, TM_LEN)
		if notm(tm) { // no metamethod?
			luaG_typeerror(L, rb, bytePtrFromString("get length of"))
		}
	}
	luaT_callTMres(L, tm, rb, rb, ra)
}

// ---- for loop helpers ---------------------------------------------------------

// forlimit converts a for limit to an integer, preserving semantics.
// Returns true if the loop must not run.
func forlimit(L *State, init Integer, lim *TValue, p *Integer, step Integer) bool {
	if luaV_tointeger(lim, p, int2F2I(step)) == 0 {
		// not coercible to an integer
		var flim Number
		if tonumber(lim, &flim) == 0 {
			luaG_forerror(L, lim, bytePtrFromString("limit"))
		}
		if Number(0) < flim {
			if step < 0 {
				return true
			}
			*p = LUA_MAXINTEGER
		} else {
			if step > 0 {
				return true
			}
			*p = LUA_MININTEGER
		}
	}
	if step > 0 {
		return init > *p
	}
	return init < *p
}

func int2F2I(step Integer) int {
	if step < 0 {
		return F2Iceil
	}
	return F2Ifloor
}

// forprep prepares a numerical for loop (OP_FORPREP).
// Returns true to skip the loop.
func forprep(L *State, ra *StackValue) bool {
	pinit := s2v(ra)
	plimit := s2v(stackAdvance(ra, 1))
	pstep := s2v(stackAdvance(ra, 2))
	if ttisinteger(pinit) && ttisinteger(pstep) { // integer loop?
		init := ivalue(pinit)
		step := ivalue(pstep)
		var limit Integer
		if step == 0 {
			luaG_runerror(L, "'for' step is zero")
		}
		if forlimit(L, init, plimit, &limit, step) {
			return true // skip the loop
		}
		var count Unsigned
		if step > 0 {
			count = l_castS2U(limit) - l_castS2U(init)
			if step != 1 {
				count /= l_castS2U(step)
			}
		} else {
			count = l_castS2U(init) - l_castS2U(limit)
			count /= l_castS2U(-(step + 1)) + 1
		}
		chgivalue(s2v(ra), l_castU2S(count))
		setivalue(s2v(stackAdvance(ra, 1)), step)
		chgivalue(s2v(stackAdvance(ra, 2)), init)
	} else { // try making all values floats
		var init, limit, step Number
		if tonumber(plimit, &limit) == 0 {
			luaG_forerror(L, plimit, bytePtrFromString("limit"))
		}
		if tonumber(pstep, &step) == 0 {
			luaG_forerror(L, pstep, bytePtrFromString("step"))
		}
		if tonumber(pinit, &init) == 0 {
			luaG_forerror(L, pinit, bytePtrFromString("initial value"))
		}
		if step == 0 {
			luaG_runerror(L, "'for' step is zero")
		}
		if Number(0) < step {
			if limit < init {
				return true
			}
		} else {
			if init < limit {
				return true
			}
		}
		setfltvalue(s2v(ra), limit)
		setfltvalue(s2v(stackAdvance(ra, 1)), step)
		setfltvalue(s2v(stackAdvance(ra, 2)), init)
	}
	return false
}

// floatforloop executes one step of a float for loop; returns true if continue.
func floatforloop(L *State, ra *StackValue) bool {
	step := fltvalue(s2v(stackAdvance(ra, 1)))
	limit := fltvalue(s2v(ra))
	idx := fltvalue(s2v(stackAdvance(ra, 2)))
	idx = idx + step
	if Number(0) < step {
		if idx <= limit {
			chgfltvalue(s2v(stackAdvance(ra, 2)), idx)
			return true
		}
	} else {
		if limit <= idx {
			chgfltvalue(s2v(stackAdvance(ra, 2)), idx)
			return true
		}
	}
	return false
}

// luai_numeq, luai_numlt, luai_numle, luai_numgt, luai_numge (llimits macros).
func luai_numeq(a, b Number) bool { return a == b }
func luai_numlt(a, b Number) bool { return a < b }
func luai_numle(a, b Number) bool { return a <= b }
func luai_numgt(a, b Number) bool { return a > b }
func luai_numge(a, b Number) bool { return a >= b }

// luai_numadd/sub/mul/div/unm/pow (llimits macros).
func luai_numadd(L *State, a, b Number) Number { _ = L; return a + b }
func luai_numsub(L *State, a, b Number) Number { _ = L; return a - b }
func luai_nummul(L *State, a, b Number) Number { _ = L; return a * b }
func luai_numdiv(L *State, a, b Number) Number { _ = L; return a / b }
func luai_numunm(L *State, a Number) Number     { _ = L; return -a }
func luai_numpow(L *State, a, b Number) Number  { _ = L; return Number(math.Pow(float64(a), float64(b))) }

// luai_numidiv is floor(a/b) (llimits macro).
func luai_numidiv(L *State, a, b Number) Number {
	_ = L
	return Number(math.Floor(float64(a) / float64(b)))
}

// pushclosure creates a new Lua closure and pushes it (lvm.c static).
func pushclosure(L *State, p *Proto, encup []*UpVal, base, ra *StackValue) {
	nup := p.Sizeupvalues
	ncl := luaF_newLclosure(L, nup)
	ncl.P = p
	setclLvalue2s(L, ra, ncl) // anchor new closure in stack
	uvs := protoUpvalues(p)
	nuvs := clUpvals(ncl)
	for i := 0; i < nup; i++ {
		if uvs[i].Instack != 0 { // upvalue refers to local variable?
			nuvs[i] = luaF_findupval(L, stackAdvance(base, int(uvs[i].Idx)))
		} else {
			nuvs[i] = encup[uvs[i].Idx]
		}
		luaC_objbarrier(L, &ncl.GCObject, &nuvs[i].GCObject)
	}
}
