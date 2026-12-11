// LuaPort: resources/lua-5.5.1/src/lapi.c (full public API)
//
// 1:1 port of the Lua 5.5.1 C API. The C API is exposed as methods on *State
// following the naming convention (lua_pushinteger -> L.PushInteger).
//
// See PORTING.md for the porting plan and conventions.

package lua

import "unsafe"

// ---- Index conversion helpers ----------------------------------------------

// ispseudo tests for pseudo index.
func ispseudo(i int) bool { return i <= LUA_REGISTRYINDEX }

// isupvalue tests for upvalue index.
func isupvalue(i int) bool { return i < LUA_REGISTRYINDEX }

// index2value converts an acceptable index to a pointer to its value.
// Non-valid indices return the special nil value G(L)->nilvalue.
func index2value(L *State, idx int) *TValue {
	ci := L.CI
	if idx > 0 {
		o := stackAdvance(ci.Func.P, idx)
		lua_assert(idx <= stackDiff(ci.Top.P, stackAdvance(ci.Func.P, 1)))
		if uintptr(unsafe.Pointer(o)) >= uintptr(unsafe.Pointer(L.Top.P)) {
			return &G(L).Nilvalue
		}
		return s2v(o)
	} else if !ispseudo(idx) {
		lua_assert(idx != 0 && -idx <= stackDiff(L.Top.P, stackAdvance(ci.Func.P, 1)))
		return s2v(stackAdvance(L.Top.P, idx))
	} else if idx == LUA_REGISTRYINDEX {
		return &G(L).LRegistry
	} else { // upvalues
		idx = LUA_REGISTRYINDEX - idx
		lua_assert(idx <= MAXUPVAL+1)
		if ttisCclosure(s2v(ci.Func.P)) {
			func_ := clCvalue(s2v(ci.Func.P))
			if idx <= int(func_.Nupvalues) {
				return &clUpvalues(func_)[idx-1]
			}
			return &G(L).Nilvalue
		}
		lua_assert(ttislcf(s2v(ci.Func.P)))
		return &G(L).Nilvalue
	}
}

// index2stack converts a valid actual index to its address.
func index2stack(L *State, idx int) *StackValue {
	ci := L.CI
	if idx > 0 {
		o := stackAdvance(ci.Func.P, idx)
		lua_assert(uintptr(unsafe.Pointer(o)) < uintptr(unsafe.Pointer(L.Top.P)))
		return o
	}
	lua_assert(idx != 0 && -idx <= stackDiff(L.Top.P, stackAdvance(ci.Func.P, 1)))
	lua_assert(!ispseudo(idx))
	return stackAdvance(L.Top.P, idx)
}

// isvalid tests for a valid index (not the nilvalue).
func isvalid(L *State, o *TValue) bool { return o != &G(L).Nilvalue }

// ---- Basic stack manipulation ----------------------------------------------

// AbsIndex converts an acceptable index into an absolute index.
func AbsIndex(L *State, idx int) int {
	if idx > 0 || ispseudo(idx) {
		return idx
	}
	return stackDiff(L.Top.P, L.CI.Func.P) + idx
}

// GetTop returns the number of elements in the stack.
func GetTop(L *State) int {
	return stackDiff(L.Top.P, stackAdvance(L.CI.Func.P, 1))
}

// SetTop sets the stack top (lua_settop).
func SetTop(L *State, idx int) {
	ci := L.CI
	func_ := ci.Func.P
	var newtop *StackValue
	diff := 0
	if idx >= 0 {
		lua_assert(idx <= stackDiff(ci.Top.P, stackAdvance(func_, 1)))
		diff = stackDiff(stackAdvance(stackAdvance(func_, 1), idx), L.Top.P)
		for ; diff > 0; diff-- {
			setnilvalue2s(L.Top.P)
			L.Top.P = stackAdvance(L.Top.P, 1)
		}
	} else {
		lua_assert(-(idx + 1) <= stackDiff(L.Top.P, stackAdvance(func_, 1)))
		diff = idx + 1
	}
	newtop = stackAdvance(L.Top.P, diff)
	if diff < 0 && uintptr(unsafe.Pointer(L.Tbclist.P)) >= uintptr(unsafe.Pointer(newtop)) {
		lua_assert(ci.Callstatus&CIST_TBC != 0)
		newtop = luaF_close(L, newtop, CLOSEKTOP, 0)
	}
	L.Top.P = newtop
}

