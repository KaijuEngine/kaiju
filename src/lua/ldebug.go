// LuaPort: resources/lua-5.5.1/src/ldebug.c
//
// 1:1 port of the Lua 5.5.1 debug interface: line/abslineinfo lookups,
// error raising (luaG_runerror, typeerror, etc.), symbol resolution for
// error messages, and the debug API (lua_getstack/getinfo/getlocal/sethook...).
//
// See PORTING.md for the porting plan and conventions.

package lua

import (
	"strings"
	"unsafe"
)

const ABSLINEINFO = -0x80

const MAXIWTHABS = 128
// Debug is lua_Debug (public API).
type Debug struct {
	Event           int
	Name            string // (n)
	Namewhat        string // (n) 'global', 'local', 'field', 'method'
	What            string // (S) 'Lua', 'C', 'main', 'tail'
	Source          string // (S)
	SrcLen          uint64 // (S)
	Currentline     int    // (l)
	Linedefined     int    // (S)
	Lastlinedefined int    // (S)
	Nups            byte   // (u)
	Nparams         byte   // (u)
	Isvararg        byte   // (u)
	Extraargs       byte   // (t)
	Istailcall      byte   // (t)
	Ftransfer       int    // (r) index of first value transferred
	Ntransfer       int    // (r) number of transferred values
	ShortSrc        [LUA_IDSIZE]byte // (S)
	ICi             *CallInfo        // active function (private)
}

const (
	strlocal = "local"
	strupval = "upvalue"
)

// LuaClosure tests whether cl is a Lua closure (macro in C).
func LuaClosure(cl *Closure) bool {
	return cl != nil && cl.C.TT == lu_byte(LUA_VLCL)
}

// pcRel converts a program counter to a relative offset.
// C pointer subtraction divides by sizeof(Instruction); Go needs a byte
// division (see PORTING.md decision 4: byte layout not required, but sizes
// still matter for index arithmetic).
func pcRel(pc *Instruction, p *Proto) int {
	return int(uintptr(unsafe.Pointer(pc))-uintptr(unsafe.Pointer(p.Code)))/int(unsafe.Sizeof(Instruction(0))) - 1
}

// ciFunc gets the active Lua function (given call info).
func ciFunc(ci *CallInfo) *LClosure {
	if !ttisclosure(s2v(ci.Func.P)) {
		return nil
	}
	return clLvalue(s2v(ci.Func.P))
}

func resethookcount(L *State) { L.Hookcount = L.Basehookcount }

// ---- Line lookups -----------------------------------------------------------

// luaG_getfuncline gets the line corresponding to instruction 'pc'.
func luaG_getfuncline(f *Proto, pc int) int {
	if f.Lineinfo == nil { // no debug information?
		return -1
	}
	var basepc int
	baseline := getbaseline(f, pc, &basepc)
	for basepc++; basepc <= pc; basepc++ {
		lua_assert(protoLineinfo(f)[basepc] != ls_byte(ABSLINEINFO))
		baseline += int(protoLineinfo(f)[basepc])
	}
	return baseline
}

func getbaseline(f *Proto, pc int, basepc *int) int {
	if f.Sizeabslineinfo == 0 || pc < int(protoAbslineinfo(f)[0].Pc) {
		*basepc = -1
		return f.Linedefined
	}
	i := pc/MAXIWTHABS - 1
	if i < 0 {
		i = 0
	}
	for i+1 < f.Sizeabslineinfo && pc >= int(protoAbslineinfo(f)[i+1].Pc) {
		i++
	}
	if i >= f.Sizeabslineinfo {
		// Defensive: inconsistent pc/proto state (should not happen); clamp.
		i = int(f.Sizeabslineinfo) - 1
	}
	*basepc = int(protoAbslineinfo(f)[i].Pc)
	return int(protoAbslineinfo(f)[i].Line)
}

func getcurrentline(ci *CallInfo) int {
	lua_assert(isLua(ci))
	return luaG_getfuncline(ciFunc(ci).P, currentpc(ci))
}

func currentpc(ci *CallInfo) int {
	return pcRel(ci.U.L.Savedpc, ciFunc(ci).P)
}

func settraps(ci *CallInfo) {
	for ; ci != nil; ci = ci.Previous {
		if isLua(ci) {
			ci.U.L.Trap = true
		}
	}
}

