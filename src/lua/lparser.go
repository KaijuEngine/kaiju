// LuaPort: resources/lua-5.5.1/src/lparser.c
//
// 1:1 port of the Lua 5.5.1 parser: recursive-descent grammar -> Proto,
// with upvalue resolution, locals, gotos, and global declarations.
//
// See PORTING.md for the porting plan and conventions.

package lua

import "unsafe"

const MAXVARS = 200

// eqstr compares strings by pointer (all strings are unified by the scanner).
func eqstr(a, b *TString) bool { return a == b }

// ---- BlockCnt --------------------------------------------------------------

// BlockCnt nodes for the block list (defined in lparser.h as fwd decl).
type blockCnt = BlockCnt

// ---- Expression kinds ----------------------------------------------------

type expkind = int

const (
	VVOID expkind = iota
	VNIL
	VTRUE
	VFALSE
	VK
	VKFLT
	VKINT
	VKSTR
	VNONRELOC
	VLOCAL
	VVARGVAR
	VGLOBAL
	VUPVAL
	VCONST
	VINDEXED
	VVARGIND
	VINDEXUP
	VINDEXI
	VINDEXSTR
	VJMP
	VRELOC
	VCALL
	VVARARG
)

func vkisvar(k expkind) bool     { return VLOCAL <= k && k <= VINDEXSTR }
func vkisindexed(k expkind) bool { return VINDEXED <= k && k <= VINDEXSTR }
func hasmultret(k expkind) bool  { return k == VCALL || k == VVARARG }

// ---- expdesc -------------------------------------------------------------

// ExpDesc describes a potentially-delayed variable/expression.
// C is a struct with union 'u'; Go uses flat fields with accessors.
type expdesc struct {
	K      expkind
	Ival   Integer
	Nval   Number
	Strval *TString
	Info   int
	// indexed variables (VINDEXED/VVARGIND/VINDEXUP/VINDEXI/VINDEXSTR)
	IndIdx    int
	IndT      lu_byte
	IndRo     lu_byte
	IndKeystr int
	// local variables (VLOCAL/VVARGVAR)
	VarRidx lu_byte
	VarVidx int
	T       int // patch list of 'exit when true'
	F       int // patch list of 'exit when false'
}

// initExp initializes e with f = t = NO_JUMP (C init_exp).
func initExp(e *expdesc, k expkind, i int) {
	e.F = NO_JUMP
	e.T = NO_JUMP
	e.K = k
	e.Info = i
}

// codestring initializes a VKSTR expression (C codestring).
func codestring(e *expdesc, s *TString) {
	e.F = NO_JUMP
	e.T = NO_JUMP
	e.K = VKSTR
	e.Strval = s
}

// const2exp converts a constant 'v' into an expression description.
func const2exp(v *TValue, e *expdesc) {
	switch ttypetag(v) {
	case LUA_VNUMINT:
		e.K = VKINT
		e.Ival = ivalue(v)
	case LUA_VNUMFLT:
		e.K = VKFLT
		e.Nval = fltvalue(v)
	case LUA_VFALSE:
		e.K = VFALSE
	case LUA_VTRUE:
		e.K = VTRUE
	case LUA_VNIL:
		e.K = VNIL
	case LUA_VSHRSTR, LUA_VLNGSTR:
		e.K = VKSTR
		e.Strval = tsvalue(v)
	default:
		lua_assert(false)
	}
}

// Variable kinds ----------------------------------------------------------
const (
	VDKREG     = 0 // regular local
	RDKCONST   = 1 // local constant
	RDKVAVAR   = 2 // vararg parameter
	RDKTOCLOSE = 3 // to-be-closed
	RDKCTC     = 4 // local compile-time constant
	GDKREG     = 5 // regular global
	GDKCONST   = 6 // global constant
)

func varinreg(v *Vardesc) bool  { return int(v.Kind) <= RDKTOCLOSE }
func varglobal(v *Vardesc) bool { return int(v.Kind) >= GDKREG }

// Vardesc describes an active variable (C union; flat fields).
type Vardesc struct {
	K    TValue // constant value (if compile-time constant)
	Kind lu_byte
	Ridx lu_byte
	Pidx int16
	Name *TString
}

// Labeldesc describes a pending goto or label statement.
type Labeldesc struct {
	Name    *TString
	Pc      int
	Line    int
	Nactvar int16
	Close   lu_byte
}

// Labellist is a list of labels or gotos.
type Labellist struct {
	Arr  *Labeldesc
	N    int
	Size int
}

// Dyndata holds the dynamic structures used by the parser.
type Dyndata struct {
	Actvar struct {
		Arr  *Vardesc
		N    int
		Size int
	}
	Gt    Labellist // list of pending gotos
	Label Labellist // list of active labels
}

// BlockCnt controls blocks (defined in lparser.c).
type BlockCnt struct {
	Previous   *BlockCnt
	Firstlabel int
	Firstgoto  int
	Nactvar    int16
	Upval      lu_byte
	Isloop     lu_byte // 1 if loop; 2 if has pending breaks
	Insidetbc  lu_byte
}

// FuncState is the state needed to generate code for a given function.
type FuncState struct {
	F            *Proto
	Prev         *FuncState
	Ls           *LexState
	Bl           *BlockCnt
	Kcache       *Table
	Pc           int
	Lasttarget   int
	Previousline int
	Nk           int
	Np           int
	Nabslineinfo int
	Firstlocal   int
	Firstlabel   int
	Ndebugvars   int16
	Nactvar      int16
	Nups         lu_byte
	Freereg      lu_byte
	Iwthabs      lu_byte
	Needclose    lu_byte
}

// LuaYChecklimit raises "too many %s (limit is %d) in %s" (lparser.c).
func luaY_checklimit(fs *FuncState, v int, l int, what string) {
	if v > l {
		errorlimit(fs, l, what)
	}
}

// errorlimit is the 1:1 port of parser errorlimit.
func errorlimit(fs *FuncState, limit int, what string) {
	L := fs.Ls.L
	line := fs.F.Linedefined
	var where *byte
	if line == 0 {
		where = bytePtrFromString("main function")
	} else {
		where = luaO_pushfstring(L, bytePtrFromString("function at line %d"), line)
	}
	msg := luaO_pushfstring(L, bytePtrFromString("too many %s (limit is %d) in %s"),
		bytePtrFromString(what), limit, where)
	luaX_syntaxerror(fs.Ls, msg)
}

// luaY_nvarstack returns the number of variables in the register stack.
func luaY_nvarstack(fs *FuncState) lu_byte {
	return reglevel(fs, int(fs.Nactvar))
}

// reglevel converts a compiler index level to its corresponding register.
func reglevel(fs *FuncState, nvar int) lu_byte {
	for nvar > 0 {
		nvar--
		vd := getlocalvardesc(fs, nvar)
		if varinreg(vd) {
			return lu_byte(vd.Ridx + 1)
		}
	}
	return 0
}

// getlocalvardesc returns the Vardesc of a variable (compiler index).
func getlocalvardesc(fs *FuncState, vidx int) *Vardesc {
	return unsafeAddVardesc(fs.Ls.Dyd.Actvar.Arr, fs.Firstlocal+vidx)
}

// error_expected raises "%s expected".
func error_expected(ls *LexState, token int) {
	luaX_syntaxerror(ls, luaO_pushfstring(ls.L, bytePtrFromString("%s expected"), luaX_token2str(ls, token)))
}

// testnext tests whether next token is 'c'; if so, skip it.
func testnext(ls *LexState, c int) int {
	if ls.T.Token == c {
		luaX_next(ls)
		return 1
	}
	return 0
}

// check checks that next token is 'c'.
func check(ls *LexState, c int) {
	if ls.T.Token != c {
		error_expected(ls, c)
	}
}

// checknext checks that next token is 'c' and skips it.
func checknext(ls *LexState, c int) {
	check(ls, c)
	luaX_next(ls)
}

// check_condition raises a syntax error unless c.
func check_condition(ls *LexState, c bool, msg string) {
	if !c {
		luaX_syntaxerror(ls, bytePtrFromString(msg))
	}
}

// check_match checks the next token is 'what' and skips it.
func check_match(ls *LexState, what, who, where int) {
	if testnext(ls, what) == 0 {
		if where == ls.Linenumber {
			error_expected(ls, what)
		} else {
			luaX_syntaxerror(ls, luaO_pushfstring(ls.L,
				bytePtrFromString("%s expected (to close %s at line %d)"),
				luaX_token2str(ls, what), luaX_token2str(ls, who), where))
		}
	}
}

