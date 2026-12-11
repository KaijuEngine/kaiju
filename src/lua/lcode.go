// LuaPort: resources/lua-5.5.1/src/lcode.c
//
// 1:1 port of the Lua 5.5.1 code generator.
//
// See PORTING.md for the porting plan and conventions.

package lua

import "unsafe"

const NO_JUMP = -1

// ---- BinOpr / UnOpr (ORDER OPR) -------------------------------------------

type BinOpr = int

const (
	OPR_ADD BinOpr = iota
	OPR_SUB
	OPR_MUL
	OPR_MOD
	OPR_POW
	OPR_DIV
	OPR_IDIV
	OPR_BAND
	OPR_BOR
	OPR_BXOR
	OPR_SHL
	OPR_SHR
	OPR_CONCAT
	OPR_EQ
	OPR_LT
	OPR_LE
	OPR_NE
	OPR_GT
	OPR_GE
	OPR_AND
	OPR_OR
	OPR_NOBINOPR
)

func foldbinop(op BinOpr) bool { return op <= OPR_SHR }

type UnOpr = int

const (
	OPR_MINUS UnOpr = iota
	OPR_BNOT
	OPR_NOT
	OPR_LEN
	OPR_NOUNOPR
)

// hasjumps reports whether expression e has jump lists (C macro).
func hasjumps(e *expdesc) bool { return e.T != e.F }

// getinstruction returns the instruction of a VRELOC/VCALL/VVARARG expression.
func getinstruction(fs *FuncState, e *expdesc) Instruction {
	return protoCode(fs.F)[e.Info]
}

// nvalue returns the number value of a number (C nvalue macro).
func nvalue(o *TValue) Number {
	if ttisinteger(o) {
		return Number(ivalue(o))
	}
	return fltvalue(o)
}

// invalidInstruction is the static 'invalidinstruction' from lcode.c.
var invalidInstruction = ^Instruction(0)

// luaK_semerror raises a semantic error (lcode.c).
func luaK_semerror(ls *LexState, fmt string, args ...any) {
	msg := luaO_pushfstring(ls.L, bytePtrFromString(fmt), args...)
	ls.T.Token = 0 // remove "near <token>" from final message
	ls.Linenumber = ls.Lastline
	luaX_syntaxerror(ls, msg)
}

// tonumeral fills 'v' with a numeric constant value; returns 1 if e is a numeral.
func tonumeral(e *expdesc, v *TValue) int {
	if hasjumps(e) {
		return 0 // not a numeral
	}
	switch e.K {
	case VKINT:
		if v != nil {
			setivalue(v, e.Ival)
		}
		return 1
	case VKFLT:
		if v != nil {
			setfltvalue(v, e.Nval)
		}
		return 1
	default:
		return 0
	}
}

// const2val gets the constant value of a VCONST expression.
func const2val(fs *FuncState, e *expdesc) *TValue {
	lua_assert(e.K == VCONST)
	return &unsafeAddVardesc(fs.Ls.Dyd.Actvar.Arr, e.Info).K
}

// luaK_exp2const fills 'v' if expression is a constant.
func luaK_exp2const(fs *FuncState, e *expdesc, v *TValue) int {
	if hasjumps(e) {
		return 0 // not a constant
	}
	switch e.K {
	case VFALSE:
		setbfvalue(v)
		return 1
	case VTRUE:
		setbtvalue(v)
		return 1
	case VNIL:
		setnilvalue(v)
		return 1
	case VKSTR:
		setsvalue(fs.Ls.L, v, e.Strval)
		return 1
	case VCONST:
		setobj(v, const2val(fs, e))
		return 1
	default:
		return tonumeral(e, v)
	}
}

// previousinstruction returns the previous instruction or the invalid one.
func previousinstruction(fs *FuncState) *Instruction {
	if fs.Pc > fs.Lasttarget {
		return &protoCode(fs.F)[fs.Pc-1]
	}
	return &invalidInstruction
}

// luaK_nil emits OP_LOADNIL, optimizing consecutive ranges.
func luaK_nil(fs *FuncState, from int, n int) {
	l := from + n - 1 // last register to set nil
	previous := previousinstruction(fs)
	if GET_OPCODE(*previous) == OP_LOADNIL { // previous is LOADNIL?
		pfrom := GETARG_A(*previous)
		pl := pfrom + GETARG_B(*previous)
		if (pfrom <= from && from <= pl+1) || (from <= pfrom && pfrom <= l+1) {
			if pfrom < from {
				from = pfrom
			}
			if pl > l {
				l = pl
			}
			SETARG_A(previous, from)
			SETARG_B(previous, l-from)
			return
		}
	}
	luaK_codeABC(fs, OP_LOADNIL, from, n-1, 0)
}

// getjump gets the destination of a jump, or NO_JUMP at list end.
func getjump(fs *FuncState, pc int) int {
	offset := GETARG_sJ(protoCode(fs.F)[pc])
	if offset == NO_JUMP {
		return NO_JUMP
	}
	return (pc + 1) + offset
}

// fixjump fixes the jump at 'pc' to jump to 'dest'.
func fixjump(fs *FuncState, pc int, dest int) {
	jmp := &protoCode(fs.F)[pc]
	offset := dest - (pc + 1)
	lua_assert(dest != NO_JUMP)
	if !(-OFFSET_sJ <= offset && offset <= MAXARG_sJ-OFFSET_sJ) {
		luaX_syntaxerror(fs.Ls, bytePtrFromString("control structure too long"))
	}
	lua_assert(GET_OPCODE(*jmp) == OP_JMP)
	SETARG_sJ(jmp, offset)
}

// luaK_concat concatenates jump-list l2 into l1.
func luaK_concat(fs *FuncState, l1 *int, l2 int) {
	if l2 == NO_JUMP {
		return
	}
	if *l1 == NO_JUMP {
		*l1 = l2
		return
	}
	list := *l1
	var next int
	for {
		next = getjump(fs, list)
		if next == NO_JUMP {
			break
		}
		list = next
	}
	fixjump(fs, list, l2)
}

// luaK_jump creates a jump instruction and returns its position.
func luaK_jump(fs *FuncState) int {
	return codesJ(fs, OP_JMP, NO_JUMP, 0)
}

// luaK_jumpto patches a jump (C macro luaK_jumpto(fs,t)).
func luaK_jumpto(fs *FuncState, t int) {
	luaK_patchlist(fs, luaK_jump(fs), t)
}

// luaK_ret codes a return instruction.
func luaK_ret(fs *FuncState, first int, nret int) {
	var op OpCode
	switch nret {
	case 0:
		op = OP_RETURN0
	case 1:
		op = OP_RETURN1
	default:
		op = OP_RETURN
	}
	luaY_checklimit(fs, nret+1, MAXARG_B, "returns")
	luaK_codeABC(fs, op, first, nret+1, 0)
}