// Rotate rotates the stack segment from idx (lua_rotate).
func Rotate(L *State, idx int, n int) {
	t := stackPrev(L.Top.P)
	p := index2stack(L, idx)
	lua_assert(uintptr(unsafe.Pointer(L.Tbclist.P)) < uintptr(unsafe.Pointer(p)))
	n2 := n
	if n2 < 0 {
		n2 = -n2
	}
	lua_assert(n2 <= stackDiff(t, p)+1)
	m := t
	if n >= 0 {
		m = stackAdvance(t, -n)
	} else {
		m = stackAdvance(p, -n-1)
	}
	reverse(L, p, m)
	reverse(L, stackAdvance(m, 1), t)
	reverse(L, p, t)
}

// reverse reverses the stack segment from 'from' to 'to'.
func reverse(L *State, from, to *StackValue) {
	for uintptr(unsafe.Pointer(from)) < uintptr(unsafe.Pointer(to)) {
		var temp TValue
		setobj(&temp, s2v(from))
		setobjs2s(L, from, to)
		setobj2s(L, to, &temp)
		from = stackAdvance(from, 1)
		to = stackPrev(to)
	}
}

// Copy copies a value from one index to another (lua_copy).
func Copy(L *State, fromidx, toidx int) {
	fr := index2value(L, fromidx)
	to := index2value(L, toidx)
	lua_assert(isvalid(L, to))
	setobj(to, fr)
	if isupvalue(toidx) {
		luaC_barrier(L, &clCvalue(s2v(L.CI.Func.P)).ClosureHeader.GCObject, fr)
	}
}

// PushValue pushes a copy of the value at idx (lua_pushvalue).
func PushValue(L *State, idx int) {
	setobj2s(L, L.Top.P, index2value(L, idx))
	api_incr_top(L)
}

// ---- Access functions (stack -> C) ------------------------------------------

// Type returns the type of the value at idx (lua_type).
func Type(L *State, idx int) int {
	o := index2value(L, idx)
	if isvalid(L, o) {
		return ttype(o)
	}
	return LUA_TNONE
}

// TypeName returns the name of a type (lua_typename).
func TypeName(L *State, t int) *byte {
	lua_assert(LUA_TNONE <= t && t < LUA_NUMTYPES)
	return bytePtrFromString(ttypename(t))
}

// IsCFunction tests whether idx is a C function (lua_iscfunction).
func IsCFunction(L *State, idx int) int {
	o := index2value(L, idx)
	return boolToInt(ttislcf(o) || ttisCclosure(o))
}

// IsInteger tests whether idx is an integer (lua_isinteger).
func IsInteger(L *State, idx int) int {
	return boolToInt(ttisinteger(index2value(L, idx)))
}

// IsNumber tests whether idx is a number (lua_isnumber).
func IsNumber(L *State, idx int) int {
	var n Number
	return tonumber(index2value(L, idx), &n)
}

// IsString tests whether idx is a string (lua_isstring).
func IsString(L *State, idx int) int {
	o := index2value(L, idx)
	return boolToInt(ttisstring(o) || cvt2str(o))
}

// IsUserdata tests whether idx is userdata (lua_isuserdata).
func IsUserdata(L *State, idx int) int {
	o := index2value(L, idx)
	return boolToInt(ttisfulluserdata(o) || ttislightuserdata(o))
}

// RawEqual tests raw equality (lua_rawequal).
func RawEqual(L *State, index1, index2 int) int {
	o1 := index2value(L, index1)
	o2 := index2value(L, index2)
	if isvalid(L, o1) && isvalid(L, o2) && luaV_rawequalobj(o1, o2) {
		return 1
	}
	return 0
}

