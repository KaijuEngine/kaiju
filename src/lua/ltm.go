// LuaPort: resources/lua-5.5.1/src/ltm.c
//
// 1:1 port of the Lua 5.5.1 tag methods: type names, TM names, gettm,
// gettmbyobj, objtypename, and TM-call helpers.
//
// See PORTING.md for the porting plan and conventions.

package lua

// TMS enum (WARNING: if you change the order, grep "ORDER TM" and "ORDER OP")
const (
	TM_INDEX = iota
	TM_NEWINDEX
	TM_GC
	TM_MODE
	TM_LEN
	TM_EQ // last tag method with fast access
	TM_ADD
	TM_SUB
	TM_MUL
	TM_MOD
	TM_POW
	TM_DIV
	TM_IDIV
	TM_BAND
	TM_BOR
	TM_BXOR
	TM_SHL
	TM_SHR
	TM_UNM
	TM_BNOT
	TM_LT
	TM_LE
	TM_CONCAT
	TM_CALL
	TM_CLOSE
	TM_N // number of elements in the enum
)

// maskflags is a mask with 1 in all fast-access methods.
const maskflags = lu_byte(^uint8(0) >> (8 - (TM_EQ + 1)))

// notm tests whether there is no tagmethod.
func notm(tm *TValue) bool { return ttisnil(tm) }

// checknoTM: whether the metatable has no tag method for event e.
func checknoTM(mt *Table, e int) bool {
	return mt == nil || mt.Flags&(1<<e) != 0
}

// gfasttm gets fast tag method, or nil.
func gfasttm(g *global_State, mt *Table, e int) *TValue {
	if checknoTM(mt, e) {
		return nil
	}
	return luaT_gettm(mt, e, g.Tmname[e])
}

func fasttm(L *State, mt *Table, e int) *TValue { return gfasttm(G(L), mt, e) }

func ttypename(x int) string { return luaT_typenames_[x+1] }

// luaT_typenames_ is the array of type names.
var luaT_typenames_ = [...]string{
	"no value", "nil", "boolean", "userdata", "number",
	"string", "table", "function", "userdata", "thread",
	"upvalue", "proto", "dead key",
}

// luaT_eventname is the array of metamethod names (ORDER TM).
var luaT_eventname = [...]string{
	"__index", "__newindex",
	"__gc", "__mode", "__len", "__eq",
	"__add", "__sub", "__mul", "__mod", "__pow",
	"__div", "__idiv",
	"__band", "__bor", "__bxor", "__shl", "__shr",
	"__unm", "__bnot", "__lt", "__le",
	"__concat", "__call", "__close",
}

// luaT_init initializes the tag-method names.
func luaT_init(L *State) {
	for i := 0; i < TM_N; i++ {
		G(L).Tmname[i] = luaS_newliteral(L, luaT_eventname[i])
		luaC_fix(L, &G(L).Tmname[i].GCObject)
	}
}

// luaT_gettm gets a tag method from a metatable (fast path).
func luaT_gettm(events *Table, event int, ename *TString) *TValue {
	tm := luaH_Hgetshortstr(events, ename)
	lua_assert(event <= TM_EQ)
	if notm(tm) {
		events.Flags |= lu_byte(1 << event)
		return nil
	}
	return tm
}

// luaT_gettmbyobj gets a tag method for an object.
func luaT_gettmbyobj(L *State, o *TValue, event int) *TValue {
	var mt *Table
	switch ttype(o) {
	case LUA_TTABLE:
		mt = hvalue(o).Metatable
	case LUA_TUSERDATA:
		mt = uvalue(o).Metatable
	default:
		mt = G(L).Mt[ttype(o)]
	}
	if mt != nil {
		return luaH_Hgetshortstr(mt, G(L).Tmname[event])
	}
	return &G(L).Nilvalue
}

// luaT_objtypename returns the name of the type of an object.
func luaT_objtypename(L *State, o *TValue) *byte {
	var mt *Table
	if (ttistable(o) && hvalue(o).Metatable != nil) ||
		(ttisfulluserdata(o) && uvalue(o).Metatable != nil) {
		if ttistable(o) {
			mt = hvalue(o).Metatable
		} else {
			mt = uvalue(o).Metatable
		}
		name := luaH_Hgetshortstr(mt, luaS_newliteral(L, "__name"))
		if ttisstring(name) {
			return getstr(tsvalue(name))
		}
	}
	return bytePtrFromString(ttypename(ttype(o)))
}

func bytePtrFromString(s string) *byte {
	// C strings are NUL-terminated; make a copy with the terminator so
	// strchr/cstrlen never walk past the Go allocation (checkptr-safe).
	b := make([]byte, len(s)+1)
	copy(b, s)
	return &b[0]
}

