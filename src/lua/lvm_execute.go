// LuaPort: resources/lua-5.5.1/src/lvm.c (luaV_execute / luaV_finishOp)
//
// 1:1 port of the Lua 5.5.1 main interpreter loop. Switch-based dispatch (no
// computed goto; do NOT port ljumptab.h).
//
// The C code uses gotos ('startfunc', 'returning', 'ret') to enter/exit the
// loop. In Go these are modeled as labels in the same function; every
// behavior is kept. C macros (RA/RB/RC/KB/KC/RKC, Protect, dojump,
// docondjump, savestate, checkGC, op_arith*, op_bitwise, op_order,
// op_orderI) are expressed as small helper functions or inline statements.
//
// See PORTING.md for the porting plan and conventions.

package lua

import "unsafe"

// ---- Interpreter helpers ----------------------------------------------------

// raSlot: RA(i) -> base + GETARG_A(i).
func raSlot(base *StackValue, i Instruction) *StackValue {
	return stackAdvance(base, GETARG_A(i))
}

// rbSlot: RB(i) -> base + GETARG_B(i).
func rbSlot(base *StackValue, i Instruction) *StackValue {
	return stackAdvance(base, GETARG_B(i))
}

// rcSlot: RC(i) -> base + GETARG_C(i).
func rcSlot(base *StackValue, i Instruction) *StackValue {
	return stackAdvance(base, GETARG_C(i))
}

// kbSlot: KB(i) -> k + GETARG_B(i).
func kbSlot(k *TValue, i Instruction) *TValue {
	return (*TValue)(unsafe.Add(unsafe.Pointer(k), GETARG_B(i)*int(unsafe.Sizeof(TValue{}))))
}

// kcSlot: KC(i) -> k + GETARG_C(i).
func kcSlot(k *TValue, i Instruction) *TValue {
	return (*TValue)(unsafe.Add(unsafe.Pointer(k), GETARG_C(i)*int(unsafe.Sizeof(TValue{}))))
}

// kxSlot: k + GETARG_Ax (LOADKX).
func kxSlot(k *TValue, ax int) *TValue {
	return (*TValue)(unsafe.Add(unsafe.Pointer(k), ax*int(unsafe.Sizeof(TValue{}))))
}

// rkcValue: RKC(i) -> k+GETARG_C(i) if TESTARG_k(i) else s2v(base+GETARG_C(i)).
func rkcValue(base *StackValue, k *TValue, i Instruction) *TValue {
	if TESTARG_k(i) != 0 {
		return kcSlot(k, i)
	}
	return s2v(rcSlot(base, i))
}

// l_addi/l_subi/l_muli/l_band/l_bor/l_bxor (macros).
func l_addi(L *State, a, b Integer) Integer { return intopAdd(a, b) }
func l_subi(L *State, a, b Integer) Integer { return intopSub(a, b) }
func l_muli(L *State, a, b Integer) Integer { return intopMul(a, b) }
func l_band(a, b Integer) Integer           { return intopAnd(a, b) }
func l_bor(a, b Integer) Integer            { return intopOr(a, b) }
func l_bxor(a, b Integer) Integer           { return intopXor(a, b) }

// l_lti/l_lei/l_gti/l_gei (macros).
func l_lti(a, b Integer) bool { return a < b }
func l_lei(a, b Integer) bool { return a <= b }
func l_gti(a, b Integer) bool { return a > b }
func l_gei(a, b Integer) bool { return a >= b }

// opArithAux: if both integers, do iop; else try floats with fop.
func opArithAux(L *State, pc **Instruction, i Instruction, base *StackValue, v1, v2 *TValue, iop func(*State, Integer, Integer) Integer, fop func(*State, Number, Number) Number) {
	if ttisinteger(v1) && ttisinteger(v2) {
		ra := raSlot(base, i)
		i1 := ivalue(v1)
		i2 := ivalue(v2)
		*pc = (*Instruction)(unsafe.Add(unsafe.Pointer(*pc), int(unsafe.Sizeof(Instruction(0)))))
		setivalue(s2v(ra), iop(L, i1, i2))
		return
	}
	opArithfAux(L, pc, i, base, v1, v2, fop)
}

// opArithfAux: try floats.
func opArithfAux(L *State, pc **Instruction, i Instruction, base *StackValue, v1, v2 *TValue, fop func(*State, Number, Number) Number) {
	var n1, n2 Number
	if tonumberns(v1, &n1) != 0 && tonumberns(v2, &n2) != 0 {
		ra := raSlot(base, i)
		*pc = (*Instruction)(unsafe.Add(unsafe.Pointer(*pc), int(unsafe.Sizeof(Instruction(0)))))
		setfltvalue(s2v(ra), fop(L, n1, n2))
	}
}

// opArith: register operands.
func opArith(L *State, pc **Instruction, i Instruction, base *StackValue, iop func(*State, Integer, Integer) Integer, fop func(*State, Number, Number) Number) {
	v1 := s2v(rbSlot(base, i))
	v2 := s2v(rcSlot(base, i))
	opArithAux(L, pc, i, base, v1, v2, iop, fop)
}

// opArithK: arithmetic with K operand.
func opArithK(L *State, pc **Instruction, i Instruction, base *StackValue, k *TValue, iop func(*State, Integer, Integer) Integer, fop func(*State, Number, Number) Number) {
	v1 := s2v(rbSlot(base, i))
	v2 := kcSlot(k, i)
	lua_assert(ttisnumber(v2))
	opArithAux(L, pc, i, base, v1, v2, iop, fop)
}

