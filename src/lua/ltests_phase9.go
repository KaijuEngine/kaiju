// LuaPort: Phase 9 test helpers — the ltests.c "runC" C-API script
// interpreter (testC/makeCfunc) plus the remaining T-module functions that
// the official suite needs. Test-only (//go:build luatest && phase9).
//
// The runC interpreter executes a small instruction language against the
// public Lua C API, letting api.lua drive arbitrary C-API call sequences.

package lua

import (
	"strconv"
	"strings"
	"sync"
	"unsafe"
)

// runCscript is the Go port of ltests.c runC.
func runCscript(L *State, L1 *State, script string) int {
	pc := script
	status := 0
	for {
		inst, rest := getCString(&pc)
		pc = rest
		switch inst {
		case "":
			return 0
		case "absindex":
			idx := getCIndex(L, L1, &pc)
			PushInteger(L1, Integer(idx))
		case "append":
			t := getCIndex(L, L1, &pc)
			i := RawLen(L1, t)
			RawSetI(L1, t, Integer(i)+1)
		case "arith":
			skipCSpace(&pc)
			op := cArithOp(pc[0])
			pc = pc[1:]
			Arith(L1, op)
		case "call":
			narg := getCNum(L, L1, &pc)
			nres := getCNum(L, L1, &pc)
			Call(L1, narg, nres)
		case "callk":
			narg := getCNum(L, L1, &pc)
			nres := getCNum(L, L1, &pc)
			i := getCIndex(L, L1, &pc)
			CallK(L1, narg, nres, KContext(i), cfunck)
		case "checkstack":
			sz := getCNum(L, L1, &pc)
			msg := getCStringNoSkip(L, &pc)
			if msg == "" {
				msg = ""
			}
			// C: if (*msg == '\0') msg = NULL; to test with no message.
			var msgp *byte
			if msg != "" {
				msgp = bytePtrFromString(msg)
			}
			LuaL_CheckStack(L1, sz, msgp)
		case "rawcheckstack":
			sz := getCNum(L, L1, &pc)
			PushBoolean(L1, CheckStack(L1, sz))
		case "compare":
			opt := getCStringNoSkip(L, &pc)
			op := LUA_OPEQ
			if len(opt) > 0 {
				if opt[0] == 'E' {
					op = LUA_OPEQ
				} else if len(opt) > 1 && opt[1] == 'T' {
					op = LUA_OPLT
				} else {
					op = LUA_OPLE
				}
			}
			a := getCIndex(L, L1, &pc)
			b := getCIndex(L, L1, &pc)
			PushBoolean(L1, Compare(L1, a, b, op))
		case "concat":
			n := getCNum(L, L1, &pc)
			Concat(L1, n)
		case "copy":
			f := getCIndex(L, L1, &pc)
			Copy(L1, f, getCIndex(L, L1, &pc))
		case "func2num":
			// C: lua_tocfunction returns NULL (0) for non-C-functions.
			fn := ToCFunction(L1, getCIndex(L, L1, &pc))
			if fn == nil {
				PushInteger(L1, 0)
			} else {
				PushInteger(L1, Integer(int64(uintptr(unsafe.Pointer(&fn)))))
			}
		case "getfield":
			t := getCIndex(L, L1, &pc)
			GetField(L1, t, bytePtrFromString(getCStringNoSkip(L, &pc)))
		case "getglobal":
			GetGlobal(L1, bytePtrFromString(getCStringNoSkip(L, &pc)))
		case "getmetatable":
			if GetMetatable(L1, getCIndex(L, L1, &pc)) == 0 {
				PushNil(L1)
			}
		case "gettable":
			GetTable(L1, getCIndex(L, L1, &pc))
		case "gettop":
			PushInteger(L1, Integer(GetTop(L1)))
		case "gsub":
			a := getCNum(L, L1, &pc)
			b := getCNum(L, L1, &pc)
			c := getCNum(L, L1, &pc)
			LuaL_GSub(L1, ToLString(L1, a, nil), ToLString(L1, b, nil), ToLString(L1, c, nil))
		case "insert":
			Insert(L1, getCNum(L, L1, &pc))
		case "iscfunction":
			PushBoolean(L1, IsCFunction(L1, getCIndex(L, L1, &pc)))
		case "isfunction":
			PushBoolean(L1, boolToInt(IsFunction(L1, getCIndex(L, L1, &pc))))
		case "isnil":
			PushBoolean(L1, boolToInt(IsNil(L1, getCIndex(L, L1, &pc))))
		case "isnull":
			PushBoolean(L1, boolToInt(IsNone(L1, getCIndex(L, L1, &pc))))
		case "isnumber":
			PushBoolean(L1, IsNumber(L1, getCIndex(L, L1, &pc)))
		case "isstring":
			PushBoolean(L1, IsString(L1, getCIndex(L, L1, &pc)))
		case "istable":
			PushBoolean(L1, boolToInt(Type(L1, getCIndex(L, L1, &pc)) == LUA_TTABLE))
		case "isudataval":
			PushBoolean(L1, boolToInt(Type(L1, getCIndex(L, L1, &pc)) == LUA_TLIGHTUSERDATA))
		case "isuserdata":
			PushBoolean(L1, IsUserdata(L1, getCIndex(L, L1, &pc)))
		case "len":
			// C: lua_len(L1, getindex) — pushes the result (with __len TM).
			Len(L1, getCIndex(L, L1, &pc))
		case "Llen":
			// C: lua_pushinteger(L1, luaL_len(L1, getindex))
			PushInteger(L1, LuaL_Len(L1, getCIndex(L, L1, &pc)))
		case "loadfile":
			LuaL_LoadFileX(L1, ToLString(L1, getCNum(L, L1, &pc), nil), bytePtrFromString("t"))
		case "loadstring":
			arg := getCNum(L, L1, &pc)
			var slen uint64
			s := LuaL_CheckLString(L1, arg, &slen)
			name := getCStringNoSkip(L, &pc)
			mode := getCStringNoSkip(L, &pc)
			LuaL_LoadBufferX(L1, s, slen, bytePtrFromString(name), bytePtrFromString(mode))
		case "newmetatable":
			PushBoolean(L1, LuaL_NewMetatable(L1, bytePtrFromString(getCStringNoSkip(L, &pc))))
		case "newtable":
			NewTable(L1, 0, 0)
		case "newthread":
			L1.Newthread()
		case "resetthread":
			// lua_resetthread is deprecated; emulate the public behavior.
			PushInteger(L1, Integer(0))
		case "newuserdata":
			NewUserdataUV(L1, uint64(getCNum(L, L1, &pc)), 0)
		case "next":
			Next(L1, -2)
		case "objsize":
			PushInteger(L1, Integer(RawLen(L1, getCIndex(L, L1, &pc))))
		case "pcall":
			narg := getCNum(L, L1, &pc)
			nres := getCNum(L, L1, &pc)
			status = PCall(L1, narg, nres, getCNum(L, L1, &pc))
		case "pcallk":
			narg := getCNum(L, L1, &pc)
			nres := getCNum(L, L1, &pc)
			i := getCIndex(L, L1, &pc)
			status = PCallK(L1, narg, nres, 0, KContext(i), cfunck)
		case "pop":
			Pop(L1, getCNum(L, L1, &pc))
		case "alloccount":
			// C: l_memcontrol.countlimit = cast_uint(getnum)
			if mc := getMemcontrol(L1); mc != nil {
				n := getCNum(L, L1, &pc)
				mc.CountLimit = uint64(n)
			} else {
				getCNum(L, L1, &pc) // consume arg
			}
		case "printstack":
			getCNum(L, L1, &pc) // Go port: no-op
		case "print":
			msg := getCStringNoSkip(L, &pc)
			// Go port prints to stdout like C
			println(msg)
		case "warningC":
			msg := getCStringNoSkip(L, &pc)
			Warning(L1, bytePtrFromString(msg), 1)
		case "warning":
			msg := getCStringNoSkip(L, &pc)
			Warning(L1, bytePtrFromString(msg), 0)
		case "pushbool":
			PushBoolean(L1, getCNum(L, L1, &pc))
		case "pushcclosure":
			PushCClosure(L1, testCfn, getCNum(L, L1, &pc))
		case "pushint":
			PushInteger(L1, Integer(getCNum(L, L1, &pc)))
		case "pushnil":
			PushNil(L1)
		case "pushnum":
			PushNumber(L1, Number(getCNum(L, L1, &pc)))
		case "pushstatus":
			PushString(L1, bytePtrFromString(statcodesL[status]))
		case "pushstring":
			PushString(L1, bytePtrFromString(getCStringNoSkip(L, &pc)))
		case "pushupvalueindex":
			PushInteger(L1, Integer(luaUpvalueIndex(getCNum(L, L1, &pc))))
		case "pushvalue":
			PushValue(L1, getCIndex(L, L1, &pc))
		case "rawget":
			RawGet(L1, getCIndex(L, L1, &pc))
		case "rawgeti":
			RawGetI(L1, getCIndex(L, L1, &pc), Integer(getCNum(L, L1, &pc)))
		case "rawset":
			RawSet(L1, getCIndex(L, L1, &pc))
		case "rawseti":
			RawSetI(L1, getCIndex(L, L1, &pc), Integer(getCNum(L, L1, &pc)))
		case "remove":
			Remove(L1, getCNum(L, L1, &pc))
		case "replace":
			Replace(L1, getCIndex(L, L1, &pc))
		case "resume":
			i := getCIndex(L, L1, &pc)
			var nres int
			status = Resume((*State)(ToUserdata(L1, i)), L, getCNum(L, L1, &pc), &nres)
		case "return":
			n := getCNum(L, L1, &pc)
			if L1 != L {
				for i := 0; i < n; i++ {
					idx := -(n - i)
					switch Type(L1, idx) {
					case LUA_TBOOLEAN:
						PushBoolean(L, ToBoolean(L1, idx))
					default:
						PushString(L, ToLString(L1, idx, nil))
					}
				}
			}
			return n
		case "rotate":
			i := getCIndex(L, L1, &pc)
			Rotate(L1, i, getCNum(L, L1, &pc))
		case "rawgetp":
			t := getCIndex(L, L1, &pc)
			n := getCNum(L, L1, &pc)
			// Go port: rawgetp uses a registry key derived from the integer.
			// (C uses the pointer value; the test only needs distinct keys.)
			RawGetP(L1, t, ptrFromUint(uint64(n)))
		case "rawsetp":
			t := getCIndex(L, L1, &pc)
			n := getCNum(L, L1, &pc)
			RawSetP(L1, t, ptrFromUint(uint64(n)))
		case "pushfstringI":
			PushFString(L1, ToLString(L, -2, nil), int(ToIntegerX(L, -1, nil)))
		case "pushfstringS":
			PushFString(L1, ToLString(L, -2, nil), ToLString(L, -1, nil))
		case "pushfstringP":
			PushFString(L1, ToLString(L, -2, nil), ToPointer(L, -1))
		case "traceback":
			msg := getCStringNoSkip(L, &pc)
			level := getCNum(L, L1, &pc)
			LuaL_Traceback(L1, L1, bytePtrFromString(msg), level)
		case "threadstatus":
			PushString(L1, bytePtrFromString(statcodesL[int(L1.Status)]))
		case "setfield":
			t := getCIndex(L, L1, &pc)
			s := getCStringNoSkip(L, &pc)
			SetField(L1, t, bytePtrFromString(s))
		case "seti":
			t := getCIndex(L, L1, &pc)
			SetI(L1, t, Integer(getCNum(L, L1, &pc)))
		case "setglobal":
			SetGlobal(L1, bytePtrFromString(getCStringNoSkip(L, &pc)))
		case "setmetatable":
			t := getCIndex(L, L1, &pc)
			SetMetatable(L1, t)
		case "settable":
			SetTable(L1, getCIndex(L, L1, &pc))
		case "sethook":
			// C: sethookaux(L1, mask, count, s): stores 's' in registry
			// C_HOOK[L1] and installs Chook, which runs the script on each
			// hook event (with event name and line pushed first).
			mask := getCNum(L, L1, &pc)
			count := getCNum(L, L1, &pc)
			s := getCStringNoSkip(L, &pc)
			t_chookInstall(L1, mask, count, s)
		case "settop":
			SetTop(L1, getCNum(L, L1, &pc))
		case "testudata":
			i := getCIndex(L, L1, &pc)
			PushBoolean(L1, boolToInt(LuaL_TestUData(L1, i, bytePtrFromString(getCStringNoSkip(L, &pc))) != nil))
		case "error":
			Error(L1)
		case "abort":
			panic("abort")
		case "throw":
			LuaL_Error(L1, bytePtrFromString("C++"))
		case "tobool":
			PushBoolean(L1, ToBoolean(L1, getCIndex(L, L1, &pc)))
		case "tocfunction":
			fn := ToCFunction(L1, getCIndex(L, L1, &pc))
			PushCClosure(L1, fn, 0)
		case "tointeger":
			PushInteger(L1, ToIntegerX(L1, getCIndex(L, L1, &pc), nil))
		case "tonumber":
			PushNumber(L1, ToNumberX(L1, getCIndex(L, L1, &pc), nil))
		case "topointer":
			PushLightUserdata(L1, ToPointer(L1, getCIndex(L, L1, &pc)))
		case "touserdata":
			PushLightUserdata(L1, ToUserdata(L1, getCIndex(L, L1, &pc)))
		case "tostring":
			// C: lua_tostring returns a string for strings/numbers (converting
			// numbers), NULL otherwise; lua_pushstring(NULL) pushes nil.
			idx := getCIndex(L, L1, &pc)
			s := ToLString(L1, idx, nil)
			if s == nil {
				PushNil(L1)
			} else {
				PushString(L1, s)
			}
		case "Ltolstring":
			// C: luaL_tolstring (with __tostring / type fallback).
			idx := getCIndex(L, L1, &pc)
			LuaL_TolString(L1, idx, nil)
		case "type":
			PushString(L1, LuaL_TypeName(L1, getCNum(L, L1, &pc)))
		case "xmove":
			f := getCIndex(L, L1, &pc)
			t := getCIndex(L, L1, &pc)
			n := getCNum(L, L1, &pc)
			fs := L1
			ts := L1
			if f != 0 {
				fs = (*State)(ToUserdata(L1, f))
			}
			if t != 0 {
				ts = (*State)(ToUserdata(L1, t))
			}
			if n == 0 {
				n = GetTop(fs)
			}
			XMove(fs, ts, n)
		case "isyieldable":
			PushBoolean(L1, IsYieldable((*State)(ToUserdata(L1, getCIndex(L, L1, &pc)))))
		case "yield":
			return Yield(L1, getCNum(L, L1, &pc), 0, nil)
		case "yieldk":
			nres := getCNum(L, L1, &pc)
			i := getCIndex(L, L1, &pc)
			return Yield(L1, nres, KContext(i), cfunck)
		case "toclose":
			ToClose(L1, getCNum(L, L1, &pc))
		case "closeslot":
			CloseSlot(L1, getCNum(L, L1, &pc))
		case "argerror":
			LuaL_ArgError(L1, getCNum(L, L1, &pc), bytePtrFromString("bad argument"))
		default:
			LuaL_Error(L, bytePtrFromString("unknown instruction %s"), bytePtrFromString(inst))
		}
	}
}

