// LuaPort: resources/lua-5.5.1/src/lcorolib.c
//
// 1:1 port of the Lua 5.5.1 coroutine library: create, resume, running,
// status, wrap, yield, isyieldable, close.
//
// See PORTING.md for the porting plan and conventions.

package lua

// getco gets the coroutine at index 1.
func getco(L *State) *State {
	co := ToThread(L, 1)
	LuaL_ArgExpected(L, co != nil, 1, bytePtrFromString("thread"))
	return co
}

// auxresume resumes a coroutine, returning number of results or -1 for error.
func auxresume(L, co *State, narg int) int {
	var status, nres int
	if CheckStack(co, narg) == 0 {
		PushString(L, bytePtrFromString("too many arguments to resume"))
		return -1
	}
	XMove(L, co, narg)
	status = Resume(co, L, narg, &nres)
	if status == LUA_OK || status == LUA_YIELD {
		if CheckStack(L, nres+1) == 0 {
			Pop(co, nres)
			PushString(L, bytePtrFromString("too many results to resume"))
			return -1
		}
		XMove(co, L, nres)
		return nres
	}
	XMove(co, L, 1)
	return -1
}

// luaB_coresume is coroutine.resume.
func luaB_coresume(L *State) int {
	co := getco(L)
	r := auxresume(L, co, GetTop(L)-1)
	if r < 0 {
		PushBoolean(L, 0)
		Insert(L, -2)
		return 2
	}
	PushBoolean(L, 1)
	Insert(L, -(r + 1))
	return r + 1
}

// luaB_auxwrap is the iterator for coroutine.wrap.
func luaB_auxwrap(L *State) int {
	co := ToThread(L, luaUpvalueIndex(1))
		r := auxresume(L, co, GetTop(L))
	if r < 0 {
		stat := Status(co)
		if stat != LUA_OK && stat != LUA_YIELD {
			stat = co.Closethread(L)
			XMove(co, L, 1)
		}
		if stat != LUA_ERRMEM && Type(L, -1) == LUA_TSTRING {
			LuaL_Where(L, 1)
			Insert(L, -2)
			Concat(L, 2)
		}
		return Error(L)
	}
	return r
}

// luaB_cocreate is coroutine.create.
func luaB_cocreate(L *State) int {
	LuaL_CheckType(L, 1, LUA_TFUNCTION)
	NL := L.Newthread()
	PushValue(L, 1)
	XMove(L, NL, 1)
	return 1
}

// luaB_cowrap is coroutine.wrap.
func luaB_cowrap(L *State) int {
	luaB_cocreate(L)
	PushCClosure(L, luaB_auxwrap, 1)
	return 1
}

// luaB_yield is coroutine.yield.
func luaB_yield(L *State) int {
	return Yield(L, GetTop(L), 0, nil)
}

// Coroutine status codes.
const (
	COS_RUN   = 0
	COS_DEAD  = 1
	COS_YIELD = 2
	COS_NORM  = 3
)

var statNames = []string{"running", "dead", "suspended", "normal"}

// auxstatus returns the status of a coroutine.
func auxstatus(L, co *State) int {
	if L == co {
		return COS_RUN
	}
	switch Status(co) {
	case LUA_YIELD:
		return COS_YIELD
	case LUA_OK:
		var ar Debug
		if GetStack(co, 0, &ar) != 0 {
			return COS_NORM
		}
		if GetTop(co) == 0 {
			return COS_DEAD
		}
		return COS_YIELD
	default:
		return COS_DEAD
	}
}

// luaB_costatus is coroutine.status.
func luaB_costatus(L *State) int {
	co := getco(L)
	PushString(L, bytePtrFromString(statNames[auxstatus(L, co)]))
	return 1
}

// getoptco returns the coroutine at index 1 or the current thread.
func getoptco(L *State) *State {
	if IsNone(L, 1) {
		return L
	}
	return getco(L)
}

// luaB_yieldable is coroutine.isyieldable.
func luaB_yieldable(L *State) int {
	co := getoptco(L)
	PushBoolean(L, IsYieldable(co))
	return 1
}

// luaB_corunning is coroutine.running.
func luaB_corunning(L *State) int {
	ismain := PushThread(L)
	PushBoolean(L, ismain)
	return 2
}

// luaB_close is coroutine.close.
func luaB_close(L *State) int {
	co := getoptco(L)
	status := auxstatus(L, co)
	switch status {
	case COS_DEAD, COS_YIELD:
		status = co.Closethread(L)
		if status == LUA_OK {
			PushBoolean(L, 1)
			return 1
		}
		PushBoolean(L, 0)
		XMove(co, L, 1)
		return 2
	case COS_NORM:
		return LuaL_Error(L, bytePtrFromString("cannot close a %s coroutine"), bytePtrFromString(statNames[status]))
	case COS_RUN:
		GetI(L, LUA_REGISTRYINDEX, LUA_RIDX_MAINTHREAD)
		if ToThread(L, -1) == co {
			return LuaL_Error(L, bytePtrFromString("cannot close main thread"))
		}
		co.Closethread(L) // close itself; does not return
	default:
		lua_assert(false)
		return 0
	}
	// unreachable in C (luaB_close falls through from COS_RUN to default)
	return 0
}

var coFuncs = []LuaL_Reg{
	{"create", luaB_cocreate},
	{"resume", luaB_coresume},
	{"running", luaB_corunning},
	{"status", luaB_costatus},
	{"wrap", luaB_cowrap},
	{"yield", luaB_yield},
	{"isyieldable", luaB_yieldable},
	{"close", luaB_close},
	{"", nil},
}

// luaopen_coroutine opens the coroutine library.
func luaopen_coroutine(L *State) int {
	LuaL_NewLib(L, coFuncs)
	return 1
}
