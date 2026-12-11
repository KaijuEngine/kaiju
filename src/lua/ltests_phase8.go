// LuaPort: Phase 8 test helpers (luatest build)
//
// Go ports of the ltests.c "T" module internal-test functions that the
// official lua-5.5.1-tests .lua files call: string/table/GC introspection,
// reference management, userdata helpers, memory queries, panic checks,
// C-function helpers, stack/code listings, and the loadlib state helper.
//
// Functions are registered into TModule (ltests.go) so luaB_opentests can
// install them. This file is test-only (//go:build luatest).

package lua

import (
	"fmt"
	"unsafe"
)

// getreftable returns the T reference table (ltests.c getreftable):
// if argument 2 is a table, use it; otherwise use the registry.
func getreftable(L *State) int {
	if Type(L, 2) == LUA_TTABLE {
		return 2
	}
	return LUA_REGISTRYINDEX
}

// t_ref is T.ref: store value at index 1 in the reference table.
func t_ref(L *State) int {
	t := getreftable(L)
	LuaL_CheckAny(L, 1)
	PushValue(L, 1)
	PushInteger(L, Integer(LuaL_Ref(L, t)))
	return 1
}

// t_getref is T.getref: retrieve a reference.
func t_getref(L *State) int {
	t := getreftable(L)
	RawGetI(L, t, LuaL_CheckInteger(L, 1))
	return 1
}

// t_unref is T.unref.
func t_unref(L *State) int {
	t := getreftable(L)
	LuaL_Unref(L, t, int(LuaL_CheckInteger(L, 1)))
	return 0
}

// t_newuserdata is T.newuserdata: creates userdata filled with zeros.
func t_newuserdata(L *State) int {
	size := uint64(LuaL_OptInteger(L, 1, 0))
	nuv := int(LuaL_OptInteger(L, 2, 0))
	NewUserdataUV(L, size, nuv)
	return 1
}

// T.pushuserdata/T.udataval (the C cast_voidp(cast_sizet(u)) round-trip)
// are ported in Phase 9 alongside api.lua/memerr.lua; they need an
// integer-to-pointer conversion that go vet's unsafeptr check flags, so
// they stay out of the Phase 8 test-only module.

// t_doonnewstack is T.doonnewstack: load and run code on a new thread.
func t_doonnewstack(L *State) int {
	L1 := L.Newthread()
	var l uint64
	s := LuaL_CheckLString(L, 1, &l)
	status := LuaL_LoadBufferX(L1, s, l, s, bytePtrFromString("t"))
	if status == LUA_OK {
		status = PCall(L1, 0, 0, 0)
	}
	PushInteger(L, Integer(status))
	return 1
}

// t_s2d is T.s2d: interpret a string as a double (bit cast).
func t_s2d(L *State) int {
	var l uint64
	s := LuaL_CheckLString(L, 1, &l)
	if l >= 8 {
		PushNumber(L, *(*Number)(unsafe.Pointer(s)))
	} else {
		PushNumber(L, 0)
	}
	return 1
}

// t_d2s is T.d2s: convert a number to its 8-byte representation string.
func t_d2s(L *State) int {
	d := LuaL_CheckNumber(L, 1)
	PushLString(L, (*byte)(unsafe.Pointer(&d)), 8)
	return 1
}

// t_num2int is T.num2int.
func t_num2int(L *State) int {
	PushInteger(L, ToIntegerX(L, 1, nil))
	return 1
}

// t_makeseed is T.makeseed.
func t_makeseed(L *State) int {
	PushInteger(L, Integer(LuaL_MakeSeed(L)))
	return 1
}

// t_sizes is T.sizes (from ltests.c): struct sizes and limits.
func t_sizes(L *State) int {
	NewTable(L, 0, 0)
	PushInteger(L, Integer(unsafe.Sizeof(TValue{})))
	SetField(L, -2, bytePtrFromString("lua_TValue"))
	PushInteger(L, Integer(unsafe.Sizeof(LuaL_Buffer{})))
	SetField(L, -2, bytePtrFromString("luaL_Buffer"))
	return 1
}

// t_log2 is T.log2.
func t_log2(L *State) int {
	x := uint32(LuaL_CheckInteger(L, 1))
	PushInteger(L, Integer(luaO_ceillog2(x)))
	return 1
}

// t_codeparam is T.codeparam.
func t_codeparam(L *State) int {
	p := uint32(LuaL_CheckInteger(L, 1))
	PushInteger(L, Integer(luaO_codeparam(p)))
	return 1
}

