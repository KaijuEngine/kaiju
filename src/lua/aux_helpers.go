// LuaPort: shared helpers for StackValue pointer arithmetic and misc.
//
// C uses pointer arithmetic heavily (StkId + n). Go pointers don't support
// that, so StkIdRel-based helpers here keep the 1:1 structure clear.

package lua

import "unsafe"

// ---- Limits ---------------------------------------------------------------

// MAX_LMEM is the maximum value of l_mem.
const MAX_LMEM = l_mem((1 << 63) - 1)

// LUAI_MAXCCALLS is the maximum depth for nested C calls.
const LUAI_MAXCCALLS = 200

// LUAI_MAXSTACK limits the size of the Lua stack.
const LUAI_MAXSTACK = 1000000

// stackAdvance returns &p[n] for a *StackValue.
func stackAdvance(p *StackValue, n int) *StackValue {
	return (*StackValue)(unsafe.Add(unsafe.Pointer(p), n*int(unsafe.Sizeof(StackValue{}))))
}

// stackPrev returns &p[-1] for a *StackValue.
func stackPrev(p *StackValue) *StackValue {
	return (*StackValue)(unsafe.Add(unsafe.Pointer(p), -int(unsafe.Sizeof(StackValue{}))))
}

// stackDiff returns p2 - p1 in elements.
func stackDiff(p2, p1 *StackValue) int {
	return int(uintptr(unsafe.Pointer(p2))-uintptr(unsafe.Pointer(p1))) / int(unsafe.Sizeof(StackValue{}))
}

// setnilvalue2s sets a stack slot to nil.
func setnilvalue2s(stk *StackValue) { setnilvalue(s2v(stk)) }

// setobjs2s copies from stack to stack.
func setobjs2s(L *State, o1, o2 *StackValue) { setobj(s2v(o1), s2v(o2)) }

// setobj2s copies from a value to the stack.
func setobj2s(L *State, o1 *StackValue, o2 *TValue) { setobj(s2v(o1), o2) }

// api_incr_top increments the top of the stack.
func api_incr_top(L *State) { L.Top.P = stackAdvance(L.Top.P, 1) }

// setthvalue sets a TValue to a thread.
func setthvalue(L *State, obj *TValue, x *State) {
	obj.Value.W = uintOfPtr(unsafe.Pointer(obj2gcoState(x)))
	obj.TT_ = lu_byte(ctb(LUA_VTHREAD))
}

// setthvalue2s sets a stack slot to a thread.
func setthvalue2s(L *State, o *StackValue, t *State) { setthvalue(L, s2v(o), t) }

// sethvalue sets a TValue to a table.
func sethvalue(L *State, obj *TValue, x *Table) {
	obj.Value.W = uintOfPtr(unsafe.Pointer(&x.GCObject))
	obj.TT_ = lu_byte(ctb(LUA_VTABLE))
}

// sethvalue2s sets a stack slot to a table.
func sethvalue2s(L *State, o *StackValue, h *Table) { sethvalue(L, s2v(o), h) }

// setsvalue sets a TValue to a string.
func setsvalue(L *State, obj *TValue, x *TString) {
	obj.Value.W = uintOfPtr(unsafe.Pointer(&x.GCObject))
	obj.TT_ = lu_byte(ctb(int(x.TT))) // values referencing strings use the collectable bit
}

// setsvalue2s sets a stack slot to a string.
func setsvalue2s(L *State, o *StackValue, s *TString) { setsvalue(L, s2v(o), s) }

// obj2gco converts a value (or object) to a GCObject pointer.
// All collectable structs embed GCObject at offset 0, so this is a
// direct pointer conversion.
func obj2gco(v *GCObject) *GCObject { return v }

// obj2gcoState converts a State (which embeds GCObject) to a GCObject.
func obj2gcoState(s *State) *GCObject { return &s.GCObject }

// gco2th converts a GCObject to a State.
func gco2th(o *GCObject) *State { return (*State)(unsafe.Pointer(o)) }

// thvalue gets the State from a TValue.
func thvalue(o *TValue) *State { return gco2th(gcvalue(o)) }

// tsvalue gets the TString from a TValue.
func tsvalue(o *TValue) *TString { return (*TString)(unsafe.Pointer(gcvalue(o))) }

// hvalue gets the Table from a TValue.
func hvalue(o *TValue) *Table { return (*Table)(unsafe.Pointer(gcvalue(o))) }

// clCvalue gets the CClosure from a TValue (Closure is a C union; direct cast).
func clCvalue(o *TValue) *CClosure { return (*CClosure)(unsafe.Pointer(gcvalue(o))) }

// clLvalue gets the LClosure from a TValue (Closure is a C union; direct cast).
func clLvalue(o *TValue) *LClosure { return (*LClosure)(unsafe.Pointer(gcvalue(o))) }

// clvalue returns the closure object: LClosure or CClosure depending on TT.
func clvalue(o *TValue) interface{} {
	if ttisLclosure(o) {
		return (*LClosure)(unsafe.Pointer(gcvalue(o)))
	}
	return (*CClosure)(unsafe.Pointer(gcvalue(o)))
}

// getproto gets the Proto from a Lua closure.
func getproto(o *TValue) *Proto { return clLvalue(o).P }

// setclLvalue2s sets a stack slot to a Lua closure (already in lparser_driver.go).

// setclCvalue sets a TValue to a C closure.
func setclCvalue(L *State, obj *TValue, x *CClosure) {
	obj.Value.W = uintOfPtr(unsafe.Pointer(&x.ClosureHeader.GCObject))
	obj.TT_ = lu_byte(ctb(LUA_VCCL))
}

