// LuaPort: resources/lua-5.5.1/src/lapi.c (GC, misc, coroutine API)
//
// 1:1 port of the remaining Lua 5.5.1 C API: garbage-collection options,
// miscellaneous functions, upvalue access, and coroutine functions.
//
// See PORTING.md for the porting plan and conventions.

package lua

import "unsafe"

// ---- Checkstack / xmove -----------------------------------------------------

// CheckStack checks whether the stack has space for n more elements
// (lua_checkstack).
func CheckStack(L *State, n int) int {
	var res int
	ci := L.CI
	lua_assert(n >= 0)
	if stackDiff(L.StackLast.P, L.Top.P) > n {
		res = 1
	} else {
		res = luaD_growstack(L, n, 0)
	}
	if res != 0 && uintptr(unsafe.Pointer(ci.Top.P)) < uintptr(unsafe.Pointer(stackAdvance(L.Top.P, n))) {
		ci.Top.P = stackAdvance(L.Top.P, n)
	}
	return res
}

// XMove moves n values between threads (lua_xmove).
func XMove(from, to *State, n int) {
	if from == to {
		return
	}
	api_checkpop(from, n)
	lua_assert(G(from) == G(to))
	lua_assert(stackDiff(to.CI.Top.P, to.Top.P) >= n)
	from.Top.P = stackAdvance(from.Top.P, -n)
	for i := 0; i < n; i++ {
		setobjs2s(to, to.Top.P, stackAdvance(from.Top.P, i))
		to.Top.P = stackAdvance(to.Top.P, 1)
	}
}

// AtPanic sets the panic function (lua_atpanic).
func AtPanic(L *State, panicf CFunction) CFunction {
	old := G(L).Panic
	G(L).Panic = panicf
	return old
}

// Version returns the Lua version (lua_version).
func Version(L *State) Number {
	_ = L
	return Number(LUA_VERSION_NUM)
}

// ---- GC options -------------------------------------------------------------

// GC provides the garbage-collection function (lua_gc).
func GC(L *State, what int, args ...any) int {
	res := 0
	g := G(L)
	if g.Gcstp&(GCSTPGC|GCSTPCLS) != 0 {
		return -1
	}
	switch what {
	case LUA_GCSTOP:
		g.Gcstp = GCSTPUSR
	case LUA_GCRESTART:
		luaE_setdebt(g, 0)
		g.Gcstp = 0
	case LUA_GCCOLLECT:
		luaC_fullgc(L, false)
	case LUA_GCCOUNT:
		res = int(gettotalbytes(g) >> 10)
	case LUA_GCCOUNTB:
		res = int(gettotalbytes(g) & 0x3ff)
	case LUA_GCSTEP:
		oldstp := g.Gcstp
		var n l_mem
		if len(args) > 0 {
			n = l_mem(toUint64(args[0])) // varargs: size_t
		}
		var newdebt l_mem
		work := false
		g.Gcstp = 0
		if n <= 0 {
			newdebt = 0
		} else if g.GCdebt >= n-MAX_LMEM {
			newdebt = g.GCdebt - n
		} else {
			newdebt = -MAX_LMEM
		}
		luaE_setdebt(g, newdebt)
		if G(L).GCdebt <= 0 {
			luaC_step(L)
			work = true
		}
		if work && g.Gcstate == GCSpause {
			res = 1
		}
		g.Gcstp = oldstp
	case LUA_GCISRUNNING:
		res = boolToInt(gcrunning(g))
	case LUA_GCGEN:
		res = LUA_GCGEN
		if g.Gckind == KGC_INC {
			res = LUA_GCINC
		}
		luaC_changemode(L, KGC_GENMINOR)
	case LUA_GCINC:
		res = LUA_GCINC
		if g.Gckind != KGC_INC {
			res = LUA_GCGEN
		}
		luaC_changemode(L, KGC_INC)
	case LUA_GCPARAM:
		var param, value int
		if len(args) >= 1 {
			param = toInt(args[0])
		}
		if len(args) >= 2 {
			value = toInt(args[1])
		}
		lua_assert(0 <= param && param < LUA_GCPN)
		res = int(luaO_applyparam(g.Gcparams[param], 100))
		if value >= 0 {
			g.Gcparams[param] = luaO_codeparam(uint32(value))
		}
	default:
		res = -1
	}
	return res
}

