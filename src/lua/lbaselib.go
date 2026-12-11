// LuaPort: resources/lua-5.5.1/src/lbaselib.c
//
// 1:1 port of the Lua 5.5.1 basic library: print, warn, tonumber, error,
// getmetatable, setmetatable, rawequal, rawlen, rawget, rawset, collectgarbage,
// type, next, pairs, ipairs, load, loadfile, dofile, assert, select, pcall,
// xpcall, tostring.
//
// See PORTING.md for the porting plan and conventions.

package lua

import "unsafe"

// luaB_print prints its arguments separated by tabs and a newline.
func luaB_print(L *State) int {
	n := GetTop(L)
	for i := 1; i <= n; i++ {
		var l uint64
		s := LuaL_TolString(L, i, &l)
		if i > 1 {
			luaWritestring(bytePtrFromString("\t"), 1)
		}
		luaWritestring(s, l)
		Pop(L, 1)
	}
	luaWriteline()
	return 0
}

// luaB_warn sends a warning with all given arguments.
func luaB_warn(L *State) int {
	n := GetTop(L)
	LuaL_CheckString(L, 1)
	for i := 2; i <= n; i++ {
		LuaL_CheckString(L, i)
	}
	for i := 1; i < n; i++ {
		Warning(L, ToLString(L, i, nil), 1)
	}
	Warning(L, ToLString(L, n, nil), 0)
	return 0
}

const SPACECHARS = " \f\n\r\t\v"

// b_str2int converts a string to an integer in the given base.
func b_str2int(s *byte, base uint, pn *Integer) *byte {
	var n Unsigned
	neg := false
	ss := s
	for {
		c := byteAt(ss, 0)
		if c == 0 || strchrGo(bytePtrFromString(SPACECHARS), c) == nil {
			break
		}
		ss = (*byte)(unsafe.Add(unsafe.Pointer(ss), 1))
	}
	if byteAt(ss, 0) == '-' {
		ss = (*byte)(unsafe.Add(unsafe.Pointer(ss), 1))
		neg = true
	} else if byteAt(ss, 0) == '+' {
		ss = (*byte)(unsafe.Add(unsafe.Pointer(ss), 1))
	}
	if !isAlnum(byteAt(ss, 0)) {
		return nil
	}
	for {
		c := byteAt(ss, 0)
		var digit uint
		if c >= '0' && c <= '9' {
			digit = uint(c - '0')
		} else if c >= 'a' && c <= 'z' {
			digit = uint(c-'a') + 10
		} else if c >= 'A' && c <= 'Z' {
			digit = uint(c-'A') + 10
		} else {
			break
		}
		if digit >= base {
			return nil
		}
		n = n*Unsigned(base) + Unsigned(digit)
		ss = (*byte)(unsafe.Add(unsafe.Pointer(ss), 1))
		_ = c
	}
	for {
		c := byteAt(ss, 0)
		if c == 0 || strchrGo(bytePtrFromString(SPACECHARS), c) == nil {
			break
		}
		ss = (*byte)(unsafe.Add(unsafe.Pointer(ss), 1))
	}
	if neg {
		*pn = Integer(0 - n)
	} else {
		*pn = Integer(n)
	}
	return ss
}