// t_applyparam is T.applyparam.
func t_applyparam(L *State) int {
	p := lu_byte(LuaL_CheckInteger(L, 1))
	x := l_mem(LuaL_CheckInteger(L, 2))
	PushInteger(L, Integer(luaO_applyparam(p, x)))
	return 1
}

// t_trick is T.trick: returns the 'l_Trick' value (0 in Go port).
func t_trick(L *State) int {
	PushLightUserdata(L, nil)
	return 1
}

// t_stacklevel is T.stacklevel.
func t_stacklevel(L *State) int {
	PushInteger(L, Integer(stackDiff(L.Top.P, L.Stack.P)))
	PushInteger(L, Integer(stacksize(L)))
	PushInteger(L, Integer(L.NCcalls))
	PushInteger(L, Integer(L.NCI))
	PushInteger(L, Integer(0))
	return 5
}

// t_alloccount is T.alloccount: with no argument it resets the allocation
// count limit (C: countlimit = ~0L when lua_isnone(L,1)); with an argument
// it sets it (C: cast(unsigned long, luaL_checkinteger)). The QUERY form is
// T.totalmem, which already returns (total, numblocks, maxmem).
func t_alloccount(L *State) int {
	mc := getMemcontrol(L)
	if mc != nil {
		if IsNone(L, 1) {
			mc.CountLimit = ^uint64(0)
		} else {
			mc.CountLimit = uint64(LuaL_CheckInteger(L, 1))
		}
	}
	return 0
}

// t_totalmem is T.totalmem: without an argument it returns (total,
// numblocks, maxmem); with a number it SETS the memory limit (C: limit 0
// means ULONG_MAX); with a string it's a per-type count query.
func t_totalmem(L *State) int {
	mc := getMemcontrol(L)
	if mc != nil {
		if IsNone(L, 1) {
			PushInteger(L, Integer(mc.Total))
			PushInteger(L, Integer(mc.NumBlocks))
			PushInteger(L, Integer(mc.MaxMem))
			return 3
		} else if IsNumber(L, 1) != 0 {
			limit := uint64(LuaL_CheckInteger(L, 1))
			if limit == 0 {
				limit = ^uint64(0)
			}
			mc.MemLimit = limit
			return 0
		} else {
			// C: strcmp(t, ttypename(i)) — count of objects of that type.
			tstr := LuaL_CheckString(L, 1)
			kind := -1
			for i := 0; i < LUA_NUMTYPES; i++ {
				if goString(tstr) == ttypename(i) {
					kind = i
					break
				}
			}
			if kind < 0 {
				return LuaL_Error(L, bytePtrFromString("unknown type '%s'"), tstr)
			}
			PushInteger(L, Integer(mc.ObjCount[kind]))
			return 1
		}
	}
	PushInteger(L, 0)
	PushInteger(L, 0)
	PushInteger(L, 0)
	return 3
}

// t_allocfailnext is T.allocfailnext: always enables a single allocation
// failure (C ignores its argument).
func t_allocfailnext(L *State) int {
	mc := getMemcontrol(L)
	if mc != nil {
		mc.FailNext = 1
	}
	return 0
}

// getMemcontrol finds the allocator's Memcontrol from the state.
func getMemcontrol(L *State) *Memcontrol {
	ud := G(L).Ud
	if mc, ok := ud.(*Memcontrol); ok {
		return mc
	}
	return nil
}

// t_checkmemory is T.checkmemory: no-op in Go port.
func t_checkmemory(L *State) int {
	return 0
}

// t_newstate is T.newstate: create a new state with the same allocator.
func t_newstate(L *State) int {
	var ud any
	f := GetAllocf(L, &ud)
	L1 := NewState(f, ud, 0)
	if L1 != nil {
		PushLightUserdata(L, unsafe.Pointer(L1))
	} else {
		PushNil(L)
	}
	return 1
}

// t_closestate is T.closestate.
func t_closestate(L *State) int {
	L1 := (*State)(ToUserdata(L, 1))
	if L1 != nil {
		lua_close(L1)
	}
	return 0
}

// t_loadlib is T.loadlib (load selected libs on another state).
func t_loadlib(L *State) int {
	L1 := (*State)(ToUserdata(L, 1))
	load := int(LuaL_CheckInteger(L, 2))
	preload := int(LuaL_CheckInteger(L, 3))
	OpenSelectedLibs(L1, load, preload)
	return 0
}