// condjump codes a test/comparison followed by a jump; returns jump position.
func condjump(fs *FuncState, op OpCode, A, B, C, k int) int {
	luaK_codeABCk(fs, op, A, B, C, k)
	return luaK_jump(fs)
}

// luaK_getlabel marks the current pc as a jump target and returns it.
func luaK_getlabel(fs *FuncState) int {
	fs.Lasttarget = fs.Pc
	return fs.Pc
}

// getjumpcontrol returns the instruction "controlling" a jump.
func getjumpcontrol(fs *FuncState, pc int) *Instruction {
	pi := &protoCode(fs.F)[pc]
	if pc >= 1 && testTMode(GET_OPCODE(protoCode(fs.F)[pc-1])) {
		return &protoCode(fs.F)[pc-1]
	}
	return pi
}

// patchtestreg patches destination register for TESTSET.
func patchtestreg(fs *FuncState, node int, reg int) int {
	i := getjumpcontrol(fs, node)
	if GET_OPCODE(*i) != OP_TESTSET {
		return 0
	}
	if reg != NO_REG && reg != GETARG_B(*i) {
		SETARG_A(i, reg)
	} else {
		*i = CREATE_ABCk(OP_TEST, GETARG_B(*i), 0, 0, GETARG_k(*i))
	}
	return 1
}

// removevalues traverses a list of tests ensuring no one produces a value.
func removevalues(fs *FuncState, list int) {
	for ; list != NO_JUMP; list = getjump(fs, list) {
		patchtestreg(fs, list, NO_REG)
	}
}

// patchlistaux patches a list of tests' destinations and registers.
func patchlistaux(fs *FuncState, list int, vtarget int, reg int, dtarget int) {
	for list != NO_JUMP {
		next := getjump(fs, list)
		if patchtestreg(fs, list, reg) != 0 {
			fixjump(fs, list, vtarget)
		} else {
			fixjump(fs, list, dtarget)
		}
		list = next
	}
}

// luaK_patchlist patches all jumps in 'list' to jump to 'target'.
func luaK_patchlist(fs *FuncState, list int, target int) {
	lua_assert(target <= fs.Pc)
	patchlistaux(fs, list, target, NO_REG, target)
}

// luaK_patchtohere patches list to the current position.
func luaK_patchtohere(fs *FuncState, list int) {
	hr := luaK_getlabel(fs)
	luaK_patchlist(fs, list, hr)
}

const LIMLINEDIFF = 0x80

// savelineinfo saves line info for a new instruction.
func savelineinfo(fs *FuncState, f *Proto, line int) {
	linedif := line - fs.Previousline
	pc := fs.Pc - 1 // last instruction coded
	if absInt(linedif) >= LIMLINEDIFF || fs.Iwthabs >= MAXIWTHABS {
		f.Abslineinfo = luaM_growvector[AbsLineInfo](fs.Ls.L, f.Abslineinfo, fs.Nabslineinfo, &f.Sizeabslineinfo, 2147483647, "lines")
		protoAbslineinfo(f)[fs.Nabslineinfo].Pc = int32(pc)
		protoAbslineinfo(f)[fs.Nabslineinfo].Line = int32(line)
		fs.Nabslineinfo++
		linedif = ABSLINEINFO
		fs.Iwthabs = 1
	}
	f.Lineinfo = luaM_growvector[ls_byte](fs.Ls.L, f.Lineinfo, pc, &f.Sizelineinfo, 2147483647, "opcodes")
	protoLineinfo(f)[pc] = ls_byte(linedif)
	fs.Previousline = line
}

// removelastlineinfo removes line info from the last instruction.
func removelastlineinfo(fs *FuncState) {
	f := fs.F
	pc := fs.Pc - 1
	if int(protoLineinfo(f)[pc]) != int(ABSLINEINFO) {
		fs.Previousline -= int(protoLineinfo(f)[pc])
		fs.Iwthabs--
	} else {
		lua_assert(protoAbslineinfo(f)[fs.Nabslineinfo-1].Pc == int32(pc))
		fs.Nabslineinfo--
		fs.Iwthabs = MAXIWTHABS + 1
	}
}

// removelastinstruction removes the last instruction created.
func removelastinstruction(fs *FuncState) {
	removelastlineinfo(fs)
	fs.Pc--
}

// luaK_code emits instruction 'i' with line info; returns its position.
func luaK_code(fs *FuncState, i Instruction) int {
	f := fs.F
	f.Code = luaM_growvector[Instruction](fs.Ls.L, f.Code, fs.Pc, &f.Sizecode, 2147483647, "opcodes")
	protoCode(f)[fs.Pc] = i
	fs.Pc++
	savelineinfo(fs, f, fs.Ls.Lastline)
	return fs.Pc - 1
}

// luaK_codeABC emits an iABC instruction with k = 0 (C macro).
func luaK_codeABC(fs *FuncState, o OpCode, A, B, C int) int {
	return luaK_codeABCk(fs, o, A, B, C, 0)
}

// luaK_codeABCk emits an iABC instruction.
func luaK_codeABCk(fs *FuncState, o OpCode, A, B, C, k int) int {
	lua_assert(getOpMode(o) == OPMODE_iABC)
	lua_assert(A <= MAXARG_A && B <= MAXARG_B && C <= MAXARG_C && (k & ^1) == 0)
	return luaK_code(fs, CREATE_ABCk(o, A, B, C, k))
}

// luaK_codevABCk emits an ivABC instruction.
func luaK_codevABCk(fs *FuncState, o OpCode, A, B, C, k int) int {
	lua_assert(getOpMode(o) == OPMODE_ivABC)
	lua_assert(A <= MAXARG_A && B <= MAXARG_vB && C <= MAXARG_vC && (k & ^1) == 0)
	return luaK_code(fs, CREATE_vABCk(o, A, B, C, k))
}

// luaK_codeABx emits an iABx instruction.
func luaK_codeABx(fs *FuncState, o OpCode, A, Bc int) int {
	lua_assert(getOpMode(o) == OPMODE_iABx)
	lua_assert(A <= MAXARG_A && Bc <= MAXARG_Bx)
	return luaK_code(fs, CREATE_ABx(o, A, Bc))
}

// codeAsBx emits an iAsBx instruction.
func codeAsBx(fs *FuncState, o OpCode, A, Bc int) int {
	b := Bc + OFFSET_sBx
	lua_assert(getOpMode(o) == OPMODE_iAsBx)
	lua_assert(A <= MAXARG_A && b <= MAXARG_Bx)
	return luaK_code(fs, CREATE_ABx(o, A, b))
}

// codesJ emits an isJ instruction.
func codesJ(fs *FuncState, o OpCode, sj, k int) int {
	j := sj + OFFSET_sJ
	lua_assert(getOpMode(o) == OPMODE_isJ)
	lua_assert(j <= MAXARG_sJ && (k & ^1) == 0)
	return luaK_code(fs, CREATE_sJ(o, j, k))
}