// opArithf: float-only operations with register operands.
func opArithf(L *State, pc **Instruction, i Instruction, base *StackValue, fop func(*State, Number, Number) Number) {
	v1 := s2v(rbSlot(base, i))
	v2 := s2v(rcSlot(base, i))
	opArithfAux(L, pc, i, base, v1, v2, fop)
}

// opArithfK: float-only arithmetic with K operand.
func opArithfK(L *State, pc **Instruction, i Instruction, base *StackValue, k *TValue, fop func(*State, Number, Number) Number) {
	v1 := s2v(rbSlot(base, i))
	v2 := kcSlot(k, i)
	lua_assert(ttisnumber(v2))
	opArithfAux(L, pc, i, base, v1, v2, fop)
}

// opBitwise: bitwise operations with register operands.
func opBitwise(L *State, pc **Instruction, i Instruction, base *StackValue, op func(Integer, Integer) Integer) {
	v1 := s2v(rbSlot(base, i))
	v2 := s2v(rcSlot(base, i))
	var i1, i2 Integer
	if tointegerns(v1, &i1) != 0 && tointegerns(v2, &i2) != 0 {
		ra := raSlot(base, i)
		*pc = (*Instruction)(unsafe.Add(unsafe.Pointer(*pc), int(unsafe.Sizeof(Instruction(0)))))
		setivalue(s2v(ra), op(i1, i2))
	}
}

// opBitwiseK: bitwise with constant operand.
func opBitwiseK(L *State, pc **Instruction, i Instruction, base *StackValue, k *TValue, op func(Integer, Integer) Integer) {
	v1 := s2v(rbSlot(base, i))
	v2 := kcSlot(k, i)
	i2 := ivalue(v2)
	var i1 Integer
	if tointegerns(v1, &i1) != 0 {
		ra := raSlot(base, i)
		*pc = (*Instruction)(unsafe.Add(unsafe.Pointer(*pc), int(unsafe.Sizeof(Instruction(0)))))
		setivalue(s2v(ra), op(i1, i2))
	}
}

// opOrder: order operations with register operands.
func opOrder(L *State, pc **Instruction, i Instruction, ci *CallInfo, base *StackValue, opi func(Integer, Integer) bool, opn func(*TValue, *TValue) int, other func(*State, *TValue, *TValue) int) {
	ra := s2v(raSlot(base, i))
	rb := s2v(rbSlot(base, i))
	var cond int
	if ttisinteger(ra) && ttisinteger(rb) {
		cond = boolToInt(opi(ivalue(ra), ivalue(rb)))
	} else if ttisnumber(ra) && ttisnumber(rb) {
		cond = opn(ra, rb)
	} else {
		// Protect(cond = other(L, ra, rb))
		ci.U.L.Savedpc = *pc
		L.Top.P = ci.Top.P
		cond = other(L, ra, rb)
	}
	docondjump(pc, ci, i, cond)
}

// opOrderI: order operations with immediate operand.
func opOrderI(L *State, pc **Instruction, i Instruction, ci *CallInfo, base *StackValue, opi func(Integer, Integer) bool, opf func(Number, Number) bool, inv int, tm int) {
	ra := s2v(raSlot(base, i))
	im := GETARG_sB(i)
	var cond int
	if ttisinteger(ra) {
		cond = boolToInt(opi(ivalue(ra), Integer(im)))
	} else if ttisfloat(ra) {
		fa := fltvalue(ra)
		cond = boolToInt(opf(fa, Number(im)))
	} else {
		isf := GETARG_C(i)
		// Protect(cond = luaT_callorderiTM(L, ra, im, inv, isf, tm))
		ci.U.L.Savedpc = *pc
		L.Top.P = ci.Top.P
		cond = luaT_callorderiTM(L, ra, im, inv, isf, tm)
	}
	docondjump(pc, ci, i, cond)
}

// dojump executes a jump instruction.
func dojump(ci *CallInfo, pc **Instruction, i Instruction, e int) {
	*pc = (*Instruction)(unsafe.Add(unsafe.Pointer(*pc), (GETARG_sJ(i)+e)*int(unsafe.Sizeof(Instruction(0)))))
	_ = ci
}

// donextjump executes the jump instruction that follows a test.
func donextjump(ci *CallInfo, pc **Instruction) {
	ni := **pc
	dojump(ci, pc, ni, 1)
}

// docondjump: skip next instruction if cond != GETARG_k(i), else jump.
func docondjump(pc **Instruction, ci *CallInfo, i Instruction, cond int) {
	if cond != GETARG_k(i) {
		*pc = (*Instruction)(unsafe.Add(unsafe.Pointer(*pc), int(unsafe.Sizeof(Instruction(0)))))
	} else {
		donextjump(ci, pc)
	}
}

// savestate saves pc and top (Protect's savestate part).
func savestate(L *State, ci *CallInfo, pc *Instruction) {
	ci.U.L.Savedpc = pc
	L.Top.P = ci.Top.P
}

// checkGC is the C macro checkGC(L,c): runs a GC step if debt allows.
// C's macro ends with updatetrap(ci): luaC_step may reallocate the stack
// (relstack/correctstack sets ci->u.l.trap = 1), so the local 'trap' and
// therefore 'base' in luaV_execute must be refreshed on the next fetch.
// Returns the new trap value (C's updatetrap(ci)).
func checkGC(L *State, ci *CallInfo, pc *Instruction, c *StackValue) int {
	ci.U.L.Savedpc = pc
	L.Top.P = c
	if G(L).GCdebt <= 0 {
		luaC_step(L)
	}
	return boolToInt(ci.U.L.Trap)
}