// ---- Debug API (lua_sethook etc.) -------------------------------------------

func sethook(L *State, func_ Hook, mask int, count int) {
	if func_ == nil || mask == 0 { // turn off hooks?
		mask = 0
		func_ = nil
	}
	L.Hook = func_
	L.Basehookcount = count
	resethookcount(L)
	L.Hookmask = mask
	if mask != 0 {
		settraps(L.CI)
	}
}

func gethook(L *State) Hook          { return L.Hook }
func gethookmask(L *State) int       { return L.Hookmask }
func gethookcount(L *State) int      { return L.Basehookcount }

func getstack(L *State, level int, ar *Debug) int {
	if level < 0 {
		return 0
	}
	ci := L.CI
	for ; level > 0 && ci != &L.BaseCI; ci = ci.Previous {
		level--
	}
	if level == 0 && ci != &L.BaseCI {
		ar.ICi = ci
		return 1
	}
	return 0
}

func upvalname(p *Proto, uv int) *byte {
	var s *TString
	if uv < p.Sizeupvalues {
		s = protoUpvalues(p)[uv].Name
	}
	if s == nil {
		return bytePtrFromString("?")
	}
	return getstr(s)
}

func findvararg(ci *CallInfo, n int, pos **StackValue) *byte {
	if getproto(s2v(ci.Func.P)).Flag&PF_VAHID != 0 {
		nextra := ci.U.L.Nextraargs
		if n >= -nextra { // 'n' is negative
			*pos = stackAdvance(ci.Func.P, -nextra-(n+1))
			return bytePtrFromString("(vararg)")
		}
	}
	return nil
}

// luaG_findlocal finds a local variable name.
func luaG_findlocal(L *State, ci *CallInfo, n int, pos **StackValue) *byte {
	base := stackAdvance(ci.Func.P, 1)
	var name *byte
	if isLua(ci) {
		if n < 0 { // access to vararg values?
			return findvararg(ci, n, pos)
		}
		name = luaF_getlocalname(ciFunc(ci).P, n, currentpc(ci))
	}
	if name == nil { // no 'standard' name?
		var limit *StackValue
		if ci == L.CI {
			limit = L.Top.P
		} else {
			limit = ci.Next.Func.P
		}
		if stackDiff(limit, base) >= n && n > 0 { // is 'n' inside 'ci' stack?
			if isLua(ci) {
				name = bytePtrFromString("(temporary)")
			} else {
				name = bytePtrFromString("(C temporary)")
			}
		} else {
			return nil
		}
	}
	if pos != nil {
		*pos = stackAdvance(base, n-1)
	}
	return name
}

func getlocal(L *State, ar *Debug, n int) *byte {
	var name *byte
	if ar == nil { // information about non-active function?
		if !ttisLclosure(s2v(stackPrev(L.Top.P))) { // not a Lua function?
			name = nil
		} else {
			name = luaF_getlocalname(clLvalue(s2v(stackPrev(L.Top.P))).P, n, 0)
		}
	} else {
		var pos *StackValue
		name = luaG_findlocal(L, ar.ICi, n, &pos)
		if name != nil {
			setobjs2s(L, L.Top.P, pos)
			api_incr_top(L)
		}
	}
	return name
}

func setlocal(L *State, ar *Debug, n int) *byte {
	var pos *StackValue
	name := luaG_findlocal(L, ar.ICi, n, &pos)
	if name != nil {
		setobjs2s(L, pos, stackPrev(L.Top.P))
		L.Top.P = stackPrev(L.Top.P)
	}
	return name
}

func funcinfo(ar *Debug, cl *GCObject) {
	if cl == nil || cl.TT == lu_byte(LUA_VCCL) || cl.TT == lu_byte(LUA_VLCF) || cl.TT == 0 {
		ar.Source = "=[C]"
		ar.SrcLen = uint64(len("=[C]"))
		ar.Linedefined = -1
		ar.Lastlinedefined = -1
		ar.What = "C"
	} else {
		p := (*LClosure)(unsafe.Pointer(cl)).P
		if p.Source != nil {
			ar.Source = goBytes(getlstr(p.Source, &ar.SrcLen), int(ar.SrcLen))
		} else {
			ar.Source = "=?"
			ar.SrcLen = uint64(len("=?"))
		}
		ar.Linedefined = p.Linedefined
		ar.Lastlinedefined = p.Lastlinedefined
		if ar.Linedefined == 0 {
			ar.What = "main"
		} else {
			ar.What = "Lua"
		}
	}
	luaO_chunkid((*byte)(unsafe.Pointer(&ar.ShortSrc[0])), bytePtrFromString(ar.Source), ar.SrcLen)
}