// codeextraarg emits an "extra argument" instruction (iAx).
func codeextraarg(fs *FuncState, A int) int {
	lua_assert(A <= MAXARG_Ax)
	return luaK_code(fs, CREATE_Ax(OP_EXTRAARG, A))
}

// luaK_codek emits a load-constant instruction (LOADK or LOADKX + extra).
func luaK_codek(fs *FuncState, reg, k int) int {
	if k <= MAXARG_Bx {
		return luaK_codeABx(fs, OP_LOADK, reg, k)
	}
	p := luaK_codeABx(fs, OP_LOADKX, reg, 0)
	codeextraarg(fs, k)
	return p
}

// luaK_checkstack checks register-stack level.
func luaK_checkstack(fs *FuncState, n int) {
	newstack := int(fs.Freereg) + n
	if newstack > int(fs.F.Maxstacksize) {
		luaY_checklimit(fs, newstack, MAX_FSTACK, "registers")
		fs.F.Maxstacksize = lu_byte(newstack)
	}
}

// luaK_reserveregs reserves n registers.
func luaK_reserveregs(fs *FuncState, n int) {
	luaK_checkstack(fs, n)
	fs.Freereg = lu_byte(int(fs.Freereg) + n)
}

// freereg frees register 'reg' if not a constant/local.
func freereg(fs *FuncState, reg int) {
	if reg >= int(luaY_nvarstack(fs)) {
		fs.Freereg--
		lua_assert(reg == int(fs.Freereg))
	}
}

// freeregs frees two registers in proper order.
func freeregs(fs *FuncState, r1, r2 int) {
	if r1 > r2 {
		freereg(fs, r1)
		freereg(fs, r2)
	} else {
		freereg(fs, r2)
		freereg(fs, r1)
	}
}

// freeexp frees the register used by expression e (if any).
func freeexp(fs *FuncState, e *expdesc) {
	if e.K == VNONRELOC {
		freereg(fs, e.Info)
	}
}

// freeexps frees registers used by e1 and e2.
func freeexps(fs *FuncState, e1, e2 *expdesc) {
	r1 := -1
	r2 := -1
	if e1.K == VNONRELOC {
		r1 = e1.Info
	}
	if e2.K == VNONRELOC {
		r2 = e2.Info
	}
	freeregs(fs, r1, r2)
}

// addk adds constant 'v' to the prototype's constant list.
func addk(fs *FuncState, f *Proto, v *TValue) int {
	L := fs.Ls.L
	oldsize := f.Sizek
	k := fs.Nk
	f.K = luaM_growvector[TValue](L, f.K, k, &f.Sizek, MAXARG_Ax, "constants")
	for oldsize < f.Sizek {
		setnilvalue(&protoK(f)[oldsize])
		oldsize++
	}
	setobj(&protoK(f)[k], v)
	fs.Nk++
	luaC_barrier(L, &f.GCObject, v)
	return k
}

// k2proto uses the cache to reuse a constant index.
func k2proto(fs *FuncState, key *TValue, v *TValue) int {
	var val TValue
	f := fs.F
	tag := luaH_get(fs.Kcache, key, &val)
	if !tagisempty(tag) {
		k := int(ivalue(&val))
		lua_assert(ttisfloat(key) || luaV_rawequalobj(&protoK(f)[k], v))
		return k
	}
	k := addk(fs, f, v)
	setivalue(&val, Integer(k))
	luaH_set(fs.Ls.L, fs.Kcache, key, &val)
	return k
}

// stringK adds a string to the constants; returns its index.
func stringK(fs *FuncState, s *TString) int {
	var o TValue
	setsvalue(fs.Ls.L, &o, s)
	return k2proto(fs, &o, &o)
}

// luaK_intK adds an integer constant.
func luaK_intK(fs *FuncState, n Integer) int {
	var o TValue
	setivalue(&o, n)
	return k2proto(fs, &o, &o)
}

// luaK_numberK adds a float constant with collision-safe key.
func luaK_numberK(fs *FuncState, r Number) int {
	var o, kv TValue
	setfltvalue(&o, r)
	if r == 0 {
		setpvalue(&kv, unsafe.Pointer(fs))
		return k2proto(fs, &kv, &o)
	}
	nbm := 53 // MANT_DIG for double
	q := Number(ldexpNumber(1.0, -nbm+1))
	k := r * (1 + q)
	var ik Integer
	setfltvalue(&kv, k)
	if luaV_flttointeger(k, &ik, F2Ieq) == 0 {
		n := k2proto(fs, &kv, &o)
		if luaV_rawequalobj(&protoK(fs.F)[n], &o) {
			return n
		}
	}
	return addk(fs, fs.F, &o)
}

// boolF adds a false constant.
func boolF(fs *FuncState) int {
	var o TValue
	setbfvalue(&o)
	return k2proto(fs, &o, &o)
}

// boolT adds a true constant.
func boolT(fs *FuncState) int {
	var o TValue
	setbtvalue(&o)
	return k2proto(fs, &o, &o)
}

// nilK adds a nil constant (uses the kcache table as key).
func nilK(fs *FuncState) int {
	L := fs.Ls.L
	var k TValue
	sethvalue(L, &k, fs.Kcache)
	return k2proto(fs, &k, &G(L).Nilvalue)
}

// fitsC checks whether i fits in an sC operand.
func fitsC(i Integer) bool {
	return Unsigned(i)+Unsigned(OFFSET_sC) <= Unsigned(MAXARG_C)
}

// fitsBx checks whether i fits in an sBx operand.
func fitsBx(i Integer) bool {
	return Integer(-OFFSET_sBx) <= i && i <= Integer(MAXARG_Bx-OFFSET_sBx)
}

// luaK_int codes an integer load (LOADI or constant).
func luaK_int(fs *FuncState, reg int, i Integer) {
	if fitsBx(i) {
		codeAsBx(fs, OP_LOADI, reg, int(i))
		return
	}
	luaK_codek(fs, reg, luaK_intK(fs, i))
}

// luaK_float codes a float load (LOADF or constant).
func luaK_float(fs *FuncState, reg int, f Number) {
	var fi Integer
	if luaV_flttointeger(f, &fi, F2Ieq) != 0 && fitsBx(fi) {
		codeAsBx(fs, OP_LOADF, reg, int(fi))
		return
	}
	luaK_codek(fs, reg, luaK_numberK(fs, f))
}

// luaK_codecheckglobal codes an ERRNNIL check for a global variable.
func luaK_codecheckglobal(fs *FuncState, var_ *expdesc, k int, line int) {
	luaK_exp2anyreg(fs, var_)
	luaK_fixline(fs, line)
	if k >= MAXARG_Bx {
		k = 0
	} else {
		k = k + 1
	}
	luaK_codeABx(fs, OP_ERRNNIL, var_.Info, k)
	luaK_fixline(fs, line)
	freeexp(fs, var_)
}

