// SPDX-FileCopyrightText: 2026 Erin Catto
// SPDX-License-Identifier: MIT
//
// ARM64 NEON (4-wide) contact solver kernels:
//   - b3WarmStartConstraintW4Asm
//   - b3PushConstraintW4Asm
//   - b3SolveConstraintW4Asm
//   - b3ApplyRestitutionConstraintW4Asm
//
// Strictly non-FMA (VFMUL + VFADD) for bit-exact determinism with W4/W8/Scalar.

//go:build arm64 && go1.27

#include "textflag.h"

DATA ·b3Eps4(SB)/4, $0x34000000
DATA ·b3Eps4+4(SB)/4, $0x34000000
DATA ·b3Eps4+8(SB)/4, $0x34000000
DATA ·b3Eps4+12(SB)/4, $0x34000000
GLOBL ·b3Eps4(SB), RODATA|NOPTR, $16

// ===========================================================================
// Helper Macros (macros only clobber V0..V11, R11..R12; GATHER/SCATTER R0..R7, R11..R15)
// ===========================================================================

#define LD4(base, off, Vd) \
	ADD  $off, base, R11 \
	VLD1 (R11), [Vd.S4]

#define ST4(Vs, base, off) \
	ADD  $off, base, R11 \
	VST1 [Vs.S4], (R11)

#define BLEND4(Va, Vb, Vmask, Vdst, Vtmp) \
	VAND Vmask.B16, Vb.B16, Vdst.B16  \
	VBIC Vmask.B16, Va.B16, Vtmp.B16  \
	VORR Vtmp.B16, Vdst.B16, Vdst.B16

#define TRANSPOSE4_INPLACE() \
	VTRN1 V1.S4, V0.S4, V4.S4 \
	VTRN2 V1.S4, V0.S4, V5.S4 \
	VTRN1 V3.S4, V2.S4, V6.S4 \
	VTRN2 V3.S4, V2.S4, V7.S4 \
	VTRN1 V6.D2, V4.D2, V0.D2 \
	VTRN1 V7.D2, V5.D2, V1.D2 \
	VTRN2 V6.D2, V4.D2, V2.D2 \
	VTRN2 V7.D2, V5.D2, V3.D2

#define LOAD_BODY_PTR(off, idxPtrReg, statesReg, idReg, dstReg) \
	MOVD  idReg, dstReg     \
	MOVW  off(idxPtrReg), R0 \
	CBZ   R0, 4(PC)         \
	SUB   $1, R0            \
	LSL   $6, R0, R0        \
	ADD   R0, statesReg, dstReg

#define GATHER_BODIES_W4(idxOff, bDstOff) \
	ADD   $idxOff, R8, R1              \
	ADD   $bDstOff, R20, R2            \
	MOVD  $·b3IdentityBodyState(SB), R11 \
	LOAD_BODY_PTR(0,  R1, R19, R11, R4) \
	LOAD_BODY_PTR(4,  R1, R19, R11, R5) \
	LOAD_BODY_PTR(8,  R1, R19, R11, R6) \
	LOAD_BODY_PTR(12, R1, R19, R11, R7) \
	\
	VLD1 (R4), [V0.S4]; VLD1 (R5), [V1.S4]; VLD1 (R6), [V2.S4]; VLD1 (R7), [V3.S4] \
	TRANSPOSE4_INPLACE() \
	ST4(V0, R2, 0); ST4(V1, R2, 16); ST4(V2, R2, 32) \
	\
	ADD $16, R4, R12; VLD1 (R12), [V0.S4] \
	ADD $16, R5, R12; VLD1 (R12), [V1.S4] \
	ADD $16, R6, R12; VLD1 (R12), [V2.S4] \
	ADD $16, R7, R12; VLD1 (R12), [V3.S4] \
	TRANSPOSE4_INPLACE() \
	ST4(V0, R2, 48); ST4(V1, R2, 64); ST4(V2, R2, 80) \
	\
	ADD $32, R4, R12; VLD1 (R12), [V0.S4] \
	ADD $32, R5, R12; VLD1 (R12), [V1.S4] \
	ADD $32, R6, R12; VLD1 (R12), [V2.S4] \
	ADD $32, R7, R12; VLD1 (R12), [V3.S4] \
	TRANSPOSE4_INPLACE() \
	ST4(V0, R2, 96); ST4(V1, R2, 112); ST4(V2, R2, 128) \
	\
	ADD $48, R4, R12; VLD1 (R12), [V0.S4] \
	ADD $48, R5, R12; VLD1 (R12), [V1.S4] \
	ADD $48, R6, R12; VLD1 (R12), [V2.S4] \
	ADD $48, R7, R12; VLD1 (R12), [V3.S4] \
	TRANSPOSE4_INPLACE() \
	ST4(V0, R2, 144); ST4(V1, R2, 160); ST4(V2, R2, 176); ST4(V3, R2, 192)

#define SCATTER_LANE_W4(idxOff, idxPtrReg, Vv, Vw, skipLbl) \
	MOVW  idxOff(idxPtrReg), R0 \
	CBZ   R0, skipLbl          \
	SUB   $1, R0               \
	LSL   $6, R0, R0           \
	ADD   R0, R19, R11         \
	MOVWU 44(R11), R12         \
	TBZ   $7, R12, skipLbl     \
	VST1  [Vv.S4], (R11)       \
	ADD   $16, R11, R12        \
	VST1  [Vw.S4], (R12)       \
skipLbl:

#define SCATTER_BODIES_W4(idxOff, bSrcOff, l0, l1, l2, l3) \
	ADD  $idxOff, R8, R1   \
	ADD  $bSrcOff, R20, R2 \
	LD4(R2, 0, V0); LD4(R2, 16, V1); LD4(R2, 32, V2); VEOR V3.B16, V3.B16, V3.B16 \
	TRANSPOSE4_INPLACE()   \
	VMOV V0.B16, V8.B16; VMOV V1.B16, V9.B16; VMOV V2.B16, V10.B16; VMOV V3.B16, V11.B16 \
	LD4(R2, 48, V0); LD4(R2, 64, V1); LD4(R2, 80, V2); VEOR V3.B16, V3.B16, V3.B16 \
	TRANSPOSE4_INPLACE()   \
	SCATTER_LANE_W4(0,  R1, V8,  V0, l0) \
	SCATTER_LANE_W4(4,  R1, V9,  V1, l1) \
	SCATTER_LANE_W4(8,  R1, V10, V2, l2) \
	SCATTER_LANE_W4(12, R1, V11, V3, l3)

#define DOT4_MM(aBase, aOff, bBase, bOff, Vdst) \
	LD4(aBase, (aOff+0),  Vdst); LD4(bBase, (bOff+0),  V1); VFMUL V1.S4, Vdst.S4, Vdst.S4 \
	LD4(aBase, (aOff+16), V1);   LD4(bBase, (bOff+16), V2); VFMUL V2.S4, V1.S4,   V1.S4; VFADD V1.S4, Vdst.S4, Vdst.S4 \
	LD4(aBase, (aOff+32), V1);   LD4(bBase, (bOff+32), V2); VFMUL V2.S4, V1.S4,   V1.S4; VFADD V1.S4, Vdst.S4, Vdst.S4

