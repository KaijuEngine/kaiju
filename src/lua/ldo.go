// LuaPort: resources/lua-5.5.1/src/ldo.c (Part 1: error machinery + stack)
//
// 1:1 port of the Lua 5.5.1 error-recovery and stack-reallocation code.
//
// setjmp/longjmp becomes panic/recover:
//   - luaD_throw panics a *LuaError (status + state).
//   - luaD_rawrunprotected installs a lua_longjmp on L.ErrorJmp, wraps the
//     protected function in a defer/recover, and restores on return.
//   - lua_yieldk (Phase 7) will also unwind via panic(LUA_YIELD).
//
// See PORTING.md decision 3.

package lua

import "unsafe"

// ---- Error-recovery functions ----------------------------------------------

// luaD_seterrorobj sets the error object at 'oldtop'.
func luaD_seterrorobj(L *State, errcode TStatus, oldtop *StackValue) {
	if errcode == LUA_ERRMEM { // memory error?
		setsvalue2s(L, oldtop, G(L).Memerrmsg) // reuse preregistered msg.
	} else {
		lua_assert(errorstatus(errcode)) // must be a real error
		lua_assert(!ttisnil(s2v(stackPrev(L.Top.P)))) // with a non-nil object
		setobjs2s(L, oldtop, stackPrev(L.Top.P))      // move it to 'oldtop'
	}
	L.Top.P = stackAdvance(oldtop, 1) // top goes back to old top plus error object
}

// luaD_throw throws a Lua error (panic carrying status + state).
func luaD_throw(L *State, errcode TStatus) {
	if L.ErrorJmp != nil { // thread has an error handler?
		L.ErrorJmp.Status = errcode // set status
		panic(&LuaError{Status: errcode, L: L})
	}
	// Thread has no error handler: propagate to main thread or panic.
	g := G(L)
	mainth := mainthread(g)
	errcode = luaE_resetthread(L, errcode) // close all upvalues
	L.Status = errcode
	if mainth.ErrorJmp != nil { // main thread has a handler?
		setobjs2s(L, mainth.Top.P, stackPrev(L.Top.P)) // copy error object
		mainth.Top.P = stackAdvance(mainth.Top.P, 1)
		luaD_throw(mainth, errcode) // re-throw in main thread
	}
	// no handler at all; panic (abort in C)
	if g.Panic != nil { // panic function?
		g.Panic(L) // last chance (usually does not return)
	}
	panic(&LuaError{Status: errcode, L: L})
}

// luaD_throwbaselevel throws after unrolling error entries to the base.
func luaD_throwbaselevel(L *State, errcode TStatus) {
	if L.ErrorJmp != nil {
		for L.ErrorJmp.Previous != nil {
			L.ErrorJmp = L.ErrorJmp.Previous
		}
	}
	luaD_throw(L, errcode)
}

// protectedRunner executes f(L, ud), catching LuaError panics.
type protectedRunner struct {
	L *State
}

// luaD_rawrunprotected calls f protected, catching errors.
//
// The restore and recover paths are deferred calls with arguments rather
// than capturing closures: a closure capturing lj would itself escape to
// the heap on every protected call (lj escapes into L.ErrorJmp), while
// deferred calls with arguments stay in open-coded stack defer records.
//
// The lua_longjmp comes from L.jmpScratch, one slot per nesting depth, so
// nested protected calls (finalizers, require, first-push wrapper builds)
// never reuse state an outer call still has installed; deeper than the
// array falls back to a fresh allocation. The depth counter is safe because
// a State's protected calls are strictly nested (LIFO) on one goroutine —
// concurrent entry into the same State would corrupt the Lua stack long
// before this counter (same assumption the rest of the port makes).
func luaD_rawrunprotected[T any](L *State, f func(*State, T), ud T) TStatus {
	oldnCcalls := L.NCcalls
	var lj *lua_longjmp
	depth := 0
	if L.jmpDepth < len(L.jmpScratch) {
		depth = L.jmpDepth
		lj = &L.jmpScratch[depth]
		*lj = lua_longjmp{Status: LUA_OK, Previous: L.ErrorJmp}
	} else {
		lj = &lua_longjmp{Status: LUA_OK, Previous: L.ErrorJmp}
	}
	L.jmpDepth++
	L.ErrorJmp = lj
	// Deferred LIFO order matters: recoverLuaPanic runs first (it sets
	// lj.Status), then restoreRawRunProtected puts the previous handler
	// back. restoreRawRunProtected still runs when recoverLuaPanic
	// re-panics a non-Lua panic, because deferred calls execute during
	// unwinding. The recover stays inside an immediately-invoked closure
	// so a recovered panic still falls through to `return lj.Status`
	// (a recover in a deferred call of the outer function would return
	// the zero status instead). That closure is invoked directly and
	// captures nothing that escapes, so it stays off the heap.
	defer restoreRawRunProtected(L, lj, oldnCcalls, depth)
	func() {
		defer recoverLuaPanic(L, lj)
		f(L, ud)
	}()
	return lj.Status
}

