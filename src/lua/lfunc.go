// LuaPort: resources/lua-5.5.1/src/lfunc.c
//
// 1:1 port of the Lua 5.5.1 auxiliary functions for prototypes and closures:
// closure creation, upvalue management, to-be-closed variables, and
// prototype free/size.
//
// See PORTING.md for the porting plan and conventions.

package lua

import (
	"sync"
	"unsafe"
)

const MAXUPVAL = 255
const MAXMISS = 10
const CLOSEKTOP = LUA_ERRERR + 1

func sizeCclosure(n int) uint64 {
	return uint64(unsafe.Offsetof(CClosure{}.Upvalue)) + uint64(unsafe.Sizeof(TValue{}))*uint64(n)
}

func sizeLclosure(n int) uint64 {
	return uint64(unsafe.Offsetof(LClosure{}.Upvals)) + uint64(unsafe.Sizeof(uintptr(0)))*uint64(n)
}

func isintwups(L *State) bool { return L.Twups != L }

func uplevel(up *UpVal) *StackValue {
	lua_assert(upisopen(up))
	return (*StackValue)(unsafe.Pointer(up.V.P))
}

// luaF_newCclosure creates a new C closure.
func luaF_newCclosure(L *State, nupvals int) *CClosure {
	o := luaC_newobj(L, lu_byte(LUA_VCCL), uintptr(sizeCclosure(nupvals)))
	c := gco2ccl(o)
	c.Nupvalues = lu_byte(nupvals)
	return c
}

// ---- Go-side CFunction rooting ---------------------------------------------
//
// CFunction values (Go funcs) live in arena-resident CClosure.F fields, which
// the Go GC cannot scan. Register every CFunction stored in a CClosure in this
// Go-side map so the func header is rooted; unregister when the closure is
// freed. Key is the closure pointer.
var cfuncRoots sync.Map // *CClosure -> CFunction

func cfuncRoot(cl *CClosure) {
	if cl.F != nil {
		cfuncRoots.Store(cl, cl.F)
	}
}

func cfuncUnroot(cl *CClosure) {
	cfuncRoots.Delete(cl)
}

// goValueRoots roots arbitrary Go values (interfaces/funcs) that are stored
// in arena-resident structs (TString.Ud/FAlloc, LStream.F, ...) and therefore
// invisible to the Go GC. Key is the arena object pointer.
var goValueRoots sync.Map // unsafe.Pointer -> Go value

func goValueRoot(key unsafe.Pointer, v any) {
	if v != nil {
		goValueRoots.Store(key, v)
	}
}

func goValueUnroot(key unsafe.Pointer) {
	goValueRoots.Delete(key)
}

// luaF_newLclosure creates a new Lua closure.
func luaF_newLclosure(L *State, nupvals int) *LClosure {
	o := luaC_newobj(L, lu_byte(LUA_VLCL), uintptr(sizeLclosure(nupvals)))
	c := gco2lcl(o)
	c.P = nil
	c.Nupvalues = lu_byte(nupvals)
	uvs := clUpvals(c)
	for i := range uvs {
		uvs[i] = nil
	}
	return c
}

// luaF_initupvals fills a closure with new closed upvalues.
func luaF_initupvals(L *State, cl *LClosure) {
	uvs := clUpvals(cl)
	for i := range uvs {
		o := luaC_newobj(L, lu_byte(LUA_VUPVAL), unsafe.Sizeof(UpVal{}))
		uv := gco2upv(o)
		uv.V.P = &uv.U.Value // make it closed
		setnilvalue(uv.V.P)
		uvs[i] = uv
		luaC_objbarrier(L, &cl.GCObject, &uv.GCObject)
	}
}

// newupval creates a new open upvalue at the given level.
func newupval(L *State, level *StackValue, prev **UpVal) *UpVal {
	o := luaC_newobj(L, lu_byte(LUA_VUPVAL), unsafe.Sizeof(UpVal{}))
	uv := gco2upv(o)
	next := *prev
	uv.V.P = s2v(level)
	uv.U.Next = next
	uv.U.Previous = prev
	if next != nil {
		next.U.Previous = &uv.U.Next
	}
	*prev = uv
	if !isintwups(L) {
		L.Twups = G(L).Twups
		G(L).Twups = L
	}
	return uv
}