// str_checkname checks a TK_NAME and returns its string.
func str_checkname(ls *LexState) *TString {
	check(ls, TK_NAME)
	ts := ls.T.Seminfo.Ts
	luaX_next(ls)
	return ts
}

// codename calls codestring on a checkname (parser.c).
func codename(ls *LexState, e *expdesc) {
	codestring(e, str_checkname(ls))
}

// registerlocalvar registers a new local variable for debug info.
func registerlocalvar(ls *LexState, fs *FuncState, varname *TString) int16 {
	f := fs.F
	oldsize := f.Sizelocvars
	f.Locvars = luaM_growvector[LocVar](ls.L, f.Locvars, int(fs.Ndebugvars), &f.Sizelocvars, 32767, "local variables")
	for oldsize < f.Sizelocvars {
		protoLocvars(f)[oldsize].Varname = nil
		oldsize++
	}
	protoLocvars(f)[fs.Ndebugvars].Varname = varname
	protoLocvars(f)[fs.Ndebugvars].Startpc = fs.Pc
	luaC_objbarrier(ls.L, &f.GCObject, &varname.GCObject)
	fs.Ndebugvars++
	return fs.Ndebugvars - 1
}

// new_varkind creates a variable with the given name and kind.
func new_varkind(ls *LexState, name *TString, kind lu_byte) int {
	L := ls.L
	fs := ls.Fs
	dyd := ls.Dyd
	dyd.Actvar.Arr = luaM_growvector[Vardesc](L, dyd.Actvar.Arr, dyd.Actvar.N+1, &dyd.Actvar.Size, 32767, "variable declarations")
	var_ := unsafeAddVardesc(dyd.Actvar.Arr, dyd.Actvar.N)
	dyd.Actvar.N++
	var_.Kind = kind
	var_.Name = name
	return dyd.Actvar.N - 1 - fs.Firstlocal
}

// new_localvar creates a new local variable with the regular kind.
func new_localvar(ls *LexState, name *TString) int {
	return new_varkind(ls, name, VDKREG)
}

// new_localvarliteral creates a local variable from a literal string.
func new_localvarliteral(ls *LexState, v string) int {
	return new_localvar(ls, luaX_newstring(ls, bytePtrFromString(v), uint64(len(v))))
}

// localdebuginfo gets the debug-info entry for current variable.
func localdebuginfo(fs *FuncState, vidx int) *LocVar {
	vd := getlocalvardesc(fs, vidx)
	if !varinreg(vd) {
		return nil
	}
	idx := int(vd.Pidx)
	lua_assert(idx < int(fs.Ndebugvars))
	return &protoLocvars(fs.F)[idx]
}

// init_var creates an expression representing a local variable.
func init_var(fs *FuncState, e *expdesc, vidx int) {
	e.F = NO_JUMP
	e.T = NO_JUMP
	e.K = VLOCAL
	e.VarVidx = vidx
	e.VarRidx = getlocalvardesc(fs, vidx).Ridx
}

// check_readonly raises an error if the variable is read-only.
func check_readonly(ls *LexState, e *expdesc) {
	fs := ls.Fs
	var varname *TString
	switch e.K {
	case VCONST:
		varname = unsafeAddVardesc(ls.Dyd.Actvar.Arr, e.Info).Name
	case VLOCAL, VVARGVAR:
		vardesc := getlocalvardesc(fs, e.VarVidx)
		if vardesc.Kind != VDKREG {
			varname = vardesc.Name
		}
	case VUPVAL:
		up := &protoUpvalues(fs.F)[e.Info]
		if up.Kind != VDKREG {
			varname = up.Name
		}
	case VVARGIND:
		needvatab(fs.F)
		e.K = VINDEXED
		fallthrough
	case VINDEXUP, VINDEXSTR, VINDEXED:
		if e.IndRo != 0 {
			varname = tsvalue(&protoK(fs.F)[e.IndKeystr])
		}
	default:
		lua_assert(e.K == VINDEXI)
		return
	}
	if varname != nil {
		luaK_semerror(ls, "attempt to assign to const variable '%s'", getstr(varname))
	}
}

// adjustlocalvars starts the scope for the last nvars created variables.
func adjustlocalvars(ls *LexState, nvars int) {
	fs := ls.Fs
	reglevel := int(luaY_nvarstack(fs))
	for i := 0; i < nvars; i++ {
		vidx := int(fs.Nactvar)
		fs.Nactvar++
		var_ := getlocalvardesc(fs, vidx)
		var_.Ridx = lu_byte(reglevel)
		reglevel++
		var_.Pidx = registerlocalvar(ls, fs, var_.Name)
		luaY_checklimit(fs, reglevel, MAXVARS, "local variables")
	}
}

// removevars closes the scope for variables up to 'tolevel'.
func removevars(fs *FuncState, tolevel int) {
	fs.Ls.Dyd.Actvar.N -= int(fs.Nactvar) - tolevel
	for int(fs.Nactvar) > tolevel {
		fs.Nactvar--
		var_ := localdebuginfo(fs, int(fs.Nactvar))
		if var_ != nil {
			var_.Endpc = fs.Pc
		}
	}
}

// searchupvalue searches the function's upvalues for a name.
func searchupvalue(fs *FuncState, name *TString) int {
	up := protoUpvalues(fs.F)
	for i := 0; i < int(fs.Nups); i++ {
		if eqstr(up[i].Name, name) {
			return i
		}
	}
	return -1
}

// allocupvalue allocates a new upvalue descriptor.
func allocupvalue(fs *FuncState) *Upvaldesc {
	f := fs.F
	oldsize := f.Sizeupvalues
	luaY_checklimit(fs, int(fs.Nups)+1, MAXUPVAL, "upvalues")
	f.Upvalues = luaM_growvector[Upvaldesc](fs.Ls.L, f.Upvalues, int(fs.Nups), &f.Sizeupvalues, MAXUPVAL, "upvalues")
	for oldsize < f.Sizeupvalues {
		protoUpvalues(f)[oldsize].Name = nil
		oldsize++
	}
	fs.Nups++
	return &protoUpvalues(f)[int(fs.Nups)-1]
}

// newupvalue creates a new upvalue.
func newupvalue(fs *FuncState, name *TString, v *expdesc) int {
	up := allocupvalue(fs)
	prev := fs.Prev
	if v.K == VLOCAL {
		up.Instack = 1
		up.Idx = v.VarRidx
		up.Kind = getlocalvardesc(prev, v.VarVidx).Kind
		lua_assert(eqstr(name, getlocalvardesc(prev, v.VarVidx).Name))
	} else {
		up.Instack = 0
		up.Idx = lu_byte(v.Info)
		up.Kind = protoUpvalues(prev.F)[v.Info].Kind
		lua_assert(eqstr(name, protoUpvalues(prev.F)[v.Info].Name))
	}
	up.Name = name
	luaC_objbarrier(fs.Ls.L, &fs.F.GCObject, &name.GCObject)
	return int(fs.Nups) - 1
}

// searchvar looks for an active variable with name n.
func searchvar(fs *FuncState, n *TString, var_ *expdesc) int {
	for i := int(fs.Nactvar) - 1; i >= 0; i-- {
		vd := getlocalvardesc(fs, i)
		if varglobal(vd) {
			if vd.Name == nil {
				if var_.Info < 0 {
					var_.Info = fs.Firstlocal + i
				}
			} else {
				if eqstr(n, vd.Name) {
					initExp(var_, VGLOBAL, fs.Firstlocal+i)
					return VGLOBAL
				}
				if var_.Info == -1 {
					var_.Info = -2
				}
			}
		} else if eqstr(n, vd.Name) {
			if vd.Kind == RDKCTC {
				initExp(var_, VCONST, fs.Firstlocal+i)
			} else {
				init_var(fs, var_, i)
				if vd.Kind == RDKVAVAR {
					var_.K = VVARGVAR
				}
			}
			return int(var_.K)
		}
	}
	return -1
}

// markupval marks the block where a variable was defined.
func markupval(fs *FuncState, level int) {
	bl := fs.Bl
	for int(bl.Nactvar) > level {
		bl = bl.Previous
	}
	bl.Upval = 1
	fs.Needclose = 1
}