// restoreRawRunProtected restores the error-handler chain, the depth slot,
// and the C-call count saved by luaD_rawrunprotected.
func restoreRawRunProtected(L *State, lj *lua_longjmp, oldnCcalls l_uint32, depth int) {
	L.jmpDepth = depth
	L.ErrorJmp = lj.Previous
	L.NCcalls = oldnCcalls
}

// recoverLuaPanic is deferred inside luaD_rawrunprotected: a luaD_throw
// panic carries a *LuaError whose status is copied into lj (the installed
// lua_longjmp). luaD_throw normally stores the status in lj itself before
// panicking, but luaD_throwbaselevel rewinds L.ErrorJmp to the base entry
// first, so the status must come from the error. Non-Lua panics are
// re-panicked unchanged.
func recoverLuaPanic(L *State, lj *lua_longjmp) {
	if r := recover(); r != nil {
		le, ok := r.(*LuaError)
		if !ok || le.L != L {
			panic(r) // non-Lua panic: re-panic
		}
		lj.Status = le.Status
	}
}

// luaD_rawrunprotectedCallS is the concrete-typed fast path of
// luaD_rawrunprotected for PCallK's protected call, with f_call inlined.
// The concrete parameter type lets escape analysis prove the per-call CallS
// stays on the stack: through the generic boundary the compiler must assume
// an indirect f retains ud, which heap-allocated `var c CallS` on every
// protected call (measured 1 obj/tick; LUA_GARBAGE_HANDOFF.md section 9).
// The body mirrors luaD_rawrunprotected exactly.
func luaD_rawrunprotectedCallS(L *State, c *CallS) TStatus {
	oldnCcalls := L.NCcalls
	var lj *lua_longjmp
	depth := 0
	if L.jmpDepth < len(L.jmpScratch) {
		depth = L.jmpDepth
		lj = &L.jmpScratch[depth]
		*lj = lua_longjmp{Status: LUA_OK, Previous: L.ErrorJmp}
	} else {
		lj = &lua_longjmp{Status: LUA_OK, Previous: L.ErrorJmp}
	}
	L.jmpDepth++
	L.ErrorJmp = lj
	defer restoreRawRunProtected(L, lj, oldnCcalls, depth)
	func() {
		defer recoverLuaPanic(L, lj)
		luaD_callnoyield(L, c.Func, c.Nresults)
	}()
	return lj.Status
}

// luaD_pcallCallS is the concrete-typed fast path of luaD_pcall for PCallK
// (see luaD_rawrunprotectedCallS).
func luaD_pcallCallS(L *State, c *CallS, oldtop int64, ef int) TStatus {
	old_ci := L.CI
	old_allowhooks := L.Allowhook
	old_errfunc := L.Errfunc
	L.Errfunc = int64(ef)
	status := luaD_rawrunprotectedCallS(L, c)
	if status != LUA_OK {
		L.CI = old_ci
		L.Allowhook = old_allowhooks
		status = luaD_closeprotected(L, oldtop, status)
		luaD_seterrorobj(L, status, restorestack(L, oldtop))
		luaD_shrinkstack(L)
	}
	L.Errfunc = old_errfunc
	return status
}

// ---- Stack reallocation ----------------------------------------------------

// STACKERRSPACE is some stack space for error handling.
const STACKERRSPACE = 200

// MAXSTACK_BYSIZET is the max stack size that respects size_t.
const MAXSTACK_BYSIZET = (^uintptr(0) / uintptr(unsafe.Sizeof(StackValue{}))) - STACKERRSPACE

// MAXSTACK is the minimum between LUAI_MAXSTACK and MAXSTACK_BYSIZET.
func maxstack() int {
	m := LUAI_MAXSTACK
	if uint64(m) > uint64(MAXSTACK_BYSIZET) {
		return int(MAXSTACK_BYSIZET)
	}
	return m
}

// ERRORSTACKSIZE is the stack size with extra space for error handling.
func errorStackSize() int { return maxstack() + STACKERRSPACE }

// luaD_errerr raises a stack error while running the message handler.
func luaD_errerr(L *State) {
	msg := luaS_newliteral(L, "error in error handling")
	setsvalue2s(L, L.Top.P, msg)
	L.Top.P = stackAdvance(L.Top.P, 1) // assume EXTRA_STACK
	luaD_throw(L, LUA_ERRERR)
}