#define CROSS4_MM(aBase, aOff, bBase, bOff, dBase, dOff) \
	LD4(aBase, (aOff+16), V0); LD4(bBase, (bOff+32), V1); VFMUL V1.S4, V0.S4, V0.S4 \
	LD4(aBase, (aOff+32), V2); LD4(bBase, (bOff+16), V3); VFMUL V3.S4, V2.S4, V2.S4; VFSUB V2.S4, V0.S4, V0.S4 \
	LD4(aBase, (aOff+32), V4); LD4(bBase, (bOff+0),  V5); VFMUL V5.S4, V4.S4, V4.S4 \
	LD4(aBase, (aOff+0),  V6); LD4(bBase, (bOff+32), V7); VFMUL V7.S4, V6.S4, V6.S4; VFSUB V6.S4, V4.S4, V4.S4 \
	LD4(aBase, (aOff+0),  V1); LD4(bBase, (bOff+16), V2); VFMUL V2.S4, V1.S4, V1.S4 \
	LD4(aBase, (aOff+16), V3); LD4(bBase, (bOff+0),  V5); VFMUL V5.S4, V3.S4, V3.S4; VFSUB V3.S4, V1.S4, V1.S4 \
	ST4(V0, dBase, (dOff+0)); ST4(V4, dBase, (dOff+16)); ST4(V1, dBase, (dOff+32))

#define SYM3_SUB_MM4(outBase, outOff, mBase, mOff, vBase, vOff) \
	LD4(vBase, (vOff+0),  V9); LD4(vBase, (vOff+16), V10); LD4(vBase, (vOff+32), V11) \
	LD4(mBase, (mOff+0),  V0); VFMUL V9.S4,  V0.S4, V0.S4; LD4(mBase, (mOff+16), V1); VFMUL V10.S4, V1.S4, V1.S4; LD4(mBase, (mOff+32), V2); VFMUL V11.S4, V2.S4, V2.S4; VFADD V2.S4, V1.S4, V1.S4; VFADD V1.S4, V0.S4, V0.S4; LD4(outBase, (outOff+0),  V3); VFSUB V0.S4, V3.S4, V3.S4; ST4(V3, outBase, (outOff+0)) \
	LD4(mBase, (mOff+16), V0); VFMUL V9.S4,  V0.S4, V0.S4; LD4(mBase, (mOff+48), V1); VFMUL V10.S4, V1.S4, V1.S4; LD4(mBase, (mOff+64), V2); VFMUL V11.S4, V2.S4, V2.S4; VFADD V2.S4, V1.S4, V1.S4; VFADD V1.S4, V0.S4, V0.S4; LD4(outBase, (outOff+16), V3); VFSUB V0.S4, V3.S4, V3.S4; ST4(V3, outBase, (outOff+16)) \
	LD4(mBase, (mOff+32), V0); VFMUL V9.S4,  V0.S4, V0.S4; LD4(mBase, (mOff+64), V1); VFMUL V10.S4, V1.S4, V1.S4; LD4(mBase, (mOff+80), V2); VFMUL V11.S4, V2.S4, V2.S4; VFADD V2.S4, V1.S4, V1.S4; VFADD V1.S4, V0.S4, V0.S4; LD4(outBase, (outOff+32), V3); VFSUB V0.S4, V3.S4, V3.S4; ST4(V3, outBase, (outOff+32))

#define SYM3_ADD_MM4(outBase, outOff, mBase, mOff, vBase, vOff) \
	LD4(vBase, (vOff+0),  V9); LD4(vBase, (vOff+16), V10); LD4(vBase, (vOff+32), V11) \
	LD4(mBase, (mOff+0),  V0); VFMUL V9.S4,  V0.S4, V0.S4; LD4(mBase, (mOff+16), V1); VFMUL V10.S4, V1.S4, V1.S4; LD4(mBase, (mOff+32), V2); VFMUL V11.S4, V2.S4, V2.S4; VFADD V2.S4, V1.S4, V1.S4; VFADD V1.S4, V0.S4, V0.S4; LD4(outBase, (outOff+0),  V3); VFADD V0.S4, V3.S4, V3.S4; ST4(V3, outBase, (outOff+0)) \
	LD4(mBase, (mOff+16), V0); VFMUL V9.S4,  V0.S4, V0.S4; LD4(mBase, (mOff+48), V1); VFMUL V10.S4, V1.S4, V1.S4; LD4(mBase, (mOff+64), V2); VFMUL V11.S4, V2.S4, V2.S4; VFADD V2.S4, V1.S4, V1.S4; VFADD V1.S4, V0.S4, V0.S4; LD4(outBase, (outOff+16), V3); VFADD V0.S4, V3.S4, V3.S4; ST4(V3, outBase, (outOff+16)) \
	LD4(mBase, (mOff+32), V0); VFMUL V9.S4,  V0.S4, V0.S4; LD4(mBase, (mOff+64), V1); VFMUL V10.S4, V1.S4, V1.S4; LD4(mBase, (mOff+80), V2); VFMUL V11.S4, V2.S4, V2.S4; VFADD V2.S4, V1.S4, V1.S4; VFADD V1.S4, V0.S4, V0.S4; LD4(outBase, (outOff+32), V3); VFADD V0.S4, V3.S4, V3.S4; ST4(V3, outBase, (outOff+32))

#define SYM3_MUL_MM4(outBase, outOff, mBase, mOff, vBase, vOff) \
	LD4(vBase, (vOff+0),  V9); LD4(vBase, (vOff+16), V10); LD4(vBase, (vOff+32), V11) \
	LD4(mBase, (mOff+0),  V0); VFMUL V9.S4,  V0.S4, V0.S4; LD4(mBase, (mOff+16), V1); VFMUL V10.S4, V1.S4, V1.S4; LD4(mBase, (mOff+32), V2); VFMUL V11.S4, V2.S4, V2.S4; VFADD V2.S4, V1.S4, V1.S4; VFADD V1.S4, V0.S4, V0.S4; ST4(V0, outBase, (outOff+0)) \
	LD4(mBase, (mOff+16), V0); VFMUL V9.S4,  V0.S4, V0.S4; LD4(mBase, (mOff+48), V1); VFMUL V10.S4, V1.S4, V1.S4; LD4(mBase, (mOff+64), V2); VFMUL V11.S4, V2.S4, V2.S4; VFADD V2.S4, V1.S4, V1.S4; VFADD V1.S4, V0.S4, V0.S4; ST4(V0, outBase, (outOff+16)) \
	LD4(mBase, (mOff+32), V0); VFMUL V9.S4,  V0.S4, V0.S4; LD4(mBase, (mOff+64), V1); VFMUL V10.S4, V1.S4, V1.S4; LD4(mBase, (mOff+80), V2); VFMUL V11.S4, V2.S4, V2.S4; VFADD V2.S4, V1.S4, V1.S4; VFADD V1.S4, V0.S4, V0.S4; ST4(V0, outBase, (outOff+32))

#define MULADD_SV4_M(outBase, outOff, Vs, vBase, vOff) \
	LD4(vBase, (vOff+0),  V0); VFMUL Vs.S4, V0.S4, V0.S4; LD4(outBase, (outOff+0),  V1); VFADD V0.S4, V1.S4, V1.S4; ST4(V1, outBase, (outOff+0)) \
	LD4(vBase, (vOff+16), V0); VFMUL Vs.S4, V0.S4, V0.S4; LD4(outBase, (outOff+16), V1); VFADD V0.S4, V1.S4, V1.S4; ST4(V1, outBase, (outOff+16)) \
	LD4(vBase, (vOff+32), V0); VFMUL Vs.S4, V0.S4, V0.S4; LD4(outBase, (outOff+32), V1); VFADD V0.S4, V1.S4, V1.S4; ST4(V1, outBase, (outOff+32))