// luaT_callTM calls a metamethod with three arguments.
func luaT_callTM(L *State, f *TValue, p1, p2, p3 *TValue) {
	func_ := L.Top.P
	setobj2s(L, func_, f)
	setobj2s(L, stackAdvance(func_, 1), p1)
	setobj2s(L, stackAdvance(func_, 2), p2)
	setobj2s(L, stackAdvance(func_, 3), p3)
	L.Top.P = stackAdvance(func_, 4)
	if isLuacode(L.CI) {
		luaD_call(L, func_, 0)
	} else {
		luaD_callnoyield(L, func_, 0)
	}
}

// luaT_callTMres calls a metamethod returning its result.
func luaT_callTMres(L *State, f, p1, p2 *TValue, res *StackValue) lu_byte {
	result := savestack(L, res)
	func_ := L.Top.P
	setobj2s(L, func_, f)
	setobj2s(L, stackAdvance(func_, 1), p1)
	setobj2s(L, stackAdvance(func_, 2), p2)
	L.Top.P = stackAdvance(func_, 3)
	if isLuacode(L.CI) {
		luaD_call(L, func_, 1)
	} else {
		luaD_callnoyield(L, func_, 1)
	}
	res = restorestack(L, result)
	// C: setobjs2s(L, res, --L->top.p);  (decrement top, move result)
	L.Top.P = stackPrev(L.Top.P)
	setobjs2s(L, res, L.Top.P)
	return lu_byte(ttypetag(s2v(res)))
}

func callbinTM(L *State, p1, p2 *TValue, res *StackValue, event int) int {
	tm := luaT_gettmbyobj(L, p1, event)
	if notm(tm) {
		tm = luaT_gettmbyobj(L, p2, event)
	}
	if notm(tm) {
		return -1
	}
	return int(luaT_callTMres(L, tm, p1, p2, res))
}

func luaT_trybinTM(L *State, p1, p2 *TValue, res *StackValue, event int) {
	if callbinTM(L, p1, p2, res, event) < 0 {
		switch event {
		case TM_BAND, TM_BOR, TM_BXOR, TM_SHL, TM_SHR, TM_BNOT:
			if ttisnumber(p1) && ttisnumber(p2) {
				luaG_tointerror(L, p1, p2)
			} else {
				luaG_opinterror(L, p1, p2, bytePtrFromString("perform bitwise operation on"))
			}
			fallthrough
		default:
			luaG_opinterror(L, p1, p2, bytePtrFromString("perform arithmetic on"))
		}
	}
}

func luaT_tryconcatTM(L *State) {
	p1 := stackPrev(stackPrev(L.Top.P))
	if callbinTM(L, s2v(p1), s2v(stackAdvance(p1, 1)), p1, TM_CONCAT) < 0 {
		luaG_concaterror(L, s2v(p1), s2v(stackAdvance(p1, 1)))
	}
}

func luaT_trybinassocTM(L *State, p1, p2 *TValue, flip int, res *StackValue, event int) {
	if flip != 0 {
		luaT_trybinTM(L, p2, p1, res, event)
	} else {
		luaT_trybinTM(L, p1, p2, res, event)
	}
}

func luaT_trybiniTM(L *State, p1 *TValue, i2 Integer, flip int, res *StackValue, event int) {
	var aux TValue
	setivalue(&aux, i2)
	luaT_trybinassocTM(L, p1, &aux, flip, res, event)
}

// luaT_callorderTM calls an order metamethod.
func luaT_callorderTM(L *State, p1, p2 *TValue, event int) int {
	tag := callbinTM(L, p1, p2, L.Top.P, event)
	if tag >= 0 {
		return boolToInt(!tagisfalse(tag))
	}
	luaG_ordererror(L, p1, p2)
	return 0
}

func luaT_callorderiTM(L *State, p1 *TValue, v2 int, flip, isfloat, event int) int {
	var aux TValue
	var p2 *TValue
	if isfloat != 0 {
		setfltvalue(&aux, Number(v2))
	} else {
		setivalue(&aux, Integer(v2))
	}
	if flip != 0 {
		p2 = p1
		p1 = &aux
	} else {
		p2 = &aux
	}
	return luaT_callorderTM(L, p1, p2, event)
}

func tagisfalse(tag int) bool { return tag == LUA_VFALSE || novariant(lu_byte(tag)) == LUA_TNIL }

func l_isfalse(o *TValue) bool { return ttisfalse(o) || ttisnil(o) }

// ---- Vararg helpers ----------------------------------------------------------

func createvarargtab(L *State, f *StackValue, n int) {
	var key, value TValue
	t := luaH_new(L)
	sethvalue(L, s2v(L.Top.P), t)
	L.Top.P = stackAdvance(L.Top.P, 1)
	luaH_resize(L, t, uint32(n), 1)
	setsvalue(L, &key, luaS_newliteral(L, "n"))
	setivalue(&value, Integer(n))
	luaH_set(L, t, &key, &value)
	for i := 0; i < n; i++ {
		luaH_setint(L, t, Integer(i)+1, s2v(stackAdvance(f, i)))
	}
	luaC_checkGC(L)
}