func nextline(p *Proto, currentline int, pc int) int {
	if protoLineinfo(p)[pc] != ls_byte(ABSLINEINFO) {
		return currentline + int(protoLineinfo(p)[pc])
	}
	return luaG_getfuncline(p, pc)
}

func collectvalidlines(L *State, f *GCObject) {
	if f == nil || f.TT != lu_byte(LUA_VLCL) {
		setnilvalue2s(L.Top.P)
		api_incr_top(L)
		return
	}
	p := (*LClosure)(unsafe.Pointer(f)).P
	currentline := p.Linedefined
	t := luaH_new(L)
	sethvalue2s(L, L.Top.P, t)
	api_incr_top(L)
	if p.Lineinfo != nil {
		var v TValue
		setbtvalue(&v)
		i := 0
		if isvararg(p) {
			lua_assert(GET_OPCODE(protoCode(p)[0]) == OP_VARARGPREP)
			currentline = nextline(p, currentline, 0)
			i = 1
		}
		for ; i < p.Sizelineinfo; i++ {
			currentline = nextline(p, currentline, i)
			luaH_setint(L, t, Integer(currentline), &v)
		}
	}
}

func getfuncname(L *State, ci *CallInfo, name **byte) *byte {
	if ci != nil && ci.Callstatus&CIST_TAIL == 0 {
		return funcnamefromcall(L, ci.Previous, name)
	}
	return nil
}

func auxgetinfo(L *State, what string, ar *Debug, f *GCObject, ci *CallInfo) int {
	status := 1
	for _, w := range what {
		switch w {
		case 'S':
			funcinfo(ar, f)
		case 'l':
			if ci != nil && isLua(ci) {
				if f != nil && f.TT == lu_byte(LUA_VLCL) {
					ar.Currentline = getcurrentline(ci)
				} else {
					ar.Currentline = -1
				}
			} else {
				ar.Currentline = -1
			}
		case 'u':
			if f == nil {
				ar.Nups = 0
			} else {
				if f.TT == lu_byte(LUA_VLCL) {
					ar.Nups = (*LClosure)(unsafe.Pointer(f)).Nupvalues
				} else {
					ar.Nups = (*CClosure)(unsafe.Pointer(f)).Nupvalues
				}
			}
			if f == nil || f.TT != lu_byte(LUA_VLCL) {
				ar.Isvararg = 1
				ar.Nparams = 0
			} else {
				if isvararg((*LClosure)(unsafe.Pointer(f)).P) {
					ar.Isvararg = 1
				} else {
					ar.Isvararg = 0
				}
				ar.Nparams = (*LClosure)(unsafe.Pointer(f)).P.Numparams
			}
		case 't':
			if ci != nil {
				if ci.Callstatus&CIST_TAIL != 0 {
					ar.Istailcall = 1
				} else {
					ar.Istailcall = 0
				}
				ar.Extraargs = byte((ci.Callstatus & MAX_CCMT) >> CIST_CCMT)
			} else {
				ar.Istailcall = 0
				ar.Extraargs = 0
			}
		case 'n':
			// C: ar->namewhat = getfuncname(L, ci, &ar->name);  (guards
			// against ci == NULL and ci->previous, unlike funcnamefromcall)
			var name *byte
			kind := getfuncname(L, ci, &name)
			if kind == nil {
				ar.Namewhat = ""
				ar.Name = ""
			} else {
				ar.Namewhat = goBytes(kind, int(cstrlen(kind)))
				ar.Name = goBytes(name, int(cstrlen(name)))
			}
		case 'r':
			if ci == nil || ci.Callstatus&CIST_HOOKED == 0 {
				ar.Ftransfer = 0
				ar.Ntransfer = 0
			} else {
				ar.Ftransfer = L.Transferinfo.Ftransfer
				ar.Ntransfer = L.Transferinfo.Ntransfer
			}
		case 'L', 'f': // handled by lua_getinfo
		default:
			status = 0
		}
	}
	return status
}