// luaV_finishOp finishes execution of an opcode interrupted by a yield.
func luaV_finishOp(L *State) {
	ci := L.CI
	base := stackAdvance(ci.Func.P, 1)
	inst := *(*Instruction)(unsafe.Add(unsafe.Pointer(ci.U.L.Savedpc), -int(unsafe.Sizeof(Instruction(0)))))
	op := GET_OPCODE(inst)
	switch op {
	case OP_MMBIN, OP_MMBINI, OP_MMBINK:
		pi := *(*Instruction)(unsafe.Add(unsafe.Pointer(ci.U.L.Savedpc), -2*int(unsafe.Sizeof(Instruction(0)))))
		setobjs2s(L, stackAdvance(base, GETARG_A(pi)), stackPrev(L.Top.P))
	case OP_UNM, OP_BNOT, OP_LEN, OP_GETTABUP, OP_GETTABLE, OP_GETI, OP_GETFIELD, OP_SELF:
		setobjs2s(L, stackAdvance(base, GETARG_A(inst)), stackPrev(L.Top.P))
	case OP_LT, OP_LE, OP_LTI, OP_LEI, OP_GTI, OP_GEI, OP_EQ:
		res := boolToInt(!l_isfalse(s2v(stackPrev(L.Top.P))))
		L.Top.P = stackPrev(L.Top.P)
		lua_assert(GET_OPCODE(*ci.U.L.Savedpc) == OP_JMP)
		if res != GETARG_k(inst) {
			ci.U.L.Savedpc = (*Instruction)(unsafe.Add(unsafe.Pointer(ci.U.L.Savedpc), int(unsafe.Sizeof(Instruction(0)))))
		}
	case OP_CONCAT:
		top := stackPrev(L.Top.P)
		a := GETARG_A(inst)
		total := stackDiff(top, stackAdvance(base, a+1)) - 1
		setobjs2s(L, stackAdvance(top, -2), top)
		L.Top.P = stackAdvance(top, -1)
		luaV_concat(L, total)
	case OP_CLOSE:
		ci.U.L.Savedpc = (*Instruction)(unsafe.Add(unsafe.Pointer(ci.U.L.Savedpc), -int(unsafe.Sizeof(Instruction(0)))))
	case OP_RETURN:
		ra := stackAdvance(base, GETARG_A(inst))
		L.Top.P = stackAdvance(ra, ci.U2.Nres)
		ci.U.L.Savedpc = (*Instruction)(unsafe.Add(unsafe.Pointer(ci.U.L.Savedpc), -int(unsafe.Sizeof(Instruction(0)))))
	default:
		lua_assert(op == OP_TFORCALL || op == OP_CALL ||
			op == OP_TAILCALL || op == OP_SETTABUP || op == OP_SETTABLE ||
			op == OP_SETI || op == OP_SETFIELD)
	}
}