// luaK_setreturns fixes an expression to return nresults.
func luaK_setreturns(fs *FuncState, e *expdesc, nresults int) {
	pc := &protoCode(fs.F)[e.Info]
	luaY_checklimit(fs, nresults+1, MAXARG_C, "multiple results")
	if e.K == VCALL {
		SETARG_C(pc, nresults+1)
	} else {
		lua_assert(e.K == VVARARG)
		SETARG_C(pc, nresults+1)
		SETARG_A(pc, int(fs.Freereg))
		luaK_reserveregs(fs, 1)
	}
}

// str2K converts VKSTR to VK.
func str2K(fs *FuncState, e *expdesc) int {
	lua_assert(e.K == VKSTR)
	e.Info = stringK(fs, e.Strval)
	e.K = VK
	return e.Info
}

// luaK_setmultret sets an expression to return all results (C macro).
func luaK_setmultret(fs *FuncState, e *expdesc) {
	luaK_setreturns(fs, e, LUA_MULTRET)
}

// luaK_setoneret fixes an expression to return one result.
func luaK_setoneret(fs *FuncState, e *expdesc) {
	if e.K == VCALL {
		lua_assert(GETARG_C(getinstruction(fs, e)) == 2)
		e.K = VNONRELOC
		e.Info = GETARG_A(getinstruction(fs, e))
	} else if e.K == VVARARG {
		SETARG_C(&protoCode(fs.F)[e.Info], 2)
		e.K = VRELOC
	}
}

// luaK_vapar2local changes a vararg parameter into a regular local.
func luaK_vapar2local(fs *FuncState, var_ *expdesc) {
	needvatab(fs.F)
	var_.K = VLOCAL
}

// luaK_dischargevars ensures expression is not a variable/const.
func luaK_dischargevars(fs *FuncState, e *expdesc) {
	switch e.K {
	case VCONST:
		const2exp(const2val(fs, e), e)
	case VVARGVAR:
		luaK_vapar2local(fs, e)
		fallthrough
	case VLOCAL:
		temp := int(e.VarRidx)
		e.Info = temp
		e.K = VNONRELOC
	case VUPVAL:
		e.Info = luaK_codeABC(fs, OP_GETUPVAL, 0, e.Info, 0)
		e.K = VRELOC
	case VINDEXUP:
		e.Info = luaK_codeABC(fs, OP_GETTABUP, 0, int(e.IndT), e.IndIdx)
		e.K = VRELOC
	case VINDEXI:
		freereg(fs, int(e.IndT))
		e.Info = luaK_codeABC(fs, OP_GETI, 0, int(e.IndT), e.IndIdx)
		e.K = VRELOC
	case VINDEXSTR:
		freereg(fs, int(e.IndT))
		e.Info = luaK_codeABC(fs, OP_GETFIELD, 0, int(e.IndT), e.IndIdx)
		e.K = VRELOC
	case VINDEXED:
		freeregs(fs, int(e.IndT), e.IndIdx)
		e.Info = luaK_codeABC(fs, OP_GETTABLE, 0, int(e.IndT), e.IndIdx)
		e.K = VRELOC
	case VVARGIND:
		freeregs(fs, int(e.IndT), e.IndIdx)
		e.Info = luaK_codeABC(fs, OP_GETVARG, 0, int(e.IndT), e.IndIdx)
		e.K = VRELOC
	case VVARARG, VCALL:
		luaK_setoneret(fs, e)
	default:
		// there is one value available (somewhere)
	}
}

// discharge2reg ensures expression value is in register 'reg'.
func discharge2reg(fs *FuncState, e *expdesc, reg int) {
	luaK_dischargevars(fs, e)
	switch e.K {
	case VNIL:
		luaK_nil(fs, reg, 1)
	case VFALSE:
		luaK_codeABC(fs, OP_LOADFALSE, reg, 0, 0)
	case VTRUE:
		luaK_codeABC(fs, OP_LOADTRUE, reg, 0, 0)
	case VKSTR:
		str2K(fs, e)
		fallthrough
	case VK:
		luaK_codek(fs, reg, e.Info)
	case VKFLT:
		luaK_float(fs, reg, e.Nval)
	case VKINT:
		luaK_int(fs, reg, e.Ival)
	case VRELOC:
		pc := &protoCode(fs.F)[e.Info]
		SETARG_A(pc, reg)
	case VNONRELOC:
		if reg != e.Info {
			luaK_codeABC(fs, OP_MOVE, reg, e.Info, 0)
		}
	default:
		lua_assert(e.K == VJMP)
		return
	}
	e.Info = reg
	e.K = VNONRELOC
}

// discharge2anyreg ensures value is in a register.
func discharge2anyreg(fs *FuncState, e *expdesc) {
	if e.K != VNONRELOC {
		luaK_reserveregs(fs, 1)
		discharge2reg(fs, e, int(fs.Freereg)-1)
	}
}

// code_loadbool codes a load-bool instruction at a jump-target-safe position.
func code_loadbool(fs *FuncState, A int, op OpCode) int {
	luaK_getlabel(fs)
	return luaK_codeABC(fs, op, A, 0, 0)
}

// need_value checks whether a list has a jump without a value.
func need_value(fs *FuncState, list int) int {
	for ; list != NO_JUMP; list = getjump(fs, list) {
		i := *getjumpcontrol(fs, list)
		if GET_OPCODE(i) != OP_TESTSET {
			return 1
		}
	}
	return 0
}

// exp2reg ensures final expression result is in register 'reg'.
func exp2reg(fs *FuncState, e *expdesc, reg int) {
	discharge2reg(fs, e, reg)
	if e.K == VJMP {
		luaK_concat(fs, &e.T, e.Info)
	}
	if hasjumps(e) {
		var final int
		p_f := NO_JUMP
		p_t := NO_JUMP
		if need_value(fs, e.T) != 0 || need_value(fs, e.F) != 0 {
			fj := NO_JUMP
			if e.K == VJMP {
				fj = NO_JUMP
			} else {
				fj = luaK_jump(fs)
			}
			p_f = code_loadbool(fs, reg, OP_LFALSESKIP)
			p_t = code_loadbool(fs, reg, OP_LOADTRUE)
			luaK_patchtohere(fs, fj)
		}
		final = luaK_getlabel(fs)
		patchlistaux(fs, e.F, final, reg, p_f)
		patchlistaux(fs, e.T, final, reg, p_t)
	}
	e.F = NO_JUMP
	e.T = NO_JUMP
	e.Info = reg
	e.K = VNONRELOC
}

// luaK_exp2nextreg ensures result is in next available register.
func luaK_exp2nextreg(fs *FuncState, e *expdesc) {
	luaK_dischargevars(fs, e)
	freeexp(fs, e)
	luaK_reserveregs(fs, 1)
	exp2reg(fs, e, int(fs.Freereg)-1)
}