// Arith performs an arithmetic operation (lua_arith).
func Arith(L *State, op int) {
	if op != LUA_OPUNM && op != LUA_OPBNOT {
		api_checkpop(L, 2)
	} else {
		api_checkpop(L, 1)
		setobjs2s(L, L.Top.P, stackPrev(L.Top.P))
		api_incr_top(L)
	}
	luaO_arith(L, op, s2v(stackAdvance(L.Top.P, -2)), s2v(stackPrev(L.Top.P)), stackAdvance(L.Top.P, -2))
	L.Top.P = stackPrev(L.Top.P)
}

// Compare compares two values (lua_compare).
func Compare(L *State, index1, index2 int, op int) int {
	o1 := index2value(L, index1)
	o2 := index2value(L, index2)
	i := 0
	if isvalid(L, o1) && isvalid(L, o2) {
		switch op {
		case LUA_OPEQ:
			i = luaV_equalobj_full(L, o1, o2)
		case LUA_OPLT:
			i = luaV_lessthan(L, o1, o2)
		case LUA_OPLE:
			i = luaV_lessequal(L, o1, o2)
		default:
			lua_assert(false)
		}
	}
	return i
}

// ToNumberX converts idx to a number (lua_tonumberx).
func ToNumberX(L *State, idx int, pisnum *int) Number {
	var n Number
	o := index2value(L, idx)
	isnum := tonumber(o, &n)
	if pisnum != nil {
		*pisnum = isnum
	}
	return n
}

// ToIntegerX converts idx to an integer (lua_tointegerx).
func ToIntegerX(L *State, idx int, pisnum *int) Integer {
	var res Integer
	o := index2value(L, idx)
	isnum := tointegerGo(o, &res)
	if pisnum != nil {
		*pisnum = isnum
	}
	return res
}

// ToBoolean converts idx to boolean (lua_toboolean).
func ToBoolean(L *State, idx int) int {
	return boolToInt(!l_isfalse(index2value(L, idx)))
}

// ToLString converts idx to a string (lua_tolstring).
func ToLString(L *State, idx int, len *uint64) *byte {
	o := index2value(L, idx)
	if !ttisstring(o) {
		if !cvt2str(o) {
			if len != nil {
				*len = 0
			}
			return nil
		}
		luaO_tostring(L, o)
		luaC_checkGC(L)
		o = index2value(L, idx)
	}
	if len != nil {
		return getlstr(tsvalue(o), len)
	}
	return getstr(tsvalue(o))
}

// RawLen returns the raw length (lua_rawlen).
func RawLen(L *State, idx int) Unsigned {
	o := index2value(L, idx)
	switch ttypetag(o) {
	case LUA_VSHRSTR:
		return Unsigned(tsvalue(o).Shrlen)
	case LUA_VLNGSTR:
		return tsvalue(o).U.Lnglen
	case LUA_VUSERDATA:
		return uvalue(o).Len
	case LUA_VTABLE:
		return luaH_getn(L, hvalue(o))
	default:
		return 0
	}
}

// ToCFunction converts idx to a C function (lua_tocfunction).
func ToCFunction(L *State, idx int) CFunction {
	o := index2value(L, idx)
	if ttislcf(o) {
		return fvalue(o)
	}
	if ttisCclosure(o) {
		return clCvalue(o).F
	}
	return nil
}

// ToUserdata converts idx to userdata (lua_touserdata).
func ToUserdata(L *State, idx int) unsafe.Pointer {
	o := index2value(L, idx)
	switch ttype(o) {
	case LUA_TUSERDATA:
		return getudatamem(uvalue(o))
	case LUA_TLIGHTUSERDATA:
		return pvalue(o)
	default:
		return nil
	}
}

// ToThread converts idx to a thread (lua_tothread).
func ToThread(L *State, idx int) *State {
	o := index2value(L, idx)
	if !ttisthread(o) {
		return nil
	}
	return thvalue(o)
}

// ToPointer returns a pointer to the internal representation of an object
// (lua_topointer). Informative only.
func ToPointer(L *State, idx int) unsafe.Pointer {
	o := index2value(L, idx)
	switch ttypetag(o) {
	case LUA_VLCF:
		return unsafe.Pointer(cfuncID(fvalue(o)))
	case LUA_VUSERDATA, LUA_VLIGHTUSERDATA:
		return ToUserdata(L, idx)
	default:
		if iscollectable(o) {
			return unsafe.Pointer(gcvalue(o))
		}
		return nil
	}
}

