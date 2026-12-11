// LuaPort: resources/lua-5.5.1/src/lopcodes.h
//
// 1:1 port of the Lua 5.5.1 header 'lopcodes.h'.
// Opcodes for the Lua VM: sizes, positions, OpCode enum.
//
// See PORTING.md for the porting plan and conventions.

package lua

// ---- Instruction formats --------------------------------------------------

const (
	OPMODE_iABC = iota
	OPMODE_ivABC
	OPMODE_iABx
	OPMODE_iAsBx
	OPMODE_iAx
	OPMODE_isJ
)

// ---- Sizes and positions --------------------------------------------------

const (
	SIZE_C  = 8
	SIZE_vC = 10
	SIZE_B  = 8
	SIZE_vB = 6
	SIZE_Bx = SIZE_C + SIZE_B + 1
	SIZE_A  = 8
	SIZE_Ax = SIZE_Bx + SIZE_A
	SIZE_sJ = SIZE_Bx + SIZE_A
	SIZE_OP = 7
)

const (
	POS_OP = 0
	POS_A  = POS_OP + SIZE_OP
	POS_k  = POS_A + SIZE_A
	POS_B  = POS_k + 1
	POS_vB = POS_k + 1
	POS_C  = POS_B + SIZE_B
	POS_vC = POS_vB + SIZE_vB
	POS_Bx = POS_k
	POS_Ax = POS_A
	POS_sJ = POS_A
)

// ---- Limits ---------------------------------------------------------------

const MAXARG_Bx = (1 << SIZE_Bx) - 1
const OFFSET_sBx = MAXARG_Bx >> 1
const MAXARG_Ax = (1 << SIZE_Ax) - 1
const MAXARG_sJ = (1 << SIZE_sJ) - 1
const OFFSET_sJ = MAXARG_sJ >> 1

const MAXARG_A = (1 << SIZE_A) - 1
const MAXARG_B = (1 << SIZE_B) - 1
const MAXARG_vB = (1 << SIZE_vB) - 1
const MAXARG_C = (1 << SIZE_C) - 1
const MAXARG_vC = (1 << SIZE_vC) - 1
const OFFSET_sC = MAXARG_C >> 1

const MAXINDEXRK = MAXARG_B

// ---- OpCode enum ----------------------------------------------------------

type OpCode = int

const (
	OP_MOVE OpCode = iota
	OP_LOADI
	OP_LOADF
	OP_LOADK
	OP_LOADKX
	OP_LOADFALSE
	OP_LFALSESKIP
	OP_LOADTRUE
	OP_LOADNIL
	OP_GETUPVAL
	OP_SETUPVAL
	OP_GETTABUP
	OP_GETTABLE
	OP_GETI
	OP_GETFIELD
	OP_SETTABUP
	OP_SETTABLE
	OP_SETI
	OP_SETFIELD
	OP_NEWTABLE
	OP_SELF
	OP_ADDI
	OP_ADDK
	OP_SUBK
	OP_MULK
	OP_MODK
	OP_POWK
	OP_DIVK
	OP_IDIVK
	OP_BANDK
	OP_BORK
	OP_BXORK
	OP_SHLI
	OP_SHRI
	OP_ADD
	OP_SUB
	OP_MUL
	OP_MOD
	OP_POW
	OP_DIV
	OP_IDIV
	OP_BAND
	OP_BOR
	OP_BXOR
	OP_SHL
	OP_SHR
	OP_MMBIN
	OP_MMBINI
	OP_MMBINK
	OP_UNM
	OP_BNOT
	OP_NOT
	OP_LEN
	OP_CONCAT
	OP_CLOSE
	OP_TBC
	OP_JMP
	OP_EQ
	OP_LT
	OP_LE
	OP_EQK
	OP_EQI
	OP_LTI
	OP_LEI
	OP_GTI
	OP_GEI
	OP_TEST
	OP_TESTSET
	OP_CALL
	OP_TAILCALL
	OP_RETURN
	OP_RETURN0
	OP_RETURN1
	OP_FORLOOP
	OP_FORPREP
	OP_TFORPREP
	OP_TFORCALL
	OP_TFORLOOP
	OP_SETLIST
	OP_CLOSURE
	OP_VARARG
	OP_GETVARG
	OP_ERRNNIL
	OP_VARARGPREP
	OP_EXTRAARG
)

const NUM_OPCODES = int(OP_EXTRAARG) + 1

const MAX_FSTACK = MAXARG_A
const NO_REG = MAX_FSTACK

// ---- Instruction masks ----------------------------------------------------

func MASK1(n, p int) Instruction { return (^(^Instruction(0) << n)) << p }
func MASK0(n, p int) Instruction { return ^MASK1(n, p) }