// marktobeclosed marks the current block as having a to-be-closed variable.
func marktobeclosed(fs *FuncState) {
	bl := fs.Bl
	bl.Upval = 1
	bl.Insidetbc = 1
	fs.Needclose = 1
}

// singlevaraux finds a variable with name n (handles upvalues/globals).
func singlevaraux(fs *FuncState, n *TString, var_ *expdesc, base int) {
	v := searchvar(fs, n, var_)
	if v >= 0 {
		if base == 0 {
			if var_.K == VVARGVAR {
				luaK_vapar2local(fs, var_)
			}
			if var_.K == VLOCAL {
				markupval(fs, var_.VarVidx)
			}
		}
		return
	}
	idx := searchupvalue(fs, n)
	if idx < 0 {
		if fs.Prev != nil {
			singlevaraux(fs.Prev, n, var_, 0)
		}
		if var_.K == VLOCAL || var_.K == VUPVAL {
			idx = newupvalue(fs, n, var_)
		} else {
			return
		}
	}
	initExp(var_, VUPVAL, idx)
}

// buildglobal builds the _ENV[varname] expression.
func buildglobal(ls *LexState, varname *TString, var_ *expdesc) {
	fs := ls.Fs
	var key expdesc
	initExp(var_, VGLOBAL, -1)
	singlevaraux(fs, ls.Envn, var_, 1)
	if var_.K == VGLOBAL {
		luaK_semerror(ls, "%s is global when accessing variable '%s'", LUA_ENV, getstr(varname))
	}
	luaK_exp2anyregup(fs, var_)
	codestring(&key, varname)
	luaK_indexed(fs, var_, &key)
}

// buildvar finds a variable with name n, handling globals.
func buildvar(ls *LexState, varname *TString, var_ *expdesc) {
	fs := ls.Fs
	initExp(var_, VGLOBAL, -1)
	singlevaraux(fs, varname, var_, 1)
	if var_.K == VGLOBAL {
		info := var_.Info
		if info == -2 {
			luaK_semerror(ls, "variable '%s' not declared", getstr(varname))
		}
		buildglobal(ls, varname, var_)
		if info != -1 && unsafeAddVardesc(ls.Dyd.Actvar.Arr, info).Kind == GDKCONST {
			var_.IndRo = 1
		} else {
			lua_assert(info == -1 || unsafeAddVardesc(ls.Dyd.Actvar.Arr, info).Kind == GDKREG)
		}
	}
}

// singlevar parses a single variable (NAME).
func singlevar(ls *LexState, var_ *expdesc) {
	buildvar(ls, str_checkname(ls), var_)
}

// adjust_assign adjusts the number of results from an expression list.
func adjust_assign(ls *LexState, nvars, nexps int, e *expdesc) {
	fs := ls.Fs
	needed := nvars - nexps
	luaK_checkstack(fs, needed)
	if hasmultret(e.K) {
		extra := needed + 1
		if extra < 0 {
			extra = 0
		}
		luaK_setreturns(fs, e, extra)
	} else {
		if e.K != VVOID {
			luaK_exp2nextreg(fs, e)
		}
		if needed > 0 {
			luaK_nil(fs, int(fs.Freereg), needed)
		}
	}
	if needed > 0 {
		luaK_reserveregs(fs, needed)
	} else {
		fs.Freereg = lu_byte(int(fs.Freereg) + needed)
	}
}

func enterlevel(ls *LexState) { luaE_incCstack(ls.L) }

func leavelevel(ls *LexState) { ls.L.NCcalls-- }

// jumpscopeerror raises an error that a goto jumps into a scope.
func jumpscopeerror(ls *LexState, gt *Labeldesc) {
	tsname := getlocalvardesc(ls.Fs, int(gt.Nactvar)).Name
	var varname *byte
	if tsname != nil {
		varname = getstr(tsname)
	} else {
		varname = bytePtrFromString("*")
	}
	luaK_semerror(ls, "<goto %s> at line %d jumps into the scope of '%s'",
		getstr(gt.Name), gt.Line, varname)
}

// closegoto closes the goto at index g to the given label.
func closegoto(ls *LexState, g int, label *Labeldesc, bup int) {
	fs := ls.Fs
	gl := &ls.Dyd.Gt
	gt := unsafeAddLabel(gl.Arr, g)
	lua_assert(eqstr(gt.Name, label.Name))
	if gt.Nactvar < label.Nactvar {
		jumpscopeerror(ls, gt)
	}
	if gt.Close != 0 || (label.Nactvar < gt.Nactvar && bup != 0) {
		stklevel := reglevel(fs, int(label.Nactvar))
		protoCode(fs.F)[gt.Pc+1] = protoCode(fs.F)[gt.Pc]
		protoCode(fs.F)[gt.Pc] = CREATE_ABCk(OP_CLOSE, int(stklevel), 0, 0, 0)
		gt.Pc++
	}
	luaK_patchlist(ls.Fs, gt.Pc, label.Pc)
	for i := g; i < gl.N-1; i++ {
		*unsafeAddLabel(gl.Arr, i) = *unsafeAddLabel(gl.Arr, i+1)
	}
	gl.N--
}

// findlabel searches for an active label with the given name.
func findlabel(ls *LexState, name *TString, ilb int) *Labeldesc {
	dyd := ls.Dyd
	for ; ilb < dyd.Label.N; ilb++ {
		lb := unsafeAddLabel(dyd.Label.Arr, ilb)
		if eqstr(lb.Name, name) {
			return lb
		}
	}
	return nil
}

// newlabelentry adds a new label/goto in the corresponding list.
func newlabelentry(ls *LexState, l *Labellist, name *TString, line, pc int) int {
	n := l.N
	l.Arr = luaM_growvector[Labeldesc](ls.L, l.Arr, n, &l.Size, 32767, "labels/gotos")
	unsafeAddLabel(l.Arr, n).Name = name
	unsafeAddLabel(l.Arr, n).Line = line
	unsafeAddLabel(l.Arr, n).Nactvar = ls.Fs.Nactvar
	unsafeAddLabel(l.Arr, n).Close = 0
	unsafeAddLabel(l.Arr, n).Pc = pc
	l.N = n + 1
	return n
}

// newgotoentry creates an entry for a goto and the code for it.
func newgotoentry(ls *LexState, name *TString, line int) int {
	fs := ls.Fs
	pc := luaK_jump(fs)
	luaK_codeABC(fs, OP_CLOSE, 0, 1, 0) // placeholder, marked as dead
	return newlabelentry(ls, &ls.Dyd.Gt, name, line, pc)
}

// createlabel creates a new label and solves pending gotos.
func createlabel(ls *LexState, name *TString, line int, last bool) {
	fs := ls.Fs
	ll := &ls.Dyd.Label
	l := newlabelentry(ls, ll, name, line, luaK_getlabel(fs))
	if last {
		unsafeAddLabel(ll.Arr, l).Nactvar = fs.Bl.Nactvar
	}
}

// solvegotos traverses pending gotos of the finishing block.
func solvegotos(fs *FuncState, bl *BlockCnt) {
	ls := fs.Ls
	gl := &ls.Dyd.Gt
	outlevel := reglevel(fs, int(bl.Nactvar))
	igt := bl.Firstgoto
	for igt < gl.N {
		gt := unsafeAddLabel(gl.Arr, igt)
		lb := findlabel(ls, gt.Name, bl.Firstlabel)
		if lb != nil {
			closegoto(ls, igt, lb, int(bl.Upval))
		} else {
			if bl.Upval != 0 && int(reglevel(fs, int(gt.Nactvar))) > int(outlevel) {
				gt.Close = 1
			}
			gt.Nactvar = bl.Nactvar
			igt++
		}
	}
	ls.Dyd.Label.N = bl.Firstlabel
}

// enterblock enters a new block.
func enterblock(fs *FuncState, bl *BlockCnt, isloop lu_byte) {
	bl.Isloop = isloop
	bl.Nactvar = fs.Nactvar
	bl.Firstlabel = fs.Ls.Dyd.Label.N
	bl.Firstgoto = fs.Ls.Dyd.Gt.N
	bl.Upval = 0
	if fs.Bl != nil && fs.Bl.Insidetbc != 0 {
		bl.Insidetbc = 1
	} else {
		bl.Insidetbc = 0
	}
	bl.Previous = fs.Bl
	fs.Bl = bl
	lua_assert(int(fs.Freereg) == int(luaY_nvarstack(fs)))
}

