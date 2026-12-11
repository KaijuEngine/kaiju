// LuaPort: resources/lua-5.5.1/src/ldblib.c
//
// 1:1 port of the Lua 5.5.1 debug library: debug, getuservalue, gethook,
// getinfo, getlocal, getregistry, getmetatable, getupvalue, upvaluejoin,
// upvalueid, setuservalue, sethook, setlocal, setmetatable, setupvalue,
// traceback.
//
// See PORTING.md for the porting plan and conventions.

package lua

import (
	"reflect"
	"unsafe"
)

const HOOKKEY = "_HOOKKEY"

// checkstack checks that L1 has n stack slots (for cross-state pushes).
func checkstack(L, L1 *State, n int) {
	if L != L1 && CheckStack(L1, n) == 0 {
		LuaL_Error(L, bytePtrFromString("stack overflow"))
	}
}

// db_getregistry is debug.getregistry.
func db_getregistry(L *State) int {
	PushValue(L, LUA_REGISTRYINDEX)
	return 1
}

// db_getmetatable is debug.getmetatable.
func db_getmetatable(L *State) int {
	LuaL_CheckAny(L, 1)
	if GetMetatable(L, 1) == 0 {
		PushNil(L)
	}
	return 1
}

// db_setmetatable is debug.setmetatable.
func db_setmetatable(L *State) int {
	t := Type(L, 2)
	LuaL_ArgExpected(L, t == LUA_TNIL || t == LUA_TTABLE, 2, bytePtrFromString("nil or table"))
	SetTop(L, 2)
	SetMetatable(L, 1)
	return 1
}

// db_getuservalue is debug.getuservalue.
func db_getuservalue(L *State) int {
	n := int(LuaL_OptInteger(L, 2, 1))
	if Type(L, 1) != LUA_TUSERDATA {
		LuaL_PushFail(L)
	} else if GetIUserValue(L, 1, n) != LUA_TNONE {
		PushBoolean(L, 1)
		return 2
	}
	return 1
}

// db_setuservalue is debug.setuservalue.
func db_setuservalue(L *State) int {
	n := int(LuaL_OptInteger(L, 3, 1))
	LuaL_CheckType(L, 1, LUA_TUSERDATA)
	LuaL_CheckAny(L, 2)
	SetTop(L, 2)
	if SetIUserValue(L, 1, n) == 0 {
		LuaL_PushFail(L)
	}
	return 1
}

// getthread checks for an optional thread as first argument.
func getthread(L *State, arg *int) *State {
	if IsThread(L, 1) {
		*arg = 1
		return ToThread(L, 1)
	}
	*arg = 0
	return L
}

// IsThread is lua_isthread (macro).
func IsThread(L *State, n int) bool { return Type(L, n) == LUA_TTHREAD }

// settabss/settabsi/settabsb set fields in a result table.
func settabss(L *State, k, v *byte) {
	PushString(L, v)
	SetField(L, -2, k)
}

func settabsi(L *State, k *byte, v int) {
	PushInteger(L, Integer(v))
	SetField(L, -2, k)
}

func settabsb(L *State, k *byte, v int) {
	PushBoolean(L, v)
	SetField(L, -2, k)
}

// treatstackoption moves a getinfo result into the result table.
func treatstackoption(L, L1 *State, fname *byte) {
	if L == L1 {
		Rotate(L, -2, 1)
	} else {
		XMove(L1, L, 1)
	}
	SetField(L, -2, fname)
}