#define MULSUB_SV4_M(outBase, outOff, Vs, vBase, vOff) \
	LD4(vBase, (vOff+0),  V0); VFMUL Vs.S4, V0.S4, V0.S4; LD4(outBase, (outOff+0),  V1); VFSUB V0.S4, V1.S4, V1.S4; ST4(V1, outBase, (outOff+0)) \
	LD4(vBase, (vOff+16), V0); VFMUL Vs.S4, V0.S4, V0.S4; LD4(outBase, (outOff+16), V1); VFSUB V0.S4, V1.S4, V1.S4; ST4(V1, outBase, (outOff+16)) \
	LD4(vBase, (vOff+32), V0); VFMUL Vs.S4, V0.S4, V0.S4; LD4(outBase, (outOff+32), V1); VFSUB V0.S4, V1.S4, V1.S4; ST4(V1, outBase, (outOff+32))

#define INVROT4_MM(qBase, qOff, aBase, aOff, oBase, oOff, sc, tmpOff) \
	CROSS4_MM(qBase, qOff, aBase, aOff, sc, tmpOff) \
	LD4(sc, (tmpOff+0),  V0); VFADD V0.S4, V0.S4, V0.S4; ST4(V0, sc, (tmpOff+0)) \
	LD4(sc, (tmpOff+16), V1); VFADD V1.S4, V1.S4, V1.S4; ST4(V1, sc, (tmpOff+16)) \
	LD4(sc, (tmpOff+32), V2); VFADD V2.S4, V2.S4, V2.S4; ST4(V2, sc, (tmpOff+32)) \
	CROSS4_MM(qBase, qOff, sc, tmpOff, sc, (tmpOff+48)) \
	LD4(qBase, (qOff+48), V8) \
	LD4(aBase, (aOff+0),  V0); LD4(sc, (tmpOff+0),  V3); VFMUL V8.S4, V3.S4, V3.S4; VFSUB V3.S4, V0.S4, V0.S4; LD4(sc, (tmpOff+48), V4); VFADD V4.S4, V0.S4, V0.S4; ST4(V0, oBase, (oOff+0)) \
	LD4(aBase, (aOff+16), V0); LD4(sc, (tmpOff+16), V3); VFMUL V8.S4, V3.S4, V3.S4; VFSUB V3.S4, V0.S4, V0.S4; LD4(sc, (tmpOff+64), V4); VFADD V4.S4, V0.S4, V0.S4; ST4(V0, oBase, (oOff+16)) \
	LD4(aBase, (aOff+32), V0); LD4(sc, (tmpOff+32), V3); VFMUL V8.S4, V3.S4, V3.S4; VFSUB V3.S4, V0.S4, V0.S4; LD4(sc, (tmpOff+80), V4); VFADD V4.S4, V0.S4, V0.S4; ST4(V0, oBase, (oOff+32))

// ===========================================================================
// 1. b3WarmStartConstraintW4Asm
// ===========================================================================

// func b3WarmStartConstraintW4Asm(c *b3ContactConstraintWideW4, manifolds *b3ContactManifoldWideW4, manifoldCount int, states *b3BodyState, sc *b3SolverScratchW4)
TEXT ·b3WarmStartConstraintW4Asm(SB), NOSPLIT, $0-40
	MOVD c+0(FP), R8
	MOVD manifolds+8(FP), R9
	MOVD manifoldCount+16(FP), R10
	MOVD states+24(FP), R19
	MOVD sc+32(FP), R20

	VEOR V0.B16, V0.B16, V0.B16
	ST4(V0, R20, 416); ST4(V0, R20, 432); ST4(V0, R20, 448)
	ST4(V0, R20, 464); ST4(V0, R20, 480); ST4(V0, R20, 496)
	ST4(V0, R20, 512); ST4(V0, R20, 528); ST4(V0, R20, 544)

	LD4(R8, 368, V1)
	VFCMEQ V0.S4, V1.S4, V1.S4
	VMOV   V1.D[0], R0
	VMOV   V1.D[1], R1
	AND    R1, R0, R0
	CMP    $-1, R0
	CSET   NE, R23

	CMP $0, R10
	BLE ws4_apply

ws4_man_loop:
	VEOR V0.B16, V0.B16, V0.B16
	ST4(V0, R20, 656)
	ST4(V0, R20, 560); ST4(V0, R20, 576); ST4(V0, R20, 592)
	ST4(V0, R20, 608); ST4(V0, R20, 624); ST4(V0, R20, 640)

	MOVW 1280(R9), R22
	CMP  $0, R22
	BLE  ws4_man_after_pts
	ADD  $448, R9, R21

ws4_pt_loop:
	LD4(R21, 112, V1)
	LD4(R20, 656, V2); VFADD V1.S4, V2.S4, V2.S4; ST4(V2, R20, 656)

	LD4(R21, 0,  V2); VFMUL V1.S4, V2.S4, V2.S4; LD4(R20, 560, V3); VFADD V2.S4, V3.S4, V3.S4; ST4(V3, R20, 560)
	LD4(R21, 16, V2); VFMUL V1.S4, V2.S4, V2.S4; LD4(R20, 576, V3); VFADD V2.S4, V3.S4, V3.S4; ST4(V3, R20, 576)
	LD4(R21, 32, V2); VFMUL V1.S4, V2.S4, V2.S4; LD4(R20, 592, V3); VFADD V2.S4, V3.S4, V3.S4; ST4(V3, R20, 592)

	LD4(R21, 48, V2); VFMUL V1.S4, V2.S4, V2.S4; LD4(R20, 608, V3); VFADD V2.S4, V3.S4, V3.S4; ST4(V3, R20, 608)
	LD4(R21, 64, V2); VFMUL V1.S4, V2.S4, V2.S4; LD4(R20, 624, V3); VFADD V2.S4, V3.S4, V3.S4; ST4(V3, R20, 624)
	LD4(R21, 80, V2); VFMUL V1.S4, V2.S4, V2.S4; LD4(R20, 640, V3); VFADD V2.S4, V3.S4, V3.S4; ST4(V3, R20, 640)

	ADD  $208, R21
	SUB  $1, R22
	CBNZ R22, ws4_pt_loop