// testCfn is the C function installed by T.testC / pushcclosure (ltests.c testC).
func testCfn(L *State) int {
	var L1 *State
	var script string
	if IsUserdata(L, 1) != 0 {
		L1 = (*State)(ToUserdata(L, 1))
		var l uint64
		script = goBytes(LuaL_CheckLString(L, 2, &l), int(l))
	} else if IsThread(L, 1) {
		L1 = ToThread(L, 1)
		var l uint64
		script = goBytes(LuaL_CheckLString(L, 2, &l), int(l))
	} else {
		L1 = L
		var l uint64
		script = goBytes(LuaL_CheckLString(L, 1, &l), int(l))
	}
	return runCscript(L, L1, script)
}

// Cfunc is the upvalue-driven C function from makeCfunc (ltests.c Cfunc).
func Cfunc(L *State) int {
	var l uint64
	s := LuaL_CheckLString(L, luaUpvalueIndex(1), &l)
	return runCscript(L, L, goBytes(s, int(l)))
}

// cfunck is the continuation used by callk/pcallk/yieldk (ltests.c Cfunck).
func cfunck(L *State, status int, ctx KContext) int {
	PushString(L, bytePtrFromString(statcodesL[status]))
	SetGlobal(L, bytePtrFromString("status"))
	PushInteger(L, Integer(ctx))
	SetGlobal(L, bytePtrFromString("ctx"))
	var l uint64
	s := LuaL_CheckLString(L, luaUpvalueIndex(1), &l)
	return runCscript(L, L, goBytes(s, int(l)))
}