func getinfo(L *State, what string, ar *Debug) int {
	var cl *GCObject
	var ci *CallInfo
	var func_ *TValue
	if len(what) > 0 && what[0] == '>' {
		ci = nil
		func_ = s2v(stackPrev(L.Top.P))
		what = what[1:]
		L.Top.P = stackPrev(L.Top.P)
	} else {
		ci = ar.ICi
		func_ = s2v(ci.Func.P)
	}
	if ttisclosure(func_) {
		cl = gcvalue(func_)
	} else {
		cl = nil
	}
	status := auxgetinfo(L, what, ar, cl, ci)
	if strings.ContainsRune(what, 'f') {
		setobj2s(L, L.Top.P, func_)
		api_incr_top(L)
	}
	if strings.ContainsRune(what, 'L') {
		collectvalidlines(L, cl)
	}
	return status
}

// ---- Symbolic execution -------------------------------------------------------

func filterpc(pc int, jmptarget int) int {
	if pc < jmptarget {
		return -1
	}
	return pc
}

func findsetreg(p *Proto, lastpc int, reg int) int {
	pc := 0
	setreg := -1
	jmptarget := 0
	if testMMMode(GET_OPCODE(protoCode(p)[lastpc])) {
		lastpc--
	}
	for ; pc < lastpc; pc++ {
		i := protoCode(p)[pc]
		op := GET_OPCODE(i)
		a := GETARG_A(i)
		change := false
		switch op {
		case OP_LOADNIL:
			b := GETARG_B(i)
			change = a <= reg && reg <= a+b
		case OP_TFORCALL:
			change = reg >= a+2
		case OP_CALL, OP_TAILCALL:
			change = reg >= a
		case OP_JMP:
			b := GETARG_sJ(i)
			dest := pc + 1 + b
			if dest <= lastpc && dest > jmptarget {
				jmptarget = dest
			}
			change = false
		default:
			change = testAMode(op) && reg == a
		}
		if change {
			setreg = filterpc(pc, jmptarget)
		}
	}
	return setreg
}

func kname(p *Proto, index int, name **byte) *byte {
	kvalue := &protoK(p)[index]
	if ttisstring(kvalue) {
		*name = getstr(tsvalue(kvalue))
		return bytePtrFromString("constant")
	}
	*name = bytePtrFromString("?")
	return nil
}

func basicgetobjname(p *Proto, ppc *int, reg int, name **byte) *byte {
	pc := *ppc
	*name = luaF_getlocalname(p, reg+1, pc)
	if *name != nil {
		return bytePtrFromString(strlocal)
	}
	pc = findsetreg(p, pc, reg)
	*ppc = pc
	if pc != -1 {
		i := protoCode(p)[pc]
		op := GET_OPCODE(i)
		switch op {
		case OP_MOVE:
			b := GETARG_B(i)
			if b < GETARG_A(i) {
				return basicgetobjname(p, ppc, b, name)
			}
		case OP_GETUPVAL:
			*name = upvalname(p, GETARG_B(i))
			return bytePtrFromString(strupval)
		case OP_LOADK:
			return kname(p, GETARG_Bx(i), name)
		case OP_LOADKX:
			return kname(p, GETARG_Ax(protoCode(p)[pc+1]), name)
		}
	}
	return nil
}

func rname(p *Proto, pc int, c int, name **byte) {
	what := basicgetobjname(p, &pc, c, name)
	if what == nil || *what != 'c' {
		*name = bytePtrFromString("?")
	}
}

func isEnv(p *Proto, pc int, i Instruction, isup int) *byte {
	t := GETARG_B(i)
	var name *byte
	if isup != 0 {
		name = upvalname(p, t)
	} else {
		what := basicgetobjname(p, &pc, t, &name)
		// C: if (what != strlocal && what != strupval) name = NULL;
		if what == nil || (goBytes(what, int(cstrlen(what))) != strlocal && goBytes(what, int(cstrlen(what))) != strupval) {
			name = nil
		}
	}
	if name != nil && goBytes(name, int(cstrlen(name))) == LUA_ENV {
		return bytePtrFromString("global")
	}
	return bytePtrFromString("field")
}