// toUint64 converts an int/uint64 any to a uint64.
func toUint64(v any) uint64 {
	switch x := v.(type) {
	case int:
		return uint64(x)
	case uint64:
		return x
	case int64:
		return uint64(x)
	case uint:
		return uint64(x)
	}
	return 0
}

// toInt converts an int/uint64 any to an int.
func toInt(v any) int {
	switch x := v.(type) {
	case int:
		return x
	case uint64:
		return int(x)
	case int64:
		return int(x)
	}
	return 0
}

// ---- Miscellaneous ----------------------------------------------------------

// StringToNumber converts a string to a number (lua_stringtonumber).
func StringToNumber(L *State, s *byte) uint64 {
	sz := luaO_str2num(s, s2v(L.Top.P))
	if sz != 0 {
		api_incr_top(L)
	}
	return sz
}

// GetAllocf returns the allocator function (lua_getallocf).
func GetAllocf(L *State, ud *any) Alloc {
	if ud != nil {
		*ud = G(L).Ud
	}
	f := G(L).Frealloc
	return f
}

// SetAllocf sets the allocator function (lua_setallocf).
func SetAllocf(L *State, f Alloc, ud any) {
	G(L).Ud = ud
	G(L).Frealloc = f
}

// SetWarnf sets the warning function (lua_setwarnf).
func SetWarnf(L *State, f WarnFunction, ud any) {
	G(L).Ud_warn = ud
	G(L).Warnf = f
}

// Warning sends a warning (lua_warning).
func Warning(L *State, msg *byte, tocont int) {
	luaE_warning(L, goBytes(msg, cstrlenInt(msg)), tocont)
}

// NewUserdataUV creates a new userdata (lua_newuserdatauv).
func NewUserdataUV(L *State, size uint64, nuvalue int) unsafe.Pointer {
	var u *Udata
	lua_assert(0 <= nuvalue && nuvalue < 0x7FFF)
	u = luaS_newudata(L, size, uint16(nuvalue))
	setuvalue(L, s2v(L.Top.P), u)
	api_incr_top(L)
	luaC_checkGC(L)
	return getudatamem(u)
}

// ---- Upvalue access ---------------------------------------------------------

// aux_upvalue gets the n-th upvalue of a closure (lapi.c).
func aux_upvalue(fi *TValue, n int, val **TValue, owner **GCObject) *byte {
	switch ttypetag(fi) {
	case LUA_VCCL:
		f := clCvalue(fi)
		if !(Unsigned(n)-1 < Unsigned(f.Nupvalues)) {
			return nil
		}
		*val = &clUpvalues(f)[n-1]
		if owner != nil {
			*owner = &f.ClosureHeader.GCObject
		}
		return bytePtrFromString("")
	case LUA_VLCL:
		f := clLvalue(fi)
		p := f.P
		if !(Unsigned(n)-1 < Unsigned(p.Sizeupvalues)) {
			return nil
		}
		*val = clUpvals(f)[n-1].V.P
		if owner != nil {
			*owner = &clUpvals(f)[n-1].GCObject
		}
		uvs := protoUpvalues(p)
		name := uvs[n-1].Name
		if name == nil {
			return bytePtrFromString("(no name)")
		}
		return getstr(name)
	default:
		return nil
	}
}

// GetUpvalue gets the n-th upvalue (lua_getupvalue).
func GetUpvalue(L *State, funcindex int, n int) *byte {
	val := (*TValue)(nil)
	name := aux_upvalue(index2value(L, funcindex), n, &val, nil)
	if name != nil {
		setobj2s(L, L.Top.P, val)
		api_incr_top(L)
	}
	return name
}

// SetUpvalue sets the n-th upvalue (lua_setupvalue).
func SetUpvalue(L *State, funcindex int, n int) *byte {
	val := (*TValue)(nil)
	owner := (*GCObject)(nil)
	fi := index2value(L, funcindex)
	api_checkpop(L, 1)
	name := aux_upvalue(fi, n, &val, &owner)
	if name != nil {
		L.Top.P = stackPrev(L.Top.P)
		setobj(val, s2v(L.Top.P))
		luaC_barrier(L, owner, val)
	}
	return name
}