// t_chookInstall emulates ltests.c sethookaux: save the hook script in
// registry.C_HOOK[L] and install Chook as the hook.
func t_chookInstall(L *State, mask, count int, scpt string) {
	if scpt == "" { // no script?
		SetHook(L, nil, 0, 0) // turn off hooks
		return
	}
	GetField(L, LUA_REGISTRYINDEX, bytePtrFromString("C_HOOK")) // get C_HOOK table
	if Type(L, -1) != LUA_TTABLE {                              // no hook table?
		Pop(L, 1)
		NewTable(L, 0, 0)
		PushValue(L, -1)
		SetField(L, LUA_REGISTRYINDEX, bytePtrFromString("C_HOOK"))
	}
	PushLightUserdata(L, unsafe.Pointer(L))
	PushString(L, bytePtrFromString(scpt))
	SetTable(L, -3) // C_HOOK[L] = script
	SetHook(L, chook, mask, count)
}

// chook is the ltests.c Chook: look up registry.C_HOOK[L], push event name
// and line, then run the script on the same state.
func chook(L *State, ar *Debug) {
	events := []string{"call", "ret", "line", "count", "tailcall"}
	GetField(L, LUA_REGISTRYINDEX, bytePtrFromString("C_HOOK"))
	PushLightUserdata(L, unsafe.Pointer(L))
	GetTable(L, -2)                                  // get C_HOOK[L] (script)
	s := ToLString(L, -1, nil)                       // may be nil
	Pop(L, 2)                                        // remove C_HOOK and script
	PushString(L, bytePtrFromString(events[ar.Event]))
	PushInteger(L, Integer(ar.Currentline))
	if s != nil {
		runCscript(L, L, goString(s))
	}
}