// db_getinfo is debug.getinfo.
func db_getinfo(L *State) int {
	var ar Debug
	var arg int
	L1 := getthread(L, &arg)
	options := LuaL_OptString(L, arg+2, bytePtrFromString("flnSrtu"))
	checkstack(L, L1, 3)
	LuaL_ArgCheck(L, byteAt(options, 0) != '>', arg+2, bytePtrFromString("invalid option '>'"))
	if IsFunction(L, arg+1) {
		options = PushFString(L, bytePtrFromString(">%s"), options)
		PushValue(L, arg+1)
		XMove(L, L1, 1)
	} else {
		if GetStack(L1, int(LuaL_CheckInteger(L, arg+1)), &ar) == 0 {
			LuaL_PushFail(L)
			return 1
		}
	}
	if GetInfo(L1, goString(options), &ar) == 0 {
		return LuaL_ArgError(L, arg+2, bytePtrFromString("invalid option"))
	}
	NewTable(L, 0, 0)
	if strchrGo(options, 'S') != nil {
		PushLString(L, bytePtrFromString(ar.Source), ar.SrcLen)
		SetField(L, -2, bytePtrFromString("source"))
		settabss(L, bytePtrFromString("short_src"), bytePtrFromString(shortSrcString(&ar)))
		settabsi(L, bytePtrFromString("linedefined"), ar.Linedefined)
		settabsi(L, bytePtrFromString("lastlinedefined"), ar.Lastlinedefined)
		settabss(L, bytePtrFromString("what"), bytePtrFromString(ar.What))
	}
	if strchrGo(options, 'l') != nil {
		settabsi(L, bytePtrFromString("currentline"), ar.Currentline)
	}
	if strchrGo(options, 'u') != nil {
		settabsi(L, bytePtrFromString("nups"), int(ar.Nups))
		settabsi(L, bytePtrFromString("nparams"), int(ar.Nparams))
		settabsb(L, bytePtrFromString("isvararg"), int(ar.Isvararg))
	}
	if strchrGo(options, 'n') != nil {
		// C: settabss(L, "name", ar.name) — ar.name is NULL when no name was
		// found, so lua_pushstring(NULL) pushes nil; namewhat is always a
		// (possibly empty) string.
		if ar.Name == "" {
			PushNil(L)
			SetField(L, -2, bytePtrFromString("name"))
		} else {
			settabss(L, bytePtrFromString("name"), bytePtrFromString(ar.Name))
		}
		settabss(L, bytePtrFromString("namewhat"), bytePtrFromString(ar.Namewhat))
	}
	if strchrGo(options, 'r') != nil {
		settabsi(L, bytePtrFromString("ftransfer"), ar.Ftransfer)
		settabsi(L, bytePtrFromString("ntransfer"), ar.Ntransfer)
	}
	if strchrGo(options, 't') != nil {
		settabsb(L, bytePtrFromString("istailcall"), int(ar.Istailcall))
		settabsi(L, bytePtrFromString("extraargs"), int(ar.Extraargs))
	}
	if strchrGo(options, 'L') != nil {
		treatstackoption(L, L1, bytePtrFromString("activelines"))
	}
	if strchrGo(options, 'f') != nil {
		treatstackoption(L, L1, bytePtrFromString("func"))
	}
	return 1
}

// IsFunction is lua_isfunction (macro).
func IsFunction(L *State, n int) bool { return Type(L, n) == LUA_TFUNCTION }

// db_getlocal is debug.getlocal.
func db_getlocal(L *State) int {
	var arg int
	L1 := getthread(L, &arg)
	nvar := int(LuaL_CheckInteger(L, arg+2))
	if IsFunction(L, arg+1) {
		PushValue(L, arg+1)
		PushString(L, GetLocal(L, nil, nvar))
		return 1
	}
	var ar Debug
	var name *byte
	level := int(LuaL_CheckInteger(L, arg+1))
	if GetStack(L1, level, &ar) == 0 {
		return LuaL_ArgError(L, arg+1, bytePtrFromString("level out of range"))
	}
	checkstack(L, L1, 1)
	name = GetLocal(L1, &ar, nvar)
	if name != nil {
		XMove(L1, L, 1)
		PushString(L, name)
		Rotate(L, -2, 1)
		return 2
	}
	LuaL_PushFail(L)
	return 1
}

// db_setlocal is debug.setlocal.
func db_setlocal(L *State) int {
	var arg int
	var name *byte
	L1 := getthread(L, &arg)
	var ar Debug
	level := int(LuaL_CheckInteger(L, arg+1))
	nvar := int(LuaL_CheckInteger(L, arg+2))
	if GetStack(L1, level, &ar) == 0 {
		return LuaL_ArgError(L, arg+1, bytePtrFromString("level out of range"))
	}
	LuaL_CheckAny(L, arg+3)
	SetTop(L, arg+3)
	checkstack(L, L1, 1)
	XMove(L, L1, 1)
	name = SetLocal(L1, &ar, nvar)
	if name == nil {
		Pop(L1, 1)
	}
	PushString(L, name)
	return 1
}