// luaK_exp2anyreg ensures result is in some register and returns it.
func luaK_exp2anyreg(fs *FuncState, e *expdesc) int {
	luaK_dischargevars(fs, e)
	if e.K == VNONRELOC {
		if !hasjumps(e) {
			return e.Info
		}
		if e.Info >= int(luaY_nvarstack(fs)) {
			exp2reg(fs, e, e.Info)
			return e.Info
		}
	}
	luaK_exp2nextreg(fs, e)
	return e.Info
}

// luaK_exp2anyregup ensures result is in a register, upvalue, or vararg param.
func luaK_exp2anyregup(fs *FuncState, e *expdesc) {
	if (e.K != VUPVAL && e.K != VVARGVAR) || hasjumps(e) {
		luaK_exp2anyreg(fs, e)
	}
}

// luaK_exp2val ensures result is in a register or is a constant.
func luaK_exp2val(fs *FuncState, e *expdesc) {
	if e.K == VJMP || hasjumps(e) {
		luaK_exp2anyreg(fs, e)
	} else {
		luaK_dischargevars(fs, e)
	}
}

// luaK_exp2K tries to make e a K expression with index in R/K range.
func luaK_exp2K(fs *FuncState, e *expdesc) int {
	if !hasjumps(e) {
		var info int
		switch e.K {
		case VTRUE:
			info = boolT(fs)
		case VFALSE:
			info = boolF(fs)
		case VNIL:
			info = nilK(fs)
		case VKINT:
			info = luaK_intK(fs, e.Ival)
		case VKFLT:
			info = luaK_numberK(fs, e.Nval)
		case VKSTR:
			info = stringK(fs, e.Strval)
		case VK:
			info = e.Info
		default:
			return 0
		}
		if info <= MAXINDEXRK {
			e.K = VK
			e.Info = info
			return 1
		}
	}
	return 0
}

// exp2RK ensures result is in a valid R/K index; returns 1 iff K.
func exp2RK(fs *FuncState, e *expdesc) int {
	if luaK_exp2K(fs, e) != 0 {
		return 1
	}
	luaK_exp2anyreg(fs, e)
	return 0
}

// codeABRK codes an instruction with R/K operand ec.
func codeABRK(fs *FuncState, o OpCode, A, B int, ec *expdesc) {
	k := exp2RK(fs, ec)
	luaK_codeABCk(fs, o, A, B, ec.Info, k)
}

// luaK_storevar generates code to store 'ex' into variable 'var'.
func luaK_storevar(fs *FuncState, var_ *expdesc, ex *expdesc) {
	switch var_.K {
	case VLOCAL:
		freeexp(fs, ex)
		exp2reg(fs, ex, int(var_.VarRidx))
		return
	case VUPVAL:
		e := luaK_exp2anyreg(fs, ex)
		luaK_codeABC(fs, OP_SETUPVAL, e, var_.Info, 0)
	case VINDEXUP:
		codeABRK(fs, OP_SETTABUP, int(var_.IndT), var_.IndIdx, ex)
	case VINDEXI:
		codeABRK(fs, OP_SETI, int(var_.IndT), var_.IndIdx, ex)
	case VINDEXSTR:
		codeABRK(fs, OP_SETFIELD, int(var_.IndT), var_.IndIdx, ex)
	case VVARGIND:
		needvatab(fs.F)
		fallthrough
	case VINDEXED:
		codeABRK(fs, OP_SETTABLE, int(var_.IndT), var_.IndIdx, ex)
	default:
		lua_assert(false)
	}
	freeexp(fs, ex)
}

// negatecondition negates a comparison condition.
func negatecondition(fs *FuncState, e *expdesc) {
	pc := getjumpcontrol(fs, e.Info)
	lua_assert(testTMode(GET_OPCODE(*pc)) && GET_OPCODE(*pc) != OP_TESTSET && GET_OPCODE(*pc) != OP_TEST)
	SETARG_k(pc, GETARG_k(*pc)^1)
}

// jumponcond emits a jump if e is 'cond'.
func jumponcond(fs *FuncState, e *expdesc, cond int) int {
	if e.K == VRELOC {
		ie := getinstruction(fs, e)
		if GET_OPCODE(ie) == OP_NOT {
			removelastinstruction(fs)
			return condjump(fs, OP_TEST, GETARG_B(ie), 0, 0, cond^1)
		}
	}
	discharge2anyreg(fs, e)
	freeexp(fs, e)
	return condjump(fs, OP_TESTSET, NO_REG, e.Info, 0, cond)
}

// luaK_goiftrue emits code to go through if e is true, jump otherwise.
func luaK_goiftrue(fs *FuncState, e *expdesc) {
	luaK_dischargevars(fs, e)
	var pc int
	switch e.K {
	case VJMP:
		negatecondition(fs, e)
		pc = e.Info
	case VK, VKFLT, VKINT, VKSTR, VTRUE:
		pc = NO_JUMP
	default:
		pc = jumponcond(fs, e, 0)
	}
	luaK_concat(fs, &e.F, pc)
	luaK_patchtohere(fs, e.T)
	e.T = NO_JUMP
}

// luaK_goiffalse emits code to go through if e is false, jump otherwise.
func luaK_goiffalse(fs *FuncState, e *expdesc) {
	luaK_dischargevars(fs, e)
	var pc int
	switch e.K {
	case VJMP:
		pc = e.Info
	case VNIL, VFALSE:
		pc = NO_JUMP
	default:
		pc = jumponcond(fs, e, 1)
	}
	luaK_concat(fs, &e.T, pc)
	luaK_patchtohere(fs, e.F)
	e.F = NO_JUMP
}

// codenot codes 'not e', doing constant folding.
func codenot(fs *FuncState, e *expdesc) {
	switch e.K {
	case VNIL, VFALSE:
		e.K = VTRUE
	case VK, VKFLT, VKINT, VKSTR, VTRUE:
		e.K = VFALSE
	case VJMP:
		negatecondition(fs, e)
	case VRELOC, VNONRELOC:
		discharge2anyreg(fs, e)
		freeexp(fs, e)
		e.Info = luaK_codeABC(fs, OP_NOT, 0, e.Info, 0)
		e.K = VRELOC
	default:
		lua_assert(false)
	}
	temp := e.F
	e.F = e.T
	e.T = temp
	removevalues(fs, e.F)
	removevalues(fs, e.T)
}

// isKstr checks short literal string.
func isKstr(fs *FuncState, e *expdesc) int {
	if e.K == VK && !hasjumps(e) && e.Info <= MAXINDEXRK {
		return boolToInt(ttisshrstring(&protoK(fs.F)[e.Info]))
	}
	return 0
}

// isKint checks literal integer.
func isKint(e *expdesc) int {
	if e.K == VKINT && !hasjumps(e) {
		return 1
	}
	return 0
}