func getobjname(p *Proto, lastpc int, reg int, name **byte) *byte {
	kind := basicgetobjname(p, &lastpc, reg, name)
	if kind != nil {
		return kind
	}
	if lastpc != -1 {
		i := protoCode(p)[lastpc]
		op := GET_OPCODE(i)
		switch op {
		case OP_GETTABUP:
			k := GETARG_C(i)
			kname(p, k, name)
			return isEnv(p, lastpc, i, 1)
		case OP_GETTABLE, OP_GETVARG:
			k := GETARG_C(i)
			rname(p, lastpc, k, name)
			return isEnv(p, lastpc, i, 0)
		case OP_GETI:
			*name = bytePtrFromString("integer index")
			return bytePtrFromString("field")
		case OP_GETFIELD:
			k := GETARG_C(i)
			kname(p, k, name)
			return isEnv(p, lastpc, i, 0)
		case OP_SELF:
			k := GETARG_C(i)
			kname(p, k, name)
			return bytePtrFromString("method")
		}
	}
	return nil
}

func funcnamefromcode(L *State, p *Proto, pc int, name **byte) *byte {
	tm := 0
	i := protoCode(p)[pc]
	switch GET_OPCODE(i) {
	case OP_CALL, OP_TAILCALL:
		return getobjname(p, pc, GETARG_A(i), name)
	case OP_TFORCALL:
		*name = bytePtrFromString("for iterator")
		return bytePtrFromString("for iterator")
	case OP_SELF, OP_GETTABUP, OP_GETTABLE, OP_GETI, OP_GETFIELD:
		tm = TM_INDEX
	case OP_SETTABUP, OP_SETTABLE, OP_SETI, OP_SETFIELD:
		tm = TM_NEWINDEX
	case OP_MMBIN, OP_MMBINI, OP_MMBINK:
		tm = GETARG_C(i)
	case OP_UNM:
		tm = TM_UNM
	case OP_BNOT:
		tm = TM_BNOT
	case OP_LEN:
		tm = TM_LEN
	case OP_CONCAT:
		tm = TM_CONCAT
	case OP_EQ:
		tm = TM_EQ
	case OP_LT, OP_LTI, OP_GTI:
		tm = TM_LT
	case OP_LE, OP_LEI, OP_GEI:
		tm = TM_LE
	case OP_CLOSE, OP_RETURN:
		tm = TM_CLOSE
	default:
		return nil
	}
	*name = (*byte)(unsafe.Add(unsafe.Pointer(getshrstr(G(L).Tmname[tm])), 2))
	return bytePtrFromString("metamethod")
}

func funcnamefromcall(L *State, ci *CallInfo, name **byte) *byte {
	if ci.Callstatus&CIST_HOOKED != 0 {
		*name = bytePtrFromString("?")
		return bytePtrFromString("hook")
	}
	if ci.Callstatus&CIST_FIN != 0 {
		*name = bytePtrFromString("__gc")
		return bytePtrFromString("metamethod")
	}
	if isLua(ci) {
		return funcnamefromcode(L, ciFunc(ci).P, currentpc(ci), name)
	}
	return nil
}

// ---- Error helpers -------------------------------------------------------------

func instack(ci *CallInfo, o *TValue) int {
	base := stackAdvance(ci.Func.P, 1)
	limit := stackDiff(ci.Top.P, base)
	for pos := 0; pos < limit; pos++ {
		if o == s2v(stackAdvance(base, pos)) {
			return pos
		}
	}
	return -1
}

func getupvalname(ci *CallInfo, o *TValue, name **byte) *byte {
	c := ciFunc(ci)
	uvs := clUpvals(c)
	for i := range uvs {
		if uvs[i].V.P == o {
			*name = upvalname(c.P, i)
			return bytePtrFromString(strupval)
		}
	}
	return nil
}

func formatvarinfo(L *State, kind, name *byte) *byte {
	if kind == nil {
		return bytePtrFromString("")
	}
	return luaO_pushfstring(L, bytePtrFromString(" (%s '%s')"), kind, name)
}