// auxupvalue gets (get=1) or sets (get=0) an upvalue.
func auxupvalue(L *State, get int) int {
	var name *byte
	n := int(LuaL_CheckInteger(L, 2))
	LuaL_CheckType(L, 1, LUA_TFUNCTION)
	if get != 0 {
		name = GetUpvalue(L, 1, n)
	} else {
		name = SetUpvalue(L, 1, n)
	}
	if name == nil {
		return 0
	}
	PushString(L, name)
	Insert(L, -(get + 1))
	return get + 1
}

// db_getupvalue is debug.getupvalue.
func db_getupvalue(L *State) int {
	return auxupvalue(L, 1)
}

// db_setupvalue is debug.setupvalue.
func db_setupvalue(L *State) int {
	LuaL_CheckAny(L, 3)
	return auxupvalue(L, 0)
}

// checkupval checks an upvalue index and returns its id.
func checkupval(L *State, argf, argnup int, pnup *int) unsafe.Pointer {
	nup := int(LuaL_CheckInteger(L, argnup))
	LuaL_CheckType(L, argf, LUA_TFUNCTION)
	id := UpvalueID(L, argf, nup)
	if pnup != nil {
		LuaL_ArgCheck(L, id != nil, argnup, bytePtrFromString("invalid upvalue index"))
		*pnup = nup
	}
	return id
}

// db_upvalueid is debug.upvalueid.
func db_upvalueid(L *State) int {
	id := checkupval(L, 1, 2, nil)
	if id != nil {
		PushLightUserdata(L, id)
	} else {
		LuaL_PushFail(L)
	}
	return 1
}

// db_upvaluejoin is debug.upvaluejoin.
func db_upvaluejoin(L *State) int {
	var n1, n2 int
	checkupval(L, 1, 2, &n1)
	checkupval(L, 3, 4, &n2)
	LuaL_ArgCheck(L, IsCFunction(L, 1) == 0, 1, bytePtrFromString("Lua function expected"))
	LuaL_ArgCheck(L, IsCFunction(L, 3) == 0, 3, bytePtrFromString("Lua function expected"))
	UpvalueJoin(L, 1, n1, 3, n2)
	return 0
}

var hookNames = []string{"call", "return", "line", "count", "tail call"}

// hookf is the hook function for debug.sethook.
func hookf(L *State, ar *Debug) {
	GetField(L, LUA_REGISTRYINDEX, bytePtrFromString(HOOKKEY))
	PushThread(L)
	if RawGet(L, -2) == LUA_TFUNCTION {
		PushString(L, bytePtrFromString(hookNames[ar.Event]))
		if ar.Currentline >= 0 {
			PushInteger(L, Integer(ar.Currentline))
		} else {
			PushNil(L)
		}
		lua_assert(GetInfo(L, "lS", ar) != 0)
		Call(L, 2, 0)
	}
}

// makemask converts a string mask to a bit mask.
func makemask(smask *byte, count int) int {
	mask := 0
	if strchrGo(smask, 'c') != nil {
		mask |= LUA_MASKCALL
	}
	if strchrGo(smask, 'r') != nil {
		mask |= LUA_MASKRET
	}
	if strchrGo(smask, 'l') != nil {
		mask |= LUA_MASKLINE
	}
	if count > 0 {
		mask |= LUA_MASKCOUNT
	}
	return mask
}

// unmakemask converts a bit mask to a string mask.
func unmakemask(mask int, smask *byte) *byte {
	i := 0
	if mask&LUA_MASKCALL != 0 {
		setByteAt(smask, i, 'c')
		i++
	}
	if mask&LUA_MASKRET != 0 {
		setByteAt(smask, i, 'r')
		i++
	}
	if mask&LUA_MASKLINE != 0 {
		setByteAt(smask, i, 'l')
		i++
	}
	setByteAt(smask, i, 0)
	return smask
}