// isCint checks integer constant that fits in register C.
func isCint(e *expdesc) int {
	return boolToInt(isKint(e) != 0 && Unsigned(e.Ival) <= Unsigned(MAXARG_C))
}

// isSCint checks integer constant that fits in sC.
func isSCint(e *expdesc) int {
	return boolToInt(isKint(e) != 0 && fitsC(e.Ival))
}

// isSCnumber checks integer/float constant fitting in sB or sC.
func isSCnumber(e *expdesc, pi *int, isfloat *int) int {
	var i Integer
	if e.K == VKINT {
		i = e.Ival
	} else if e.K == VKFLT && luaV_flttointeger(e.Nval, &i, F2Ieq) != 0 {
		*isfloat = 1
	} else {
		return 0
	}
	if !hasjumps(e) && fitsC(i) {
		*pi = int2sC(int(i))
		return 1
	}
	return 0
}

// luaK_self emits SELF instruction or equivalent.
func luaK_self(fs *FuncState, e *expdesc, key *expdesc) {
	luaK_exp2anyreg(fs, e)
	ereg := e.Info
	freeexp(fs, e)
	base := int(fs.Freereg)
	e.Info = base
	e.K = VNONRELOC
	luaK_reserveregs(fs, 2)
	lua_assert(key.K == VKSTR)
	if strisshr(key.Strval) && luaK_exp2K(fs, key) != 0 {
		luaK_codeABCk(fs, OP_SELF, base, ereg, key.Info, 0)
	} else {
		luaK_exp2anyreg(fs, key)
		luaK_codeABC(fs, OP_MOVE, base+1, ereg, 0)
		luaK_codeABC(fs, OP_GETTABLE, base, ereg, key.Info)
	}
	freeexp(fs, key)
}

// fillidxk fills an index expression kind/idx.
func fillidxk(t *expdesc, idx int, k expkind) {
	t.IndIdx = idx
	t.K = k
}

// luaK_indexed creates expression t[k].
func luaK_indexed(fs *FuncState, t *expdesc, k *expdesc) {
	keystr := -1
	if k.K == VKSTR {
		keystr = str2K(fs, k)
	}
	lua_assert(!hasjumps(t) && (t.K == VLOCAL || t.K == VVARGVAR || t.K == VNONRELOC || t.K == VUPVAL))
	if t.K == VUPVAL && isKstr(fs, k) == 0 {
		luaK_exp2anyreg(fs, t)
	}
	if t.K == VUPVAL {
		temp := lu_byte(t.Info)
		t.IndT = temp
		lua_assert(isKstr(fs, k) != 0)
		fillidxk(t, k.Info, VINDEXUP)
	} else if t.K == VVARGVAR {
		kreg := luaK_exp2anyreg(fs, k)
		vreg := lu_byte(t.VarRidx)
		lua_assert(int(vreg) == int(fs.F.Numparams))
		t.IndT = vreg
		fillidxk(t, kreg, VVARGIND)
	} else {
		var temp lu_byte
		if t.K == VLOCAL {
			temp = t.VarRidx
		} else {
			temp = lu_byte(t.Info)
		}
		t.IndT = temp
		if isKstr(fs, k) != 0 {
			fillidxk(t, k.Info, VINDEXSTR)
		} else if isCint(k) != 0 {
			fillidxk(t, int(k.Ival), VINDEXI)
		} else {
			fillidxk(t, luaK_exp2anyreg(fs, k), VINDEXED)
		}
	}
	t.IndKeystr = keystr
	t.IndRo = 0
}

// validop returns false if folding can raise an error.
func validop(op int, v1, v2 *TValue) int {
	switch op {
	case LUA_OPBAND, LUA_OPBOR, LUA_OPBXOR, LUA_OPSHL, LUA_OPSHR, LUA_OPBNOT:
		var i Integer
		if luaV_tointegerns(v1, &i, LUA_FLOORN2I) == 0 || luaV_tointegerns(v2, &i, LUA_FLOORN2I) == 0 {
			return 0
		}
		return 1
	case LUA_OPDIV, LUA_OPIDIV, LUA_OPMOD:
		return boolToInt(nvalue(v2) != 0)
	default:
		return 1
	}
}

// constfolding tries to constant-fold an operation.
func constfolding(fs *FuncState, op int, e1 *expdesc, e2 *expdesc) int {
	var v1, v2, res TValue
	if tonumeral(e1, &v1) == 0 || tonumeral(e2, &v2) == 0 || validop(op, &v1, &v2) == 0 {
		return 0
	}
	luaO_rawarith(fs.Ls.L, op, &v1, &v2, &res)
	if ttisinteger(&res) {
		e1.K = VKINT
		e1.Ival = ivalue(&res)
	} else {
		n := fltvalue(&res)
		if luai_numisnan(n) || n == 0 {
			return 0
		}
		e1.K = VKFLT
		e1.Nval = n
	}
	return 1
}

// binopr2op converts BinOpr to OpCode (ORDER OPR - ORDER OP).
func binopr2op(opr BinOpr, baser BinOpr, base OpCode) OpCode {
	lua_assert(baser <= opr && ((baser == OPR_ADD && opr <= OPR_SHR) || (baser == OPR_LT && opr <= OPR_LE)))
	return OpCode((int(opr) - int(baser)) + int(base))
}

// unopr2op converts UnOpr to OpCode (ORDER OPR - ORDER OP).
func unopr2op(opr UnOpr) OpCode {
	return OpCode((int(opr) - int(OPR_MINUS)) + int(OP_UNM))
}

// binopr2TM converts BinOpr to a tag method (ORDER OPR - ORDER TM).
func binopr2TM(opr BinOpr) int {
	lua_assert(OPR_ADD <= opr && opr <= OPR_SHR)
	return (int(opr) - int(OPR_ADD)) + int(TM_ADD)
}

// codeunexpval emits code for unary value-producing expressions.
func codeunexpval(fs *FuncState, op OpCode, e *expdesc, line int) {
	r := luaK_exp2anyreg(fs, e)
	freeexp(fs, e)
	e.Info = luaK_codeABC(fs, op, 0, r, 0)
	e.K = VRELOC
	luaK_fixline(fs, line)
}

// finishbinexpval emits binary value-producing expressions.
func finishbinexpval(fs *FuncState, e1, e2 *expdesc, op OpCode, v2, flip, line int, mmop OpCode, event int) {
	v1 := luaK_exp2anyreg(fs, e1)
	pc := luaK_codeABCk(fs, op, 0, v1, v2, 0)
	freeexps(fs, e1, e2)
	e1.Info = pc
	e1.K = VRELOC
	luaK_fixline(fs, line)
	luaK_codeABCk(fs, mmop, v1, v2, event, flip)
	luaK_fixline(fs, line)
}