// t_doremote is T.doremote: run code on another state.
func t_doremote(L *State) int {
	L1 := (*State)(ToUserdata(L, 1))
	var lcode uint64
	code := LuaL_CheckLString(L, 2, &lcode)
	SetTop(L1, 0)
	status := LuaL_LoadBufferX(L1, code, lcode, code, bytePtrFromString("t"))
	if status == LUA_OK {
		status = PCall(L1, 0, LUA_MULTRET, 0)
	}
	if status != LUA_OK {
		PushNil(L)
		PushString(L, ToLString(L1, -1, nil))
		PushInteger(L, Integer(status))
		return 3
	}
	i := 0
	for {
		i++
		if IsNone(L1, i) {
			break
		}
		PushString(L, ToLString(L1, i, nil))
	}
	SetTop(L1, i-1)
	return i - 1
}

// t_d2s_alias is reserved.

// ---- lib2 test module (libs/lib22.c) ---------------------------------------

// strBlk is the C 'struct STR' allocation header used by newstr. In Go it is
// Go-side metadata; the string bytes live in the block allocated by the Lua
// allocator and are released through falloc.
type strBlk struct {
	ud     any
	allocf Alloc
}

// t_freestr is the external-string deallocation function (lib22.c t_freestr).
func t_freestr(ud any, ptr unsafe.Pointer, osize, nsize uintptr) unsafe.Pointer {
	blk := (*strBlk)(unsafe.Add(ptr, -int(unsafe.Sizeof(strBlk{}))))
	blk.allocf(blk.ud, unsafe.Pointer(blk), unsafe.Sizeof(strBlk{})+osize, 0)
	return nil
}

// luaopen_lib2 opens the lib2-v2 test module (lib22.c).
func luaopen_lib2(L *State) int {
	// lua_settop(L, 2); lua_setglobal(L, "y"); lua_setglobal(L, "x");
	if GetTop(L) >= 2 {
		PushValue(L, 2)
		SetGlobal(L, bytePtrFromString("y"))
		PushValue(L, 1)
		SetGlobal(L, bytePtrFromString("x"))
	}
	// initstr: create an external string and keep it in the registry.
	LuaL_GetSubTable(L, LUA_REGISTRYINDEX, bytePtrFromString("T_REF"))
	luaPushexternalstring(L, unsafe.SliceData([]byte("012345678901234567890123456789012345678901234567890123456789")),
		uint64(60), nil, nil)
	SetField(L, -2, bytePtrFromString("initstr"))
	Pop(L, 1)
	// luaL_newlib(L, funcs)
	LuaL_NewLib(L, []LuaL_Reg{
		{"id", func(L *State) int {
			PushBoolean(L, 1)
			Insert(L, 1)
			return GetTop(L)
		}},
		{"newstr", func(L *State) int {
			var l uint64
			str := LuaL_CheckLString(L, 1, &l)
			allocf := GetAllocf(L, nil)
			// Go port: use luaS_newextlstr with a Go-heap copy (external
			// strings in the Go port are backed by Go memory; the C code
			// allocates a header+bytes block, the Go port keeps it simple).
			raw := allocf(G(L).Ud, nil, 0, uintptr(l)+1)
			if raw == nil {
				PushString(L, bytePtrFromString("not enough memory"))
				Error(L)
			}
			Memcpy(raw, unsafe.Pointer(str), uint64(l))
			*(*byte)(unsafe.Add(raw, uintptr(l))) = 0
			luaPushexternalstring(L, (*byte)(raw), l, nil, nil)
			return 1
		}},
		{"", nil},
	})
	return 1
}

// RegisterLib2Module installs lib2-v2 into package.preload for the phase9
// runner, mirroring the C test suite's libs/lib22.c loaded through require.
func RegisterLib2Module(L *State) {
	LuaL_GetSubTable(L, LUA_REGISTRYINDEX, bytePtrFromString(LUA_PRELOAD_TABLE))
	PushCClosure(L, luaopen_lib2, 0)
	SetField(L, -2, bytePtrFromString("lib2-v2"))
	Pop(L, 1)
}

// ---- Additional T functions (ltests.c) --------------------------------------