func GET_OPCODE(i Instruction) int { return int((i >> POS_OP) & MASK1(SIZE_OP, 0)) }
func SET_OPCODE(i *Instruction, o int) {
	*i = (*i & MASK0(SIZE_OP, POS_OP)) | (Instruction(o)<<POS_OP)&MASK1(SIZE_OP, POS_OP)
}

func getarg(i Instruction, pos, size int) int { return int((i >> pos) & MASK1(size, 0)) }
func setarg(i *Instruction, v, pos, size int) {
	*i = (*i & MASK0(size, pos)) | (Instruction(v)<<pos)&MASK1(size, pos)
}

func GETARG_A(i Instruction) int  { return getarg(i, POS_A, SIZE_A) }
func SETARG_A(i *Instruction, v int) { setarg(i, v, POS_A, SIZE_A) }

func GETARG_B(i Instruction) int  { return getarg(i, POS_B, SIZE_B) }
func GETARG_vB(i Instruction) int { return getarg(i, POS_vB, SIZE_vB) }
func GETARG_sB(i Instruction) int { return sC2int(GETARG_B(i)) }
func SETARG_B(i *Instruction, v int)  { setarg(i, v, POS_B, SIZE_B) }
func SETARG_vB(i *Instruction, v int) { setarg(i, v, POS_vB, SIZE_vB) }

func GETARG_C(i Instruction) int  { return getarg(i, POS_C, SIZE_C) }
func GETARG_vC(i Instruction) int { return getarg(i, POS_vC, SIZE_vC) }
func GETARG_sC(i Instruction) int { return sC2int(GETARG_C(i)) }
func SETARG_C(i *Instruction, v int)  { setarg(i, v, POS_C, SIZE_C) }
func SETARG_vC(i *Instruction, v int) { setarg(i, v, POS_vC, SIZE_vC) }

func TESTARG_k(i Instruction) int { return int(i & (1 << POS_k)) }
func GETARG_k(i Instruction) int  { return getarg(i, POS_k, 1) }
func SETARG_k(i *Instruction, v int) { setarg(i, v, POS_k, 1) }

func GETARG_Bx(i Instruction) int  { return getarg(i, POS_Bx, SIZE_Bx) }
func SETARG_Bx(i *Instruction, v int) { setarg(i, v, POS_Bx, SIZE_Bx) }

func GETARG_Ax(i Instruction) int  { return getarg(i, POS_Ax, SIZE_Ax) }
func SETARG_Ax(i *Instruction, v int) { setarg(i, v, POS_Ax, SIZE_Ax) }

func GETARG_sBx(i Instruction) int  { return getarg(i, POS_Bx, SIZE_Bx) - OFFSET_sBx }
func SETARG_sBx(i *Instruction, b int) { SETARG_Bx(i, int(Unsigned(b+OFFSET_sBx))) }

func GETARG_sJ(i Instruction) int  { return getarg(i, POS_sJ, SIZE_sJ) - OFFSET_sJ }
func SETARG_sJ(i *Instruction, j int) {
	setarg(i, int(Unsigned(j+OFFSET_sJ)), POS_sJ, SIZE_sJ)
}

func sC2int(i int) int { return i - OFFSET_sC }
func int2sC(i int) int { return i + OFFSET_sC }

// ---- CREATE helpers -------------------------------------------------------

func CREATE_ABCk(o, a, b, c, k int) Instruction {
	return Instruction(o)<<POS_OP | Instruction(a)<<POS_A |
		Instruction(b)<<POS_B | Instruction(c)<<POS_C | Instruction(k)<<POS_k
}

func CREATE_vABCk(o, a, b, c, k int) Instruction {
	return Instruction(o)<<POS_OP | Instruction(a)<<POS_A |
		Instruction(b)<<POS_vB | Instruction(c)<<POS_vC | Instruction(k)<<POS_k
}

func CREATE_ABx(o, a, bc int) Instruction {
	return Instruction(o)<<POS_OP | Instruction(a)<<POS_A | Instruction(bc)<<POS_Bx
}

func CREATE_Ax(o, a int) Instruction {
	return Instruction(o)<<POS_OP | Instruction(a)<<POS_Ax
}

func CREATE_sJ(o, j, k int) Instruction {
	return Instruction(o)<<POS_OP | Instruction(j)<<POS_sJ | Instruction(k)<<POS_k
}

// ---- opmode data (lopcodes.c) --------------------------------------------------

// opmode mirrors the C macro: ((mm)<<7) | ((ot)<<6) | ((it)<<5) | ((t)<<4) | ((a)<<3) | (m).
func opmode(mm, ot, it, t, a, m int) lu_byte {
	return lu_byte((mm << 7) | (ot << 6) | (it << 5) | (t << 4) | (a << 3) | m)
}