// api_checknelems ensures the stack has at least n elements (lapi.h).
func api_checknelems(L *State, n int) {
	lua_assert(n < stackDiff(L.Top.P, L.CI.Func.P))
}

// api_checkpop ensures the stack has at least n elements to be popped (lapi.h).
func api_checkpop(L *State, n int) {
	lua_assert(n < stackDiff(L.Top.P, L.CI.Func.P) && stackDiff(L.Tbclist.P, L.Top.P) < stackDiff(L.Top.P, L.CI.Func.P)-n)
}

// Pop pops n elements (Go convenience for lua_pop).
func Pop(L *State, n int) {
	L.Top.P = stackAdvance(L.Top.P, -n)
}

// ---- Push functions (C -> stack) -------------------------------------------

// PushNil pushes nil.
func PushNil(L *State) {
	setnilvalue2s(L.Top.P)
	api_incr_top(L)
}

// PushNumber pushes a number.
func PushNumber(L *State, n Number) {
	setfltvalue(s2v(L.Top.P), n)
	api_incr_top(L)
}

// PushInteger pushes an integer.
func PushInteger(L *State, n Integer) {
	setivalue(s2v(L.Top.P), n)
	api_incr_top(L)
}

// PushBoolean pushes a boolean.
func PushBoolean(L *State, b int) {
	if b != 0 {
		setbtvalue(s2v(L.Top.P))
	} else {
		setbfvalue(s2v(L.Top.P))
	}
	api_incr_top(L)
}

// PushLightUserdata pushes a light userdata.
func PushLightUserdata(L *State, p unsafe.Pointer) {
	setpvalue(s2v(L.Top.P), p)
	api_incr_top(L)
}

// PushString pushes a zero-terminated string (lua_pushstring).
func PushString(L *State, s *byte) *byte {
	if s == nil {
		setnilvalue2s(L.Top.P)
	} else {
		ts := luaS_new(L, s)
		setsvalue2s(L, L.Top.P, ts)
		s = getstr(ts)
	}
	api_incr_top(L)
	luaC_checkGC(L)
	return s
}

// PushLString pushes a string with given length (lua_pushlstring).
func PushLString(L *State, s *byte, len uint64) *byte {
	// Lua accepts a nil buffer for a zero-length string.
	if len == 0 {
		s = unsafe.StringData("\x00")
	}
	var ts *TString
	ts = luaS_newlstr(L, s, len)
	setsvalue2s(L, L.Top.P, ts)
	api_incr_top(L)
	luaC_checkGC(L)
	return getstr(ts)
}

// PushFString pushes a formatted string (lua_pushfstring). fmt uses *byte.
func PushFString(L *State, fmt *byte, args ...any) *byte {
	ret := luaO_pushvfstring(L, fmt, args)
	luaC_checkGC(L)
	return ret
}

// PushCClosure pushes a C closure with n upvalues (lua_pushcclosure).
func PushCClosure(L *State, fn CFunction, n int) {
	if n == 0 {
		setfvalue(s2v(L.Top.P), fn)
		api_incr_top(L)
	} else {
		api_checkpop(L, n)
		lua_assert(n <= MAXUPVAL)
		cl := luaF_newCclosure(L, n)
		cl.F = fn
		cfuncRoot(cl)
		uvs := clUpvalues(cl)
		for i := range uvs {
			setobj(&uvs[i], s2v(stackAdvance(L.Top.P, -n+i)))
		}
		L.Top.P = stackAdvance(L.Top.P, -n)
		setclCvalue(L, s2v(L.Top.P), cl)
		api_incr_top(L)
		luaC_checkGC(L)
	}
}

// PushThread pushes the current thread (lua_pushthread).
func PushThread(L *State) int {
	setthvalue(L, s2v(L.Top.P), L)
	api_incr_top(L)
	return boolToInt(mainthread(G(L)) == L)
}

// ---- Get functions (Lua -> stack) ------------------------------------------