// getupvalref gets the pointer to an upvalue slot (lapi.c).
func getupvalref(L *State, fidx int, n int, pf **LClosure) **UpVal {
	var f *LClosure
	fi := index2value(L, fidx)
	lua_assert(ttisLclosure(fi))
	f = clLvalue(fi)
	if pf != nil {
		*pf = f
	}
	if 1 <= n && n <= f.P.Sizeupvalues {
		return &clUpvals(f)[n-1]
	}
	return nil
}

// UpvalueID gets the upvalue id (lua_upvalueid).
func UpvalueID(L *State, fidx int, n int) unsafe.Pointer {
	fi := index2value(L, fidx)
	switch ttypetag(fi) {
	case LUA_VLCL:
		up := getupvalref(L, fidx, n, nil)
		if up != nil {
			return unsafe.Pointer(*up)
		}
		return nil
	case LUA_VCCL:
		f := clCvalue(fi)
		if 1 <= n && n <= int(f.Nupvalues) {
			return unsafe.Pointer(&clUpvalues(f)[n-1])
		}
	case LUA_VLCF:
		return nil
	default:
		lua_assert(false)
		return nil
	}
	return nil
}

// UpvalueJoin joins two upvalues (lua_upvaluejoin).
func UpvalueJoin(L *State, fidx1 int, n1 int, fidx2 int, n2 int) {
	f1 := (*LClosure)(nil)
	up1 := getupvalref(L, fidx1, n1, &f1)
	up2 := getupvalref(L, fidx2, n2, nil)
	lua_assert(up1 != nil && up2 != nil)
	*up1 = *up2
	luaC_objbarrier(L, &f1.GCObject, &(*up1).GCObject)
}

// ---- Coroutine functions ----------------------------------------------------

// Status returns the thread status (lua_status).
func Status(L *State) int {
	return APIstatus(L.Status)
}

// IsYieldable tests whether the thread can yield (lua_isyieldable).
func IsYieldable(L *State) int {
	return boolToInt(yieldable(L))
}

// Yield yields (lua_yieldk).
func Yield(L *State, nresults int, ctx KContext, k KFunction) int {
	ci := L.CI
	api_checkpop(L, nresults)
	if !yieldable(L) {
		if L != mainthread(G(L)) {
			luaG_runerror(L, "attempt to yield across a C-call boundary")
		} else {
			luaG_runerror(L, "attempt to yield from outside a coroutine")
		}
	}
	L.Status = LUA_YIELD
	ci.U2.Nyield = nresults
	if isLua(ci) {
		lua_assert(!isLuacode(ci))
		lua_assert(nresults == 0)
		lua_assert(k == nil)
	} else {
		ci.U.C.K = k
		if k != nil {
			ci.U.C.Ctx = ctx
		}
		luaD_throw(L, LUA_YIELD)
	}
	lua_assert(ci.Callstatus&CIST_HOOKED != 0)
	return 0
}

// Resume resumes a coroutine (lua_resume).
func Resume(L *State, from *State, nargs int, nresults *int) int {
	var status TStatus
	if L.Status == LUA_OK {
		if L.CI != &L.BaseCI {
			return resume_error(L, "cannot resume non-suspended coroutine", nargs)
		} else if stackDiff(L.Top.P, stackAdvance(L.CI.Func.P, 1)) == nargs {
			return resume_error(L, "cannot resume dead coroutine", nargs)
		}
	} else if L.Status != LUA_YIELD {
		return resume_error(L, "cannot resume dead coroutine", nargs)
	}
	if from != nil {
		L.NCcalls = l_uint32(getCcalls(from))
	} else {
		L.NCcalls = 0
	}
	if getCcalls(L) >= LUAI_MAXCCALLS {
		return resume_error(L, "C stack overflow", nargs)
	}
	L.NCcalls++
	api_checkpop(L, boolToInt(L.Status == LUA_OK)*(nargs+1)+boolToInt(L.Status != LUA_OK)*nargs)
	status = luaD_rawrunprotected(L, resume, &nargs)
	status = precover(L, status)
	if !errorstatus(status) {
		lua_assert(status == L.Status)
	} else {
		L.Status = status
		luaD_seterrorobj(L, status, L.Top.P)
		L.CI.Top.P = L.Top.P
	}
	if status == LUA_YIELD {
		*nresults = L.CI.U2.Nyield
	} else {
		*nresults = stackDiff(L.Top.P, stackAdvance(L.CI.Func.P, 1))
	}
	return APIstatus(status)
}