ws4_man_after_pts:
	LD4(R9, 320, V12); LD4(R9, 336, V13)
	LD4(R9, 48,  V0); VFMUL V12.S4, V0.S4, V0.S4; LD4(R9, 96,  V1); VFMUL V13.S4, V1.S4, V1.S4; VFADD V1.S4, V0.S4, V0.S4; ST4(V0, R20, 672)
	LD4(R9, 64,  V0); VFMUL V12.S4, V0.S4, V0.S4; LD4(R9, 112, V1); VFMUL V13.S4, V1.S4, V1.S4; VFADD V1.S4, V0.S4, V0.S4; ST4(V0, R20, 688)
	LD4(R9, 80,  V0); VFMUL V12.S4, V0.S4, V0.S4; LD4(R9, 128, V1); VFMUL V13.S4, V1.S4, V1.S4; VFADD V1.S4, V0.S4, V0.S4; ST4(V0, R20, 704)

	LD4(R20, 656, V12)
	LD4(R9, 0,  V0); VFMUL V12.S4, V0.S4, V0.S4; LD4(R20, 672, V1); VFADD V0.S4, V1.S4, V1.S4; LD4(R20, 416, V2); VFADD V1.S4, V2.S4, V2.S4; ST4(V2, R20, 416)
	LD4(R9, 16, V0); VFMUL V12.S4, V0.S4, V0.S4; LD4(R20, 688, V1); VFADD V0.S4, V1.S4, V1.S4; LD4(R20, 432, V2); VFADD V1.S4, V2.S4, V2.S4; ST4(V2, R20, 432)
	LD4(R9, 32, V0); VFMUL V12.S4, V0.S4, V0.S4; LD4(R20, 704, V1); VFADD V0.S4, V1.S4, V1.S4; LD4(R20, 448, V2); VFADD V1.S4, V2.S4, V2.S4; ST4(V2, R20, 448)

	CROSS4_MM(R20, 560, R9, 0, R20, 720)
	CROSS4_MM(R9, 144, R20, 672, R20, 768)
	LD4(R9, 256, V12)
	LD4(R9, 0,  V0); VFMUL V12.S4, V0.S4, V0.S4; LD4(R20, 720, V1); LD4(R20, 768, V2); VFADD V2.S4, V1.S4, V1.S4; VFADD V0.S4, V1.S4, V1.S4; ST4(V1, R20, 720)
	LD4(R9, 16, V0); VFMUL V12.S4, V0.S4, V0.S4; LD4(R20, 736, V1); LD4(R20, 784, V2); VFADD V2.S4, V1.S4, V1.S4; VFADD V0.S4, V1.S4, V1.S4; ST4(V1, R20, 736)
	LD4(R9, 32, V0); VFMUL V12.S4, V0.S4, V0.S4; LD4(R20, 752, V1); LD4(R20, 800, V2); VFADD V2.S4, V1.S4, V1.S4; VFADD V0.S4, V1.S4, V1.S4; ST4(V1, R20, 752)

	CROSS4_MM(R20, 608, R9, 0, R20, 816)
	CROSS4_MM(R9, 192, R20, 672, R20, 768)
	LD4(R9, 256, V12)
	LD4(R9, 0,  V0); VFMUL V12.S4, V0.S4, V0.S4; LD4(R20, 816, V1); LD4(R20, 768, V2); VFADD V2.S4, V1.S4, V1.S4; VFADD V0.S4, V1.S4, V1.S4; ST4(V1, R20, 816)
	LD4(R9, 16, V0); VFMUL V12.S4, V0.S4, V0.S4; LD4(R20, 832, V1); LD4(R20, 784, V2); VFADD V2.S4, V1.S4, V1.S4; VFADD V0.S4, V1.S4, V1.S4; ST4(V1, R20, 832)
	LD4(R9, 32, V0); VFMUL V12.S4, V0.S4, V0.S4; LD4(R20, 848, V1); LD4(R20, 800, V2); VFADD V2.S4, V1.S4, V1.S4; VFADD V0.S4, V1.S4, V1.S4; ST4(V1, R20, 848)

	CBZ R23, ws4_acc_ang
	LD4(R9, 352, V0); LD4(R20, 720, V1); VFADD V0.S4, V1.S4, V1.S4; ST4(V1, R20, 720); LD4(R20, 816, V2); VFADD V0.S4, V2.S4, V2.S4; ST4(V2, R20, 816)
	LD4(R9, 368, V0); LD4(R20, 736, V1); VFADD V0.S4, V1.S4, V1.S4; ST4(V1, R20, 736); LD4(R20, 832, V2); VFADD V0.S4, V2.S4, V2.S4; ST4(V2, R20, 832)
	LD4(R9, 384, V0); LD4(R20, 752, V1); VFADD V0.S4, V1.S4, V1.S4; ST4(V1, R20, 752); LD4(R20, 848, V2); VFADD V0.S4, V2.S4, V2.S4; ST4(V2, R20, 848)

ws4_acc_ang:
	LD4(R20, 720, V0); LD4(R20, 464, V1); VFADD V0.S4, V1.S4, V1.S4; ST4(V1, R20, 464)
	LD4(R20, 736, V0); LD4(R20, 480, V1); VFADD V0.S4, V1.S4, V1.S4; ST4(V1, R20, 480)
	LD4(R20, 752, V0); LD4(R20, 496, V1); VFADD V0.S4, V1.S4, V1.S4; ST4(V1, R20, 496)
	LD4(R20, 816, V0); LD4(R20, 512, V1); VFADD V0.S4, V1.S4, V1.S4; ST4(V1, R20, 512)
	LD4(R20, 832, V0); LD4(R20, 528, V1); VFADD V0.S4, V1.S4, V1.S4; ST4(V1, R20, 528)
	LD4(R20, 848, V0); LD4(R20, 544, V1); VFADD V0.S4, V1.S4, V1.S4; ST4(V1, R20, 544)

	ADD  $1296, R9
	SUB  $1, R10
	CBNZ R10, ws4_man_loop

ws4_apply:
	GATHER_BODIES_W4(0, 0)
	GATHER_BODIES_W4(16, 208)

	SYM3_SUB_MM4(R20, 48, R8, 64, R20, 464)
	LD4(R8, 32, V12)
	MULSUB_SV4_M(R20, 0, V12, R20, 416)

	SYM3_ADD_MM4(R20, 256, R8, 160, R20, 512)
	LD4(R8, 48, V12)
	MULADD_SV4_M(R20, 208, V12, R20, 416)

	SCATTER_BODIES_W4(0,  0,   ws4_sa0, ws4_sa1, ws4_sa2, ws4_sa3)
	SCATTER_BODIES_W4(16, 208, ws4_sb0, ws4_sb1, ws4_sb2, ws4_sb3)
	RET

// ===========================================================================
// 2. b3PushConstraintW4Asm
// ===========================================================================

// func b3PushConstraintW4Asm(c *b3ContactConstraintWideW4, manifolds *b3ContactManifoldWideW4, manifoldCount int, states *b3BodyState, p *b3PushParams, sc *b3SolverScratchW4)
TEXT ·b3PushConstraintW4Asm(SB), NOSPLIT, $0-48
	MOVD c+0(FP), R8
	MOVD manifolds+8(FP), R9
	MOVD manifoldCount+16(FP), R10
	MOVD states+24(FP), R19
	MOVD p+32(FP), R0
	MOVD sc+40(FP), R20

	MOVWU 0(R0), R11;  VDUP R11, V24.S4 // invH
	MOVWU 4(R0), R11;  VDUP R11, V25.S4 // contactSpeed
	MOVWU 8(R0), R11;  VDUP R11, V2.S4
	MOVWU 12(R0), R11; VDUP R11, V3.S4
	MOVWU 16(R0), R11; VDUP R11, V4.S4
	MOVWU 20(R0), R11; VDUP R11, V5.S4
	MOVWU 24(R0), R11; VDUP R11, V6.S4
	MOVWU 28(R0), R11; VDUP R11, V7.S4

	VEOR  V8.B16, V8.B16, V8.B16
	LD4(R8, 0, V9);  VCMEQ V8.S4, V9.S4,  V9.S4
	LD4(R8, 16, V10); VCMEQ V8.S4, V10.S4, V10.S4
	VORR  V10.B16, V9.B16, V9.B16 // softMask

	BLEND4(V2, V5, V9, V26, V11) // biasRate
	BLEND4(V3, V6, V9, V27, V11) // massScale
	BLEND4(V4, V7, V9, V28, V11) // impulseScale

	GATHER_BODIES_W4(0, 0)
	GATHER_BODIES_W4(16, 208)

	LD4(R20, 304, V0); LD4(R20, 96,  V1); VFSUB V1.S4, V0.S4, V0.S4; ST4(V0, R20, 416)
	LD4(R20, 320, V0); LD4(R20, 112, V1); VFSUB V1.S4, V0.S4, V0.S4; ST4(V0, R20, 432)
	LD4(R20, 336, V0); LD4(R20, 128, V1); VFSUB V1.S4, V0.S4, V0.S4; ST4(V0, R20, 448)

	LD4(R8, 32, V0); LD4(R8, 48, V1); VFADD V1.S4, V0.S4, V29.S4 // invMass
	MOVD $·b3One4(SB), R11;      VLD1 (R11), [V30.S4]
	MOVD $·b3SignMask4(SB), R11; VLD1 (R11), [V31.B16]

	CMP $0, R10
	BLE push4_scatter