// rawgetstr is auxgetstr (lapi.c). C uses luaV_fastget with luaH_getstr,
// which handles both short and long strings (lua_getfield/getglobal can be
// called with arbitrary-length keys).
func rawgetstr(L *State, t *TValue, k string) int {
	str := luaS_new(L, bytePtrFromString(k))
	var key TValue
	setsvalue(nil, &key, str)
	tag := lu_byte(0)
	luaV_fastget(t, &key, s2v(L.Top.P), luaH_get, &tag)
	if !tagisempty(tag) {
		api_incr_top(L)
	} else {
		setsvalue2s(L, L.Top.P, str)
		api_incr_top(L)
		tag = luaV_finishget(L, t, s2v(stackPrev(L.Top.P)), stackPrev(L.Top.P), tag)
	}
	return novariant(tag)
}

// GetGlobal gets a global (lua_getglobal).
func GetGlobal(L *State, name *byte) int {
	var gt TValue
	getGlobalTable(L, &gt)
	return rawgetstr(L, &gt, goBytes(name, cstrlenInt(name)))
}

// GetTable gets t[idx] (lua_gettable).
func GetTable(L *State, idx int) int {
	api_checkpop(L, 1)
	t := index2value(L, idx)
	tag := lu_byte(0)
	luaV_fastget(t, s2v(stackPrev(L.Top.P)), s2v(stackPrev(L.Top.P)), luaH_get, &tag)
	if tagisempty(tag) {
		tag = luaV_finishget(L, t, s2v(stackPrev(L.Top.P)), stackPrev(L.Top.P), tag)
	}
	return novariant(tag)
}

// GetField gets a field (lua_getfield).
func GetField(L *State, idx int, k *byte) int {
	return rawgetstr(L, index2value(L, idx), goBytes(k, cstrlenInt(k)))
}

// GetI gets t[n] (lua_geti).
func GetI(L *State, idx int, n Integer) int {
	t := index2value(L, idx)
	tag := lu_byte(0)
	luaV_fastgeti(t, n, s2v(L.Top.P), &tag)
	if tagisempty(tag) {
		var key TValue
		setivalue(&key, n)
		tag = luaV_finishget(L, t, &key, L.Top.P, tag)
	}
	api_incr_top(L)
	return novariant(tag)
}

// NewTable creates a new table (lua_createtable).
func NewTable(L *State, narray, nrec int) {
	t := luaH_new(L)
	sethvalue2s(L, L.Top.P, t)
	api_incr_top(L)
	if narray > 0 || nrec > 0 {
		luaH_resize(L, t, uint32(narray), uint32(nrec))
	}
	luaC_checkGC(L)
}

// GetMetatable returns the metatable of objindex (lua_getmetatable).
func GetMetatable(L *State, objindex int) int {
	obj := index2value(L, objindex)
	var mt *Table
	switch ttype(obj) {
	case LUA_TTABLE:
		mt = hvalue(obj).Metatable
	case LUA_TUSERDATA:
		mt = uvalue(obj).Metatable
	default:
		mt = G(L).Mt[ttype(obj)]
	}
	if mt != nil {
		sethvalue2s(L, L.Top.P, mt)
		api_incr_top(L)
		return 1
	}
	return 0
}

// GetIUserValue gets the n-th user value (lua_getiuservalue).
func GetIUserValue(L *State, idx int, n int) int {
	o := index2value(L, idx)
	lua_assert(ttisfulluserdata(o))
	var t int
	if n <= 0 || n > int(uvalue(o).Nuvalue) {
		setnilvalue2s(L.Top.P)
		t = LUA_TNONE
	} else {
		ud := uvalue(o)
		setobj2s(L, L.Top.P, &udataUValues(ud)[n-1].UV)
		t = ttype(s2v(L.Top.P))
	}
	api_incr_top(L)
	return t
}

// ---- Set functions (stack -> Lua) ------------------------------------------

// auxsetstr sets t[k] = top (lua_setfield helper).
func auxsetstr(L *State, t *TValue, k *byte) {
	str := luaS_new(L, k)
	api_checkpop(L, 1)
	hres := 0
	luaV_fastsetstr(t, str, s2v(stackPrev(L.Top.P)), &hres)
	if hres == HOK {
		luaV_finishfastset(L, t, s2v(stackPrev(L.Top.P)))
		L.Top.P = stackPrev(L.Top.P)
	} else {
		setsvalue2s(L, L.Top.P, str)
		api_incr_top(L)
		luaV_finishset(L, t, s2v(stackPrev(L.Top.P)), s2v(stackAdvance(L.Top.P, -2)), hres)
		L.Top.P = stackAdvance(L.Top.P, -2)
	}
}