// undefgoto raises an error for an undefined 'goto'.
func undefgoto(ls *LexState, gt *Labeldesc) {
	lua_assert(!eqstr(gt.Name, ls.Brkn))
	luaK_semerror(ls, "no visible label '%s' for <goto> at line %d", getstr(gt.Name), gt.Line)
}

// leaveblock leaves the current block.
func leaveblock(fs *FuncState) {
	bl := fs.Bl
	ls := fs.Ls
	stklevel := reglevel(fs, int(bl.Nactvar))
	if bl.Previous != nil && bl.Upval != 0 {
		luaK_codeABC(fs, OP_CLOSE, int(stklevel), 0, 0)
	}
	fs.Freereg = stklevel
	removevars(fs, int(bl.Nactvar))
	lua_assert(int(bl.Nactvar) == int(fs.Nactvar))
	if bl.Isloop == 2 {
		createlabel(ls, ls.Brkn, 0, false)
	}
	solvegotos(fs, bl)
	if bl.Previous == nil {
		if bl.Firstgoto < ls.Dyd.Gt.N {
			undefgoto(ls, unsafeAddLabel(ls.Dyd.Gt.Arr, bl.Firstgoto))
		}
	}
	fs.Bl = bl.Previous
}

// addprototype adds a new prototype into the list of prototypes.
func addprototype(ls *LexState) *Proto {
	L := ls.L
	fs := ls.Fs
	f := fs.F
	if fs.Np >= f.Sizep {
		oldsize := f.Sizep
		f.P = luaM_growvector[*Proto](L, f.P, fs.Np, &f.Sizep, MAXARG_Bx, "functions")
		for oldsize < f.Sizep {
			protoP(f)[oldsize] = nil
			oldsize++
		}
	}
	clp := luaF_newproto(L)
	protoP(f)[fs.Np] = clp
	fs.Np++
	luaC_objbarrier(L, &f.GCObject, &clp.GCObject)
	return clp
}

// codeclosure codes a closure creation in the parent function.
func codeclosure(ls *LexState, v *expdesc) {
	fs := ls.Fs.Prev
	initExp(v, VRELOC, luaK_codeABx(fs, OP_CLOSURE, 0, fs.Np-1))
	luaK_exp2nextreg(fs, v)
}

// open_func opens a new function state.
func open_func(ls *LexState, fs *FuncState, bl *BlockCnt) {
	L := ls.L
	f := fs.F
	fs.Prev = ls.Fs
	fs.Ls = ls
	ls.Fs = fs
	fs.Pc = 0
	fs.Previousline = f.Linedefined
	fs.Iwthabs = 0
	fs.Lasttarget = 0
	fs.Freereg = 0
	fs.Nk = 0
	fs.Nabslineinfo = 0
	fs.Np = 0
	fs.Nups = 0
	fs.Ndebugvars = 0
	fs.Nactvar = 0
	fs.Needclose = 0
	fs.Firstlocal = ls.Dyd.Actvar.N
	fs.Firstlabel = ls.Dyd.Label.N
	fs.Bl = nil
	f.Source = ls.Source
	luaC_objbarrier(L, &f.GCObject, &f.Source.GCObject)
	f.Maxstacksize = 2
	fs.Kcache = luaH_new(L)
	luaD_anchorobj(L, ls.H, obj2gco(&fs.Kcache.GCObject))
	enterblock(fs, bl, 0)
}

// close_func closes a function state.
func close_func(ls *LexState) {
	L := ls.L
	fs := ls.Fs
	f := fs.F
	var temp TValue
	luaK_ret(fs, int(luaY_nvarstack(fs)), 0)
	leaveblock(fs)
	lua_assert(fs.Bl == nil)
	luaK_finish(fs)
	f.Code = luaM_shrinkvector[Instruction](L, f.Code, &f.Sizecode, fs.Pc)
	f.Lineinfo = luaM_shrinkvector[ls_byte](L, f.Lineinfo, &f.Sizelineinfo, fs.Pc)
	f.Abslineinfo = luaM_shrinkvector[AbsLineInfo](L, f.Abslineinfo, &f.Sizeabslineinfo, fs.Nabslineinfo)
	f.K = luaM_shrinkvector[TValue](L, f.K, &f.Sizek, fs.Nk)
	f.P = luaM_shrinkvector[*Proto](L, f.P, &f.Sizep, fs.Np)
	f.Locvars = luaM_shrinkvector[LocVar](L, f.Locvars, &f.Sizelocvars, int(fs.Ndebugvars))
	f.Upvalues = luaM_shrinkvector[Upvaldesc](L, f.Upvalues, &f.Sizeupvalues, int(fs.Nups))
	sethvalue(L, &temp, fs.Kcache)
	luaH_set(L, ls.H, &temp, &G(L).Nilvalue)
	ls.Fs = fs.Prev
	luaC_checkGC(L)
}

// block_follow checks whether the current token follows a block.
func block_follow(ls *LexState, withuntil int) int {
	switch ls.T.Token {
	case TK_ELSE, TK_ELSEIF, TK_END, TK_EOS:
		return 1
	case TK_UNTIL:
		return withuntil
	default:
		return 0
	}
}

// statlist parses a list of statements.
func statlist(ls *LexState) {
	for block_follow(ls, 1) == 0 {
		if ls.T.Token == TK_RETURN {
			statement(ls)
			return
		}
		statement(ls)
	}
}

// fieldsel parses ['.' | ':'] NAME.
func fieldsel(ls *LexState, v *expdesc) {
	fs := ls.Fs
	var key expdesc
	luaK_exp2anyregup(fs, v)
	luaX_next(ls)
	codename(ls, &key)
	luaK_indexed(fs, v, &key)
}

// yindex parses '[' expr ']'.
func yindex(ls *LexState, v *expdesc) {
	luaX_next(ls)
	expr(ls, v)
	luaK_exp2val(ls.Fs, v)
	checknext(ls, ']')
}

// ---- Constructors ----------------------------------------------------------

// ConsControl controls constructor parsing/codegen.
type ConsControl struct {
	V          expdesc
	T          *expdesc
	Nh         int
	Na         int
	Tostore    int
	Maxtostore int
}

const MAX_CNST = (1 << 30) - 1 // INT_MAX/2

// recfield parses a record field: (NAME | '['exp']') = exp.
func recfield(ls *LexState, cc *ConsControl) {
	fs := ls.Fs
	reg := int(fs.Freereg)
	var tab, key, val expdesc
	if ls.T.Token == TK_NAME {
		codename(ls, &key)
	} else {
		yindex(ls, &key)
	}
	cc.Nh++
	checknext(ls, '=')
	tab = *cc.T
	luaK_indexed(fs, &tab, &key)
	expr(ls, &val)
	luaK_storevar(fs, &tab, &val)
	fs.Freereg = lu_byte(reg)
}

// closelistfield closes a pending list field.
func closelistfield(fs *FuncState, cc *ConsControl) {
	lua_assert(cc.Tostore > 0)
	luaK_exp2nextreg(fs, &cc.V)
	cc.V.K = VVOID
	if cc.Tostore >= cc.Maxtostore {
		luaK_setlist(fs, cc.T.Info, cc.Na, cc.Tostore)
		cc.Na += cc.Tostore
		cc.Tostore = 0
	}
}

// lastlistfield closes the last list field.
func lastlistfield(fs *FuncState, cc *ConsControl) {
	if cc.Tostore == 0 {
		return
	}
	if hasmultret(cc.V.K) {
		luaK_setmultret(fs, &cc.V)
		luaK_setlist(fs, cc.T.Info, cc.Na, LUA_MULTRET)
		cc.Na--
	} else {
		if cc.V.K != VVOID {
			luaK_exp2nextreg(fs, &cc.V)
		}
		luaK_setlist(fs, cc.T.Info, cc.Na, cc.Tostore)
	}
	cc.Na += cc.Tostore
}

// listfield parses a list field.
func listfield(ls *LexState, cc *ConsControl) {
	expr(ls, &cc.V)
	cc.Tostore++
}

// field parses a field: listfield | recfield.
func field(ls *LexState, cc *ConsControl) {
	switch ls.T.Token {
	case TK_NAME:
		if luaX_lookahead(ls) != '=' {
			listfield(ls, cc)
		} else {
			recfield(ls, cc)
		}
	case '[':
		recfield(ls, cc)
	default:
		listfield(ls, cc)
	}
}