// codebinexpval emits binary value-producing expressions over two registers.
func codebinexpval(fs *FuncState, opr BinOpr, e1, e2 *expdesc, line int) {
	op := binopr2op(opr, OPR_ADD, OP_ADD)
	v2 := luaK_exp2anyreg(fs, e2)
	lua_assert((VNIL <= e1.K && e1.K <= VKSTR) || e1.K == VNONRELOC || e1.K == VRELOC)
	lua_assert(OP_ADD <= op && op <= OP_SHR)
	finishbinexpval(fs, e1, e2, op, v2, 0, line, OP_MMBIN, binopr2TM(opr))
}

// codebini codes binary operators with immediate operands.
func codebini(fs *FuncState, op OpCode, e1, e2 *expdesc, flip, line int, event int) {
	v2 := int2sC(int(e2.Ival))
	lua_assert(e2.K == VKINT)
	finishbinexpval(fs, e1, e2, op, v2, flip, line, OP_MMBINI, event)
}

// codebinK codes binary operators with K operand.
func codebinK(fs *FuncState, opr BinOpr, e1, e2 *expdesc, flip, line int) {
	event := binopr2TM(opr)
	v2 := e2.Info
	op := binopr2op(opr, OPR_ADD, OP_ADDK)
	finishbinexpval(fs, e1, e2, op, v2, flip, line, OP_MMBINK, event)
}

// finishbinexpneg tries to code a binary operator negating its second operand.
func finishbinexpneg(fs *FuncState, e1, e2 *expdesc, op OpCode, line int, event int) int {
	if isKint(e2) == 0 {
		return 0
	}
	i2 := e2.Ival
	if !(fitsC(i2) && fitsC(-i2)) {
		return 0
	}
	v2 := int(i2)
	finishbinexpval(fs, e1, e2, op, int2sC(-v2), 0, line, OP_MMBINI, event)
	SETARG_B(&protoCode(fs.F)[fs.Pc-1], int2sC(v2))
	return 1
}

// swapexps swaps two expressions.
func swapexps(e1, e2 *expdesc) {
	temp := *e1
	*e1 = *e2
	*e2 = temp
}

// codebinNoK codes binary operators with no constant operand.
func codebinNoK(fs *FuncState, opr BinOpr, e1, e2 *expdesc, flip, line int) {
	if flip != 0 {
		swapexps(e1, e2)
	}
	codebinexpval(fs, opr, e1, e2, line)
}

// codearith codes arithmetic operators.
func codearith(fs *FuncState, opr BinOpr, e1, e2 *expdesc, flip, line int) {
	if tonumeral(e2, nil) != 0 && luaK_exp2K(fs, e2) != 0 {
		codebinK(fs, opr, e1, e2, flip, line)
	} else {
		codebinNoK(fs, opr, e1, e2, flip, line)
	}
}

// codecommutative codes commutative operators.
func codecommutative(fs *FuncState, op BinOpr, e1, e2 *expdesc, line int) {
	flip := 0
	if tonumeral(e1, nil) != 0 {
		swapexps(e1, e2)
		flip = 1
	}
	if op == OPR_ADD && isSCint(e2) != 0 {
		codebini(fs, OP_ADDI, e1, e2, flip, line, TM_ADD)
	} else {
		codearith(fs, op, e1, e2, flip, line)
	}
}

// codebitwise codes bitwise operations.
func codebitwise(fs *FuncState, opr BinOpr, e1, e2 *expdesc, line int) {
	flip := 0
	if e1.K == VKINT {
		swapexps(e1, e2)
		flip = 1
	}
	if e2.K == VKINT && luaK_exp2K(fs, e2) != 0 {
		codebinK(fs, opr, e1, e2, flip, line)
	} else {
		codebinNoK(fs, opr, e1, e2, flip, line)
	}
}

// codeorder emits code for order comparisons.
func codeorder(fs *FuncState, opr BinOpr, e1, e2 *expdesc) {
	var r1, r2 int
	isfloat := 0
	var op OpCode
	if isSCnumber(e2, &r2, &isfloat) != 0 {
		r1 = luaK_exp2anyreg(fs, e1)
		op = binopr2op(opr, OPR_LT, OP_LTI)
	} else if isSCnumber(e1, &r2, &isfloat) != 0 {
		r1 = luaK_exp2anyreg(fs, e2)
		op = binopr2op(opr, OPR_LT, OP_GTI)
	} else {
		r1 = luaK_exp2anyreg(fs, e1)
		r2 = luaK_exp2anyreg(fs, e2)
		op = binopr2op(opr, OPR_LT, OP_LT)
	}
	freeexps(fs, e1, e2)
	e1.Info = condjump(fs, op, r1, r2, isfloat, 1)
	e1.K = VJMP
}

// codeeq emits code for equality comparisons.
func codeeq(fs *FuncState, opr BinOpr, e1, e2 *expdesc) {
	var r1, r2 int
	isfloat := 0
	var op OpCode
	if e1.K != VNONRELOC {
		lua_assert(e1.K == VK || e1.K == VKINT || e1.K == VKFLT)
		swapexps(e1, e2)
	}
	r1 = luaK_exp2anyreg(fs, e1)
	if isSCnumber(e2, &r2, &isfloat) != 0 {
		op = OP_EQI
	} else if exp2RK(fs, e2) != 0 {
		op = OP_EQK
		r2 = e2.Info
	} else {
		op = OP_EQ
		r2 = luaK_exp2anyreg(fs, e2)
	}
	freeexps(fs, e1, e2)
	if opr == OPR_EQ {
		e1.Info = condjump(fs, op, r1, r2, isfloat, 1)
	} else {
		e1.Info = condjump(fs, op, r1, r2, isfloat, 0)
	}
	e1.K = VJMP
}

// luaK_prefix applies a prefix operation.
func luaK_prefix(fs *FuncState, opr UnOpr, e *expdesc, line int) {
	ef := expdesc{K: VKINT, F: NO_JUMP, T: NO_JUMP}
	luaK_dischargevars(fs, e)
	switch opr {
	case OPR_MINUS, OPR_BNOT:
		if constfolding(fs, int(opr)+LUA_OPUNM, e, &ef) != 0 {
			break
		}
		fallthrough
	case OPR_LEN:
		codeunexpval(fs, unopr2op(opr), e, line)
	case OPR_NOT:
		codenot(fs, e)
	default:
		lua_assert(false)
	}
}

// luaK_infix processes the 1st operand of a binary operation.
func luaK_infix(fs *FuncState, op BinOpr, v *expdesc) {
	luaK_dischargevars(fs, v)
	switch op {
	case OPR_AND:
		luaK_goiftrue(fs, v)
	case OPR_OR:
		luaK_goiffalse(fs, v)
	case OPR_CONCAT:
		luaK_exp2nextreg(fs, v)
	case OPR_ADD, OPR_SUB, OPR_MUL, OPR_DIV, OPR_IDIV, OPR_MOD, OPR_POW,
		OPR_BAND, OPR_BOR, OPR_BXOR, OPR_SHL, OPR_SHR:
		if tonumeral(v, nil) == 0 {
			luaK_exp2anyreg(fs, v)
		}
	case OPR_EQ, OPR_NE:
		if tonumeral(v, nil) == 0 {
			exp2RK(fs, v)
		}
	case OPR_LT, OPR_LE, OPR_GT, OPR_GE:
		var dummy, dummy2 int
		if isSCnumber(v, &dummy, &dummy2) == 0 {
			luaK_exp2anyreg(fs, v)
		}
	default:
		lua_assert(false)
	}
}