push4_man_loop:
	DOT4_MM(R9, 0, R20, 416, V0); ST4(V0, R20, 752) // normalSeparation

	INVROT4_MM(R20, 144, R9, 0, R20, 464, R20, 656)
	INVROT4_MM(R20, 352, R9, 0, R20, 512, R20, 656)

	LD4(R20, 208, V0); LD4(R20, 0,  V1); VFSUB V1.S4, V0.S4, V0.S4; ST4(V0, R20, 560)
	LD4(R20, 224, V0); LD4(R20, 16, V1); VFSUB V1.S4, V0.S4, V0.S4; ST4(V0, R20, 576)
	LD4(R20, 240, V0); LD4(R20, 32, V1); VFSUB V1.S4, V0.S4, V0.S4; ST4(V0, R20, 592)
	DOT4_MM(R9, 0, R20, 560, V0); ST4(V0, R20, 768) // linearNormalVelocity

	VEOR V0.B16, V0.B16, V0.B16
	ST4(V0, R20, 784) // manifoldImpulse

	MOVW 1280(R9), R22
	CMP  $0, R22
	BLE  push4_man_done
	ADD  $448, R9, R21

push4_pt_loop:
	DOT4_MM(R20, 512, R21, 48, V12)
	DOT4_MM(R20, 464, R21, 0,  V13)
	VFSUB V13.S4, V12.S4, V12.S4
	LD4(R20, 752, V14); VFADD V12.S4, V14.S4, V14.S4
	LD4(R21, 96,  V1);  VFADD V1.S4,  V14.S4, V14.S4 // s in V14

	VEOR   V12.B16, V12.B16, V12.B16
	VFCMGT V12.S4, V14.S4, V13.S4 // separated = s > 0

	VFMUL V24.S4, V14.S4, V15.S4 // specBias
	VFMUL V26.S4, V14.S4, V0.S4
	VFMAX V25.S4, V0.S4, V0.S4   // overlapBias
	BLEND4(V0, V15, V13, V12, V1) // velocityBias in V12

	BLEND4(V27, V30, V13, V14, V2) // pointMassScale in V14
	VEOR   V1.B16, V1.B16, V1.B16
	BLEND4(V28, V1, V13, V15, V2)  // pointImpulseScale in V15

	CROSS4_MM(R21, 0,  R9, 0, R20, 560)
	CROSS4_MM(R21, 48, R9, 0, R20, 608)
	SYM3_MUL_MM4(R20, 656, R8, 64,  R20, 560)
	SYM3_MUL_MM4(R20, 704, R8, 160, R20, 608)

	DOT4_MM(R20, 608, R20, 256, V0)
	DOT4_MM(R20, 560, R20, 48,  V3)
	VFSUB V3.S4, V0.S4, V0.S4
	LD4(R20, 768, V1); VFADD V0.S4, V1.S4, V1.S4 // vn in V1

	VFMUL V14.S4, V1.S4, V1.S4
	VFADD V12.S4, V1.S4, V1.S4
	LD4(R21, 144, V2); VFMUL V2.S4, V1.S4, V1.S4
	LD4(R21, 112, V3)
	VFMUL V3.S4, V15.S4, V15.S4
	VFADD V15.S4, V1.S4, V1.S4 // negImpulse

	VEOR  V31.B16, V1.B16, V1.B16
	VEOR  V31.B16, V3.B16, V3.B16
	VFMAX V3.S4, V1.S4, V1.S4 // impulse in V1
	LD4(R21, 112, V3); VFADD V1.S4, V3.S4, V3.S4; ST4(V3, R21, 112)

	VFMUL V29.S4, V1.S4, V4.S4; LD4(R20, 768, V5); VFADD V4.S4, V5.S4, V5.S4; ST4(V5, R20, 768)
	LD4(R20, 784, V5); VFADD V1.S4, V5.S4, V5.S4; ST4(V5, R20, 784)

	VMOV V1.B16, V12.B16
	MULSUB_SV4_M(R20, 48,  V12, R20, 656)
	MULADD_SV4_M(R20, 256, V12, R20, 704)

	ADD  $208, R21
	SUB  $1, R22
	CBNZ R22, push4_pt_loop

push4_man_done:
	LD4(R20, 784, V12)
	LD4(R9, 0,  V0); VFMUL V12.S4, V0.S4, V0.S4; ST4(V0, R20, 560)
	LD4(R9, 16, V1); VFMUL V12.S4, V1.S4, V1.S4; ST4(V1, R20, 576)
	LD4(R9, 32, V2); VFMUL V12.S4, V2.S4, V2.S4; ST4(V2, R20, 592)

	LD4(R8, 32, V12); MULSUB_SV4_M(R20, 0,   V12, R20, 560)
	LD4(R8, 48, V12); MULADD_SV4_M(R20, 208, V12, R20, 560)

	ADD  $1296, R9
	SUB  $1, R10
	CBNZ R10, push4_man_loop

push4_scatter:
	SCATTER_BODIES_W4(0,  0,   push4_sa0, push4_sa1, push4_sa2, push4_sa3)
	SCATTER_BODIES_W4(16, 208, push4_sb0, push4_sb1, push4_sb2, push4_sb3)
	RET

// ===========================================================================
// 3. b3SolveConstraintW4Asm
// ===========================================================================

// func b3SolveConstraintW4Asm(c *b3ContactConstraintWideW4, manifolds *b3ContactManifoldWideW4, manifoldCount int, states *b3BodyState, invH float32, sc *b3SolverScratchW4)
TEXT ·b3SolveConstraintW4Asm(SB), NOSPLIT, $0-48
	MOVD  c+0(FP), R8
	MOVD  manifolds+8(FP), R9
	MOVD  manifoldCount+16(FP), R10
	MOVD  states+24(FP), R19
	MOVWU invH+32(FP), R11
	VDUP  R11, V24.S4 // invH
	MOVD  sc+40(FP), R20

	GATHER_BODIES_W4(0, 0)
	GATHER_BODIES_W4(16, 208)

	VEOR   V0.B16, V0.B16, V0.B16
	LD4(R8, 368, V1)
	VFCMEQ V0.S4, V1.S4, V1.S4
	VMOV   V1.D[0], R0
	VMOV   V1.D[1], R1
	AND    R1, R0, R0
	CMP    $-1, R0
	CSET   NE, R23 // anyRolling

	LD4(R20, 304, V0); LD4(R20, 96,  V1); VFSUB V1.S4, V0.S4, V0.S4; ST4(V0, R20, 416)
	LD4(R20, 320, V0); LD4(R20, 112, V1); VFSUB V1.S4, V0.S4, V0.S4; ST4(V0, R20, 432)
	LD4(R20, 336, V0); LD4(R20, 128, V1); VFSUB V1.S4, V0.S4, V0.S4; ST4(V0, R20, 448)

	LD4(R8, 32, V0); LD4(R8, 48, V1); VFADD V1.S4, V0.S4, V25.S4 // invMass
	MOVD $·b3One4(SB), R11;      VLD1 (R11), [V29.S4]
	MOVD $·b3Eps4(SB), R11;      VLD1 (R11), [V30.S4]
	MOVD $·b3SignMask4(SB), R11; VLD1 (R11), [V31.B16]

	CMP $0, R10
	BLE solve4_scatter

