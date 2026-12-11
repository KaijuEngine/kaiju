// LuaPort: resources/lua-5.5.1/src/ldo.c (Part 2: calls, tail calls, yields)
//
// 1:1 port of the Lua 5.5.1 call machinery: precall/precallC/pretailcall,
// poscall, ccall, luaD_call/luaD_callnoyield, tryfuncTM, moveresults, and
// the continuation/yield/resume machinery (finishCcall, unroll, precover,
// resume, lua_resume, lua_yieldk).
//
// See PORTING.md for the porting plan and conventions.

package lua



// ---- tryfuncTM --------------------------------------------------------------

// tryfuncTM checks whether 'func' has a '__call' metafield; if so, puts it
// in the stack below 'func' so that luaD_precall can call it.
func tryfuncTM(L *State, func_ *StackValue, status uint32) uint32 {
	tm := luaT_gettmbyobj(L, s2v(func_), TM_CALL)
	if ttisnil(tm) { // no metamethod?
		luaG_callerror(L, s2v(func_))
	}
	for p := L.Top.P; p != func_; {
		setobjs2s(L, p, stackPrev(p)) // open space for metamethod
		p = stackPrev(p)
	}
	L.Top.P = stackAdvance(L.Top.P, 1)
	setobj2s(L, func_, tm) // metamethod is the new function to be called
	if status&MAX_CCMT == MAX_CCMT { // is counter full?
		luaG_runerror(L, "'__call' chain too long")
	}
	return status + (1 << CIST_CCMT) // increment counter
}

// ---- Result handling --------------------------------------------------------

// genmoveresults moves 'nres' results to 'res', completing to 'wanted'.
func genmoveresults(L *State, res *StackValue, nres int, wanted int) {
	firstresult := stackAdvance(L.Top.P, -nres)
	var i int
	if nres > wanted {
		nres = wanted
	}
	for i = 0; i < nres; i++ {
		setobjs2s(L, stackAdvance(res, i), stackAdvance(firstresult, i))
	}
	for ; i < wanted; i++ {
		setnilvalue2s(stackAdvance(res, i))
	}
	L.Top.P = stackAdvance(res, wanted)
}

// moveresults moves results to the proper place (typical cases separated).
func moveresults(L *State, res *StackValue, nres int, fwanted l_uint32) {
	switch fwanted {
	case 0 + 1: // no values needed
		L.Top.P = res
		return
	case 1 + 1: // one value needed
		if nres == 0 {
			setnilvalue2s(res)
		} else {
			setobjs2s(L, res, stackAdvance(L.Top.P, -nres))
		}
		L.Top.P = stackAdvance(res, 1)
		return
	case LUA_MULTRET + 1:
		genmoveresults(L, res, nres, nres)
	default: // two/more results and/or to-be-closed variables
		wanted := getNresults(fwanted)
		if fwanted&CIST_TBC != 0 { // to-be-closed variables?
			L.CI.U2.Nres = nres
			L.CI.Callstatus |= CIST_CLSRET
			res = luaF_close(L, res, CLOSEKTOP, 1)
			L.CI.Callstatus &^= CIST_CLSRET
			if L.Hookmask != 0 {
				savedres := savestack(L, res)
				luaD_rethook(L, L.CI, nres)
				res = restorestack(L, savedres)
			}
			if wanted == LUA_MULTRET {
				wanted = nres
			}
		}
		genmoveresults(L, res, nres, wanted)
	}
}

// luaD_poscall finishes a function call.
func luaD_poscall(L *State, ci *CallInfo, nres int) {
	fwanted := ci.Callstatus & (CIST_TBC | CIST_NRESULTS)
	if L.Hookmask != 0 && fwanted&CIST_TBC == 0 {
		luaD_rethook(L, ci, nres)
	}
	moveresults(L, ci.Func.P, nres, fwanted)
	lua_assert(ci.Callstatus&(CIST_HOOKED|CIST_YPCALL|CIST_FIN|CIST_CLSRET) == 0)
	L.CI = ci.Previous
}

// next_ci returns the next (or a new) CallInfo.
func next_ci(L *State) *CallInfo {
	if L.CI.Next != nil {
		return L.CI.Next
	}
	return luaE_extendCI(L, 1)
}

// prepCallInfo allocates and initializes a CallInfo structure.
func prepCallInfo(L *State, func_ *StackValue, status uint32, top *StackValue) *CallInfo {
	ci := L.CI
	ci = next_ci(L)
	L.CI = ci
	ci.Func.P = func_
	lua_assert(status&^uint32(CIST_NRESULTS|CIST_C|MAX_CCMT) == 0)
	ci.Callstatus = status
	ci.Top.P = top
	return ci
}