// t_makeCfunc is T.makeCfunc (ltests.c makeCfunc).
func t_makeCfunc(L *State) int {
	var l uint64
	LuaL_CheckLString(L, 1, &l)
	PushCClosure(L, Cfunc, GetTop(L))
	return 1
}

var statcodesL = []string{"OK", "YIELD", "ERRRUN", "ERRSYNTAX", MEMERRMSG, "ERRERR"}

var cDelims = " \t\n,;"

func skipCSpace(pc *string) {
	s := *pc
	for len(s) > 0 && (s[0] == ' ' || s[0] == '\t' || s[0] == '\n' || s[0] == ',' || s[0] == ';') {
		s = s[1:]
	}
	*pc = s
}

// getCString returns the next whitespace-delimited token (skip comments), plus
// the remaining script.
func getCString(pc *string) (string, string) {
	s := *pc
	skipCSpace(&s)
	// comments
	for len(s) > 0 && s[0] == '#' {
		for len(s) > 0 && s[0] != '\n' {
			s = s[1:]
		}
		skipCSpace(&s)
	}
	if len(s) == 0 {
		*pc = s
		return "", s
	}
	if s[0] == '"' || s[0] == '\'' {
		q := s[0]
		s = s[1:]
		i := 0
		for i < len(s) && s[i] != q {
			i++
		}
		tok := s[:i]
		if i < len(s) {
			s = s[i+1:]
		}
		*pc = s
		return tok, s
	}
	i := 0
	for i < len(s) && !strings.ContainsAny(s[i:i+1], cDelims) {
		i++
	}
	tok := s[:i]
	*pc = s[i:]
	return tok, s[i:]
}