// SetGlobal sets a global (lua_setglobal).
func SetGlobal(L *State, name *byte) {
	var gt TValue
	getGlobalTable(L, &gt)
	auxsetstr(L, &gt, name)
}

// SetTable sets t[idx] = top-1 (lua_settable).
func SetTable(L *State, idx int) {
	api_checkpop(L, 2)
	t := index2value(L, idx)
	hres := 0
	luaV_fastset(t, s2v(stackAdvance(L.Top.P, -2)), s2v(stackPrev(L.Top.P)), &hres, luaH_pset)
	if hres == HOK {
		luaV_finishfastset(L, t, s2v(stackPrev(L.Top.P)))
	} else {
		luaV_finishset(L, t, s2v(stackAdvance(L.Top.P, -2)), s2v(stackPrev(L.Top.P)), hres)
	}
	L.Top.P = stackAdvance(L.Top.P, -2)
}

// SetField sets t[k] = top (lua_setfield).
func SetField(L *State, idx int, k *byte) {
	auxsetstr(L, index2value(L, idx), k)
}

// SetI sets t[n] = top (lua_seti).
func SetI(L *State, idx int, n Integer) {
	t := index2value(L, idx)
	api_checkpop(L, 1)
	hres := 0
	luaV_fastseti(t, n, s2v(stackPrev(L.Top.P)), &hres)
	if hres == HOK {
		luaV_finishfastset(L, t, s2v(stackPrev(L.Top.P)))
	} else {
		var temp TValue
		setivalue(&temp, n)
		luaV_finishset(L, t, &temp, s2v(stackPrev(L.Top.P)), hres)
	}
	L.Top.P = stackPrev(L.Top.P)
}

// RawSet sets t[top-2] = top (lua_rawset).
func RawSet(L *State, idx int) {
	aux_rawset(L, idx, s2v(stackAdvance(L.Top.P, -2)), 2)
}

// RawSetI sets t[n] = top (lua_rawseti).
func RawSetI(L *State, idx int, n Integer) {
	api_checkpop(L, 1)
	t := gettable(L, idx)
	luaH_setint(L, t, n, s2v(stackPrev(L.Top.P)))
	luaC_barrierback(L, &t.GCObject, s2v(stackPrev(L.Top.P)))
	L.Top.P = stackPrev(L.Top.P)
}

// RawSetP sets t[p] = top (lua_rawsetp).
func RawSetP(L *State, idx int, p unsafe.Pointer) {
	var k TValue
	setpvalue(&k, p)
	aux_rawset(L, idx, &k, 1)
}

// SetMetatable sets the metatable (lua_setmetatable).
func SetMetatable(L *State, objindex int) int {
	api_checkpop(L, 1)
	obj := index2value(L, objindex)
	var mt *Table
	if ttisnil(s2v(stackPrev(L.Top.P))) {
		mt = nil
	} else {
		lua_assert(ttistable(s2v(stackPrev(L.Top.P))))
		mt = hvalue(s2v(stackPrev(L.Top.P)))
	}
	switch ttype(obj) {
	case LUA_TTABLE:
		hvalue(obj).Metatable = mt
		if mt != nil {
			luaC_objbarrier(L, gcvalue(obj), &mt.GCObject)
			luaC_checkfinalizer(L, gcvalue(obj), mt)
		}
	case LUA_TUSERDATA:
		uvalue(obj).Metatable = mt
		if mt != nil {
			luaC_objbarrier(L, gcvalue(obj), &mt.GCObject)
			luaC_checkfinalizer(L, gcvalue(obj), mt)
		}
	default:
		G(L).Mt[ttype(obj)] = mt
	}
	L.Top.P = stackPrev(L.Top.P)
	return 1
}