func buildhiddenargs(L *State, ci *CallInfo, p *Proto, totalargs, nfixparams, nextra int) {
	ci.U.L.Nextraargs = nextra
	luaD_checkstack(L, int(p.Maxstacksize)+1)
	setobjs2s(L, L.Top.P, ci.Func.P)
	L.Top.P = stackAdvance(L.Top.P, 1)
	for i := 1; i <= nfixparams; i++ {
		setobjs2s(L, L.Top.P, stackAdvance(ci.Func.P, i))
		L.Top.P = stackAdvance(L.Top.P, 1)
		setnilvalue2s(stackAdvance(ci.Func.P, i))
	}
	ci.Func.P = stackAdvance(ci.Func.P, totalargs+1)
	ci.Top.P = stackAdvance(ci.Top.P, totalargs+1)
}

func luaT_adjustvarargs(L *State, ci *CallInfo, p *Proto) {
	totalargs := stackDiff(L.Top.P, ci.Func.P) - 1
	nfixparams := int(p.Numparams)
	nextra := totalargs - nfixparams
	if p.Flag&PF_VATAB != 0 {
		lua_assert(p.Flag&PF_VAHID == 0)
		createvarargtab(L, stackAdvance(ci.Func.P, nfixparams+1), nextra)
		setobjs2s(L, stackAdvance(ci.Func.P, nfixparams+1), stackPrev(L.Top.P))
	} else {
		lua_assert(p.Flag&PF_VAHID != 0)
		buildhiddenargs(L, ci, p, totalargs, nfixparams, nextra)
		setnilvalue2s(stackAdvance(ci.Func.P, nfixparams+1))
	}
}

func luaT_getvararg(ci *CallInfo, ra *StackValue, rc *TValue) {
	nextra := ci.U.L.Nextraargs
	var n Integer
	if luaV_tointegerns(rc, &n, F2Ieq) != 0 {
		if uint64(n)-1 < uint64(nextra) {
			slot := stackAdvance(ci.Func.P, -nextra+int(n)-1)
			setobjs2s(nil, ra, slot)
			return
		}
	} else if ttisstring(rc) {
		strlen := uint64(0)
		s := getlstr(tsvalue(rc), &strlen)
		if strlen == 1 && byteAt(s, 0) == 'n' {
			setivalue(s2v(ra), Integer(nextra))
			return
		}
	}
	setnilvalue2s(ra)
}

func getnumargs(L *State, ci *CallInfo, h *Table) int {
	if h == nil {
		return ci.U.L.Nextraargs
	}
	var res TValue
	if luaH_getshortstr(h, luaS_newliteral(L, "n"), &res) != lu_byte(LUA_VNUMINT) ||
		uint64(ivalue(&res)) > uint64(^uint32(0)>>1) {
		luaG_runerror(L, "vararg table has no proper 'n'")
	}
	return int(ivalue(&res))
}

func luaT_getvarargs(L *State, ci *CallInfo, where *StackValue, wanted, vatab int) {
	var h *Table
	if vatab < 0 {
		h = nil
	} else {
		h = hvalue(s2v(stackAdvance(ci.Func.P, vatab+1)))
	}
	nargs := getnumargs(L, ci, h)
	touse := 0
	if wanted < 0 {
		touse = nargs
		wanted = nargs
		where = checkstackp(L, nargs, where)
		L.Top.P = stackAdvance(where, nargs)
	} else {
		if nargs > wanted {
			touse = wanted
		} else {
			touse = nargs
		}
	}
	var i int
	if h == nil {
		for i = 0; i < touse; i++ {
			setobjs2s(L, stackAdvance(where, i), stackAdvance(ci.Func.P, -nargs+i))
		}
	} else {
		for i = 0; i < touse; i++ {
			tag := luaH_getint(h, Integer(i)+1, s2v(stackAdvance(where, i)))
			if tagisempty(tag) {
				setnilvalue2s(stackAdvance(where, i))
			}
		}
	}
	for ; i < wanted; i++ {
		setnilvalue2s(stackAdvance(where, i))
	}
}

// checkstackp checks/guarantees stack space for n more elements relative to
// the current top, and returns the (possibly moved) pointer 'p' (C macro
// checkstackp uses StkIdRel to restore 'p' after luaD_growstack).
func checkstackp(L *State, n int, p *StackValue) *StackValue {
	if stackDiff(L.StackLast.P, L.Top.P) <= n {
		saved := savestack(L, p)
		luaD_growstack(L, n, 1)
		return restorestack(L, saved)
	}
	return p
}

func luaC_checkGC(L *State) {
	if G(L).GCdebt <= 0 {
		luaC_step(L)
	}
}