// maxtostore computes the constructor register limit.
func maxtostore(fs *FuncState) int {
	numfreeregs := MAX_FSTACK - int(fs.Freereg)
	if numfreeregs >= 160 {
		return numfreeregs / 5
	}
	if numfreeregs >= 80 {
		return 10
	}
	return 1
}

// constructor parses a table constructor.
func constructor(ls *LexState, t *expdesc) {
	fs := ls.Fs
	line := ls.Linenumber
	pc := luaK_codevABCk(fs, OP_NEWTABLE, 0, 0, 0, 0)
	var cc ConsControl
	luaK_code(fs, 0) // space for extra arg
	cc.Na = 0
	cc.Nh = 0
	cc.Tostore = 0
	cc.T = t
	initExp(t, VNONRELOC, int(fs.Freereg))
	luaK_reserveregs(fs, 1)
	initExp(&cc.V, VVOID, 0)
	checknext(ls, '{')
	cc.Maxtostore = maxtostore(fs)
	for {
		if ls.T.Token == '}' {
			break
		}
		if cc.V.K != VVOID {
			closelistfield(fs, &cc)
		}
		field(ls, &cc)
		luaY_checklimit(fs, cc.Tostore+cc.Na+cc.Nh, MAX_CNST, "items in a constructor")
		if testnext(ls, ',') == 0 && testnext(ls, ';') == 0 {
			break
		}
	}
	check_match(ls, '}', '{', line)
	lastlistfield(fs, &cc)
	luaK_settablesize(fs, pc, t.Info, cc.Na, cc.Nh)
}

// setvararg marks the function as vararg.
func setvararg(fs *FuncState) {
	fs.F.Flag |= PF_VAHID
	luaK_codeABC(fs, OP_VARARGPREP, 0, 0, 0)
}

// parlist parses a parameter list.
func parlist(ls *LexState) {
	fs := ls.Fs
	f := fs.F
	nparams := 0
	varargk := 0
	if ls.T.Token != ')' {
		for {
			switch ls.T.Token {
			case TK_NAME:
				new_localvar(ls, str_checkname(ls))
				nparams++
			case TK_DOTS:
				varargk = 1
				luaX_next(ls)
				if ls.T.Token == TK_NAME {
					new_varkind(ls, str_checkname(ls), RDKVAVAR)
				} else {
					new_localvarliteral(ls, "(vararg table)")
				}
			default:
				luaX_syntaxerror(ls, bytePtrFromString("<name> or '...' expected"))
			}
			if varargk != 0 || testnext(ls, ',') == 0 {
				break
			}
		}
	}
	adjustlocalvars(ls, nparams)
	f.Numparams = lu_byte(int(fs.Nactvar))
	if varargk != 0 {
		setvararg(fs)
		adjustlocalvars(ls, 1)
	}
	luaK_reserveregs(fs, int(fs.Nactvar))
}

// body parses a function body.
func body(ls *LexState, e *expdesc, ismethod int, line int) {
	var new_fs FuncState
	var bl BlockCnt
	new_fs.F = addprototype(ls)
	new_fs.F.Linedefined = line
	open_func(ls, &new_fs, &bl)
	checknext(ls, '(')
	if ismethod != 0 {
		new_localvarliteral(ls, "self")
		adjustlocalvars(ls, 1)
	}
	parlist(ls)
	checknext(ls, ')')
	statlist(ls)
	new_fs.F.Lastlinedefined = ls.Linenumber
	check_match(ls, TK_END, TK_FUNCTION, line)
	codeclosure(ls, e)
	close_func(ls)
}

// explist parses an expression list; returns count.
func explist(ls *LexState, v *expdesc) int {
	n := 1
	expr(ls, v)
	for testnext(ls, ',') != 0 {
		luaK_exp2nextreg(ls.Fs, v)
		expr(ls, v)
		n++
	}
	return n
}

// funcargs parses a function call argument list.
func funcargs(ls *LexState, f *expdesc) {
	fs := ls.Fs
	var args expdesc
	var base, nparams int
	line := ls.Linenumber
	switch ls.T.Token {
	case '(':
		luaX_next(ls)
		if ls.T.Token == ')' {
			args.K = VVOID
		} else {
			explist(ls, &args)
			if hasmultret(args.K) {
				luaK_setmultret(fs, &args)
			}
		}
		check_match(ls, ')', '(', line)
	case '{':
		constructor(ls, &args)
	case TK_STRING:
		codestring(&args, ls.T.Seminfo.Ts)
		luaX_next(ls)
	default:
		luaX_syntaxerror(ls, bytePtrFromString("function arguments expected"))
		return
	}
	lua_assert(f.K == VNONRELOC)
	base = f.Info
	if hasmultret(args.K) {
		nparams = LUA_MULTRET
	} else {
		if args.K != VVOID {
			luaK_exp2nextreg(fs, &args)
		}
		nparams = int(fs.Freereg) - (base + 1)
	}
	initExp(f, VCALL, luaK_codeABC(fs, OP_CALL, base, nparams+1, 2))
	luaK_fixline(fs, line)
	fs.Freereg = lu_byte(base + 1)
}

// ---- Expressions -----------------------------------------------------------

// primaryexp parses NAME or '(' expr ')'.
func primaryexp(ls *LexState, v *expdesc) {
	switch ls.T.Token {
	case '(':
		line := ls.Linenumber
		luaX_next(ls)
		expr(ls, v)
		check_match(ls, ')', '(', line)
		luaK_dischargevars(ls.Fs, v)
	case TK_NAME:
		singlevar(ls, v)
	default:
		luaX_syntaxerror(ls, bytePtrFromString("unexpected symbol"))
	}
}

// suffixedexp parses a suffixed expression.
func suffixedexp(ls *LexState, v *expdesc) {
	fs := ls.Fs
	primaryexp(ls, v)
	for {
		switch ls.T.Token {
		case '.':
			fieldsel(ls, v)
		case '[':
			var key expdesc
			luaK_exp2anyregup(fs, v)
			yindex(ls, &key)
			luaK_indexed(fs, v, &key)
		case ':':
			var key expdesc
			luaX_next(ls)
			codename(ls, &key)
			luaK_self(fs, v, &key)
			funcargs(ls, v)
		case '(', TK_STRING, '{':
			luaK_exp2nextreg(fs, v)
			funcargs(ls, v)
		default:
			return
		}
	}
}

// simpleexp parses a simple expression.
func simpleexp(ls *LexState, v *expdesc) {
	switch ls.T.Token {
	case TK_FLT:
		initExp(v, VKFLT, 0)
		v.Nval = ls.T.Seminfo.R
	case TK_INT:
		initExp(v, VKINT, 0)
		v.Ival = ls.T.Seminfo.I
	case TK_STRING:
		codestring(v, ls.T.Seminfo.Ts)
	case TK_NIL:
		initExp(v, VNIL, 0)
	case TK_TRUE:
		initExp(v, VTRUE, 0)
	case TK_FALSE:
		initExp(v, VFALSE, 0)
	case TK_DOTS:
		fs := ls.Fs
		check_condition(ls, isvararg(fs.F), "cannot use '...' outside a vararg function")
		initExp(v, VVARARG, luaK_codeABC(fs, OP_VARARG, 0, int(fs.F.Numparams), 1))
	case '{':
		constructor(ls, v)
		return
	case TK_FUNCTION:
		luaX_next(ls)
		body(ls, v, 0, ls.Linenumber)
		return
	default:
		suffixedexp(ls, v)
		return
	}
	luaX_next(ls)
}

// getunopr maps a token to a unary operator.
func getunopr(op int) UnOpr {
	switch op {
	case TK_NOT:
		return OPR_NOT
	case '-':
		return OPR_MINUS
	case '~':
		return OPR_BNOT
	case '#':
		return OPR_LEN
	default:
		return OPR_NOUNOPR
	}
}