func varinfo(L *State, o *TValue) *byte {
	ci := L.CI
	var name *byte
	var kind *byte
	if isLua(ci) {
		kind = getupvalname(ci, o, &name)
		if kind == nil {
			reg := instack(ci, o)
			if reg >= 0 {
				kind = getobjname(ciFunc(ci).P, currentpc(ci), reg, &name)
			}
		}
	}
	return formatvarinfo(L, kind, name)
}

func typeerror(L *State, o *TValue, op *byte, extra *byte) {
	t := luaT_objtypename(L, o)
	var ex string
	if extra != nil {
		ex = goBytes(extra, int(cstrlen(extra)))
	}
	luaG_runerror(L, "attempt to %s a %s value%s",
		goBytes(op, int(cstrlen(op))),
		goBytes(t, int(cstrlen(t))),
		ex)
}

func luaG_typeerror(L *State, o *TValue, op *byte) {
	typeerror(L, o, op, varinfo(L, o))
}

func luaG_callerror(L *State, o *TValue) {
	ci := L.CI
	var name *byte
	kind := funcnamefromcall(L, ci, &name)
	var extra *byte
	if kind != nil {
		extra = formatvarinfo(L, kind, name)
	} else {
		extra = varinfo(L, o)
	}
	typeerror(L, o, bytePtrFromString("call"), extra)
}

func luaG_forerror(L *State, o *TValue, what *byte) {
	luaG_runerror(L, "bad 'for' %s (number expected, got %s)",
		goBytes(what, int(cstrlen(what))), goBytes(luaT_objtypename(L, o), int(cstrlen(luaT_objtypename(L, o)))))
}

func luaG_concaterror(L *State, p1, p2 *TValue) {
	if ttisstring(p1) || cvt2str(p1) {
		p1 = p2
	}
	luaG_typeerror(L, p1, bytePtrFromString("concatenate"))
}

func luaG_opinterror(L *State, p1, p2 *TValue, msg *byte) {
	if !ttisnumber(p1) {
		p2 = p1
	}
	luaG_typeerror(L, p2, msg)
}

func luaG_tointerror(L *State, p1, p2 *TValue) {
	var temp Integer
	if luaV_tointegerns(p1, &temp, LUA_FLOORN2I) == 0 {
		p2 = p1
	}
	luaG_runerror(L, "number%s has no integer representation", goBytes(varinfo(L, p2), int(cstrlen(varinfo(L, p2)))))
}

func luaG_ordererror(L *State, p1, p2 *TValue) {
	t1 := luaT_objtypename(L, p1)
	t2 := luaT_objtypename(L, p2)
	if goBytes(t1, int(cstrlen(t1))) == goBytes(t2, int(cstrlen(t2))) {
		luaG_runerror(L, "attempt to compare two %s values", goBytes(t1, int(cstrlen(t1))))
	}
	luaG_runerror(L, "attempt to compare %s with %s", goBytes(t1, int(cstrlen(t1))), goBytes(t2, int(cstrlen(t2))))
}

func luaG_errnnil(L *State, cl *LClosure, k int) {
	globalname := bytePtrFromString("?")
	if k > 0 {
		kname(cl.P, k-1, &globalname)
	}
	luaG_runerror(L, "global '%s' already defined", goBytes(globalname, int(cstrlen(globalname))))
}

func luaG_addinfo(L *State, msg *byte, src *TString, line int) *byte {
	if src == nil {
		return luaO_pushfstring(L, bytePtrFromString("?:?: %s"), msg)
	}
	var buff [LUA_IDSIZE]byte
	var idlen uint64
	id := getlstr(src, &idlen)
	luaO_chunkid((*byte)(unsafe.Pointer(&buff[0])), id, idlen)
	return luaO_pushfstring(L, bytePtrFromString("%s:%d: %s"), (*byte)(unsafe.Pointer(&buff[0])), line, msg)
}