// codeconcat creates code for '(e1 .. e2)', merging nested concats.
func codeconcat(fs *FuncState, e1, e2 *expdesc, line int) {
	ie2 := previousinstruction(fs)
	if GET_OPCODE(*ie2) == OP_CONCAT {
		n := GETARG_B(*ie2)
		lua_assert(e1.Info+1 == GETARG_A(*ie2))
		freeexp(fs, e2)
		SETARG_A(ie2, e1.Info)
		SETARG_B(ie2, n+1)
	} else {
		luaK_codeABC(fs, OP_CONCAT, e1.Info, 2, 0)
		freeexp(fs, e2)
		luaK_fixline(fs, line)
	}
}

// luaK_posfix finalizes a binary operation.
func luaK_posfix(fs *FuncState, opr BinOpr, e1, e2 *expdesc, line int) {
	luaK_dischargevars(fs, e2)
	if foldbinop(opr) && constfolding(fs, int(opr)+LUA_OPADD, e1, e2) != 0 {
		return
	}
	switch opr {
	case OPR_AND:
		lua_assert(e1.T == NO_JUMP)
		luaK_concat(fs, &e2.F, e1.F)
		*e1 = *e2
	case OPR_OR:
		lua_assert(e1.F == NO_JUMP)
		luaK_concat(fs, &e2.T, e1.T)
		*e1 = *e2
	case OPR_CONCAT:
		luaK_exp2nextreg(fs, e2)
		codeconcat(fs, e1, e2, line)
	case OPR_ADD, OPR_MUL:
		codecommutative(fs, opr, e1, e2, line)
	case OPR_SUB:
		if finishbinexpneg(fs, e1, e2, OP_ADDI, line, TM_SUB) != 0 {
			break // coded as (r1 + -I)
		}
		fallthrough
	case OPR_DIV, OPR_IDIV, OPR_MOD, OPR_POW:
		codearith(fs, opr, e1, e2, 0, line)
	case OPR_BAND, OPR_BOR, OPR_BXOR:
		codebitwise(fs, opr, e1, e2, line)
	case OPR_SHL:
		if isSCint(e1) != 0 {
			swapexps(e1, e2)
			codebini(fs, OP_SHLI, e1, e2, 1, line, TM_SHL)
		} else if finishbinexpneg(fs, e1, e2, OP_SHRI, line, TM_SHL) != 0 {
			// coded as (r1 >> -I)
		} else {
			codebinexpval(fs, opr, e1, e2, line)
		}
	case OPR_SHR:
		if isSCint(e2) != 0 {
			codebini(fs, OP_SHRI, e1, e2, 0, line, TM_SHR)
		} else {
			codebinexpval(fs, opr, e1, e2, line)
		}
	case OPR_EQ, OPR_NE:
		codeeq(fs, opr, e1, e2)
	case OPR_GT, OPR_GE:
		swapexps(e1, e2)
		opr = (opr - OPR_GT) + OPR_LT
		fallthrough
	case OPR_LT, OPR_LE:
		codeorder(fs, opr, e1, e2)
	default:
		lua_assert(false)
	}
}

// luaK_fixline changes line info at the current position.
func luaK_fixline(fs *FuncState, line int) {
	removelastlineinfo(fs)
	savelineinfo(fs, fs.F, line)
}

// luaK_settablesize sets the NEWTABLE instruction sizes.
func luaK_settablesize(fs *FuncState, pc int, ra, asize, hsize int) {
	inst := &protoCode(fs.F)[pc]
	extra := asize / (MAXARG_vC + 1)
	rc := asize % (MAXARG_vC + 1)
	k := boolToInt(extra > 0)
	if hsize != 0 {
		hsize = int(luaO_ceillog2(uint32(hsize))) + 1
	} else {
		hsize = 0
	}
	*inst = CREATE_vABCk(OP_NEWTABLE, ra, hsize, rc, k)
	protoCode(fs.F)[pc+1] = CREATE_Ax(OP_EXTRAARG, extra)
}

// luaK_setlist emits a SETLIST instruction.
func luaK_setlist(fs *FuncState, base, nelems, tostore int) {
	lua_assert(tostore != 0)
	if tostore == LUA_MULTRET {
		tostore = 0
	}
	if nelems <= MAXARG_vC {
		luaK_codevABCk(fs, OP_SETLIST, base, tostore, nelems, 0)
	} else {
		extra := nelems / (MAXARG_vC + 1)
		nelems %= (MAXARG_vC + 1)
		luaK_codevABCk(fs, OP_SETLIST, base, tostore, nelems, 1)
		codeextraarg(fs, extra)
	}
	fs.Freereg = lu_byte(base + 1)
}

// finaltarget returns the final target of a jump (skipping jumps to jumps).
func finaltarget(code []Instruction, i int) int {
	for count := 0; count < 100; count++ {
		pc := code[i]
		if GET_OPCODE(pc) != OP_JMP {
			break
		}
		i += GETARG_sJ(pc) + 1
	}
	return i
}

// luaK_finish does the final peephole pass over function code.
func luaK_finish(fs *FuncState) {
	p := fs.F
	if p.Flag&PF_VATAB != 0 {
		p.Flag &= ^lu_byte(PF_VAHID)
	}
	code := protoCode(p)
	for i := 0; i < fs.Pc; i++ {
		pc := &code[i]
		lua_assert(i == 0 || luaP_isOT(code[i-1]) == luaP_isIT(*pc))
		switch GET_OPCODE(*pc) {
		case OP_RETURN0, OP_RETURN1:
			if fs.Needclose != 0 || (p.Flag&PF_VAHID) != 0 {
				SET_OPCODE(pc, OP_RETURN)
			} else {
				break
			}
			fallthrough
		case OP_RETURN, OP_TAILCALL:
			if fs.Needclose != 0 {
				SETARG_k(pc, 1)
			}
			if p.Flag&PF_VAHID != 0 {
				SETARG_C(pc, int(p.Numparams)+1)
			}
		case OP_GETVARG:
			if p.Flag&PF_VATAB != 0 {
				SET_OPCODE(pc, OP_GETTABLE)
			}
		case OP_VARARG:
			if p.Flag&PF_VATAB != 0 {
				SETARG_k(pc, 1)
			}
		case OP_JMP:
			target := finaltarget(code, i)
			fixjump(fs, i, target)
		default:
		}
	}
}


// absInt returns the absolute value of an int.
func absInt(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