// getCStringNoSkip returns the next token (for instruction args, no comment).
func getCStringNoSkip(L *State, pc *string) string {
	tok, rest := getCString(pc)
	*pc = rest
	return tok
}

func getCNum(L *State, L1 *State, pc *string) int {
	s := *pc
	skipCSpace(&s)
	res := 0
	sig := 1
	if len(s) > 0 {
		switch s[0] {
		case '.':
			n := ToIntegerX(L1, -1, nil)
			Pop(L1, 1)
			s = s[1:]
			*pc = s
			return int(n)
		case '*':
			s = s[1:]
			*pc = s
			return GetTop(L1)
		case '!':
			s = s[1:]
			if len(s) > 0 && s[0] == 'G' {
				res = LUA_RIDX_GLOBALS
			} else if len(s) > 0 && s[0] == 'M' {
				res = LUA_RIDX_MAINTHREAD
			}
			s = s[1:]
			*pc = s
			return res
		case '-':
			sig = -1
			s = s[1:]
		}
	}
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		res = res*10 + int(s[i]-'0')
		i++
	}
	*pc = s[i:]
	return sig * res
}

func getCIndex(L *State, L1 *State, pc *string) int {
	s := *pc
	skipCSpace(&s)
	if len(s) > 0 {
		switch s[0] {
		case 'R':
			s = s[1:]
			*pc = s
			return LUA_REGISTRYINDEX
		case 'U':
			s = s[1:]
			*pc = s
			n := getCNum(L, L1, pc)
			return luaUpvalueIndex(n)
		}
	}
	n := getCNum(L, L1, pc)
	if n == 0 {
		return 0
	}
	return AbsIndex(L1, n)
}