solve4_man_loop:
	DOT4_MM(R9, 0, R20, 416, V0); ST4(V0, R20, 752) // normalSeparation
	INVROT4_MM(R20, 144, R9, 0, R20, 464, R20, 656)
	INVROT4_MM(R20, 352, R9, 0, R20, 512, R20, 656)

	LD4(R20, 208, V0); LD4(R20, 0,  V1); VFSUB V1.S4, V0.S4, V0.S4; ST4(V0, R20, 560)
	LD4(R20, 224, V0); LD4(R20, 16, V1); VFSUB V1.S4, V0.S4, V0.S4; ST4(V0, R20, 576)
	LD4(R20, 240, V0); LD4(R20, 32, V1); VFSUB V1.S4, V0.S4, V0.S4; ST4(V0, R20, 592)

	DOT4_MM(R9, 0,  R20, 560, V0); ST4(V0, R20, 768)
	DOT4_MM(R9, 48, R20, 560, V0); LD4(R9, 416, V1); VFSUB V1.S4, V0.S4, V26.S4 // linearTangentVelocity1
	DOT4_MM(R9, 96, R20, 560, V0); LD4(R9, 432, V1); VFSUB V1.S4, V0.S4, V27.S4 // linearTangentVelocity2

	VEOR V0.B16, V0.B16, V0.B16
	ST4(V0, R20, 784) // manifoldImpulse
	ST4(V0, R20, 832) // totalNormalImpulse
	ST4(V0, R20, 848) // totalTwistLimit

	MOVW 1280(R9), R22
	CMP  $0, R22
	BLE  solve4_rolling
	ADD  $448, R9, R21

solve4_pt_loop:
	DOT4_MM(R20, 512, R21, 48, V12)
	DOT4_MM(R20, 464, R21, 0,  V13)
	VFSUB V13.S4, V12.S4, V12.S4
	LD4(R20, 752, V14); VFADD V12.S4, V14.S4, V14.S4
	LD4(R21, 96,  V1);  VFADD V1.S4,  V14.S4, V14.S4 // s

	VFMUL V24.S4, V14.S4, V1.S4
	VEOR  V12.B16, V12.B16, V12.B16
	VFMAX V1.S4, V12.S4, V12.S4 // velocityBias in V12

	CROSS4_MM(R21, 0,  R9, 0, R20, 560)
	CROSS4_MM(R21, 48, R9, 0, R20, 608)
	SYM3_MUL_MM4(R20, 656, R8, 64,  R20, 560)
	SYM3_MUL_MM4(R20, 704, R8, 160, R20, 608)

	DOT4_MM(R20, 608, R20, 256, V0)
	DOT4_MM(R20, 560, R20, 48,  V3)
	VFSUB V3.S4, V0.S4, V0.S4
	LD4(R20, 768, V1); VFADD V0.S4, V1.S4, V1.S4 // vn

	VFADD V12.S4, V1.S4, V1.S4
	LD4(R21, 144, V2); VFMUL V2.S4, V1.S4, V1.S4
	VEOR  V31.B16, V1.B16, V1.B16
	LD4(R21, 112, V3)
	VEOR  V31.B16, V3.B16, V5.B16
	VFMAX V5.S4, V1.S4, V1.S4   // impulse in V1
	VFADD V1.S4, V3.S4, V6.S4   // newImpulse in V6
	ST4(V6, R21, 112)
	LD4(R21, 128, V7); VFADD V6.S4, V7.S4, V7.S4; ST4(V7, R21, 128)

	LD4(R20, 832, V7); VFADD V6.S4, V7.S4, V7.S4; ST4(V7, R20, 832)
	LD4(R21, 160, V7); VFMUL V6.S4, V7.S4, V7.S4; LD4(R20, 848, V2); VFADD V7.S4, V2.S4, V2.S4; ST4(V2, R20, 848)

	VFMUL V25.S4, V1.S4, V4.S4; LD4(R20, 768, V5); VFADD V4.S4, V5.S4, V5.S4; ST4(V5, R20, 768)
	LD4(R20, 784, V5); VFADD V1.S4, V5.S4, V5.S4; ST4(V5, R20, 784)

	VMOV V1.B16, V12.B16
	MULSUB_SV4_M(R20, 48,  V12, R20, 656)
	MULADD_SV4_M(R20, 256, V12, R20, 704)

	ADD  $208, R21
	SUB  $1, R22
	CBNZ R22, solve4_pt_loop

solve4_rolling:
	CBZ R23, solve4_twist

	LD4(R20, 48, V0); LD4(R20, 256, V1); VFSUB V1.S4, V0.S4, V0.S4; ST4(V0, R20, 608)
	LD4(R20, 64, V0); LD4(R20, 272, V1); VFSUB V1.S4, V0.S4, V0.S4; ST4(V0, R20, 624)
	LD4(R20, 80, V0); LD4(R20, 288, V1); VFSUB V1.S4, V0.S4, V0.S4; ST4(V0, R20, 640)
	SYM3_MUL_MM4(R20, 560, R8, 256, R20, 608)

	LD4(R9, 352, V0); ST4(V0, R20, 608); LD4(R20, 560, V1); VFADD V1.S4, V0.S4, V0.S4; ST4(V0, R9, 352)
	LD4(R9, 368, V0); ST4(V0, R20, 624); LD4(R20, 576, V1); VFADD V1.S4, V0.S4, V0.S4; ST4(V0, R9, 368)
	LD4(R9, 384, V0); ST4(V0, R20, 640); LD4(R20, 592, V1); VFADD V1.S4, V0.S4, V0.S4; ST4(V0, R9, 384)

	LD4(R8,  368, V12); LD4(R20, 832, V0); VFMUL V0.S4, V12.S4, V12.S4
	DOT4_MM(R9, 352, R9, 352, V13)

	VFMUL  V12.S4, V12.S4, V1.S4
	VFADD  V30.S4, V1.S4,  V1.S4
	VFCMGT V1.S4,  V13.S4, V15.S4

	VFSQRT V13.S4, V0.S4
	VFADD  V30.S4, V0.S4,  V0.S4
	VFDIV  V0.S4,  V12.S4, V12.S4
	BLEND4(V29, V12, V15, V14, V2) // V14 = scale

	LD4(R9, 400, V9)
	VEOR   V10.B16, V10.B16, V10.B16
	VFCMEQ V10.S4, V9.S4, V9.S4
	MOVD   $-1, R11; VDUP R11, V11.S4; VEOR V11.B16, V9.B16, V9.B16 // mask = rollingMask != 0.0

	LD4(R9, 352, V0); VFMUL V14.S4, V0.S4, V0.S4; BLEND4(V10, V0, V9, V1, V2); ST4(V1, R9, 352)
	LD4(R9, 368, V0); VFMUL V14.S4, V0.S4, V0.S4; BLEND4(V10, V0, V9, V1, V2); ST4(V1, R9, 368)
	LD4(R9, 384, V0); VFMUL V14.S4, V0.S4, V0.S4; BLEND4(V10, V0, V9, V1, V2); ST4(V1, R9, 384)

	LD4(R9, 352, V0); LD4(R20, 608, V1); VFSUB V1.S4, V0.S4, V0.S4; ST4(V0, R20, 560)
	LD4(R9, 368, V0); LD4(R20, 624, V1); VFSUB V1.S4, V0.S4, V0.S4; ST4(V0, R20, 576)
	LD4(R9, 384, V0); LD4(R20, 640, V1); VFSUB V1.S4, V0.S4, V0.S4; ST4(V0, R20, 592)

	SYM3_SUB_MM4(R20, 48,  R8, 64,  R20, 560)
	SYM3_ADD_MM4(R20, 256, R8, 160, R20, 560)