func luaG_errormsg(L *State) {
	if L.Errfunc != 0 {
		errfunc := restorestack(L, L.Errfunc)
		lua_assert(ttisfunction(s2v(errfunc)))
		setobjs2s(L, L.Top.P, stackPrev(L.Top.P))
		setobjs2s(L, stackPrev(L.Top.P), errfunc)
		L.Top.P = stackAdvance(L.Top.P, 1)
		// C: luaD_callnoyield(L, L->top.p - 2, 1);  (function at top-2,
		// argument at top-1). stackPrev again to reach the function.
		luaD_callnoyield(L, stackPrev(stackPrev(L.Top.P)), 1)
	}
	if ttisnil(s2v(stackPrev(L.Top.P))) {
		setsvalue2s(L, stackPrev(L.Top.P), luaS_newliteral(L, "<no error object>"))
	}
	luaD_throw(L, LUA_ERRRUN)
}

// luaG_runerror raises a runtime error with source:line info.
func luaG_runerror(L *State, format string, args ...any) {
	ci := L.CI
	msg := luaO_pushfstring(L, bytePtrFromString(format), args...)
	luaC_checkGC(L) // error message uses memory
	if isLua(ci) {
		msg = luaG_addinfo(L, msg, ciFunc(ci).P.Source, getcurrentline(ci))
		setobjs2s(L, stackPrev(stackPrev(L.Top.P)), stackPrev(L.Top.P))
		L.Top.P = stackPrev(L.Top.P)
	}
	luaG_errormsg(L)
}

// ---- Hooks ----------------------------------------------------------------------

func changedline(p *Proto, oldpc int, newpc int) bool {
	if p.Lineinfo == nil {
		return false
	}
	if newpc-oldpc < MAXIWTHABS/2 {
		delta := 0
		pc := oldpc
		for {
			lineinfo := int(protoLineinfo(p)[pc+1])
			if lineinfo == ABSLINEINFO {
				break
			}
			delta += lineinfo
			if pc+1 == newpc {
				return delta != 0
			}
			pc++
		}
	}
	return luaG_getfuncline(p, oldpc) != luaG_getfuncline(p, newpc)
}

// luaG_tracecall traces Lua calls.
func luaG_tracecall(L *State) int {
	ci := L.CI
	p := ciFunc(ci).P
	ci.U.L.Trap = true
	if ci.U.L.Savedpc == p.Code { // first instruction (not resuming)?
		if isvararg(p) {
			return 0
		}
		if ci.Callstatus&CIST_HOOKYIELD == 0 {
			luaD_hookcall(L, ci)
		}
	}
	return 1
}

// luaG_traceexec traces the execution of a Lua function.
func luaG_traceexec(L *State, pc *Instruction) int {
	ci := L.CI
	mask := L.Hookmask
	p := ciFunc(ci).P
	if mask&(LUA_MASKLINE|LUA_MASKCOUNT) == 0 { // no hooks?
		ci.U.L.Trap = false
		return 0
	}
	pc = (*Instruction)(unsafe.Add(unsafe.Pointer(pc), unsafe.Sizeof(Instruction(0))))
	ci.U.L.Savedpc = pc
	counthook := false
	if mask&LUA_MASKCOUNT != 0 {
		L.Hookcount--
		counthook = L.Hookcount == 0
	}
	if counthook {
		resethookcount(L)
	} else if mask&LUA_MASKLINE == 0 {
		return 1
	}
	if ci.Callstatus&CIST_HOOKYIELD != 0 {
		ci.Callstatus &^= CIST_HOOKYIELD
		return 1
	}
	if !luaP_isIT(*(*Instruction)(unsafe.Add(unsafe.Pointer(ci.U.L.Savedpc), -int(unsafe.Sizeof(Instruction(0)))))) {
		L.Top.P = ci.Top.P
	}
	if counthook {
		luaD_hook(L, LUA_HOOKCOUNT, -1, 0, 0)
	}
	if mask&LUA_MASKLINE != 0 {
		oldpc := L.Oldpc
		if oldpc >= p.Sizecode {
			oldpc = 0
		}
		npci := pcRel(pc, p)
		if npci <= oldpc || changedline(p, oldpc, npci) {
			newline := luaG_getfuncline(p, npci)
			luaD_hook(L, LUA_HOOKLINE, newline, 0, 0)
		}
		L.Oldpc = npci
	}
	if L.Status == LUA_YIELD {
		if counthook {
			L.Hookcount = 1
		}
		ci.Callstatus |= CIST_HOOKYIELD
		luaD_throw(L, LUA_YIELD)
	}
	return 1
}