// t_hash is T.hash (ltests.c hash_query).
func t_hash(L *State) int {
	if IsNone(L, 2) {
		LuaL_ArgCheck(L, Type(L, 1) == LUA_TSTRING, 1, bytePtrFromString("string expected"))
		ts := tsvalue(index2value(L, 1))
		if ts.TT == lu_byte(LUA_VLNGSTR) {
			luaS_hashlongstr(ts) // make sure long string has a hash
		}
		PushInteger(L, Integer(ts.Hash))
	} else {
		o := index2value(L, 1)
		LuaL_CheckType(L, 2, LUA_TTABLE)
		t := hvalue(index2value(L, 2))
		node := luaH_mainposition(t, o)
		PushInteger(L, Integer(nodeDiff(node, &t.Node[0])))
	}
	return 1
}

// t_externKstr is T.externKstr (ltests.c externKstr): external string using
// the source buffer directly (no allocation).
func t_externKstr(L *State) int {
	var l uint64
	s := LuaL_CheckLString(L, 1, &l)
	luaPushexternalstring(L, s, l, nil, nil)
	return 1
}

// t_externstr is T.externstr (ltests.c externstr).
func t_externstr(L *State) int {
	var l uint64
	s := LuaL_CheckLString(L, 1, &l)
	allocf := GetAllocf(L, nil)
	raw := allocf(G(L).Ud, nil, 0, uintptr(l)+1)
	if raw == nil {
		PushString(L, bytePtrFromString("not enough memory"))
		Error(L)
	}
	Memcpy(raw, unsafe.Pointer(s), uint64(l))
	*(*byte)(unsafe.Add(raw, uintptr(l))) = 0
	luaPushexternalstring(L, (*byte)(raw), l, allocf, G(L).Ud)
	return 1
}

// t_querytab is T.querytab (ltests.c table_query).
func t_querytab(L *State) int {
	LuaL_CheckType(L, 1, LUA_TTABLE)
	t := hvalue(index2value(L, 1))
	i := int(LuaL_OptInteger(L, 2, -1))
	asize := t.Asize
	if i == -1 {
		PushInteger(L, Integer(asize))
		PushInteger(L, Integer(allocsizenode(t)))
		if asize > 0 {
			PushInteger(L, Integer(int(*lenhint(t))))
		} else {
			PushInteger(L, 0)
		}
		return 3
	} else if uint32(i) < asize {
		// array entry
		PushValue(L, 1)
		PushInteger(L, Integer(i))
		GetTable(L, -2)
		Remove(L, -2)
		PushInteger(L, Integer(i))
		return 2
	} else if uint32(i)-asize < sizenode(t) {
		n := gnode(t, int(uint32(i)-asize))
		var k TValue
		getnodekey(L, &k, n)
		if !isempty(gval(n)) || ttisnil(&k) || ttisnumber(&k) {
			// key
			setobj(s2v(L.Top.P), &k)
			api_incr_top(L)
			// value
			setobj(s2v(L.Top.P), gval(n))
			api_incr_top(L)
			return 2
		}
		PushNil(L)
		return 1
	}
	PushNil(L)
	return 1
}

// t_gcquery is T.gcquery (ltests.c gc_query).
func t_gcquery(L *State) int {
	g := G(L)
	kind := "genminor"
	if g.Gckind == KGC_INC {
		kind = "inc"
	} else if g.Gckind == KGC_GENMAJOR {
		kind = "genmajor"
	}
	PushString(L, bytePtrFromString(kind))
	PushString(L, bytePtrFromString(statenames[g.Gcstate]))
	PushInteger(L, Integer(gettotalbytes(g)))
	PushInteger(L, Integer(g.GCdebt))
	PushInteger(L, Integer(g.GCmarked))
	PushInteger(L, Integer(g.GCmajorminor))
	return 6
}