solve4_twist:
	LD4(R20, 256, V0); LD4(R20, 48, V1); VFSUB V1.S4, V0.S4, V0.S4; ST4(V0, R20, 560)
	LD4(R20, 272, V0); LD4(R20, 64, V1); VFSUB V1.S4, V0.S4, V0.S4; ST4(V0, R20, 576)
	LD4(R20, 288, V0); LD4(R20, 80, V1); VFSUB V1.S4, V0.S4, V0.S4; ST4(V0, R20, 592)
	DOT4_MM(R9, 0, R20, 560, V0) // twistSpeed

	LD4(R8,  352, V1); LD4(R20, 848, V2); VFMUL V2.S4, V1.S4, V1.S4 // maxLambda
	LD4(R9,  256, V2) // oldImpulse
	LD4(R9,  240, V3); VFMUL V0.S4, V3.S4, V3.S4; VEOR V31.B16, V3.B16, V3.B16

	VFSUB V2.S4, V1.S4, V5.S4
	VFMIN V5.S4, V3.S4, V3.S4
	VEOR  V31.B16, V1.B16, V1.B16
	VFSUB V2.S4, V1.S4, V1.S4
	VFMAX V1.S4, V3.S4, V3.S4

	VFADD V3.S4, V2.S4, V2.S4
	ST4(V2, R9, 256)

	VMOV V3.B16, V12.B16
	SYM3_MUL_MM4(R20, 560, R8, 64,  R9, 0); MULSUB_SV4_M(R20, 48,  V12, R20, 560)
	SYM3_MUL_MM4(R20, 560, R8, 160, R9, 0); MULADD_SV4_M(R20, 256, V12, R20, 560)

	// Central friction
	CROSS4_MM(R20, 256, R9, 192, R20, 608)
	CROSS4_MM(R20, 48,  R9, 144, R20, 656)
	LD4(R20, 608, V0); LD4(R20, 656, V1); VFSUB V1.S4, V0.S4, V0.S4; ST4(V0, R20, 704)
	LD4(R20, 624, V0); LD4(R20, 672, V1); VFSUB V1.S4, V0.S4, V0.S4; ST4(V0, R20, 720)
	LD4(R20, 640, V0); LD4(R20, 688, V1); VFSUB V1.S4, V0.S4, V0.S4; ST4(V0, R20, 736)

	DOT4_MM(R20, 704, R9, 48, V0); VFADD V26.S4, V0.S4, V12.S4 // vt.x
	DOT4_MM(R20, 704, R9, 96, V0); VFADD V27.S4, V0.S4, V13.S4 // vt.y

	LD4(R9, 272, V0); VFMUL V12.S4, V0.S4, V0.S4
	LD4(R9, 288, V1); VFMUL V13.S4, V1.S4, V1.S4; VFADD V1.S4, V0.S4, V0.S4
	LD4(R9, 288, V5); VFMUL V12.S4, V5.S4, V5.S4
	LD4(R9, 304, V6); VFMUL V13.S4, V6.S4, V6.S4; VFADD V6.S4, V5.S4, V5.S4
	VEOR V31.B16, V0.B16, V0.B16
	VEOR V31.B16, V5.B16, V5.B16

	LD4(R9, 320, V12) // old.X
	LD4(R9, 336, V13) // old.Y
	VFADD V12.S4, V0.S4, V0.S4 // new.X
	VFADD V13.S4, V5.S4, V5.S4 // new.Y

	LD4(R8,  352, V6); LD4(R20, 832, V7); VFMUL V7.S4, V6.S4, V6.S4 // maxImpulse
	VFMUL V0.S4, V0.S4, V7.S4
	VFMUL V5.S4, V5.S4, V8.S4
	VFADD V8.S4, V7.S4, V7.S4 // len2

	VFMUL  V6.S4, V6.S4, V8.S4
	VFCMGT V8.S4, V7.S4, V8.S4 // len2 > maxImpulse^2

	VFSQRT V7.S4,  V9.S4
	VFADD  V30.S4, V9.S4, V9.S4
	VFDIV  V9.S4,  V6.S4, V6.S4
	BLEND4(V29, V6, V8, V10, V11) // scale

	VFMUL V10.S4, V0.S4, V0.S4
	VFMUL V10.S4, V5.S4, V5.S4
	VFSUB V12.S4, V0.S4, V12.S4 // deltaX
	VFSUB V13.S4, V5.S4, V13.S4 // deltaY
	ST4(V0, R9, 320)
	ST4(V5, R9, 336)

	LD4(R9, 48, V0); VFMUL V12.S4, V0.S4, V0.S4; LD4(R9, 96,  V1); VFMUL V13.S4, V1.S4, V1.S4; VFADD V1.S4, V0.S4, V0.S4; ST4(V0, R20, 560)
	LD4(R9, 64, V0); VFMUL V12.S4, V0.S4, V0.S4; LD4(R9, 112, V1); VFMUL V13.S4, V1.S4, V1.S4; VFADD V1.S4, V0.S4, V0.S4; ST4(V0, R20, 576)
	LD4(R9, 80, V0); VFMUL V12.S4, V0.S4, V0.S4; LD4(R9, 128, V1); VFMUL V13.S4, V1.S4, V1.S4; VFADD V1.S4, V0.S4, V0.S4; ST4(V0, R20, 592)

	CROSS4_MM(R9, 144, R20, 560, R20, 608); SYM3_SUB_MM4(R20, 48,  R8, 64,  R20, 608)
	CROSS4_MM(R9, 192, R20, 560, R20, 608); SYM3_ADD_MM4(R20, 256, R8, 160, R20, 608)

	LD4(R20, 784, V12)
	LD4(R9, 0,  V0); VFMUL V12.S4, V0.S4, V0.S4; LD4(R20, 560, V1); VFADD V0.S4, V1.S4, V1.S4; ST4(V1, R20, 560)
	LD4(R9, 16, V0); VFMUL V12.S4, V0.S4, V0.S4; LD4(R20, 576, V1); VFADD V0.S4, V1.S4, V1.S4; ST4(V1, R20, 576)
	LD4(R9, 32, V0); VFMUL V12.S4, V0.S4, V0.S4; LD4(R20, 592, V1); VFADD V0.S4, V1.S4, V1.S4; ST4(V1, R20, 592)

	LD4(R8, 32, V12); MULSUB_SV4_M(R20, 0,   V12, R20, 560)
	LD4(R8, 48, V12); MULADD_SV4_M(R20, 208, V12, R20, 560)

	ADD  $1296, R9
	SUB  $1, R10
	CBNZ R10, solve4_man_loop

solve4_scatter:
	SCATTER_BODIES_W4(0,  0,   solve4_sa0, solve4_sa1, solve4_sa2, solve4_sa3)
	SCATTER_BODIES_W4(16, 208, solve4_sb0, solve4_sb1, solve4_sb2, solve4_sb3)
	RET

// ===========================================================================
// 4. b3ApplyRestitutionConstraintW4Asm
// ===========================================================================

// func b3ApplyRestitutionConstraintW4Asm(c *b3ContactConstraintWideW4, manifolds *b3ContactManifoldWideW4, manifoldCount int, states *b3BodyState, invH, negThreshold float32, propagate bool, sc *b3SolverScratchW4)
TEXT ·b3ApplyRestitutionConstraintW4Asm(SB), NOSPLIT, $0-56
	MOVD  c+0(FP), R8
	MOVD  manifolds+8(FP), R9
	MOVD  manifoldCount+16(FP), R10
	MOVD  states+24(FP), R19
	MOVD  sc+48(FP), R20

	MOVD  $0, R23
	MOVBU propagate+40(FP), R0
	CBZ   R0, rest4_check_zero
	MOVD  $1, R23
	B     rest4_start

rest4_check_zero:
	VEOR   V0.B16, V0.B16, V0.B16
	LD4(R8, 384, V1)
	VFCMEQ V0.S4, V1.S4, V1.S4
	VMOV   V1.D[0], R0
	VMOV   V1.D[1], R1
	AND    R1, R0, R0
	CMP    $-1, R0
	BEQ    rest4_ret