// isAlnum reports whether c is alphanumeric (C isalnum).
func isAlnum(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

// luaB_tonumber is the tonumber function.
func luaB_tonumber(L *State) int {
	if IsNoneOrNil(L, 2) {
		if Type(L, 1) == LUA_TNUMBER {
			SetTop(L, 1)
			return 1
		}
		var l uint64
		s := ToLString(L, 1, &l)
		if s != nil && StringToNumber(L, s) == l+1 {
			return 1
		}
		LuaL_CheckAny(L, 1)
	} else {
		var l uint64
		var n Integer
		base := LuaL_CheckInteger(L, 2)
		LuaL_CheckType(L, 1, LUA_TSTRING)
		LuaL_ArgCheck(L, 2 <= base && base <= 36, 2, bytePtrFromString("base out of range"))
		s := ToLString(L, 1, &l)
		if strDiff(b_str2int(s, uint(base), &n), s) == int(l) {
			PushInteger(L, n)
			return 1
		}
	}
	LuaL_PushFail(L)
	return 1
}

// strDiff returns p2 - p1 in bytes.
func strDiff(p2, p1 *byte) int {
	return int(uintptr(unsafe.Pointer(p2)) - uintptr(unsafe.Pointer(p1)))
}

// luaB_error is the error function.
func luaB_error(L *State) int {
	level := int(LuaL_OptInteger(L, 2, 1))
	SetTop(L, 1)
	if Type(L, 1) == LUA_TSTRING && level > 0 {
		LuaL_Where(L, level)
		PushValue(L, 1)
		Concat(L, 2)
	}
	return Error(L)
}

// luaB_getmetatable is the getmetatable function.
func luaB_getmetatable(L *State) int {
	LuaL_CheckAny(L, 1)
	if GetMetatable(L, 1) == 0 {
		PushNil(L)
		return 1
	}
	LuaL_GetMetaField(L, 1, "__metatable")
	return 1
}

// luaB_setmetatable is the setmetatable function.
func luaB_setmetatable(L *State) int {
	t := Type(L, 2)
	LuaL_CheckType(L, 1, LUA_TTABLE)
	LuaL_ArgExpected(L, t == LUA_TNIL || t == LUA_TTABLE, 2, bytePtrFromString("nil or table"))
	if LuaL_GetMetaField(L, 1, "__metatable") != LUA_TNIL {
		return LuaL_Error(L, bytePtrFromString("cannot change a protected metatable"))
	}
	SetTop(L, 2)
	SetMetatable(L, 1)
	return 1
}

// luaB_rawequal is the rawequal function.
func luaB_rawequal(L *State) int {
	LuaL_CheckAny(L, 1)
	LuaL_CheckAny(L, 2)
	PushBoolean(L, RawEqual(L, 1, 2))
	return 1
}

// luaB_rawlen is the rawlen function.
func luaB_rawlen(L *State) int {
	t := Type(L, 1)
	LuaL_ArgExpected(L, t == LUA_TTABLE || t == LUA_TSTRING, 1, bytePtrFromString("table or string"))
	PushInteger(L, Integer(RawLen(L, 1)))
	return 1
}

// luaB_rawget is the rawget function.
func luaB_rawget(L *State) int {
	LuaL_CheckType(L, 1, LUA_TTABLE)
	LuaL_CheckAny(L, 2)
	SetTop(L, 2)
	RawGet(L, 1)
	return 1
}

// luaB_rawset is the rawset function.
func luaB_rawset(L *State) int {
	LuaL_CheckType(L, 1, LUA_TTABLE)
	LuaL_CheckAny(L, 2)
	LuaL_CheckAny(L, 3)
	SetTop(L, 3)
	RawSet(L, 1)
	return 1
}

// pushmode pushes "incremental" or "generational".
func pushmode(L *State, oldmode int) int {
	if oldmode == -1 {
		LuaL_PushFail(L)
	} else {
		if oldmode == LUA_GCINC {
			PushString(L, bytePtrFromString("incremental"))
		} else {
			PushString(L, bytePtrFromString("generational"))
		}
	}
	return 1
}

var gcOpts = []*byte{
	bytePtrFromString("stop"), bytePtrFromString("restart"), bytePtrFromString("collect"),
	bytePtrFromString("count"), bytePtrFromString("step"), bytePtrFromString("isrunning"),
	bytePtrFromString("generational"), bytePtrFromString("incremental"),
	bytePtrFromString("param"), nil,
}

var gcOptsNum = []int{
	LUA_GCSTOP, LUA_GCRESTART, LUA_GCCOLLECT,
	LUA_GCCOUNT, LUA_GCSTEP, LUA_GCISRUNNING,
	LUA_GCGEN, LUA_GCINC, LUA_GCPARAM,
}

// luaB_collectgarbage is the collectgarbage function.
func luaB_collectgarbage(L *State) int {
	o := gcOptsNum[LuaL_CheckOption(L, 1, bytePtrFromString("collect"), gcOpts)]
	switch o {
	case LUA_GCCOUNT:
		k := GC(L, o)
		b := GC(L, LUA_GCCOUNTB)
		if k == -1 || b == -1 { // checkvalres: -1 -> push fail (inside finalizer)
			LuaL_PushFail(L)
			return 1
		}
		PushNumber(L, Number(k)+Number(b)/1024)
		return 1
	case LUA_GCSTEP:
		n := LuaL_OptInteger(L, 2, 0)
		res := GC(L, o, int(n))
		if res == -1 {
			LuaL_PushFail(L)
			return 1
		}
		PushBoolean(L, res)
		return 1
	case LUA_GCISRUNNING:
		res := GC(L, o)
		if res == -1 {
			LuaL_PushFail(L)
			return 1
		}
		PushBoolean(L, res)
		return 1
	case LUA_GCGEN:
		return pushmode(L, GC(L, o))
	case LUA_GCINC:
		return pushmode(L, GC(L, o))
	case LUA_GCPARAM:
		params := []*byte{
			bytePtrFromString("minormul"), bytePtrFromString("majorminor"), bytePtrFromString("minormajor"),
			bytePtrFromString("pause"), bytePtrFromString("stepmul"), bytePtrFromString("stepsize"), nil,
		}
		pnums := []int{LUA_GCPMINORMUL, LUA_GCPMAJORMINOR, LUA_GCPMINORMAJOR,
			LUA_GCPPAUSE, LUA_GCPSTEPMUL, LUA_GCPSTEPSIZE}
		p := pnums[LuaL_CheckOption(L, 2, nil, params)]
		value := LuaL_OptInteger(L, 3, -1)
		rv := GC(L, o, p, int(value))
		if rv == -1 {
			LuaL_PushFail(L)
			return 1
		}
		PushInteger(L, Integer(rv))
		return 1
	default:
		res := GC(L, o)
		if res == -1 { // checkvalres: invalid call (inside a finalizer) -> push fail
			LuaL_PushFail(L)
			return 1
		}
		PushInteger(L, Integer(res))
		return 1
	}
}

// luaB_type is the type function.
func luaB_type(L *State) int {
	t := Type(L, 1)
	LuaL_ArgCheck(L, t != LUA_TNONE, 1, bytePtrFromString("value expected"))
	PushString(L, TypeName(L, t))
	return 1
}

// luaB_next is the next function.
func luaB_next(L *State) int {
	LuaL_CheckType(L, 1, LUA_TTABLE)
	SetTop(L, 2)
	if Next(L, 1) != 0 {
		return 2
	}
	PushNil(L)
	return 1
}

// pairscont is the continuation for pairs (returns 4 values).
func pairscont(L *State, status int, k KContext) int {
	return 4
}

// luaB_pairs is the pairs function.
func luaB_pairs(L *State) int {
	LuaL_CheckAny(L, 1)
	if LuaL_GetMetaField(L, 1, "__pairs") == LUA_TNIL {
		PushCClosure(L, luaB_next, 0)
		PushValue(L, 1)
		PushNil(L)
		PushNil(L)
	} else {
		PushValue(L, 1)
		CallK(L, 1, 4, 0, pairscont)
	}
	return 4
}

// ipairsaux is the traversal function for ipairs.
func ipairsaux(L *State) int {
	i := LuaL_CheckInteger(L, 2)
	i = Integer(uint64(i) + 1)
	PushInteger(L, i)
	if GetI(L, 1, i) == LUA_TNIL {
		return 1
	}
	return 2
}

// luaB_ipairs is the ipairs function.
func luaB_ipairs(L *State) int {
	LuaL_CheckAny(L, 1)
	PushCClosure(L, ipairsaux, 0)
	PushValue(L, 1)
	PushInteger(L, 0)
	return 3
}

// load_aux is the helper for load/loadfile.
func load_aux(L *State, status int, envidx int) int {
	if status == LUA_OK {
		if envidx != 0 {
			PushValue(L, envidx)
			if SetUpvalue(L, -2, 1) == nil {
				Pop(L, 1)
			}
		}
		return 1
	}
	LuaL_PushFail(L)
	Insert(L, -2)
	return 2
}

// getMode gets the mode string for load/loadfile.
func getMode(L *State, idx int) *byte {
	mode := LuaL_OptString(L, idx, nil)
	if mode != nil && strchrGo(mode, 'B') != nil {
		LuaL_ArgError(L, idx, bytePtrFromString("invalid mode"))
	}
	return mode
}

// luaB_loadfile is the loadfile function.
func luaB_loadfile(L *State) int {
	fname := LuaL_OptString(L, 1, nil)
	mode := getMode(L, 2)
	env := 0
	if !IsNone(L, 3) {
		env = 3
	}
	status := LuaL_LoadFileX(L, fname, mode)
	return load_aux(L, status, env)
}

// generic_reader is the reader for the generic load function.
func generic_reader(L *State, ud any) (unsafe.Pointer, uintptr) {
	firstcall := ud.(*int)
	LuaL_CheckStackStr(L, 2, "too many nested functions")
	if *firstcall != 0 {
		*firstcall = 0
	} else {
		Pop(L, 1)
	}
	PushValue(L, 1)
	Call(L, 0, 1)
	if IsNil(L, -1) {
		return nil, 0
	}
	if IsString(L, -1) == 0 {
		LuaL_Error(L, bytePtrFromString("reader function must return a string"))
	}
	var size uint64
	s := ToLString(L, -1, &size)
	return unsafe.Pointer(s), uintptr(size)
}

// luaB_load is the load function.
func luaB_load(L *State) int {
	var status int
	var l uint64
	s := ToLString(L, 1, &l)
	mode := getMode(L, 3)
	env := 0
	if !IsNone(L, 4) {
		env = 4
	}
	if s != nil {
		chunkname := LuaL_OptString(L, 2, s)
		status = LuaL_LoadBufferX(L, s, l, chunkname, mode)
	} else {
		firstcall := 1
		chunkname := LuaL_OptString(L, 2, bytePtrFromString("=(load)"))
		LuaL_CheckType(L, 1, LUA_TFUNCTION)
		status = lua_load(L, generic_reader, &firstcall, chunkname, mode)
	}
	return load_aux(L, status, env)
}

// dofilecont is the continuation for dofile.
func dofilecont(L *State, d1 int, d2 KContext) int {
	return GetTop(L) - 1
}

// luaB_dofile is the dofile function.
func luaB_dofile(L *State) int {
	fname := LuaL_OptString(L, 1, nil)
	SetTop(L, 1)
	if LuaL_LoadFileX(L, fname, bytePtrFromString("bt")) != LUA_OK {
		return Error(L)
	}
	// C: lua_callk(L, 0, LUA_MULTRET, 0, dofilecont) — the continuation makes
	// the call yieldable (files.lua yields through dofile).
	CallK(L, 0, LUA_MULTRET, 0, dofilecont)
	return dofilecont(L, LUA_OK, 0)
}

// luaB_assert is the assert function.
func luaB_assert(L *State) int {
	if ToBoolean(L, 1) != 0 {
		return GetTop(L)
	}
	LuaL_CheckAny(L, 1)
	Remove(L, 1)
	PushString(L, bytePtrFromString("assertion failed!"))
	SetTop(L, 1)
	return luaB_error(L)
}

// luaB_select is the select function.
func luaB_select(L *State) int {
	n := GetTop(L)
	if Type(L, 1) == LUA_TSTRING && byteAt(ToLString(L, 1, nil), 0) == '#' {
		PushInteger(L, Integer(n-1))
		return 1
	}
	i := LuaL_CheckInteger(L, 1)
	if i < 0 {
		i = Integer(n) + i
	} else if i > Integer(n) {
		i = Integer(n)
	}
	LuaL_ArgCheck(L, 1 <= i, 1, bytePtrFromString("index out of range"))
	return n - int(i)
}

// finishpcall is the continuation for pcall/xpcall.
func finishpcall(L *State, status int, extra KContext) int {
	if status != LUA_OK && status != LUA_YIELD {
		PushBoolean(L, 0)
		PushValue(L, -2)
		return 2
	}
	return GetTop(L) - int(extra)
}

// luaB_pcall is the pcall function.
func luaB_pcall(L *State) int {
	LuaL_CheckAny(L, 1)
	PushBoolean(L, 1)
	Insert(L, 1)
	status := PCallK(L, GetTop(L)-2, LUA_MULTRET, 0, 0, finishpcall)
	return finishpcall(L, status, 0)
}

// luaB_xpcall is the xpcall function.
func luaB_xpcall(L *State) int {
	n := GetTop(L)
	LuaL_CheckType(L, 2, LUA_TFUNCTION)
	PushBoolean(L, 1)
	PushValue(L, 1)
	Rotate(L, 3, 2)
	status := PCallK(L, n-2, LUA_MULTRET, 2, 2, finishpcall)
	return finishpcall(L, status, 2)
}

// luaB_tostring is the tostring function.
func luaB_tostring(L *State) int {
	LuaL_CheckAny(L, 1)
	LuaL_TolString(L, 1, nil)
	return 1
}

var baseFuncs = []LuaL_Reg{
	{"assert", luaB_assert},
	{"collectgarbage", luaB_collectgarbage},
	{"dofile", luaB_dofile},
	{"error", luaB_error},
	{"getmetatable", luaB_getmetatable},
	{"ipairs", luaB_ipairs},
	{"loadfile", luaB_loadfile},
	{"load", luaB_load},
	{"next", luaB_next},
	{"pairs", luaB_pairs},
	{"pcall", luaB_pcall},
	{"print", luaB_print},
	{"warn", luaB_warn},
	{"rawequal", luaB_rawequal},
	{"rawlen", luaB_rawlen},
	{"rawget", luaB_rawget},
	{"rawset", luaB_rawset},
	{"select", luaB_select},
	{"setmetatable", luaB_setmetatable},
	{"tonumber", luaB_tonumber},
	{"tostring", luaB_tostring},
	{"type", luaB_type},
	{"xpcall", luaB_xpcall},
	{LUA_GNAME, nil},
	{"_VERSION", nil},
	{"", nil},
}

// luaopen_base opens the base library into the global table.
func luaopen_base(L *State) int {
	PushGlobalTable(L)
	LuaL_SetFuncs(L, baseFuncs, 0)
	PushValue(L, -1)
	SetField(L, -2, bytePtrFromString(LUA_GNAME))
	PushString(L, bytePtrFromString(LUA_VERSION))
	SetField(L, -2, bytePtrFromString("_VERSION"))
	return 1
}

// PushGlobalTable is lua_pushglobaltable (macro).
func PushGlobalTable(L *State) {
	RawGetI(L, LUA_REGISTRYINDEX, LUA_RIDX_GLOBALS)
}