// t_gcstate is T.gcstate (ltests.c gc_state).
func t_gcstate(L *State) int {
	g := G(L)
	gcStates := []*byte{
		bytePtrFromString("propagate"), bytePtrFromString("enteratomic"),
		bytePtrFromString("atomic"), bytePtrFromString("sweepallgc"),
		bytePtrFromString("sweepfinobj"), bytePtrFromString("sweeptobefnz"),
		bytePtrFromString("sweepend"), bytePtrFromString("callfin"),
		bytePtrFromString("pause"), nil,
	}
	if IsNone(L, 1) || IsNil(L, 1) {
		// query form
	} else {
		gcStateValues := []int{GCSpropagate, GCSenteratomic, GCSatomic, GCSswpallgc,
			GCSswpfinobj, GCSswptobefnz, GCSswpend, GCScallfin, GCSpause, -1}
		option := gcStateValues[LuaL_CheckOption(L, 1, bytePtrFromString(""), gcStates)]
		if option == -1 {
			// query form: no arg -> just report
		} else {
			if g.Gckind != KGC_INC {
				LuaL_Error(L, bytePtrFromString("cannot change states in generational mode"))
			}
			if option < int(g.Gcstate) { // must cross 'pause'?
				luaC_runtilstate(L, GCSpause, 1)
			}
			luaC_runtilstate(L, option, 0) // do not skip propagation state
			PushString(L, bytePtrFromString(statenames[g.Gcstate]))
			return 1
		}
	}
	PushString(L, bytePtrFromString(statenames[g.Gcstate]))
	return 1
}

var statenames = []string{
	"propagate", "enteratomic", "atomic", "sweepallgc", "sweepfinobj",
	"sweeptobefnz", "sweepend", "callfin", "pause", "",
}

// t_querystr is T.querystr (ltests.c string_query).
func t_querystr(L *State) int {
	tb := &G(L).Strt
	s := int(LuaL_OptInteger(L, 1, 0)) - 1
	if s == -1 {
		PushInteger(L, Integer(tb.Size))
		PushInteger(L, Integer(tb.Nuse))
		return 2
	} else if s < tb.Size {
		n := 0
		for ts := tb.Hash[s]; ts != nil; ts = ts.U.Hnext {
			PushValue(L, 0)
			setsvalue2s(L, L.Top.P, ts)
			api_incr_top(L)
			n++
		}
		return n
	}
	return 0
}

// t_upvalue is T.upvalue (ltests.c upvalue).
func t_upvalue(L *State) int {
	n := int(LuaL_CheckInteger(L, 2))
	LuaL_CheckType(L, 1, LUA_TFUNCTION)
	if IsNone(L, 3) {
		name := GetUpvalue(L, 1, n)
		if name == nil {
			return 0
		}
		PushString(L, name)
		return 2
	}
	name := SetUpvalue(L, 1, n)
	if name == nil {
		return 0
	}
	PushString(L, name)
	return 1
}

// t_gccolor / t_gcage are the GC introspection helpers.
func gcobj(L *State, idx int) *GCObject {
	o := index2value(L, idx)
	if !iscollectable(o) {
		return nil
	}
	return gcvalue(o)
}

func t_gccolor(L *State) int {
	LuaL_CheckAny(L, 1)
	o := gcobj(L, 1)
	var s string
	if o == nil {
		s = "no collectable"
	} else if isdead(G(L), o) {
		s = "dead"
	} else if iswhite(o) {
		s = "white"
	} else if isblack(o) {
		s = "black"
	} else {
		s = "gray"
	}
	PushString(L, bytePtrFromString(s))
	return 1
}

var gennames = []string{"new", "survival", "old0", "old1", "old", "touched1", "touched2"}

func t_gcage(L *State) int {
	LuaL_CheckAny(L, 1)
	o := gcobj(L, 1)
	if o == nil {
		PushString(L, bytePtrFromString("no collectable"))
	} else {
		PushString(L, bytePtrFromString(gennames[getage(o)]))
	}
	return 1
}

// t_limits is T.limits (ltests.c get_limits).
func t_limits(L *State) int {
	NewTable(L, 0, 5)
	PushInteger(L, Integer(1)) // IS32INT
	SetField(L, -2, bytePtrFromString("IS32INT"))
	PushInteger(L, Integer(MAXARG_Ax))
	SetField(L, -2, bytePtrFromString("MAXARG_Ax"))
	PushInteger(L, Integer(MAXARG_Bx))
	SetField(L, -2, bytePtrFromString("MAXARG_Bx"))
	PushInteger(L, Integer(OFFSET_sBx))
	SetField(L, -2, bytePtrFromString("OFFSET_sBx"))
	PushInteger(L, Integer(NUM_OPCODES))
	SetField(L, -2, bytePtrFromString("NUM_OPCODES"))
	return 1
}

// t_listk is T.listk (ltests.c listk).
func t_listk(L *State) int {
	f := index2value(L, 1)
	p := getproto(f)
	NewTable(L, int(p.Sizek), 0)
	ks := protoK(p)
	for i := 0; i < int(p.Sizek); i++ {
		setobj(s2v(L.Top.P), &ks[i])
		api_incr_top(L)
		RawSetI(L, -2, Integer(i+1))
	}
	return 1
}