// getbinopr maps a token to a binary operator.
func getbinopr(op int) BinOpr {
	switch op {
	case '+':
		return OPR_ADD
	case '-':
		return OPR_SUB
	case '*':
		return OPR_MUL
	case '%':
		return OPR_MOD
	case '^':
		return OPR_POW
	case '/':
		return OPR_DIV
	case TK_IDIV:
		return OPR_IDIV
	case '&':
		return OPR_BAND
	case '|':
		return OPR_BOR
	case '~':
		return OPR_BXOR
	case TK_SHL:
		return OPR_SHL
	case TK_SHR:
		return OPR_SHR
	case TK_CONCAT:
		return OPR_CONCAT
	case TK_NE:
		return OPR_NE
	case TK_EQ:
		return OPR_EQ
	case '<':
		return OPR_LT
	case TK_LE:
		return OPR_LE
	case '>':
		return OPR_GT
	case TK_GE:
		return OPR_GE
	case TK_AND:
		return OPR_AND
	case TK_OR:
		return OPR_OR
	default:
		return OPR_NOBINOPR
	}
}

// priority is the priority table for binary operators (ORDER OPR).
var priority = [...]struct{ Left, Right int }{
	{10, 10}, {10, 10}, // '+' '-'
	{11, 11}, {11, 11}, // '*' '%'
	{14, 13},           // '^' (right associative)
	{11, 11}, {11, 11}, // '/' '//'
	{6, 6}, {4, 4}, {5, 5}, // '&' '|' '~'
	{7, 7}, {7, 7}, // '<<' '>>'
	{9, 8},                 // '..' (right associative)
	{3, 3}, {3, 3}, {3, 3}, // ==, <, <=
	{3, 3}, {3, 3}, {3, 3}, // ~=, >, >=
	{2, 2}, {1, 1}, // and, or
}

const UNARY_PRIORITY = 12

// subexpr parses (simpleexp | unop subexpr) { binop subexpr }.
func subexpr(ls *LexState, v *expdesc, limit int) BinOpr {
	enterlevel(ls)
	uop := getunopr(ls.T.Token)
	if uop != OPR_NOUNOPR {
		line := ls.Linenumber
		luaX_next(ls)
		subexpr(ls, v, UNARY_PRIORITY)
		luaK_prefix(ls.Fs, uop, v, line)
	} else {
		simpleexp(ls, v)
	}
	op := getbinopr(ls.T.Token)
	for op != OPR_NOBINOPR && priority[op].Left > limit {
		var v2 expdesc
		line := ls.Linenumber
		luaX_next(ls)
		luaK_infix(ls.Fs, op, v)
		nextop := subexpr(ls, &v2, priority[op].Right)
		luaK_posfix(ls.Fs, op, v, &v2, line)
		op = nextop
	}
	leavelevel(ls)
	return op
}

// expr parses an expression.
func expr(ls *LexState, v *expdesc) {
	subexpr(ls, v, 0)
}

// ---- Statements ------------------------------------------------------------

// block parses a block (enter/leave a block scope).
func block(ls *LexState) {
	fs := ls.Fs
	var bl BlockCnt
	enterblock(fs, &bl, 0)
	statlist(ls)
	leaveblock(fs)
}

// LHS_assign chains variables on the left of an assignment.
type LHS_assign struct {
	Prev *LHS_assign
	V    expdesc
}

// check_conflict checks for conflicts in an assignment to a table.
func check_conflict(ls *LexState, lh *LHS_assign, v *expdesc) {
	fs := ls.Fs
	extra := int(fs.Freereg)
	conflict := 0
	for ; lh != nil; lh = lh.Prev {
		if vkisindexed(lh.V.K) {
			if lh.V.K == VINDEXUP {
				if v.K == VUPVAL && lh.V.IndT == lu_byte(v.Info) {
					conflict = 1
					lh.V.K = VINDEXSTR
					lh.V.IndT = lu_byte(extra)
				}
			} else {
				if v.K == VLOCAL && lh.V.IndT == v.VarRidx {
					conflict = 1
					lh.V.IndT = lu_byte(extra)
				}
				if lh.V.K == VINDEXED && v.K == VLOCAL && lh.V.IndIdx == int(v.VarRidx) {
					conflict = 1
					lh.V.IndIdx = extra
				}
			}
		}
	}
	if conflict != 0 {
		if v.K == VLOCAL {
			luaK_codeABC(fs, OP_MOVE, extra, int(v.VarRidx), 0)
		} else {
			luaK_codeABC(fs, OP_GETUPVAL, extra, v.Info, 0)
		}
		luaK_reserveregs(fs, 1)
	}
}

// storevartop stores the "top" register in 'var'.
func storevartop(fs *FuncState, var_ *expdesc) {
	var e expdesc
	initExp(&e, VNONRELOC, int(fs.Freereg)-1)
	luaK_storevar(fs, var_, &e)
}

// restassign parses and compiles a multiple assignment.
func restassign(ls *LexState, lh *LHS_assign, nvars int) {
	var e expdesc
	check_condition(ls, vkisvar(lh.V.K), "syntax error")
	check_readonly(ls, &lh.V)
	if testnext(ls, ',') != 0 {
		var nv LHS_assign
		nv.Prev = lh
		suffixedexp(ls, &nv.V)
		if !vkisindexed(nv.V.K) {
			check_conflict(ls, lh, &nv.V)
		}
		enterlevel(ls)
		restassign(ls, &nv, nvars+1)
		leavelevel(ls)
	} else {
		var nexps int
		checknext(ls, '=')
		nexps = explist(ls, &e)
		if nexps != nvars {
			adjust_assign(ls, nvars, nexps, &e)
		} else {
			luaK_setoneret(ls.Fs, &e)
			luaK_storevar(ls.Fs, &lh.V, &e)
			return
		}
	}
	storevartop(ls.Fs, &lh.V)
}

// cond parses a condition and returns its false jump list.
func cond(ls *LexState) int {
	var v expdesc
	expr(ls, &v)
	if v.K == VNIL {
		v.K = VFALSE
	}
	luaK_goiftrue(ls.Fs, &v)
	return v.F
}

// gotostat parses a goto statement.
func gotostat(ls *LexState, line int) {
	name := str_checkname(ls)
	newgotoentry(ls, name, line)
}

// breakstat parses a break statement.
func breakstat(ls *LexState, line int) {
	var bl *BlockCnt
	for bl = ls.Fs.Bl; bl != nil; bl = bl.Previous {
		if bl.Isloop != 0 {
			break
		}
	}
	if bl == nil {
		luaX_syntaxerror(ls, bytePtrFromString("break outside loop"))
	}
	bl.Isloop = 2
	luaX_next(ls)
	newgotoentry(ls, ls.Brkn, line)
}

// checkrepeated checks for an already-defined label.
func checkrepeated(ls *LexState, name *TString) {
	lb := findlabel(ls, name, ls.Fs.Firstlabel)
	if lb != nil {
		luaK_semerror(ls, "label '%s' already defined on line %d", getstr(name), lb.Line)
	}
}

// labelstat parses a label statement.
func labelstat(ls *LexState, name *TString, line int) {
	checknext(ls, TK_DBCOLON)
	for ls.T.Token == ';' || ls.T.Token == TK_DBCOLON {
		statement(ls)
	}
	checkrepeated(ls, name)
	createlabel(ls, name, line, block_follow(ls, 0) != 0)
}

// whilestat parses a while statement.
func whilestat(ls *LexState, line int) {
	fs := ls.Fs
	var whileinit, condexit int
	var bl BlockCnt
	luaX_next(ls)
	whileinit = luaK_getlabel(fs)
	condexit = cond(ls)
	enterblock(fs, &bl, 1)
	checknext(ls, TK_DO)
	block(ls)
	luaK_jumpto(fs, whileinit)
	check_match(ls, TK_END, TK_WHILE, line)
	leaveblock(fs)
	luaK_patchtohere(fs, condexit)
}

// repeatstat parses a repeat statement.
func repeatstat(ls *LexState, line int) {
	var condexit int
	fs := ls.Fs
	repeat_init := luaK_getlabel(fs)
	var bl1, bl2 BlockCnt
	enterblock(fs, &bl1, 1)
	enterblock(fs, &bl2, 0)
	luaX_next(ls)
	statlist(ls)
	check_match(ls, TK_UNTIL, TK_REPEAT, line)
	condexit = cond(ls)
	if bl2.Upval != 0 {
		exit := luaK_jump(fs)
		luaK_patchtohere(fs, condexit)
		luaK_codeABC(fs, OP_CLOSE, int(reglevel(fs, int(bl2.Nactvar))), 0, 0)
		condexit = luaK_jump(fs)
		luaK_patchtohere(fs, exit)
	}
	luaK_patchlist(fs, condexit, repeat_init)
	leaveblock(fs)
	leaveblock(fs)
}