// db_sethook is debug.sethook.
func db_sethook(L *State) int {
	var mask, count int
	var func_ Hook
	var arg int
	L1 := getthread(L, &arg)
	if IsNoneOrNil(L, arg+1) {
		SetTop(L, arg+1)
		func_ = nil
		mask = 0
		count = 0
	} else {
		smask := LuaL_CheckString(L, arg+2)
		LuaL_CheckType(L, arg+1, LUA_TFUNCTION)
		count = int(LuaL_OptInteger(L, arg+3, 0))
		func_ = hookf
		mask = makemask(smask, count)
	}
	if LuaL_GetSubTable(L, LUA_REGISTRYINDEX, bytePtrFromString(HOOKKEY)) == 0 {
		PushString(L, bytePtrFromString("k"))
		SetField(L, -2, bytePtrFromString("__mode"))
		PushValue(L, -1)
		SetMetatable(L, -2)
	}
	checkstack(L, L1, 1)
	PushThread(L1)
	XMove(L1, L, 1)
	PushValue(L, arg+1)
	RawSet(L, -3)
	SetHook(L1, func_, mask, count)
	return 0
}

// db_gethook is debug.gethook.
func db_gethook(L *State) int {
	var arg int
	L1 := getthread(L, &arg)
	var buff [5]byte
	mask := GetHookMask(L1)
	hook := GetHook(L1)
	if hook == nil {
		LuaL_PushFail(L)
		return 1
	} else if reflect.ValueOf(hook).Pointer() != reflect.ValueOf(Hook(hookf)).Pointer() {
		PushString(L, bytePtrFromString("external hook"))
	} else {
		GetField(L, LUA_REGISTRYINDEX, bytePtrFromString(HOOKKEY))
		checkstack(L, L1, 1)
		PushThread(L1)
		XMove(L1, L, 1)
		RawGet(L, -2)
		Remove(L, -2)
	}
	PushString(L, unmakemask(mask, &buff[0]))
	PushInteger(L, Integer(GetHookCount(L1)))
	return 3
}

// db_debug is debug.debug.
func db_debug(L *State) int {
	for {
		var buffer [250]byte
		luaWritestringerror("%s", "lua_debug> ")
		// Go port: no interactive stdin loop; read a line if available.
		n, _ := osStdinRead(buffer[:])
		if n == 0 || string(buffer[:n]) == "cont\n" {
			return 0
		}
		if LuaL_LoadBufferX(L, &buffer[0], uint64(n), bytePtrFromString("=(debug command)"), bytePtrFromString("t")) != LUA_OK ||
			PCall(L, 0, 0, 0) != LUA_OK {
			luaWritestringerror("%s\n", goString(LuaL_TolString(L, -1, nil)))
		}
		SetTop(L, 0)
	}
}

// db_traceback is debug.traceback.
func db_traceback(L *State) int {
	var arg int
	L1 := getthread(L, &arg)
	msg := ToLString(L, arg+1, nil)
	if msg == nil && !IsNoneOrNil(L, arg+1) {
		PushValue(L, arg+1)
	} else {
		var level int
		if L == L1 {
			level = int(LuaL_OptInteger(L, arg+2, 1))
		} else {
			level = int(LuaL_OptInteger(L, arg+2, 0))
		}
		LuaL_Traceback(L, L1, msg, level)
	}
	return 1
}

var dbLib = []LuaL_Reg{
	{"debug", db_debug},
	{"getuservalue", db_getuservalue},
	{"gethook", db_gethook},
	{"getinfo", db_getinfo},
	{"getlocal", db_getlocal},
	{"getregistry", db_getregistry},
	{"getmetatable", db_getmetatable},
	{"getupvalue", db_getupvalue},
	{"upvaluejoin", db_upvaluejoin},
	{"upvalueid", db_upvalueid},
	{"setuservalue", db_setuservalue},
	{"sethook", db_sethook},
	{"setlocal", db_setlocal},
	{"setmetatable", db_setmetatable},
	{"setupvalue", db_setupvalue},
	{"traceback", db_traceback},
	{"", nil},
}

// luaopen_debug opens the debug library.
func luaopen_debug(L *State) int {
	LuaL_NewLib(L, dbLib)
	return 1
}