// resume is the protected resume worker (ldo.c).
func resume(L *State, n *int) {
	firstArg := stackAdvance(L.Top.P, -*n)
	ci := L.CI
	if L.Status == LUA_OK {
		ccall(L, stackPrev(firstArg), LUA_MULTRET, 0)
	} else {
		lua_assert(L.Status == LUA_YIELD)
		L.Status = LUA_OK
		if isLua(ci) {
			lua_assert(ci.Callstatus&CIST_HOOKYIELD != 0)
			ci.U.L.Savedpc = (*Instruction)(unsafe.Add(unsafe.Pointer(ci.U.L.Savedpc), -int(unsafe.Sizeof(Instruction(0)))))
			L.Top.P = firstArg
			luaV_execute(L, ci)
		} else {
			if ci.U.C.K != nil {
				n2 := ci.U.C.K(L, LUA_YIELD, ci.U.C.Ctx)
				api_checknelems(L, n2)
				*n = n2
			}
			luaD_poscall(L, ci, *n)
		}
		unroll(L, nil)
	}
}

// resume_error signals an error in the call to lua_resume (ldo.c).
func resume_error(L *State, msg string, narg int) int {
	api_checkpop(L, narg)
	L.Top.P = stackAdvance(L.Top.P, -narg)
	setsvalue2s(L, L.Top.P, luaS_new(L, bytePtrFromString(msg)))
	api_incr_top(L)
	return LUA_ERRRUN
}

// precover unrolls a coroutine over recoverable errors (ldo.c).
func precover(L *State, status TStatus) TStatus {
	for errorstatus(status) {
		ci := findpcall(L)
		if ci == nil {
			break
		}
		L.CI = ci
		setcistrecst(ci, int(status))
		status = luaD_rawrunprotected(L, unroll, nil)
	}
	return status
}

// unroll executes everything in the stack (ldo.c).
func unroll(L *State, ud any) {
	_ = ud
	for L.CI != &L.BaseCI {
		ci := L.CI
		if !isLua(ci) {
			finishCcall(L, ci)
		} else {
			luaV_finishOp(L)
			luaV_execute(L, ci)
		}
	}
}

// findpcall finds a suspended protected call (ldo.c).
func findpcall(L *State) *CallInfo {
	for ci := L.CI; ci != nil; ci = ci.Previous {
		if ci.Callstatus&CIST_YPCALL != 0 {
			return ci
		}
	}
	return nil
}

// finishCcall completes a C function interrupted by a yield (ldo.c).
func finishCcall(L *State, ci *CallInfo) {
	var n int
	if ci.Callstatus&CIST_CLSRET != 0 {
		lua_assert(ci.Callstatus&CIST_TBC != 0)
		n = ci.U2.Nres
	} else {
		status := TStatus(LUA_YIELD)
		kf := ci.U.C.K
		lua_assert(kf != nil && yieldable(L))
		if ci.Callstatus&CIST_YPCALL != 0 {
			status = finishpcallk(L, ci)
		}
		adjustresults(L, LUA_MULTRET)
		n = kf(L, APIstatus(status), ci.U.C.Ctx)
		api_checknelems(L, n)
	}
	luaD_poscall(L, ci, n)
}

// finishpcallk finishes a lua_pcallk interrupted by a yield (ldo.c).
func finishpcallk(L *State, ci *CallInfo) TStatus {
	status := TStatus(getcistrecst(ci))
	if status == LUA_OK {
		status = LUA_YIELD
	} else {
		func_ := restorestack(L, int64(ci.U2.Funcidx))
		L.Allowhook = boolToByte(getoah(ci))
		func_ = luaF_close(L, func_, status, 1)
		luaD_seterrorobj(L, status, func_)
		luaD_shrinkstack(L)
		setcistrecst(ci, LUA_OK)
	}
	ci.Callstatus &^= CIST_YPCALL
	L.Errfunc = ci.U.C.OldErrfunc
	return status
}

// boolToByte converts a bool to lu_byte.
func boolToByte(b bool) lu_byte {
	if b {
		return 1
	}
	return 0
}

// getoah returns the saved 'allowhook' value.
func getoah(ci *CallInfo) bool { return ci.Callstatus&CIST_OAH != 0 }