rest4_start:
	MOVWU invH+32(FP), R11;         VDUP R11, V24.S4
	MOVWU negThreshold+36(FP), R11; VDUP R11, V25.S4
	MOVD  $·b3SignMask4(SB), R11;   VLD1 (R11), [V31.B16]

	GATHER_BODIES_W4(0, 0)
	GATHER_BODIES_W4(16, 208)

	VEOR   V0.B16, V0.B16, V0.B16
	LD4(R8, 384, V1)
	VFCMGT V0.S4, V1.S4, V26.S4 // restitutionMask = c.restitution > 0

	LD4(R20, 304, V0); LD4(R20, 96,  V1); VFSUB V1.S4, V0.S4, V0.S4; ST4(V0, R20, 416)
	LD4(R20, 320, V0); LD4(R20, 112, V1); VFSUB V1.S4, V0.S4, V0.S4; ST4(V0, R20, 432)
	LD4(R20, 336, V0); LD4(R20, 128, V1); VFSUB V1.S4, V0.S4, V0.S4; ST4(V0, R20, 448)

	CMP $0, R10
	BLE rest4_scatter

rest4_man_loop:
	DOT4_MM(R9, 0, R20, 416, V0); ST4(V0, R20, 752)
	INVROT4_MM(R20, 144, R9, 0, R20, 464, R20, 656)
	INVROT4_MM(R20, 352, R9, 0, R20, 512, R20, 656)

	MOVW 1280(R9), R22
	CMP  $0, R22
	BLE  rest4_man_done
	ADD  $448, R9, R21

rest4_pt_loop:
	DOT4_MM(R20, 512, R21, 48, V12)
	DOT4_MM(R20, 464, R21, 0,  V13)
	VFSUB V13.S4, V12.S4, V12.S4
	LD4(R20, 752, V14); VFADD V12.S4, V14.S4, V14.S4
	LD4(R21, 96,  V1);  VFADD V1.S4,  V14.S4, V14.S4 // s

	LD4(R21, 144, V13) // cp.normalMasses
	CBNZ R23, rest4_pt_armed
	VEOR V0.B16, V0.B16, V0.B16
	BLEND4(V0, V13, V26, V13, V3)

rest4_pt_armed:
	LD4(R21, 128, V12); LD4(R21, 192, V0); VFSUB V0.S4, V12.S4, V12.S4 // compressionImpulse

	LD4(R21, 176, V0)
	VFCMGT V0.S4, V25.S4, V0.S4 // relVel < negThreshold
	VEOR   V1.B16, V1.B16, V1.B16
	VFCMGT V1.S4, V12.S4, V1.S4 // compressionImpulse > 0
	VAND   V1.B16,  V0.B16,  V0.B16
	VAND   V26.B16, V0.B16,  V15.B16 // armed

	VFMUL V24.S4, V14.S4, V0.S4
	VEOR  V1.B16, V1.B16, V1.B16
	VFMAX V1.S4,  V0.S4,  V0.S4 // specBias
	LD4(R8, 384, V2); LD4(R21, 176, V3); VFMUL V3.S4, V2.S4, V2.S4 // restBias
	BLEND4(V0, V2, V15, V14, V1) // velocityBias

	CROSS4_MM(R20, 48, R21, 0, R20, 560)
	LD4(R20, 560, V0); LD4(R20, 0,  V1); VFADD V1.S4, V0.S4, V0.S4; ST4(V0, R20, 560)
	LD4(R20, 576, V0); LD4(R20, 16, V1); VFADD V1.S4, V0.S4, V0.S4; ST4(V0, R20, 576)
	LD4(R20, 592, V0); LD4(R20, 32, V1); VFADD V1.S4, V0.S4, V0.S4; ST4(V0, R20, 592)

	CROSS4_MM(R20, 256, R21, 48, R20, 608)
	LD4(R20, 608, V0); LD4(R20, 208, V1); VFADD V1.S4, V0.S4, V0.S4; LD4(R20, 560, V2); VFSUB V2.S4, V0.S4, V0.S4; ST4(V0, R20, 560)
	LD4(R20, 624, V0); LD4(R20, 224, V1); VFADD V1.S4, V0.S4, V0.S4; LD4(R20, 576, V2); VFSUB V2.S4, V0.S4, V0.S4; ST4(V0, R20, 576)
	LD4(R20, 640, V0); LD4(R20, 240, V1); VFADD V1.S4, V0.S4, V0.S4; LD4(R20, 592, V2); VFSUB V2.S4, V0.S4, V0.S4; ST4(V0, R20, 592)

	DOT4_MM(R20, 560, R9, 0, V0) // vn

	VFADD V14.S4, V0.S4,  V1.S4
	VFMUL V13.S4, V1.S4,  V1.S4 // negImpulse

	LD4(R21, 112, V2) // cp.normalImpulses
	VFSUB V1.S4,  V2.S4,  V3.S4
	VEOR  V4.B16, V4.B16, V4.B16
	VFMAX V4.S4,  V3.S4,  V3.S4 // newImpulse
	VFSUB V2.S4,  V3.S4,  V3.S4 // impulse

	VFMUL V0.S4,   V13.S4, V13.S4
	VEOR  V31.B16, V13.B16, V13.B16
	VFMAX V4.S4,   V13.S4, V13.S4
	VFMAX V4.S4,   V3.S4,  V6.S4
	VFMIN V6.S4,   V13.S4, V13.S4 // approachImpulse

	VFADD V13.S4, V12.S4, V12.S4
	LD4(R8,  384, V7); VFMUL V7.S4, V12.S4, V12.S4
	LD4(R21, 192, V8); VFSUB V8.S4, V12.S4, V12.S4 // allowance

	VFMAX V4.S4,  V12.S4, V12.S4
	VFADD V13.S4, V12.S4, V12.S4 // maxImpulse
	VFMIN V12.S4, V3.S4,  V9.S4
	BLEND4(V3, V9, V15, V16, V11) // V16 = clamped impulse

	VFADD V16.S4, V2.S4, V2.S4; ST4(V2, R21, 112)
	VFSUB V13.S4, V16.S4, V11.S4; VFADD V11.S4, V8.S4, V8.S4; ST4(V8, R21, 192)
	LD4(R21, 128, V9); VFADD V16.S4, V9.S4, V9.S4; ST4(V9, R21, 128)

	LD4(R9, 0,  V0); VFMUL V16.S4, V0.S4, V0.S4; ST4(V0, R20, 560)
	LD4(R9, 16, V1); VFMUL V16.S4, V1.S4, V1.S4; ST4(V1, R20, 576)
	LD4(R9, 32, V2); VFMUL V16.S4, V2.S4, V2.S4; ST4(V2, R20, 592)

	CROSS4_MM(R21, 0, R20, 560, R20, 608); SYM3_SUB_MM4(R20, 48, R8, 64, R20, 608)
	LD4(R8, 32, V12); MULSUB_SV4_M(R20, 0, V12, R20, 560)

	CROSS4_MM(R21, 48, R20, 560, R20, 608); SYM3_ADD_MM4(R20, 256, R8, 160, R20, 608)
	LD4(R8, 48, V12); MULADD_SV4_M(R20, 208, V12, R20, 560)

	ADD  $208, R21
	SUB  $1, R22
	CBNZ R22, rest4_pt_loop

rest4_man_done:
	ADD  $1296, R9
	SUB  $1, R10
	CBNZ R10, rest4_man_loop

rest4_scatter:
	SCATTER_BODIES_W4(0,  0,   rest4_sa0, rest4_sa1, rest4_sa2, rest4_sa3)
	SCATTER_BODIES_W4(16, 208, rest4_sb0, rest4_sb1, rest4_sb2, rest4_sb3)
rest4_ret:
	RET