// SetIUserValue sets the n-th user value (lua_setiuservalue).
func SetIUserValue(L *State, idx int, n int) int {
	api_checkpop(L, 1)
	o := index2value(L, idx)
	lua_assert(ttisfulluserdata(o))
	res := 0
	if Unsigned(n)-1 < Unsigned(uvalue(o).Nuvalue) {
		ud := uvalue(o)
		setobj(&udataUValues(ud)[n-1].UV, s2v(stackPrev(L.Top.P)))
		luaC_barrierback(L, gcvalue(o), s2v(stackPrev(L.Top.P)))
		res = 1
	}
	L.Top.P = stackPrev(L.Top.P)
	return res
}

// gettable gets a table from an index (lapi.c).
func gettable(L *State, idx int) *Table {
	t := index2value(L, idx)
	lua_assert(ttistable(t))
	return hvalue(t)
}

// aux_rawset sets t[key] = top (lapi.c).
func aux_rawset(L *State, idx int, key *TValue, n int) {
	api_checkpop(L, n)
	t := gettable(L, idx)
	luaH_set(L, t, key, s2v(stackPrev(L.Top.P)))
	invalidateTMcache(t)
	luaC_barrierback(L, &t.GCObject, s2v(stackPrev(L.Top.P)))
	L.Top.P = stackAdvance(L.Top.P, -n)
}

// ---- Table helpers (rawget) -------------------------------------------------

// RawGet gets t[top-1] (lua_rawget).
func RawGet(L *State, idx int) int {
	api_checkpop(L, 1)
	t := gettable(L, idx)
	tag := luaH_get(t, s2v(stackPrev(L.Top.P)), s2v(stackPrev(L.Top.P)))
	L.Top.P = stackPrev(L.Top.P)
	return finishrawget(L, tag)
}

// RawGetI gets t[n] (lua_rawgeti).
func RawGetI(L *State, idx int, n Integer) int {
	t := gettable(L, idx)
	tag := luaH_getint(t, n, s2v(L.Top.P))
	return finishrawget(L, tag)
}

// RawGetP gets t[p] (lua_rawgetp).
func RawGetP(L *State, idx int, p unsafe.Pointer) int {
	t := gettable(L, idx)
	var k TValue
	setpvalue(&k, p)
	return finishrawget(L, luaH_get(t, &k, s2v(L.Top.P)))
}

// finishrawget finishes a raw get (lapi.c).
func finishrawget(L *State, tag lu_byte) int {
	if tagisempty(tag) {
		setnilvalue2s(L.Top.P)
	}
	api_incr_top(L)
	return novariant(tag)
}

// ---- 'load' and 'call' functions -------------------------------------------

// checkresults checks results fit (lapi.c).
func checkresults(L *State, na, nr int) {
	lua_assert(nr == LUA_MULTRET || stackDiff(L.CI.Top.P, L.Top.P) >= nr-na)
	lua_assert(LUA_MULTRET <= nr && nr <= MaxResults)
}

// CallK calls a function (lua_callk).
func CallK(L *State, nargs int, nresults int, ctx KContext, k KFunction) {
	lua_assert(k == nil || !isLua(L.CI))
	api_checkpop(L, nargs+1)
	lua_assert(L.Status == LUA_OK)
	checkresults(L, nargs, nresults)
	func_ := stackAdvance(L.Top.P, -(nargs + 1))
	if k != nil && yieldable(L) {
		L.CI.U.C.K = k
		L.CI.U.C.Ctx = ctx
		luaD_call(L, func_, nresults)
	} else {
		luaD_callnoyield(L, func_, nresults)
	}
	adjustresults(L, nresults)
}

// Call is lua_call.
func Call(L *State, nargs, nresults int) {
	CallK(L, nargs, nresults, 0, nil)
}

// CallS is the data passed through the protected call to luaD_callnoyield.
type CallS struct {
	Func     *StackValue
	Nresults int
}