// exp1 reads an expression and puts its result in the next stack slot.
func exp1(ls *LexState) {
	var e expdesc
	expr(ls, &e)
	luaK_exp2nextreg(ls.Fs, &e)
	lua_assert(e.K == VNONRELOC)
}

// fixforjump fixes a for-loop jump.
func fixforjump(fs *FuncState, pc int, dest int, back int) {
	jmp := &protoCode(fs.F)[pc]
	offset := dest - (pc + 1)
	if back != 0 {
		offset = -offset
	}
	if offset > MAXARG_Bx {
		luaX_syntaxerror(fs.Ls, bytePtrFromString("control structure too long"))
	}
	SETARG_Bx(jmp, offset)
}

// forbody parses a for body.
func forbody(ls *LexState, base int, line int, nvars int, isgen int) {
	var forprep = [2]OpCode{OP_FORPREP, OP_TFORPREP}
	var forloop = [2]OpCode{OP_FORLOOP, OP_TFORLOOP}
	var bl BlockCnt
	fs := ls.Fs
	var prep, endfor int
	checknext(ls, TK_DO)
	prep = luaK_codeABx(fs, forprep[isgen], base, 0)
	fs.Freereg--
	enterblock(fs, &bl, 0)
	adjustlocalvars(ls, nvars)
	luaK_reserveregs(fs, nvars)
	block(ls)
	leaveblock(fs)
	fixforjump(fs, prep, luaK_getlabel(fs), 0)
	if isgen != 0 {
		luaK_codeABC(fs, OP_TFORCALL, base, 0, nvars)
		luaK_fixline(fs, line)
	}
	endfor = luaK_codeABx(fs, forloop[isgen], base, 0)
	fixforjump(fs, endfor, prep+1, 1)
	luaK_fixline(fs, line)
}

// fornum parses a numeric for.
func fornum(ls *LexState, varname *TString, line int) {
	fs := ls.Fs
	base := int(fs.Freereg)
	new_localvarliteral(ls, "(for state)")
	new_localvarliteral(ls, "(for state)")
	new_varkind(ls, varname, RDKCONST)
	checknext(ls, '=')
	exp1(ls)
	checknext(ls, ',')
	exp1(ls)
	if testnext(ls, ',') != 0 {
		exp1(ls)
	} else {
		luaK_int(fs, int(fs.Freereg), 1)
		luaK_reserveregs(fs, 1)
	}
	adjustlocalvars(ls, 2)
	forbody(ls, base, line, 1, 0)
}

// forlist parses a generic for.
func forlist(ls *LexState, indexname *TString) {
	fs := ls.Fs
	var e expdesc
	nvars := 4
	var line int
	base := int(fs.Freereg)
	new_localvarliteral(ls, "(for state)")
	new_localvarliteral(ls, "(for state)")
	new_localvarliteral(ls, "(for state)")
	new_varkind(ls, indexname, RDKCONST)
	for testnext(ls, ',') != 0 {
		new_localvar(ls, str_checkname(ls))
		nvars++
	}
	checknext(ls, TK_IN)
	line = ls.Linenumber
	adjust_assign(ls, 4, explist(ls, &e), &e)
	adjustlocalvars(ls, 3)
	marktobeclosed(fs)
	luaK_checkstack(fs, 2)
	forbody(ls, base, line, nvars-3, 1)
}

// forstat parses a for statement.
func forstat(ls *LexState, line int) {
	fs := ls.Fs
	var varname *TString
	var bl BlockCnt
	enterblock(fs, &bl, 1)
	luaX_next(ls)
	varname = str_checkname(ls)
	switch ls.T.Token {
	case '=':
		fornum(ls, varname, line)
	case ',', TK_IN:
		forlist(ls, varname)
	default:
		luaX_syntaxerror(ls, bytePtrFromString("'=' or 'in' expected"))
	}
	check_match(ls, TK_END, TK_FOR, line)
	leaveblock(fs)
}

// test_then_block parses [IF | ELSEIF] cond THEN block.
func test_then_block(ls *LexState, escapelist *int) {
	fs := ls.Fs
	var condtrue int
	luaX_next(ls)
	condtrue = cond(ls)
	checknext(ls, TK_THEN)
	block(ls)
	if ls.T.Token == TK_ELSE || ls.T.Token == TK_ELSEIF {
		luaK_concat(fs, escapelist, luaK_jump(fs))
	}
	luaK_patchtohere(fs, condtrue)
}

// ifstat parses an if statement.
func ifstat(ls *LexState, line int) {
	fs := ls.Fs
	escapelist := NO_JUMP
	test_then_block(ls, &escapelist)
	for ls.T.Token == TK_ELSEIF {
		test_then_block(ls, &escapelist)
	}
	if testnext(ls, TK_ELSE) != 0 {
		block(ls)
	}
	check_match(ls, TK_END, TK_IF, line)
	luaK_patchtohere(fs, escapelist)
}

// localfunc parses a local function.
func localfunc(ls *LexState) {
	var b expdesc
	fs := ls.Fs
	fvar := int(fs.Nactvar)
	new_localvar(ls, str_checkname(ls))
	adjustlocalvars(ls, 1)
	body(ls, &b, 0, ls.Linenumber)
	localdebuginfo(fs, fvar).Startpc = fs.Pc
}

// getvarattribute parses an attribute.
func getvarattribute(ls *LexState, df lu_byte) lu_byte {
	if testnext(ls, '<') != 0 {
		ts := str_checkname(ls)
		attr := getstr(ts)
		checknext(ls, '>')
		if stringBytesEqual(attr, "const") {
			return RDKCONST
		}
		if stringBytesEqual(attr, "close") {
			return RDKTOCLOSE
		}
		luaK_semerror(ls, "unknown attribute '%s'", attr)
	}
	return df
}

// checktoclose emits TBC if there is a to-be-closed variable.
func checktoclose(fs *FuncState, level int) {
	if level != -1 {
		marktobeclosed(fs)
		luaK_codeABC(fs, OP_TBC, int(reglevel(fs, level)), 0, 0)
	}
}

// localstat parses a local variable statement.
func localstat(ls *LexState) {
	fs := ls.Fs
	toclose := -1
	var vidx int
	nvars := 0
	var nexps int
	var e expdesc
	defkind := getvarattribute(ls, VDKREG)
	for {
		vname := str_checkname(ls)
		kind := getvarattribute(ls, defkind)
		vidx = new_varkind(ls, vname, kind)
		if kind == RDKTOCLOSE {
			if toclose != -1 {
				luaK_semerror(ls, "multiple to-be-closed variables in local list")
			}
			toclose = int(fs.Nactvar) + nvars
		}
		nvars++
		if testnext(ls, ',') == 0 {
			break
		}
	}
	if testnext(ls, '=') != 0 {
		nexps = explist(ls, &e)
	} else {
		e.K = VVOID
		nexps = 0
	}
	var_ := getlocalvardesc(fs, vidx)
	if nvars == nexps && var_.Kind == RDKCONST && luaK_exp2const(fs, &e, &var_.K) != 0 {
		var_.Kind = RDKCTC
		adjustlocalvars(ls, nvars-1)
		fs.Nactvar++
	} else {
		adjust_assign(ls, nvars, nexps, &e)
		adjustlocalvars(ls, nvars)
	}
	checktoclose(fs, toclose)
}

// getglobalattribute gets a global variable attribute.
func getglobalattribute(ls *LexState, df lu_byte) lu_byte {
	kind := getvarattribute(ls, df)
	switch kind {
	case RDKTOCLOSE:
		luaK_semerror(ls, "global variables cannot be to-be-closed")
		return kind
	case RDKCONST:
		return GDKCONST
	default:
		return kind
	}
}

// checkglobal generates an ERRNNIL check for a global variable.
func checkglobal(ls *LexState, varname *TString, line int) {
	fs := ls.Fs
	var var_ expdesc
	buildglobal(ls, varname, &var_)
	k := var_.IndKeystr
	luaK_codecheckglobal(fs, &var_, k, line)
}

// initglobal traverses a list of globals to be initialized.
func initglobal(ls *LexState, nvars, firstidx, n, line int) {
	if n == nvars {
		var e expdesc
		nexps := explist(ls, &e)
		adjust_assign(ls, nvars, nexps, &e)
	} else {
		fs := ls.Fs
		var var_ expdesc
		varname := getlocalvardesc(fs, firstidx+n).Name
		buildglobal(ls, varname, &var_)
		enterlevel(ls)
		initglobal(ls, nvars, firstidx, n+1, line)
		leavelevel(ls)
		checkglobal(ls, varname, line)
		storevartop(fs, &var_)
	}
}