// luaP_opmodes mirrors luaP_opmodes[] from lopcodes.c (ORDER OP).
// Bits: MM<<7 | OT<<6 | IT<<5 | T<<4 | A<<3 | mode.
var luaP_opmodes = [NUM_OPCODES]lu_byte{
	opmode(0, 0, 0, 0, 1, OPMODE_iABC),   // OP_MOVE
	opmode(0, 0, 0, 0, 1, OPMODE_iAsBx),  // OP_LOADI
	opmode(0, 0, 0, 0, 1, OPMODE_iAsBx),  // OP_LOADF
	opmode(0, 0, 0, 0, 1, OPMODE_iABx),   // OP_LOADK
	opmode(0, 0, 0, 0, 1, OPMODE_iABx),   // OP_LOADKX
	opmode(0, 0, 0, 0, 1, OPMODE_iABC),   // OP_LOADFALSE
	opmode(0, 0, 0, 0, 1, OPMODE_iABC),   // OP_LFALSESKIP
	opmode(0, 0, 0, 0, 1, OPMODE_iABC),   // OP_LOADTRUE
	opmode(0, 0, 0, 0, 1, OPMODE_iABC),   // OP_LOADNIL
	opmode(0, 0, 0, 0, 1, OPMODE_iABC),   // OP_GETUPVAL
	opmode(0, 0, 0, 0, 0, OPMODE_iABC),   // OP_SETUPVAL
	opmode(0, 0, 0, 0, 1, OPMODE_iABC),   // OP_GETTABUP
	opmode(0, 0, 0, 0, 1, OPMODE_iABC),   // OP_GETTABLE
	opmode(0, 0, 0, 0, 1, OPMODE_iABC),   // OP_GETI
	opmode(0, 0, 0, 0, 1, OPMODE_iABC),   // OP_GETFIELD
	opmode(0, 0, 0, 0, 0, OPMODE_iABC),   // OP_SETTABUP
	opmode(0, 0, 0, 0, 0, OPMODE_iABC),   // OP_SETTABLE
	opmode(0, 0, 0, 0, 0, OPMODE_iABC),   // OP_SETI
	opmode(0, 0, 0, 0, 0, OPMODE_iABC),   // OP_SETFIELD
	opmode(0, 0, 0, 0, 1, OPMODE_ivABC),  // OP_NEWTABLE
	opmode(0, 0, 0, 0, 1, OPMODE_iABC),   // OP_SELF
	opmode(0, 0, 0, 0, 1, OPMODE_iABC),   // OP_ADDI
	opmode(0, 0, 0, 0, 1, OPMODE_iABC),   // OP_ADDK
	opmode(0, 0, 0, 0, 1, OPMODE_iABC),   // OP_SUBK
	opmode(0, 0, 0, 0, 1, OPMODE_iABC),   // OP_MULK
	opmode(0, 0, 0, 0, 1, OPMODE_iABC),   // OP_MODK
	opmode(0, 0, 0, 0, 1, OPMODE_iABC),   // OP_POWK
	opmode(0, 0, 0, 0, 1, OPMODE_iABC),   // OP_DIVK
	opmode(0, 0, 0, 0, 1, OPMODE_iABC),   // OP_IDIVK
	opmode(0, 0, 0, 0, 1, OPMODE_iABC),   // OP_BANDK
	opmode(0, 0, 0, 0, 1, OPMODE_iABC),   // OP_BORK
	opmode(0, 0, 0, 0, 1, OPMODE_iABC),   // OP_BXORK
	opmode(0, 0, 0, 0, 1, OPMODE_iABC),   // OP_SHLI
	opmode(0, 0, 0, 0, 1, OPMODE_iABC),   // OP_SHRI
	opmode(0, 0, 0, 0, 1, OPMODE_iABC),   // OP_ADD
	opmode(0, 0, 0, 0, 1, OPMODE_iABC),   // OP_SUB
	opmode(0, 0, 0, 0, 1, OPMODE_iABC),   // OP_MUL
	opmode(0, 0, 0, 0, 1, OPMODE_iABC),   // OP_MOD
	opmode(0, 0, 0, 0, 1, OPMODE_iABC),   // OP_POW
	opmode(0, 0, 0, 0, 1, OPMODE_iABC),   // OP_DIV
	opmode(0, 0, 0, 0, 1, OPMODE_iABC),   // OP_IDIV
	opmode(0, 0, 0, 0, 1, OPMODE_iABC),   // OP_BAND
	opmode(0, 0, 0, 0, 1, OPMODE_iABC),   // OP_BOR
	opmode(0, 0, 0, 0, 1, OPMODE_iABC),   // OP_BXOR
	opmode(0, 0, 0, 0, 1, OPMODE_iABC),   // OP_SHL
	opmode(0, 0, 0, 0, 1, OPMODE_iABC),   // OP_SHR
	opmode(1, 0, 0, 0, 0, OPMODE_iABC),   // OP_MMBIN
	opmode(1, 0, 0, 0, 0, OPMODE_iABC),   // OP_MMBINI
	opmode(1, 0, 0, 0, 0, OPMODE_iABC),   // OP_MMBINK
	opmode(0, 0, 0, 0, 1, OPMODE_iABC),   // OP_UNM
	opmode(0, 0, 0, 0, 1, OPMODE_iABC),   // OP_BNOT
	opmode(0, 0, 0, 0, 1, OPMODE_iABC),   // OP_NOT
	opmode(0, 0, 0, 0, 1, OPMODE_iABC),   // OP_LEN
	opmode(0, 0, 0, 0, 1, OPMODE_iABC),   // OP_CONCAT
	opmode(0, 0, 0, 0, 0, OPMODE_iABC),   // OP_CLOSE
	opmode(0, 0, 0, 0, 0, OPMODE_iABC),   // OP_TBC
	opmode(0, 0, 0, 0, 0, OPMODE_isJ),    // OP_JMP
	opmode(0, 0, 0, 1, 0, OPMODE_iABC),   // OP_EQ
	opmode(0, 0, 0, 1, 0, OPMODE_iABC),   // OP_LT
	opmode(0, 0, 0, 1, 0, OPMODE_iABC),   // OP_LE
	opmode(0, 0, 0, 1, 0, OPMODE_iABC),   // OP_EQK
	opmode(0, 0, 0, 1, 0, OPMODE_iABC),   // OP_EQI
	opmode(0, 0, 0, 1, 0, OPMODE_iABC),   // OP_LTI
	opmode(0, 0, 0, 1, 0, OPMODE_iABC),   // OP_LEI
	opmode(0, 0, 0, 1, 0, OPMODE_iABC),   // OP_GTI
	opmode(0, 0, 0, 1, 0, OPMODE_iABC),   // OP_GEI
	opmode(0, 0, 0, 1, 0, OPMODE_iABC),   // OP_TEST
	opmode(0, 0, 0, 1, 1, OPMODE_iABC),   // OP_TESTSET
	opmode(0, 1, 1, 0, 1, OPMODE_iABC),   // OP_CALL
	opmode(0, 1, 1, 0, 1, OPMODE_iABC),   // OP_TAILCALL
	opmode(0, 0, 1, 0, 0, OPMODE_iABC),   // OP_RETURN
	opmode(0, 0, 0, 0, 0, OPMODE_iABC),   // OP_RETURN0
	opmode(0, 0, 0, 0, 0, OPMODE_iABC),   // OP_RETURN1
	opmode(0, 0, 0, 0, 1, OPMODE_iABx),   // OP_FORLOOP
	opmode(0, 0, 0, 0, 1, OPMODE_iABx),   // OP_FORPREP
	opmode(0, 0, 0, 0, 0, OPMODE_iABx),   // OP_TFORPREP
	opmode(0, 0, 0, 0, 0, OPMODE_iABC),   // OP_TFORCALL
	opmode(0, 0, 0, 0, 1, OPMODE_iABx),   // OP_TFORLOOP
	opmode(0, 0, 1, 0, 0, OPMODE_ivABC),  // OP_SETLIST
	opmode(0, 0, 0, 0, 1, OPMODE_iABx),   // OP_CLOSURE
	opmode(0, 1, 0, 0, 1, OPMODE_iABC),   // OP_VARARG
	opmode(0, 0, 0, 0, 1, OPMODE_iABC),   // OP_GETVARG
	opmode(0, 0, 0, 0, 0, OPMODE_iABx),   // OP_ERRNNIL
	opmode(0, 0, 0, 0, 0, OPMODE_iABC),   // OP_VARARGPREP
	opmode(0, 0, 0, 0, 0, OPMODE_iAx),    // OP_EXTRAARG
}

// luaP_isOT checks whether an instruction sets top for the next instruction.
func luaP_isOT(i Instruction) bool {
	op := GET_OPCODE(i)
	if op == OP_TAILCALL {
		return true
	}
	return luaP_opmodes[op]&(1<<6) != 0 && GETARG_C(i) == 0
}

// testITMode tests whether instruction sets top for next instruction.
func testITMode(m int) bool { return luaP_opmodes[m]&(1<<5) != 0 }

// testTMode tests whether an opcode is a test (next instruction must be a jump).
func testTMode(m int) bool { return luaP_opmodes[m]&(1<<4) != 0 }

// luaP_isIT checks whether instruction 'i' uses top.
func luaP_isIT(i Instruction) bool {
	op := GET_OPCODE(i)
	switch op {
	case OP_SETLIST:
		return GETARG_vB(i) == 0
	case OP_VARARGPREP:
		return true
	default:
		return testITMode(op) && GETARG_B(i) == 0
	}
}