// buildop builds a printable representation of an instruction (ltests.c).
func buildop(p *Proto, pc int) string {
	i := protoCode(p)[pc]
	o := GET_OPCODE(i)
	name := opnames[o]
	line := 0
	if pc >= 0 && int(p.Sizelineinfo) > pc {
		line = int(protoLineinfo(p)[pc])
	}
	abs := ""
	if line == ABSLINEINFO {
		abs = "(__"
	} else {
		abs = fmt.Sprintf("(%2d", line)
	}
	pre := abs + " - " + fmt.Sprintf("%4d) %4d - ", 0, pc)
	switch getOpMode(int(o)) {
	case OPMODE_iABC:
		kt := ""
		if GETARG_k(i) != 0 {
			kt = " (k)"
		}
		return pre + fmt.Sprintf("%-12s%4d %4d %4d%s", name, GETARG_A(i), GETARG_B(i), GETARG_C(i), kt)
	case OPMODE_ivABC:
		kt := ""
		if GETARG_k(i) != 0 {
			kt = " (k)"
		}
		return pre + fmt.Sprintf("%-12s%4d %4d %4d%s", name, GETARG_A(i), GETARG_vB(i), GETARG_vC(i), kt)
	case OPMODE_iABx:
		return pre + fmt.Sprintf("%-12s%4d %4d", name, GETARG_A(i), GETARG_Bx(i))
	case OPMODE_iAsBx:
		return pre + fmt.Sprintf("%-12s%4d %4d", name, GETARG_A(i), GETARG_sBx(i))
	case OPMODE_iAx:
		return pre + fmt.Sprintf("%-12s%4d", name, GETARG_Ax(i))
	case OPMODE_isJ:
		return pre + fmt.Sprintf("%-12s%4d", name, GETARG_sJ(i))
	}
	return pre + name
}

// t_listcode is T.listcode (ltests.c listcode).
func t_listcode(L *State) int {
	f := index2value(L, 1)
	p := getproto(f)
	NewTable(L, 0, 2)
	PushInteger(L, Integer(p.Maxstacksize))
	SetField(L, -2, bytePtrFromString("maxstack"))
	PushInteger(L, Integer(p.Numparams))
	SetField(L, -2, bytePtrFromString("numparams"))
	code := protoCode(p)
	for pc := 0; pc < len(code); pc++ {
		// C: lua_pushinteger(pc+1); lua_pushstring(buildop(...)); lua_settable(-3)
		PushInteger(L, Integer(pc+1))
		PushString(L, bytePtrFromString(buildop(p, pc)))
		SetTable(L, -3)
	}
	return 1
}

// t_tracegc is T.tracegc (no-op in the Go port).
func t_tracegc(L *State) int {
	return 0
}

// t_resume is T.resume (ltests.c coresume).
func t_resume(L *State) int {
	co := (*State)(ToUserdata(L, 1))
	if co == nil {
		LuaL_ArgError(L, 1, bytePtrFromString("coroutine expected"))
	}
	var nres int
	status := Resume(co, L, 0, &nres)
	if status != LUA_OK && status != LUA_YIELD {
		PushBoolean(L, 0)
		Insert(L, -2)
		return 2
	}
	PushBoolean(L, 1)
	return 1
}

// t_sethook is T.sethook (no-op: hooks run through Go machinery).
func t_sethook(L *State) int {
	return 0
}

// ---- pushuserdata / udataval (integer<->lightuserdata round-trip) -----------

// t_pushuserdata is T.pushuserdata (ltests.c pushuserdata): the integer is
// interpreted directly as a pointer value, exactly like C's
// cast_voidp(cast_sizet(u)). This keeps pushuserdata consistent with
// testC's rawsetp/rawgetp, which use the same integer-as-pointer identity.
func t_pushuserdata(L *State) int {
	u := LuaL_CheckInteger(L, 1)
	PushLightUserdata(L, ptrFromUint(uint64(u)))
	return 1
}

// t_udataval is T.udataval (ltests.c udataval): the pointer is interpreted
// back as an integer, exactly like C's cast_st2S(cast_sizet(p)).
func t_udataval(L *State) int {
	p := ToUserdata(L, 1)
	PushInteger(L, Integer(uintOfPtr(unsafe.Pointer(p))))
	return 1
}

// ---- checkpanic -------------------------------------------------------------