// luaF_findupval finds and reuses, or creates, an upvalue at the given level.
func luaF_findupval(L *State, level *StackValue) *UpVal {
	pp := &L.Openupval
	var p *UpVal
	lua_assert(isintwups(L) || L.Openupval == nil)
	for p = *pp; p != nil && stackDiff(uplevel(p), L.Stack.P) >= stackDiff(level, L.Stack.P); p = *pp {
		lua_assert(!isdead(G(L), &p.GCObject))
		if uplevel(p) == level {
			return p
		}
		pp = &p.U.Next
	}
	return newupval(L, level, pp)
}

// luaF_unlinkupval removes an upvalue from the open upvalue list.
func luaF_unlinkupval(uv *UpVal) {
	lua_assert(upisopen(uv))
	*uv.U.Previous = uv.U.Next
	if uv.U.Next != nil {
		uv.U.Next.U.Previous = uv.U.Previous
	}
}

// luaF_closeupval closes all upvalues up to the given stack level.
func luaF_closeupval(L *State, level *StackValue) {
	var uv *UpVal
	for uv = L.Openupval; uv != nil && stackDiff(uplevel(uv), L.Stack.P) >= stackDiff(level, L.Stack.P); uv = L.Openupval {
		slot := &uv.U.Value
		lua_assert(stackDiff(uplevel(uv), L.Stack.P) < stackDiff(L.Top.P, L.Stack.P))
		luaF_unlinkupval(uv)
		setobj(slot, uv.V.P)
		uv.V.P = slot
		if !iswhite(&uv.GCObject) {
			nw2black(&uv.GCObject)
			luaC_barrier(L, &uv.GCObject, slot)
		}
	}
}

// luaF_newtbcupval inserts a variable in the list of to-be-closed variables.
func luaF_newtbcupval(L *State, level *StackValue) {
	lua_assert(stackDiff(level, L.Stack.P) > stackDiff(L.Tbclist.P, L.Stack.P))
	if l_isfalse(s2v(level)) {
		return
	}
	checkclosemth(L, level)
	for uint32(stackDiff(level, L.Stack.P)-stackDiff(L.Tbclist.P, L.Stack.P)) > MaxUint16 {
		L.Tbclist.P = stackAdvance(L.Tbclist.P, int(MaxUint16))
		L.Tbclist.P.Delta = 0
	}
	level.Delta = uint16(stackDiff(level, L.Stack.P) - stackDiff(L.Tbclist.P, L.Stack.P))
	L.Tbclist.P = level
}

const MaxUint16 = 1<<16 - 1

// luaF_close closes all upvalues and to-be-closed variables up to level.
func luaF_close(L *State, level *StackValue, status TStatus, yy int) *StackValue {
	levelrel := savestack(L, level)
	luaF_closeupval(L, level)
	for stackDiff(L.Tbclist.P, L.Stack.P) >= stackDiff(level, L.Stack.P) {
		tbc := L.Tbclist.P
		poptbclist(L)
		prepcallclosemth(L, tbc, status, yy)
		level = restorestack(L, levelrel)
	}
	return level
}

// poptbclist removes the first element from the tbclist plus dummy nodes.
func poptbclist(L *State) {
	tbc := L.Tbclist.P
	lua_assert(tbc.Delta > 0)
	tbc = stackAdvance(tbc, -int(tbc.Delta))
	for stackDiff(tbc, L.Stack.P) > 0 && tbc.Delta == 0 {
		tbc = stackAdvance(tbc, -int(MaxUint16))
	}
	L.Tbclist.P = tbc
}

// checkclosemth checks whether the object at level has a close metamethod.
func checkclosemth(L *State, level *StackValue) {
	tm := luaT_gettmbyobj(L, s2v(level), TM_CLOSE)
	if ttisnil(tm) {
		idx := stackDiff(level, L.CI.Func.P)
		var vname *byte
		vname = luaG_findlocal(L, L.CI, idx, nil)
		if vname == nil {
			vname = bytePtrFromString("?")
		}
		luaG_runerror(L, "variable '%s' got a non-closable value", goBytes(vname, cstrlenInt(vname)))
	}
}

func cstrlenInt(p *byte) int {
	i := 0
	for byteAt(p, i) != 0 {
		i++
	}
	return i
}