// setuvalue sets a TValue to a Udata (like setthvalue but for userdata).
func setuvalue(L *State, obj *TValue, x *Udata) {
	obj.Value.W = uintOfPtr(unsafe.Pointer(&x.GCObject))
	obj.TT_ = lu_byte(ctb(LUA_VUSERDATA))
}

// getudatamem gets the address of the memory block inside a Udata.
func getudatamem(u *Udata) unsafe.Pointer {
	return unsafe.Add(unsafe.Pointer(u), int(udatamemoffset(int(u.Nuvalue))))
}

// ---- Proto slice accessors ---------------------------------------------------
// C uses raw pointers to arrays; Go accesses them through unsafe slices.

func protoK(f *Proto) []TValue {
	if f.K == nil || f.Sizek == 0 {
		return nil
	}
	return unsafe.Slice(f.K, f.Sizek)
}

func protoCode(f *Proto) []Instruction {
	if f.Code == nil || f.Sizecode == 0 {
		return nil
	}
	return unsafe.Slice(f.Code, f.Sizecode)
}

func protoP(f *Proto) []*Proto {
	if f.P == nil || f.Sizep == 0 {
		return nil
	}
	return unsafe.Slice(f.P, f.Sizep)
}

func protoUpvalues(f *Proto) []Upvaldesc {
	if f.Upvalues == nil || f.Sizeupvalues == 0 {
		return nil
	}
	return unsafe.Slice(f.Upvalues, f.Sizeupvalues)
}

func protoLineinfo(f *Proto) []ls_byte {
	if f.Lineinfo == nil || f.Sizelineinfo == 0 {
		return nil
	}
	return unsafe.Slice(f.Lineinfo, f.Sizelineinfo)
}

func protoAbslineinfo(f *Proto) []AbsLineInfo {
	if f.Abslineinfo == nil || f.Sizeabslineinfo == 0 {
		return nil
	}
	return unsafe.Slice(f.Abslineinfo, f.Sizeabslineinfo)
}

func protoLocvars(f *Proto) []LocVar {
	if f.Locvars == nil || f.Sizelocvars == 0 {
		return nil
	}
	return unsafe.Slice(f.Locvars, f.Sizelocvars)
}

func protoLupvals(f *Proto, i int) *Upvaldesc { return &protoUpvalues(f)[i] }

// ---- Closure / userdata flexible-array accessors -------------------------------
// C declares LClosure.upvals, CClosure.upvalue, and Udata.uv as structs with a
// trailing [1] flexible array; the struct is allocated with room for n elements
// and indexed with a variable index. Go cannot index past a [1] array, so
// accesses go through these unsafe.Slice views (same pattern as proto* accessors).

func clUpvals(cl *LClosure) []*UpVal {
	if cl == nil || int(cl.Nupvalues) == 0 {
		return nil
	}
	return unsafe.Slice(&cl.Upvals[0], int(cl.Nupvalues))
}

func clUpvalues(cl *CClosure) []TValue {
	if cl == nil || int(cl.Nupvalues) == 0 {
		return nil
	}
	return unsafe.Slice(&cl.Upvalue[0], int(cl.Nupvalues))
}

func udataUValues(u *Udata) []UValue {
	if u == nil || int(u.Nuvalue) == 0 {
		return nil
	}
	return unsafe.Slice(&u.UV[0], int(u.Nuvalue))
}

// uvalue gets the Udata from a TValue.
func uvalue(o *TValue) *Udata { return (*Udata)(unsafe.Pointer(gcvalue(o))) }

// ---- GCObject conversions ---------------------------------------------------

func gco2ts(o *GCObject) *TString { return (*TString)(unsafe.Pointer(o)) }
func gco2u(o *GCObject) *Udata    { return (*Udata)(unsafe.Pointer(o)) }
// gco2lcl converts a GCObject to an LClosure. In C, Closure is a union:
// both CClosure and LClosure start at offset 0 of the GCObject, so the
// conversion is a direct cast (NOT &((*Closure)(o)).L, which would offset
// by sizeof(CClosure) and corrupt the closure).
func gco2lcl(o *GCObject) *LClosure {
	return (*LClosure)(unsafe.Pointer(o))
}
func gco2ccl(o *GCObject) *CClosure {
	return (*CClosure)(unsafe.Pointer(o))
}
func gco2cl(o *GCObject) interface{} {
	if o.TT == lu_byte(LUA_VLCL) {
		return (*LClosure)(unsafe.Pointer(o))
	}
	return (*CClosure)(unsafe.Pointer(o))
}
func gco2t(o *GCObject) *Table    { return (*Table)(unsafe.Pointer(o)) }
func gco2p(o *GCObject) *Proto    { return (*Proto)(unsafe.Pointer(o)) }
func gco2upv(o *GCObject) *UpVal  { return (*UpVal)(unsafe.Pointer(o)) }

// ---- Node key helpers -------------------------------------------------------

// setnodekey copies a value into a node key.
func setnodekey(node *Node, obj *TValue) {
	node.KeyVal = obj.Value
	node.KeyTT = obj.TT_
}

// getnodekey copies a node key into a TValue.
func getnodekey(L *State, obj *TValue, node *Node) {
	obj.Value = node.KeyVal
	obj.TT_ = node.KeyTT
}

func isabstkey(v *TValue) bool { return checktag(v, LUA_VABSTKEY) }

// tagisempty is true for any kind of nil.
func tagisempty(tag lu_byte) bool { return novariant(tag) == LUA_TNIL }

func isempty(v *TValue) bool { return ttisnil(v) }

func setempty(v *TValue) { v.TT_ = lu_byte(LUA_VEMPTY) }