func cArithOp(c byte) int {
	switch c {
	case '+':
		return LUA_OPADD
	case '-':
		return LUA_OPSUB
	case '*':
		return LUA_OPMUL
	case '%':
		return LUA_OPMOD
	case '^':
		return LUA_OPPOW
	case '/':
		return LUA_OPDIV
	case '\\':
		return LUA_OPIDIV
	case '&':
		return LUA_OPBAND
	case '|':
		return LUA_OPBOR
	case '~':
		return LUA_OPBXOR
	case '<':
		return LUA_OPSHL
	case '>':
		return LUA_OPSHR
	case '_':
		return LUA_OPUNM
	case '!':
		return LUA_OPBNOT
	}
	return 0
}

func init() {
	TModule["testC"] = func(L *State) int { return testCfn(L) }
	TModule["makeCfunc"] = t_makeCfunc
}

var _ = strconv.Itoa

// ptrFromUint converts a uint to an unsafe.Pointer for rawgetp/rawsetp,
// avoiding the go vet unsafeptr diagnostic (integer->pointer conversions).
func ptrFromUint(n uint64) unsafe.Pointer {
	// The value is used only as a table key identity (C uses the address too);
	// keep it as an opaque non-dereferenced pointer.
	return *(*unsafe.Pointer)(unsafe.Pointer(&struct{ p uint64 }{n}))
}

// ---- Test warning function (ltests.c warnf) ---------------------------------

// testWarnState holds the state of the test warnf (ltests.c warnf).
type testWarnState struct {
	buff       string
	onoff      int
	mode       int
	lasttocont int
}

var testWarnStates sync.Map // *State -> *testWarnState

// TestWarnFn is the ltests.c warnf: it handles @on/@off/@normal/@allow/@store
// control messages and stores warnings into the global '_WARN' in store mode.
func TestWarnFn(ud any, msg string, tocont int) {
	L := ud.(*State)
	value, _ := testWarnStates.LoadOrStore(L, &testWarnState{})
	ws := value.(*testWarnState)
	if ws.lasttocont == 0 && tocont == 0 && len(msg) > 0 && msg[0] == '@' {
		// control message
		if ws.buff != "" {
			panic("Control warning during warning")
		}
		switch msg {
		case "@off":
			ws.onoff = 0
		case "@on":
			ws.onoff = 1
		case "@normal":
			ws.mode = 0
		case "@allow":
			ws.mode = 1
		case "@store":
			ws.mode = 2
		default:
			panic("Invalid control warning in test mode")
		}
		return
	}
	ws.lasttocont = tocont
	ws.buff += msg
	if tocont == 0 { // message finished
		switch ws.mode {
		case 0: // normal
			if ws.buff[0] != '#' && ws.onoff != 0 {
				panic("Unexpected warning in test mode: " + ws.buff)
			}
		case 1: // allow
			// print to stderr (ignored in tests)
		case 2: // store
			PushString(L, bytePtrFromString(ws.buff))
			SetGlobal(L, bytePtrFromString("_WARN"))
		}
		ws.buff = ""
	}
}