// luaD_checkminstack checks whether stacks have enough space.
func luaD_checkminstack(L *State) int {
	if getCcalls(L) >= LUAI_MAXCCALLS-2 {
		return 0
	}
	if L.CI.Next == nil && luaE_extendCI(L, 0) == nil {
		return 0
	}
	if L.CI.Next.Next == nil && luaE_extendCI(L, 0) == nil {
		return 0
	}
	if stackDiff(L.StackLast.P, L.Top.P) >= BASIC_STACK_SIZE {
		return 1
	}
	return luaD_growstack(L, BASIC_STACK_SIZE, 0)
}

// relstack changes all pointers to the stack into offsets.
func relstack(L *State) {
	L.Top.Offset = savestack(L, L.Top.P)
	L.Tbclist.Offset = savestack(L, L.Tbclist.P)
	for up := L.Openupval; up != nil; up = up.U.Next {
		up.V.Offset = savestack(L, (*StackValue)(unsafe.Pointer(up.V.P)))
	}
	for ci := L.CI; ci != nil; ci = ci.Previous {
		ci.Top.Offset = savestack(L, ci.Top.P)
		ci.Func.Offset = savestack(L, ci.Func.P)
	}
}

// correctstack changes all offsets back into pointers.
func correctstack(L *State, oldstack *StackValue) {
	L.Top.P = restorestack(L, L.Top.Offset)
	L.Tbclist.P = restorestack(L, L.Tbclist.Offset)
	for up := L.Openupval; up != nil; up = up.U.Next {
		up.V.P = s2v(restorestack(L, up.V.Offset))
	}
	for ci := L.CI; ci != nil; ci = ci.Previous {
		ci.Top.P = restorestack(L, ci.Top.Offset)
		ci.Func.P = restorestack(L, ci.Func.Offset)
		if isLua(ci) {
			ci.U.L.Trap = true
		}
	}
}

// luaD_reallocstack reallocates the stack to 'newsize'.
func luaD_reallocstack(L *State, newsize int, raiseerror int) int {
	oldsize := stacksize(L)
	var i int
	var newstack *StackValue
	oldstack := L.Stack.P
	oldgcstop := G(L).Gcstopem
	lua_assert(newsize <= maxstack() || newsize == errorStackSize())
	relstack(L)
	G(L).Gcstopem = 1
	newstack = luaM_reallocvector[StackValue](L, oldstack, oldsize+EXTRA_STACK, newsize+EXTRA_STACK)
	G(L).Gcstopem = oldgcstop
	if newstack == nil { // reallocation failed?
		correctstack(L, oldstack) // change offsets back to pointers
		if raiseerror != 0 {
			luaM_error(L)
		} else {
			return 0
		}
	}
	L.Stack.P = newstack
	correctstack(L, oldstack)
	L.StackLast.P = stackAdvance(L.Stack.P, newsize)
	for i = oldsize + EXTRA_STACK; i < newsize+EXTRA_STACK; i++ {
		setnilvalue2s(stackAdvance(newstack, i)) // erase new segment
	}
	return 1
}

// luaD_growstack grows the stack by at least 'n' elements.
func luaD_growstack(L *State, n int, raiseerror int) int {
	size := stacksize(L)
	if size > maxstack() {
		lua_assert(stacksize(L) == errorStackSize())
		if raiseerror != 0 {
			luaD_errerr(L)
		}
		return 0
	} else if n < maxstack() { // avoids arithmetic overflows
		newsize := size + (size >> 1) // tentative new size (size * 1.5)
		needed := stackDiff(L.Top.P, L.Stack.P) + n
		if newsize > maxstack() { // cannot cross the limit
			newsize = maxstack()
		}
		if newsize < needed { // but must respect what was asked for
			newsize = needed
		}
		if newsize <= maxstack() {
			return luaD_reallocstack(L, newsize, raiseerror)
		}
	}
	// else stack overflow
	luaD_reallocstack(L, errorStackSize(), raiseerror)
	if raiseerror != 0 {
		luaG_runerror(L, "stack overflow")
	}
	return 0
}

// stackinuse computes how much of the stack is being used.
func stackinuse(L *State) int {
	lim := L.Top.P
	for ci := L.CI; ci != nil; ci = ci.Previous {
		if lim == nil || (ci.Top.P != nil && stackDiff(ci.Top.P, L.Stack.P) > stackDiff(lim, L.Stack.P)) {
			lim = ci.Top.P
		}
	}
	lua_assert(stackDiff(lim, L.Stack.P) <= stacksize(L)+EXTRA_STACK)
	res := stackDiff(lim, L.Stack.P) + 1
	if res < LUA_MINSTACK {
		res = LUA_MINSTACK
	}
	return res
}