// luaV_execute is the main interpreter loop.
func luaV_execute(L *State, ci *CallInfo) {
	var cl *LClosure
	var k *TValue
	var base *StackValue
	var pc *Instruction
	trap := L.Hookmask

startfunc:
	trap = L.Hookmask
returning:
	cl = ciFunc(ci)
	k = cl.P.K
	pc = ci.U.L.Savedpc
	if trap != 0 {
		trap = luaG_tracecall(L)
	}
	base = stackAdvance(ci.Func.P, 1)
	for {
		if trap != 0 {
			// A count-only hook (bounded scripts) has no line work to
			// perform between ticks. Keep the PC current for diagnostics.
			if L.Hookmask == LUA_MASKCOUNT && L.Hookcount > 1 {
				L.Hookcount--
				ci.U.L.Savedpc = (*Instruction)(unsafe.Add(unsafe.Pointer(pc), unsafe.Sizeof(*pc)))
			} else {
				trap = luaG_traceexec(L, pc)
			}
			base = stackAdvance(ci.Func.P, 1)
		}
		i := *pc
		pc = (*Instruction)(unsafe.Add(unsafe.Pointer(pc), int(unsafe.Sizeof(Instruction(0)))))
		lua_assert(base == stackAdvance(ci.Func.P, 1))
		lua_assert(uintptr(unsafe.Pointer(base)) <= uintptr(unsafe.Pointer(L.Top.P)) && uintptr(unsafe.Pointer(L.Top.P)) <= uintptr(unsafe.Pointer(L.StackLast.P)))
		if !luaP_isIT(i) {
			L.Top.P = base
		}
		switch GET_OPCODE(i) {
		case OP_MOVE:
			ra := raSlot(base, i)
			setobjs2s(L, ra, rbSlot(base, i))
		case OP_LOADI:
			ra := raSlot(base, i)
			setivalue(s2v(ra), Integer(GETARG_sBx(i)))
		case OP_LOADF:
			ra := raSlot(base, i)
			setfltvalue(s2v(ra), Number(GETARG_sBx(i)))
		case OP_LOADK:
			ra := raSlot(base, i)
			setobj2s(L, ra, (*TValue)(unsafe.Add(unsafe.Pointer(k), GETARG_Bx(i)*int(unsafe.Sizeof(TValue{})))))
		case OP_LOADKX:
			ra := raSlot(base, i)
			setobj2s(L, ra, kxSlot(k, GETARG_Ax(*pc)))
			pc = (*Instruction)(unsafe.Add(unsafe.Pointer(pc), int(unsafe.Sizeof(Instruction(0)))))
		case OP_LOADFALSE:
			ra := raSlot(base, i)
			setbfvalue(s2v(ra))
		case OP_LFALSESKIP:
			ra := raSlot(base, i)
			setbfvalue(s2v(ra))
			pc = (*Instruction)(unsafe.Add(unsafe.Pointer(pc), int(unsafe.Sizeof(Instruction(0)))))
		case OP_LOADTRUE:
			ra := raSlot(base, i)
			setbtvalue(s2v(ra))
		case OP_LOADNIL:
			ra := raSlot(base, i)
			b := GETARG_B(i)
			for {
				setnilvalue(s2v(ra))
				ra = stackAdvance(ra, 1)
				if b == 0 {
					break
				}
				b--
			}
		case OP_GETUPVAL:
			ra := raSlot(base, i)
			setobj2s(L, ra, clUpvals(cl)[GETARG_B(i)].V.P)
		case OP_SETUPVAL:
			ra := raSlot(base, i)
			uv := clUpvals(cl)[GETARG_B(i)]
			setobj(uv.V.P, s2v(ra))
			luaC_barrier(L, &uv.GCObject, s2v(ra))
		case OP_GETTABUP:
			ra := raSlot(base, i)
			upval := clUpvals(cl)[GETARG_B(i)].V.P
			rc := kcSlot(k, i)
			tag := lu_byte(0)
			luaV_fastgetstr(upval, tsvalue(rc), s2v(ra), &tag)
			if tagisempty(tag) {
				savestate(L, ci, pc)
				luaV_finishget(L, upval, rc, ra, tag)
				trap = boolToInt(ci.U.L.Trap)
			}
		case OP_GETTABLE:
			ra := raSlot(base, i)
			rb := s2v(rbSlot(base, i))
			rc := s2v(rcSlot(base, i))
			tag := lu_byte(0)
			if ttisinteger(rc) {
				luaV_fastgeti(rb, ivalue(rc), s2v(ra), &tag)
			} else {
				luaV_fastget(rb, rc, s2v(ra), luaH_get, &tag)
			}
			if tagisempty(tag) {
				savestate(L, ci, pc)
				luaV_finishget(L, rb, rc, ra, tag)
				trap = boolToInt(ci.U.L.Trap)
			}
		case OP_GETI:
			ra := raSlot(base, i)
			rb := s2v(rbSlot(base, i))
			tag := lu_byte(0)
			luaV_fastgeti(rb, Integer(GETARG_C(i)), s2v(ra), &tag)
			if tagisempty(tag) {
				var key TValue
				setivalue(&key, Integer(GETARG_C(i)))
				savestate(L, ci, pc)
				luaV_finishget(L, rb, &key, ra, tag)
				trap = boolToInt(ci.U.L.Trap)
			}
		case OP_GETFIELD:
			ra := raSlot(base, i)
			rb := s2v(rbSlot(base, i))
			rc := kcSlot(k, i)
			tag := lu_byte(0)
			luaV_fastgetstr(rb, tsvalue(rc), s2v(ra), &tag)
			if tagisempty(tag) {
				savestate(L, ci, pc)
				luaV_finishget(L, rb, rc, ra, tag)
				trap = boolToInt(ci.U.L.Trap)
			}
		case OP_SETTABUP:
			hres := 0
			upval := clUpvals(cl)[GETARG_A(i)].V.P
			rb := kbSlot(k, i)
			rc := rkcValue(base, k, i)
			luaV_fastsetstr(upval, tsvalue(rb), rc, &hres)
			if hres == HOK {
				luaV_finishfastset(L, upval, rc)
			} else {
				savestate(L, ci, pc)
				luaV_finishset(L, upval, rb, rc, hres)
				trap = boolToInt(ci.U.L.Trap)
			}
		case OP_SETTABLE:
			ra := raSlot(base, i)
			hres := 0
			rb := s2v(rbSlot(base, i))
			rc := rkcValue(base, k, i)
			if ttisinteger(rb) {
				luaV_fastseti(s2v(ra), ivalue(rb), rc, &hres)
			} else {
				luaV_fastset(s2v(ra), rb, rc, &hres, luaH_pset)
			}
			if hres == HOK {
				luaV_finishfastset(L, s2v(ra), rc)
			} else {
				savestate(L, ci, pc)
				luaV_finishset(L, s2v(ra), rb, rc, hres)
				trap = boolToInt(ci.U.L.Trap)
			}
		case OP_SETI:
			ra := raSlot(base, i)
			hres := 0
			rc := rkcValue(base, k, i)
			luaV_fastseti(s2v(ra), Integer(GETARG_B(i)), rc, &hres)
			if hres == HOK {
				luaV_finishfastset(L, s2v(ra), rc)
			} else {
				var key TValue
				setivalue(&key, Integer(GETARG_B(i)))
				savestate(L, ci, pc)
				luaV_finishset(L, s2v(ra), &key, rc, hres)
				trap = boolToInt(ci.U.L.Trap)
			}
		case OP_SETFIELD:
			ra := raSlot(base, i)
			hres := 0
			rb := kbSlot(k, i)
			rc := rkcValue(base, k, i)
			luaV_fastsetstr(s2v(ra), tsvalue(rb), rc, &hres)
			if hres == HOK {
				luaV_finishfastset(L, s2v(ra), rc)
			} else {
				savestate(L, ci, pc)
				luaV_finishset(L, s2v(ra), rb, rc, hres)
				trap = boolToInt(ci.U.L.Trap)
			}
		case OP_NEWTABLE:
			ra := raSlot(base, i)
			b := uint32(GETARG_vB(i))
			c := uint32(GETARG_vC(i))
			if b > 0 {
				b = 1 << (b - 1)
			}
			if TESTARG_k(i) != 0 {
				c += uint32(GETARG_Ax(*pc)) * (MAXARG_vC + 1)
			}
			pc = (*Instruction)(unsafe.Add(unsafe.Pointer(pc), int(unsafe.Sizeof(Instruction(0)))))
			L.Top.P = stackAdvance(ra, 1)
			t := luaH_new(L)
			sethvalue2s(L, ra, t)
			if b != 0 || c != 0 {
				luaH_resize(L, t, c, b)
			}
			checkGC(L, ci, pc, stackAdvance(ra, 1))
			trap = boolToInt(ci.U.L.Trap)
		case OP_SELF:
			ra := raSlot(base, i)
			rb := s2v(rbSlot(base, i))
			rc := kcSlot(k, i)
			setobj2s(L, stackAdvance(ra, 1), rb)
			tag := lu_byte(0)
			luaV_fastgetstr(rb, tsvalue(rc), s2v(ra), &tag)
			if tagisempty(tag) {
				savestate(L, ci, pc)
				luaV_finishget(L, rb, rc, ra, tag)
				trap = boolToInt(ci.U.L.Trap)
			}
		case OP_ADDI:
			ra := s2v(raSlot(base, i))
			v1 := s2v(rbSlot(base, i))
			imm := GETARG_sC(i)
			if ttisinteger(v1) {
				pc = (*Instruction)(unsafe.Add(unsafe.Pointer(pc), int(unsafe.Sizeof(Instruction(0)))))
				setivalue(ra, intopAdd(ivalue(v1), Integer(imm)))
			} else if ttisfloat(v1) {
				pc = (*Instruction)(unsafe.Add(unsafe.Pointer(pc), int(unsafe.Sizeof(Instruction(0)))))
				setfltvalue(ra, luai_numadd(L, fltvalue(v1), Number(imm)))
			}
		case OP_ADDK:
			opArithK(L, &pc, i, base, k, l_addi, luai_numadd)
		case OP_SUBK:
			opArithK(L, &pc, i, base, k, l_subi, luai_numsub)
		case OP_MULK:
			opArithK(L, &pc, i, base, k, l_muli, luai_nummul)
		case OP_MODK:
			savestate(L, ci, pc)
			opArithK(L, &pc, i, base, k, luaV_mod, luaV_modf)
		case OP_POWK:
			opArithfK(L, &pc, i, base, k, luai_numpow)
		case OP_DIVK:
			opArithfK(L, &pc, i, base, k, luai_numdiv)
		case OP_IDIVK:
			savestate(L, ci, pc)
			opArithK(L, &pc, i, base, k, luaV_idiv, luai_numidiv)
		case OP_BANDK:
			opBitwiseK(L, &pc, i, base, k, l_band)
		case OP_BORK:
			opBitwiseK(L, &pc, i, base, k, l_bor)
		case OP_BXORK:
			opBitwiseK(L, &pc, i, base, k, l_bxor)
		case OP_SHLI:
			ra := raSlot(base, i)
			rb := s2v(rbSlot(base, i))
			ic := GETARG_sC(i)
			var ib Integer
			if tointegerns(rb, &ib) != 0 {
				pc = (*Instruction)(unsafe.Add(unsafe.Pointer(pc), int(unsafe.Sizeof(Instruction(0)))))
				setivalue(s2v(ra), luaV_shiftl(Integer(ic), ib))
			}
		case OP_SHRI:
			ra := raSlot(base, i)
			rb := s2v(rbSlot(base, i))
			ic := GETARG_sC(i)
			var ib Integer
			if tointegerns(rb, &ib) != 0 {
				pc = (*Instruction)(unsafe.Add(unsafe.Pointer(pc), int(unsafe.Sizeof(Instruction(0)))))
				setivalue(s2v(ra), luaV_shiftl(ib, -Integer(ic)))
			}
		case OP_ADD:
			opArith(L, &pc, i, base, l_addi, luai_numadd)
		case OP_SUB:
			opArith(L, &pc, i, base, l_subi, luai_numsub)
		case OP_MUL:
			opArith(L, &pc, i, base, l_muli, luai_nummul)
		case OP_MOD:
			savestate(L, ci, pc)
			opArith(L, &pc, i, base, luaV_mod, luaV_modf)
		case OP_POW:
			opArithf(L, &pc, i, base, luai_numpow)
		case OP_DIV:
			opArithf(L, &pc, i, base, luai_numdiv)
		case OP_IDIV:
			savestate(L, ci, pc)
			opArith(L, &pc, i, base, luaV_idiv, luai_numidiv)
		case OP_BAND:
			opBitwise(L, &pc, i, base, l_band)
		case OP_BOR:
			opBitwise(L, &pc, i, base, l_bor)
		case OP_BXOR:
			opBitwise(L, &pc, i, base, l_bxor)
		case OP_SHL:
			opBitwise(L, &pc, i, base, luaV_shiftl)
		case OP_SHR:
			opBitwise(L, &pc, i, base, luaV_shiftr)
		case OP_MMBIN:
			ra := raSlot(base, i)
			pi := *(*Instruction)(unsafe.Add(unsafe.Pointer(pc), -2*int(unsafe.Sizeof(Instruction(0)))))
			rb := s2v(rbSlot(base, i))
			tm := GETARG_C(i)
			result := raSlot(base, pi)
			savestate(L, ci, pc)
			luaT_trybinTM(L, s2v(ra), rb, result, tm)
			trap = boolToInt(ci.U.L.Trap)
		case OP_MMBINI:
			ra := raSlot(base, i)
			pi := *(*Instruction)(unsafe.Add(unsafe.Pointer(pc), -2*int(unsafe.Sizeof(Instruction(0)))))
			imm := GETARG_sB(i)
			tm := GETARG_C(i)
			flip := GETARG_k(i)
			result := raSlot(base, pi)
			savestate(L, ci, pc)
			luaT_trybiniTM(L, s2v(ra), Integer(imm), flip, result, tm)
			trap = boolToInt(ci.U.L.Trap)
		case OP_MMBINK:
			ra := raSlot(base, i)
			pi := *(*Instruction)(unsafe.Add(unsafe.Pointer(pc), -2*int(unsafe.Sizeof(Instruction(0)))))
			imm := kbSlot(k, i)
			tm := GETARG_C(i)
			flip := GETARG_k(i)
			result := raSlot(base, pi)
			savestate(L, ci, pc)
			luaT_trybinassocTM(L, s2v(ra), imm, flip, result, tm)
			trap = boolToInt(ci.U.L.Trap)
		case OP_UNM:
			ra := raSlot(base, i)
			rb := s2v(rbSlot(base, i))
			var nb Number
			if ttisinteger(rb) {
				setivalue(s2v(ra), intopSub(0, ivalue(rb)))
			} else if tonumberns(rb, &nb) != 0 {
				setfltvalue(s2v(ra), luai_numunm(L, nb))
			} else {
				savestate(L, ci, pc)
				luaT_trybinTM(L, rb, rb, ra, TM_UNM)
				trap = boolToInt(ci.U.L.Trap)
			}
		case OP_BNOT:
			ra := raSlot(base, i)
			rb := s2v(rbSlot(base, i))
			var ib Integer
			if tointegerns(rb, &ib) != 0 {
				setivalue(s2v(ra), Integer(^Unsigned(ib)))
			} else {
				savestate(L, ci, pc)
				luaT_trybinTM(L, rb, rb, ra, TM_BNOT)
				trap = boolToInt(ci.U.L.Trap)
			}
		case OP_NOT:
			ra := raSlot(base, i)
			rb := s2v(rbSlot(base, i))
			if l_isfalse(rb) {
				setbtvalue(s2v(ra))
			} else {
				setbfvalue(s2v(ra))
			}
		case OP_LEN:
			ra := raSlot(base, i)
			savestate(L, ci, pc)
			luaV_objlen(L, ra, s2v(rbSlot(base, i)))
			trap = boolToInt(ci.U.L.Trap)
		case OP_CONCAT:
			ra := raSlot(base, i)
			n := GETARG_B(i)
			L.Top.P = stackAdvance(ra, n)
			// C: ProtectNT(luaV_concat(L, n)) — savepc only (does NOT reset
			// top; a metamethod must see the concat operands as its call site)
			ci.U.L.Savedpc = pc
			luaV_concat(L, n)
			trap = boolToInt(ci.U.L.Trap)
			trap = checkGC(L, ci, pc, L.Top.P)
		case OP_CLOSE:
			ra := raSlot(base, i)
			lua_assert(GETARG_B(i) == 0)
			savestate(L, ci, pc)
			luaF_close(L, ra, LUA_OK, 1)
			trap = boolToInt(ci.U.L.Trap)
		case OP_TBC:
			ra := raSlot(base, i)
			savestate(L, ci, pc)
			luaF_newtbcupval(L, ra)
		case OP_JMP:
			dojump(ci, &pc, i, 0)
		case OP_EQ:
			ra := raSlot(base, i)
			rb := s2v(rbSlot(base, i))
			savestate(L, ci, pc)
			cond := luaV_equalobj_full(L, s2v(ra), rb)
			trap = boolToInt(ci.U.L.Trap)
			docondjump(&pc, ci, i, cond)
		case OP_LT:
			opOrder(L, &pc, i, ci, base, l_lti, LTnum, lessthanothers)
		case OP_LE:
			opOrder(L, &pc, i, ci, base, l_lei, LEnum, lessequalothers)
		case OP_EQK:
			ra := raSlot(base, i)
			rb := kbSlot(k, i)
			cond := boolToInt(luaV_rawequalobj(s2v(ra), rb))
			docondjump(&pc, ci, i, cond)
		case OP_EQI:
			ra := raSlot(base, i)
			im := GETARG_sB(i)
			cond := 0
			if ttisinteger(s2v(ra)) {
				cond = boolToInt(ivalue(s2v(ra)) == Integer(im))
			} else if ttisfloat(s2v(ra)) {
				cond = boolToInt(fltvalue(s2v(ra)) == Number(im))
			}
			docondjump(&pc, ci, i, cond)
		case OP_LTI:
			opOrderI(L, &pc, i, ci, base, l_lti, luai_numlt, 0, TM_LT)
		case OP_LEI:
			opOrderI(L, &pc, i, ci, base, l_lei, luai_numle, 0, TM_LE)
		case OP_GTI:
			opOrderI(L, &pc, i, ci, base, l_gti, luai_numgt, 1, TM_LT)
		case OP_GEI:
			opOrderI(L, &pc, i, ci, base, l_gei, luai_numge, 1, TM_LE)
		case OP_TEST:
			ra := raSlot(base, i)
			cond := boolToInt(!l_isfalse(s2v(ra)))
			docondjump(&pc, ci, i, cond)
		case OP_TESTSET:
			ra := raSlot(base, i)
			rb := s2v(rbSlot(base, i))
			if boolToInt(l_isfalse(rb)) == GETARG_k(i) {
				pc = (*Instruction)(unsafe.Add(unsafe.Pointer(pc), int(unsafe.Sizeof(Instruction(0)))))
			} else {
				setobj2s(L, ra, rb)
				donextjump(ci, &pc)
			}
		case OP_CALL:
			ra := raSlot(base, i)
			b := GETARG_B(i)
			nresults := GETARG_C(i) - 1
			if b != 0 {
				L.Top.P = stackAdvance(ra, b)
			}
			ci.U.L.Savedpc = pc
			newci := luaD_precall(L, ra, nresults)
			if newci == nil {
				trap = boolToInt(ci.U.L.Trap)
			} else {
				ci = newci
				goto startfunc
			}
		case OP_TAILCALL:
			ra := raSlot(base, i)
			b := GETARG_B(i)
			nparams1 := GETARG_C(i)
			delta := 0
			if nparams1 != 0 {
				delta = ci.U.L.Nextraargs + nparams1
			}
			if b != 0 {
				L.Top.P = stackAdvance(ra, b)
			} else {
				b = stackDiff(L.Top.P, ra)
			}
			ci.U.L.Savedpc = pc
			if TESTARG_k(i) != 0 {
				luaF_closeupval(L, base)
				lua_assert(stackDiff(L.Tbclist.P, base) < 0)
				lua_assert(base == stackAdvance(ci.Func.P, 1))
			}
			n := luaD_pretailcall(L, ci, ra, b, delta)
			if n < 0 {
				goto startfunc
			}
			ci.Func.P = stackAdvance(ci.Func.P, -delta)
			luaD_poscall(L, ci, n)
			trap = boolToInt(ci.U.L.Trap)
			goto retLabel
		case OP_RETURN:
			ra := raSlot(base, i)
			n := GETARG_B(i) - 1
			nparams1 := GETARG_C(i)
			if n < 0 {
				n = stackDiff(L.Top.P, ra)
			}
			ci.U.L.Savedpc = pc
			if TESTARG_k(i) != 0 {
				ci.U2.Nres = n
				if stackDiff(L.Top.P, ci.Top.P) < 0 {
					L.Top.P = ci.Top.P
				}
				luaF_close(L, base, CLOSEKTOP, 1)
				trap = boolToInt(ci.U.L.Trap)
				base = stackAdvance(ci.Func.P, 1)
			}
			if nparams1 != 0 {
				ci.Func.P = stackAdvance(ci.Func.P, -(ci.U.L.Nextraargs + nparams1))
			}
			L.Top.P = stackAdvance(ra, n)
			luaD_poscall(L, ci, n)
			trap = boolToInt(ci.U.L.Trap)
			goto retLabel
		case OP_RETURN0:
			if L.Hookmask != 0 {
				ra := raSlot(base, i)
				L.Top.P = ra
				ci.U.L.Savedpc = pc
				luaD_poscall(L, ci, 0)
				trap = 1
			} else {
				nres := getNresults(ci.Callstatus)
				L.CI = ci.Previous
				L.Top.P = stackPrev(base)
				for ; nres > 0; nres-- {
					setnilvalue(s2v(L.Top.P))
					L.Top.P = stackAdvance(L.Top.P, 1)
				}
			}
			goto retLabel
		case OP_RETURN1:
			if L.Hookmask != 0 {
				ra := raSlot(base, i)
				L.Top.P = stackAdvance(ra, 1)
				ci.U.L.Savedpc = pc
				luaD_poscall(L, ci, 1)
				trap = 1
			} else {
				nres := getNresults(ci.Callstatus)
				L.CI = ci.Previous
				if nres == 0 {
					L.Top.P = stackPrev(base)
				} else {
					ra := raSlot(base, i)
					setobjs2s(L, stackPrev(base), ra)
					L.Top.P = base
					for ; nres > 1; nres-- {
						setnilvalue(s2v(L.Top.P))
						L.Top.P = stackAdvance(L.Top.P, 1)
					}
				}
			}
			goto retLabel
		case OP_FORLOOP:
			ra := raSlot(base, i)
			if ttisinteger(s2v(stackAdvance(ra, 1))) {
				count := l_castS2U(ivalue(s2v(ra)))
				if count > 0 {
					step := ivalue(s2v(stackAdvance(ra, 1)))
					idx := ivalue(s2v(stackAdvance(ra, 2)))
					chgivalue(s2v(ra), l_castU2S(count-1))
					idx = intopAdd(idx, step)
					chgivalue(s2v(stackAdvance(ra, 2)), idx)
					pc = (*Instruction)(unsafe.Add(unsafe.Pointer(pc), -GETARG_Bx(i)*int(unsafe.Sizeof(Instruction(0)))))
				}
			} else if floatforloop(L, ra) {
				pc = (*Instruction)(unsafe.Add(unsafe.Pointer(pc), -GETARG_Bx(i)*int(unsafe.Sizeof(Instruction(0)))))
			}
			trap = boolToInt(ci.U.L.Trap)
		case OP_FORPREP:
			ra := raSlot(base, i)
			savestate(L, ci, pc)
			if forprep(L, ra) {
				pc = (*Instruction)(unsafe.Add(unsafe.Pointer(pc), (GETARG_Bx(i)+1)*int(unsafe.Sizeof(Instruction(0)))))
			}
		case OP_TFORPREP:
			ra := raSlot(base, i)
			var temp TValue
			setobj(&temp, s2v(stackAdvance(ra, 3)))
			setobjs2s(L, stackAdvance(ra, 3), stackAdvance(ra, 2))
			setobj2s(L, stackAdvance(ra, 2), &temp)
			luaF_newtbcupval(L, stackAdvance(ra, 2))
			pc = (*Instruction)(unsafe.Add(unsafe.Pointer(pc), GETARG_Bx(i)*int(unsafe.Sizeof(Instruction(0)))))
			i = *pc
			pc = (*Instruction)(unsafe.Add(unsafe.Pointer(pc), int(unsafe.Sizeof(Instruction(0)))))
			lua_assert(GET_OPCODE(i) == OP_TFORCALL && ra == raSlot(base, i))
			fallthrough
		case OP_TFORCALL:
			ra := raSlot(base, i)
			setobjs2s(L, stackAdvance(ra, 5), stackAdvance(ra, 3))
			setobjs2s(L, stackAdvance(ra, 4), stackAdvance(ra, 1))
			setobjs2s(L, stackAdvance(ra, 3), ra)
			L.Top.P = stackAdvance(ra, 3+3)
			// C: ProtectNT(luaD_call(L, ra + 3, GETARG_C(i))) — savepc then
			// call so the iterator sees OP_TFORCALL as its call site.
			ci.U.L.Savedpc = pc
			luaD_call(L, stackAdvance(ra, 3), GETARG_C(i))
			base = stackAdvance(ci.Func.P, 1)
			ra = raSlot(base, i) // recompute (stack may have been reallocated)
			i = *pc
			pc = (*Instruction)(unsafe.Add(unsafe.Pointer(pc), int(unsafe.Sizeof(Instruction(0)))))
			lua_assert(GET_OPCODE(i) == OP_TFORLOOP && ra == raSlot(base, i))
			fallthrough
		case OP_TFORLOOP:
			ra := raSlot(base, i)
			if !ttisnil(s2v(stackAdvance(ra, 3))) {
				pc = (*Instruction)(unsafe.Add(unsafe.Pointer(pc), -GETARG_Bx(i)*int(unsafe.Sizeof(Instruction(0)))))
			}
		case OP_SETLIST:
			ra := raSlot(base, i)
			n := uint32(GETARG_vB(i))
			last := uint32(GETARG_vC(i))
			h := hvalue(s2v(ra))
			if n == 0 {
				n = uint32(stackDiff(L.Top.P, ra)) - 1
			} else {
				L.Top.P = ci.Top.P
			}
			last += n
			if TESTARG_k(i) != 0 {
				last += uint32(GETARG_Ax(*pc)) * (MAXARG_vC + 1)
				pc = (*Instruction)(unsafe.Add(unsafe.Pointer(pc), int(unsafe.Sizeof(Instruction(0)))))
			}
			if last > h.Asize {
				lua_assert(GETARG_vB(i) == 0)
				luaH_resizearray(L, h, last)
			}
			for ; n > 0; n-- {
				val := s2v(stackAdvance(ra, int(n)))
				obj2arr(h, last-1, val)
				last--
				luaC_barrierback(L, &h.GCObject, val)
			}
		case OP_CLOSURE:
			ra := raSlot(base, i)
			p := protoP(cl.P)[GETARG_Bx(i)]
			pushclosure(L, p, clUpvals(cl), base, ra)
			L.Top.P = stackAdvance(ra, 1)
			trap = checkGC(L, ci, pc, stackAdvance(ra, 1))
		case OP_VARARG:
			ra := raSlot(base, i)
			n := GETARG_C(i) - 1
			vatab := -1
			if GETARG_k(i) != 0 {
				vatab = GETARG_B(i)
			}
			savestate(L, ci, pc)
			luaT_getvarargs(L, ci, ra, n, vatab)
			trap = boolToInt(ci.U.L.Trap)
		case OP_GETVARG:
			ra := raSlot(base, i)
			rc := s2v(rcSlot(base, i))
			luaT_getvararg(ci, ra, rc)
		case OP_ERRNNIL:
			ra := s2v(raSlot(base, i))
			if !ttisnil(ra) {
				luaG_errnnil(L, cl, GETARG_Bx(i))
			}
		case OP_VARARGPREP:
			// C: ProtectNT(luaT_adjustvarargs(...)) — savepc, adjust, then
			// updatetrap(ci); the 'if' below must see the trap reloaded from
			// ci->u.l.trap (luaG_tracecall set it to 1 even though it returned
			// 0 for vararg functions, which is how the first line hook fires).
			ci.U.L.Savedpc = pc
			luaT_adjustvarargs(L, ci, cl.P)
			trap = boolToInt(ci.U.L.Trap)
			if trap != 0 {
				luaD_hookcall(L, ci)
				L.Oldpc = 1
			}
			base = stackAdvance(ci.Func.P, 1)
		case OP_EXTRAARG:
			lua_assert(false)
		}
	}

retLabel:
	if ci.Callstatus&CIST_FRESH != 0 {
		return
	}
	ci = ci.Previous
	goto returning
}