// callclosemethod calls the __close metamethod.
func callclosemethod(L *State, obj *TValue, err *TValue, yy int) {
	top := L.Top.P
	func_ := top
	tm := luaT_gettmbyobj(L, obj, TM_CLOSE)
	setobj2s(L, top, tm)
	top = stackAdvance(top, 1)
	setobj2s(L, top, obj)
	top = stackAdvance(top, 1)
	if err != nil {
		setobj2s(L, top, err)
		top = stackAdvance(top, 1)
	}
	L.Top.P = top
	if yy != 0 {
		luaD_call(L, func_, 0)
	} else {
		luaD_callnoyield(L, func_, 0)
	}
}

// prepcallclosemth prepares and calls a closing method.
func prepcallclosemth(L *State, level *StackValue, status TStatus, yy int) {
	uv := s2v(level)
	var errobj *TValue
	switch status {
	case LUA_OK:
		L.Top.P = stackAdvance(level, 1)
		fallthrough
	case CLOSEKTOP:
		errobj = nil
	default:
		errobj = s2v(stackAdvance(level, 1))
		luaD_seterrorobj(L, status, stackAdvance(level, 1))
	}
	callclosemethod(L, uv, errobj, yy)
}

// luaF_newproto creates a new prototype.
func luaF_newproto(L *State) *Proto {
	o := luaC_newobj(L, lu_byte(LUA_VPROTO), unsafe.Sizeof(Proto{}))
	f := gco2p(o)
	f.K = nil
	f.Sizek = 0
	f.P = nil
	f.Sizep = 0
	f.Code = nil
	f.Sizecode = 0
	f.Lineinfo = nil
	f.Sizelineinfo = 0
	f.Abslineinfo = nil
	f.Sizeabslineinfo = 0
	f.Upvalues = nil
	f.Sizeupvalues = 0
	f.Numparams = 0
	f.Flag = 0
	f.Maxstacksize = 0
	f.Locvars = nil
	f.Sizelocvars = 0
	f.Linedefined = 0
	f.Lastlinedefined = 0
	f.Source = nil
	return f
}

// luaF_protosize computes the size of a prototype.
func luaF_protosize(p *Proto) lu_mem {
	sz := lu_mem(unsafe.Sizeof(Proto{})) +
		lu_mem(p.Sizep)*lu_mem(unsafe.Sizeof((*Proto)(nil))) +
		lu_mem(p.Sizek)*lu_mem(unsafe.Sizeof(TValue{})) +
		lu_mem(p.Sizelocvars)*lu_mem(unsafe.Sizeof(LocVar{})) +
		lu_mem(p.Sizeupvalues)*lu_mem(unsafe.Sizeof(Upvaldesc{}))
	if p.Flag&PF_FIXED == 0 {
		sz += lu_mem(p.Sizecode) * lu_mem(unsafe.Sizeof(Instruction(0)))
		sz += lu_mem(p.Sizelineinfo) * lu_mem(unsafe.Sizeof(lu_byte(0)))
		sz += lu_mem(p.Sizeabslineinfo) * lu_mem(unsafe.Sizeof(AbsLineInfo{}))
	}
	return sz
}

// luaF_freeproto frees a prototype.
func luaF_freeproto(L *State, f *Proto) {
	if f.Flag&PF_FIXED == 0 {
		luaM_freearray[Instruction](L, f.Code, f.Sizecode)
		luaM_freearray[ls_byte](L, f.Lineinfo, f.Sizelineinfo)
		luaM_freearray[AbsLineInfo](L, f.Abslineinfo, f.Sizeabslineinfo)
	}
	luaM_freearray[*Proto](L, f.P, f.Sizep)
	luaM_freearray[TValue](L, f.K, f.Sizek)
	luaM_freearray[LocVar](L, f.Locvars, f.Sizelocvars)
	luaM_freearray[Upvaldesc](L, f.Upvalues, f.Sizeupvalues)
	luaM_free[Proto](L, f)
}

// luaF_getlocalname gets the n-th local variable at given pc.
func luaF_getlocalname(f *Proto, local_number, pc int) *byte {
	lvs := protoLocvars(f)
	for i := 0; i < len(lvs) && lvs[i].Startpc <= pc; i++ {
		if pc < lvs[i].Endpc {
			local_number--
			if local_number == 0 {
				ts := lvs[i].Varname
				if ts == nil {
					return nil
				}
				return getstr(ts)
			}
		}
	}
	return nil
}