// precallC prepares and runs a C function call.
func precallC(L *State, func_ *StackValue, status uint32, f CFunction) int {
	var n int
	var ci *CallInfo
	func_ = checkstackp(L, LUA_MINSTACK, func_)
	ci = prepCallInfo(L, func_, status|CIST_C, stackAdvance(L.Top.P, LUA_MINSTACK))
	L.CI = ci
	lua_assert(stackDiff(ci.Top.P, L.Stack.P) <= stacksize(L))
	if L.Hookmask&LUA_MASKCALL != 0 {
		narg := stackDiff(L.Top.P, func_) - 1
		luaD_hook(L, LUA_HOOKCALL, -1, 1, narg)
	}
	lua_unlock(L)
	n = f(L)
	lua_lock(L)
	api_checknelems(L, n)
	luaD_poscall(L, ci, n)
	return n
}

// luaD_precall prepares a call to a function (C or Lua).
func luaD_precall(L *State, func_ *StackValue, nresults int) *CallInfo {
	status := uint32(nresults + 1)
	lua_assert(status <= MaxResults+1)
retry:
	switch ttypetag(s2v(func_)) {
	case LUA_VCCL:
		precallC(L, func_, status, clCvalue(s2v(func_)).F)
		return nil
	case LUA_VLCF:
		precallC(L, func_, status, fvalue(s2v(func_)))
		return nil
	case LUA_VLCL:
		var ci *CallInfo
		p := clLvalue(s2v(func_)).P
		narg := stackDiff(L.Top.P, func_) - 1
		nfixparams := int(p.Numparams)
		fsize := int(p.Maxstacksize)
		func_ = checkstackp(L, fsize, func_)
		ci = prepCallInfo(L, func_, status, stackAdvance(stackAdvance(func_, 1), fsize))
		L.CI = ci
		ci.U.L.Savedpc = p.Code
		for narg < nfixparams {
			setnilvalue2s(L.Top.P)
			L.Top.P = stackAdvance(L.Top.P, 1)
			narg++
		}
		lua_assert(stackDiff(ci.Top.P, L.Stack.P) <= stacksize(L))
		return ci
	default:
		func_ = checkstackp(L, 1, func_)
		status = tryfuncTM(L, func_, status)
		goto retry
	}
}

// luaD_pretailcall prepares a tail call.
func luaD_pretailcall(L *State, ci *CallInfo, func_ *StackValue, narg1 int, delta int) int {
	status := uint32(LUA_MULTRET + 1)
retry:
	switch ttypetag(s2v(func_)) {
	case LUA_VCCL:
		return precallC(L, func_, status, clCvalue(s2v(func_)).F)
	case LUA_VLCF:
		return precallC(L, func_, status, fvalue(s2v(func_)))
	case LUA_VLCL:
		p := clLvalue(s2v(func_)).P
		fsize := int(p.Maxstacksize)
		nfixparams := int(p.Numparams)
		var i int
		func_ = checkstackp(L, fsize-delta, func_)
		ci.Func.P = stackAdvance(ci.Func.P, -delta)
		for i = 0; i < narg1; i++ {
			setobjs2s(L, stackAdvance(ci.Func.P, i), stackAdvance(func_, i))
		}
		func_ = ci.Func.P
		for ; narg1 <= nfixparams; narg1++ {
			setnilvalue2s(stackAdvance(func_, narg1))
		}
		ci.Top.P = stackAdvance(stackAdvance(func_, 1), fsize)
		lua_assert(stackDiff(ci.Top.P, L.Stack.P) <= stacksize(L))
		ci.U.L.Savedpc = p.Code
		ci.Callstatus |= CIST_TAIL
		L.Top.P = stackAdvance(func_, narg1)
		return -1
	default:
		func_ = checkstackp(L, 1, func_)
		status = tryfuncTM(L, func_, status)
		narg1++
		goto retry
	}
}

// ---- ccall / luaD_call ------------------------------------------------------

// ccall calls a function (C or Lua) through C.
func ccall(L *State, func_ *StackValue, nResults int, inc l_uint32) {
	var ci *CallInfo
	L.NCcalls += inc
	if getCcalls(L) >= LUAI_MAXCCALLS {
		func_ = checkstackp(L, 0, func_)
		luaE_checkcstack(L)
	}
	ci = luaD_precall(L, func_, nResults)
	if ci != nil {
		ci.Callstatus |= CIST_FRESH
		luaV_execute(L, ci)
	}
	L.NCcalls -= inc
}

// luaD_call calls a function (external interface for ccall).
func luaD_call(L *State, func_ *StackValue, nResults int) {
	ccall(L, func_, nResults, 1)
}

// luaD_callnoyield calls a function without allowing yields.
func luaD_callnoyield(L *State, func_ *StackValue, nResults int) {
	ccall(L, func_, nResults, nyci)
}