// globalnames parses a list of global names.
func globalnames(ls *LexState, defkind lu_byte) {
	fs := ls.Fs
	nvars := 0
	var lastidx int
	for {
		vname := str_checkname(ls)
		kind := getglobalattribute(ls, defkind)
		lastidx = new_varkind(ls, vname, kind)
		nvars++
		if testnext(ls, ',') == 0 {
			break
		}
	}
	if testnext(ls, '=') != 0 {
		initglobal(ls, nvars, lastidx-nvars+1, 0, ls.Linenumber)
	}
	fs.Nactvar += int16(nvars) // activate declaration
}

// globalstat parses a global declaration statement.
func globalstat(ls *LexState) {
	fs := ls.Fs
	defkind := getglobalattribute(ls, GDKREG)
	if testnext(ls, '*') == 0 {
		globalnames(ls, defkind)
	} else {
		new_varkind(ls, nil, defkind)
		fs.Nactvar++ // activate declaration
	}
}

// globalfunc parses a global function declaration.
func globalfunc(ls *LexState, line int) {
	var var_, b expdesc
	fs := ls.Fs
	fname := str_checkname(ls)
	new_varkind(ls, fname, GDKREG)
	fs.Nactvar++
	buildglobal(ls, fname, &var_)
	body(ls, &b, 0, ls.Linenumber)
	checkglobal(ls, fname, line)
	luaK_storevar(fs, &var_, &b)
	luaK_fixline(fs, line)
}

// globalstatfunc parses GLOBAL globalfunc | GLOBAL globalstat.
func globalstatfunc(ls *LexState, line int) {
	luaX_next(ls) // skip 'global'
	if testnext(ls, TK_FUNCTION) != 0 {
		globalfunc(ls, line)
	} else {
		globalstat(ls)
	}
}

// funcname parses a function name; returns ismethod.
func funcname(ls *LexState, v *expdesc) int {
	ismethod := 0
	singlevar(ls, v)
	for ls.T.Token == '.' {
		fieldsel(ls, v)
	}
	if ls.T.Token == ':' {
		ismethod = 1
		fieldsel(ls, v)
	}
	return ismethod
}

// funcstat parses a function statement.
func funcstat(ls *LexState, line int) {
	var v, b expdesc
	ismethod := 0
	luaX_next(ls)
	ismethod = funcname(ls, &v)
	check_readonly(ls, &v)
	body(ls, &b, ismethod, line)
	luaK_storevar(ls.Fs, &v, &b)
	luaK_fixline(ls.Fs, line)
}

// exprstat parses a function call or assignment statement.
func exprstat(ls *LexState) {
	fs := ls.Fs
	var v LHS_assign
	suffixedexp(ls, &v.V)
	if ls.T.Token == '=' || ls.T.Token == ',' {
		v.Prev = nil
		restassign(ls, &v, 1)
	} else {
		check_condition(ls, v.V.K == VCALL, "syntax error")
		inst := &protoCode(fs.F)[v.V.Info]
		SETARG_C(inst, 1)
	}
}

// retstat parses a return statement.
func retstat(ls *LexState) {
	fs := ls.Fs
	var e expdesc
	var nret int
	first := int(luaY_nvarstack(fs))
	if block_follow(ls, 1) != 0 || ls.T.Token == ';' {
		nret = 0
	} else {
		nret = explist(ls, &e)
		if hasmultret(e.K) {
			luaK_setmultret(fs, &e)
			if e.K == VCALL && nret == 1 && fs.Bl.Insidetbc == 0 {
				SET_OPCODE(&protoCode(fs.F)[e.Info], OP_TAILCALL)
				lua_assert(GETARG_A(protoCode(fs.F)[e.Info]) == int(luaY_nvarstack(fs)))
			}
			nret = LUA_MULTRET
		} else {
			if nret == 1 {
				first = luaK_exp2anyreg(fs, &e)
			} else {
				luaK_exp2nextreg(fs, &e)
				lua_assert(nret == int(fs.Freereg)-first)
			}
		}
	}
	luaK_ret(fs, first, nret)
	testnext(ls, ';') // skip optional semicolon
}

// statement parses a statement.
func statement(ls *LexState) {
	line := ls.Linenumber
	enterlevel(ls)
	switch ls.T.Token {
	case ';':
		luaX_next(ls)
	case TK_IF:
		ifstat(ls, line)
	case TK_WHILE:
		whilestat(ls, line)
	case TK_DO:
		luaX_next(ls)
		block(ls)
		check_match(ls, TK_END, TK_DO, line)
	case TK_FOR:
		forstat(ls, line)
	case TK_REPEAT:
		repeatstat(ls, line)
	case TK_FUNCTION:
		funcstat(ls, line)
	case TK_LOCAL:
		luaX_next(ls)
		if testnext(ls, TK_FUNCTION) != 0 {
			localfunc(ls)
		} else {
			localstat(ls)
		}
	case TK_GLOBAL:
		globalstatfunc(ls, line)
	case TK_DBCOLON:
		luaX_next(ls)
		labelstat(ls, str_checkname(ls), line)
	case TK_RETURN:
		luaX_next(ls)
		retstat(ls)
	case TK_BREAK:
		breakstat(ls, line)
	case TK_GOTO:
		luaX_next(ls)
		gotostat(ls, line)
	case TK_NAME:
		if LuaTestCompatGlobal && ls.T.Seminfo.Ts == ls.Glbn {
			lk := luaX_lookahead(ls)
			if lk == '<' || lk == TK_NAME || lk == '*' || lk == TK_FUNCTION {
				globalstatfunc(ls, line)
				break
			}
		}
		fallthrough
	default:
		exprstat(ls)
	}
	lua_assert(ls.Fs.F.Maxstacksize >= ls.Fs.Freereg && ls.Fs.Freereg >= luaY_nvarstack(ls.Fs))
	ls.Fs.Freereg = luaY_nvarstack(ls.Fs)
	leavelevel(ls)
}

// mainfunc compiles the main function.
func mainfunc(ls *LexState, fs *FuncState) {
	var bl BlockCnt
	open_func(ls, fs, &bl)
	setvararg(fs)
	env := allocupvalue(fs)
	env.Instack = 1
	env.Idx = 0
	env.Kind = VDKREG
	env.Name = ls.Envn
	luaC_objbarrier(ls.L, &fs.F.GCObject, &env.Name.GCObject)
	luaX_next(ls)
	statlist(ls)
	check(ls, TK_EOS)
	close_func(ls)
}

// luaY_parser compiles a chunk to a closure.
func luaY_parser(L *State, z *ZIO, anchor *Table, buff *Mbuffer, dyd *Dyndata, name *byte, firstchar int, tokens *[]SourceToken) *LClosure {
	var lexstate LexState
	lexstate.tokens = tokens
	var funcstate FuncState
	lexstate.H = anchor
	cl := luaF_newLclosure(L, 1)
	luaD_anchorobj(L, anchor, obj2gco(&cl.ClosureHeader.GCObject))
	funcstate.F = luaF_newproto(L)
	cl.P = funcstate.F
	luaC_objbarrier(L, &cl.ClosureHeader.GCObject, &funcstate.F.GCObject)
	funcstate.F.Source = luaS_new(L, name)
	luaC_objbarrier(L, &funcstate.F.GCObject, &funcstate.F.Source.GCObject)
	lexstate.Buff = buff
	lexstate.Dyd = dyd
	dyd.Actvar.N = 0
	dyd.Gt.N = 0
	dyd.Label.N = 0
	luaX_setinput(L, &lexstate, z, funcstate.F.Source, firstchar)
	mainfunc(&lexstate, &funcstate)
	lua_assert(funcstate.Prev == nil && funcstate.Nups == 1 && lexstate.Fs == nil)
	lua_assert(dyd.Actvar.N == 0 && dyd.Gt.N == 0 && dyd.Label.N == 0)
	return cl
}

// stringBytesEqual compares a C-string to a Go string.
func stringBytesEqual(p *byte, s string) bool {
	n := int(cstrlen(p))
	if n != len(s) {
		return false
	}
	b := unsafe.Slice(p, n)
	for i := 0; i < n; i++ {
		if b[i] != s[i] {
			return false
		}
	}
	return true
}