// t_checkpanic is T.checkpanic (ltests.c checkpanic): run an unprotected
// script on a fresh state whose panic function records the error message.
func t_checkpanic(L *State) int {
	var l uint64
	code := goBytes(LuaL_CheckLString(L, 1, &l), int(l))
	paniccode := ""
	if !IsNone(L, 2) && !IsNil(L, 2) {
		var l2 uint64
		paniccode = goBytes(LuaL_CheckLString(L, 2, &l2), int(l2))
	}
	// fresh state with the caller's allocator (arena). The panic code runs on
	// this state so it observes the error state (status/stack), like C.
	var ud any
	f := GetAllocf(L, &ud)
	L1 := NewState(f, ud, 0)
	if L1 == nil {
		PushString(L, bytePtrFromString(MEMERRMSG))
		return 1
	}
	msg := "no errors"
	var b struct {
		msg       string
		paniccode string
		L         *State
	}
	b.msg = ""
	b.paniccode = paniccode
	b.L = L
	// panic handler: record the error message, then run the panic code
	AtPanic(L1, func(L *State) int {
		if Type(L, -1) == LUA_TSTRING {
			var ll uint64
			s := ToLString(L, -1, &ll)
			msg = goBytes(s, int(ll))
		} else {
			msg = "error object is not a string"
		}
		// C's panicback: run the panic code on the error state so it sees the
		// error status/stack. The Go port's panic handler must not re-enter
		// the Lua allocator in ways that recurse, but pushstring/status are
		// safe here.
		if b.paniccode != "" {
			runCscript(L, L, b.paniccode)
			if Type(L, -1) == LUA_TSTRING {
				var ll uint64
				s := ToLString(L, -1, &ll)
				msg = goBytes(s, int(ll))
			}
		}
		return 0
	})
	// run the code unprotected (no pcall) — Go catches via recover in
	// rawrunprotected; emulate by running in a fresh goroutine-like recover.
	func() {
		defer func() {
			if r := recover(); r != nil {
				if _, ok := r.(*LuaError); !ok {
					msg = "PANIC: " + fmt.Sprintf("%v", r)
				}
			}
		}()
		runCscript(L, L1, code)
	}()
	PushString(L, bytePtrFromString(msg))
	lua_close(L1)
	return 1
}

// RegisterPhase8TModule adds the Phase 8 T functions to TModule.
func RegisterPhase8TModule() {
	if _, ok := TModule["ref"]; ok {
		return
	}
	TModule["ref"] = t_ref
	TModule["getref"] = t_getref
	TModule["unref"] = t_unref
	TModule["newuserdata"] = t_newuserdata
	TModule["doonnewstack"] = t_doonnewstack
	TModule["s2d"] = t_s2d
	TModule["d2s"] = t_d2s
	TModule["num2int"] = t_num2int
	TModule["makeseed"] = t_makeseed
	TModule["sizes"] = t_sizes
	TModule["log2"] = t_log2
	TModule["codeparam"] = t_codeparam
	TModule["applyparam"] = t_applyparam
	TModule["trick"] = t_trick
	TModule["stacklevel"] = t_stacklevel
	TModule["alloccount"] = t_alloccount
	TModule["totalmem"] = t_totalmem
	TModule["allocfailnext"] = t_allocfailnext
	TModule["checkmemory"] = t_checkmemory
	TModule["newstate"] = t_newstate
	TModule["closestate"] = t_closestate
	TModule["loadlib"] = t_loadlib
	TModule["doremote"] = t_doremote
	TModule["hash"] = t_hash
	TModule["externstr"] = t_externstr
	TModule["externKstr"] = t_externKstr
	TModule["querytab"] = t_querytab
	TModule["gcquery"] = t_gcquery
	TModule["querystr"] = t_querystr
	TModule["upvalue"] = t_upvalue
	TModule["gccolor"] = t_gccolor
	TModule["gcage"] = t_gcage
	TModule["limits"] = t_limits
	TModule["listk"] = t_listk
	TModule["listcode"] = t_listcode
	TModule["tracegc"] = t_tracegc
	TModule["resume"] = t_resume
	TModule["sethook"] = t_sethook
	TModule["gcstate"] = t_gcstate
	TModule["pushuserdata"] = t_pushuserdata
	TModule["udataval"] = t_udataval
	TModule["checkpanic"] = t_checkpanic
}

func init() {
	RegisterPhase8TModule()
}