// PCallK performs a protected call (lua_pcallk).
func PCallK(L *State, nargs int, nresults int, errfunc int, ctx KContext, k KFunction) int {
	var c CallS
	var status TStatus
	var func_ int64
	lua_assert(k == nil || !isLua(L.CI))
	api_checkpop(L, nargs+1)
	lua_assert(L.Status == LUA_OK)
	checkresults(L, nargs, nresults)
	if errfunc == 0 {
		func_ = 0
	} else {
		o := index2stack(L, errfunc)
		lua_assert(ttisfunction(s2v(o)))
		func_ = savestack(L, o)
	}
	c.Func = stackAdvance(L.Top.P, -(nargs + 1))
	if k == nil || !yieldable(L) {
		c.Nresults = nresults
		status = luaD_pcallCallS(L, &c, savestack(L, c.Func), int(func_))
	} else {
		ci := L.CI
		ci.U.C.K = k
		ci.U.C.Ctx = ctx
		ci.U2.Funcidx = int(savestack(L, c.Func))
		ci.U.C.OldErrfunc = L.Errfunc
		L.Errfunc = func_
		setoah(ci, L.Allowhook != 0)
		ci.Callstatus |= CIST_YPCALL
		luaD_call(L, c.Func, nresults)
		ci.Callstatus &^= CIST_YPCALL
		L.Errfunc = ci.U.C.OldErrfunc
		status = LUA_OK
	}
	adjustresults(L, nresults)
	return APIstatus(status)
}

// PCall is lua_pcall.
func PCall(L *State, nargs, nresults, errfunc int) int {
	return PCallK(L, nargs, nresults, errfunc, 0, nil)
}

// adjustresults adjusts the stack for multiple returns (lapi.h).
func adjustresults(L *State, nres int) {
	if nres <= LUA_MULTRET && uintptr(unsafe.Pointer(L.CI.Top.P)) < uintptr(unsafe.Pointer(L.Top.P)) {
		L.CI.Top.P = L.Top.P
	}
}

// Next iterates over a table (lua_next).
func Next(L *State, idx int) int {
	api_checkpop(L, 1)
	t := gettable(L, idx)
	more := luaH_next(L, t, stackPrev(L.Top.P))
	if more != 0 {
		api_incr_top(L)
	} else {
		L.Top.P = stackPrev(L.Top.P)
	}
	return more
}

// Concat concatenates n values (lua_concat).
func Concat(L *State, n int) {
	if n > 0 {
		api_checkpop(L, n)
		luaV_concat(L, n)
		luaC_checkGC(L)
	} else {
		setsvalue2s(L, L.Top.P, luaS_newlstr(L, bytePtrFromString(""), 0))
		api_incr_top(L)
	}
}

// Len computes #idx (lua_len).
func Len(L *State, idx int) {
	t := index2value(L, idx)
	luaV_objlen(L, L.Top.P, t)
	api_incr_top(L)
}

// Error raises an error with the object at the top (lua_error).
func Error(L *State) int {
	errobj := s2v(stackPrev(L.Top.P))
	api_checkpop(L, 1)
	if ttisshrstring(errobj) && eqshrstr(tsvalue(errobj), G(L).Memerrmsg) {
		luaM_error(L)
	} else {
		luaG_errormsg(L)
	}
	return 0
}

// Toclo se marks a slot as to-be-closed (lua_toclose).
func ToClose(L *State, idx int) {
	o := index2stack(L, idx)
	lua_assert(uintptr(unsafe.Pointer(L.Tbclist.P)) < uintptr(unsafe.Pointer(o)))
	luaF_newtbcupval(L, o)
	L.CI.Callstatus |= CIST_TBC
}

// CloseSlot closes a slot (lua_closeslot).
func CloseSlot(L *State, idx int) {
	level := index2stack(L, idx)
	lua_assert(L.CI.Callstatus&CIST_TBC != 0 && L.Tbclist.P == level)
	level = luaF_close(L, level, CLOSEKTOP, 0)
	setnilvalue2s(level)
}

// Dump dumps a Lua function as precompiled chunk (lua_dump).
func Dump(L *State, writer Writer, data any, strip int) int {
	status := 0
	otop := savestack(L, L.Top.P)
	f := s2v(stackPrev(L.Top.P))
	api_checkpop(L, 1)
	lua_assert(ttisLclosure(f))
	status = luaU_dump(L, clLvalue(f).P, writer, data, strip)
	L.Top.P = restorestack(L, otop)
	return status
}