// luaD_shrinkstack shrinks the stack if it is too large.
func luaD_shrinkstack(L *State) {
	inuse := stackinuse(L)
	max := maxstack()
	if inuse > max/3 {
		// stay at max
	} else {
		max = inuse * 3
	}
	if inuse <= maxstack() && stacksize(L) > max {
		nsize := maxstack()
		if inuse <= maxstack()/2 {
			nsize = inuse * 2
		}
		luaD_reallocstack(L, nsize, 0)
	}
	luaE_shrinkCI(L)
}

// condmovestack is a no-op (used in heavy tests only).
func condmovestack(L *State, pre, pos func()) {}

// luaD_checkstack checks whether stack has space for n more elements.
func luaD_checkstack(L *State, n int) {
	if stackDiff(L.StackLast.P, L.Top.P) <= n {
		luaD_growstack(L, n, 1)
	}
}

// luaD_checkstackaux preserves 'p' across a possible stack realloc.
func luaD_checkstackaux(L *State, n int, p **StackValue) {
	if stackDiff(L.StackLast.P, L.Top.P) <= n {
		saved := savestack(L, *p)
		luaD_growstack(L, n, 1)
		*p = restorestack(L, saved)
	}
}

// ---- Hooks (ldo.c luaD_hook / luaD_hookcall) --------------------------------

// luaD_hook calls a hook for the given event, if any.
func luaD_hook(L *State, event int, line int, ftransfer int, ntransfer int) {
	hook := L.Hook
	if hook != nil && L.Allowhook != 0 { // make sure there is a hook
		ci := L.CI
		top := savestack(L, L.Top.P)
		ciTop := savestack(L, ci.Top.P)
		var ar Debug
		ar.Event = event
		ar.Currentline = line
		ar.ICi = ci
		L.Transferinfo.Ftransfer = ftransfer
		L.Transferinfo.Ntransfer = ntransfer
		if isLua(ci) && stackDiff(L.Top.P, ci.Top.P) < 0 {
			L.Top.P = ci.Top.P // protect entire activation register
		}
		luaD_checkstack(L, LUA_MINSTACK)
		if stackDiff(ci.Top.P, stackAdvance(L.Top.P, LUA_MINSTACK)) < 0 {
			ci.Top.P = stackAdvance(L.Top.P, LUA_MINSTACK)
		}
		L.Allowhook = 0
		ci.Callstatus |= CIST_HOOKED
		lua_unlock(L)
		hook(L, &ar)
		lua_lock(L)
		lua_assert(L.Allowhook == 0)
		L.Allowhook = 1
		ci.Top.P = restorestack(L, ciTop)
		L.Top.P = restorestack(L, top)
		ci.Callstatus &^= CIST_HOOKED
	}
}

// luaD_hookcall executes a call hook for Lua functions.
func luaD_hookcall(L *State, ci *CallInfo) {
	L.Oldpc = 0 // set 'oldpc' for new function
	if L.Hookmask&LUA_MASKCALL != 0 { // is call hook on?
		event := LUA_HOOKCALL
		if ci.Callstatus&CIST_TAIL != 0 {
			event = LUA_HOOKTAILCALL
		}
		p := ciFunc(ci).P
		ci.U.L.Savedpc = (*Instruction)(unsafe.Add(unsafe.Pointer(ci.U.L.Savedpc), unsafe.Sizeof(Instruction(0))))
		luaD_hook(L, event, -1, 1, int(p.Numparams))
		ci.U.L.Savedpc = (*Instruction)(unsafe.Add(unsafe.Pointer(ci.U.L.Savedpc), -int(unsafe.Sizeof(Instruction(0)))))
	}
}

// luaD_rethook executes a return hook for Lua and C functions.
func luaD_rethook(L *State, ci *CallInfo, nres int) {
	if L.Hookmask&LUA_MASKRET != 0 {
		firstres := stackAdvance(L.Top.P, -nres)
		delta := 0
		if isLua(ci) {
			p := ciFunc(ci).P
			if p.Flag&PF_VAHID != 0 {
				delta = ci.U.L.Nextraargs + int(p.Numparams) + 1
			}
		}
		ci.Func.P = stackAdvance(ci.Func.P, delta)
		ftransfer := stackDiff(firstres, ci.Func.P)
		luaD_hook(L, LUA_HOOKRET, -1, ftransfer, nres)
		ci.Func.P = stackAdvance(ci.Func.P, -delta)
	}
	if ci.Previous != nil && isLua(ci.Previous) {
		L.Oldpc = pcRel(ci.Previous.U.L.Savedpc, ciFunc(ci.Previous).P)
	}
}
