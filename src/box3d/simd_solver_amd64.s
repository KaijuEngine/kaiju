// SPDX-FileCopyrightText: 2026 Erin Catto
// SPDX-License-Identifier: MIT
//
// SSE2 (4-wide) and AVX2 (8-wide) contact solver kernels for amd64:
//   - b3WarmStartConstraintW4Asm / W8Asm
//   - b3PushConstraintW4Asm / W8Asm
//   - b3SolveConstraintW4Asm / W8Asm
//   - b3ApplyRestitutionConstraintW4Asm / W8Asm
//
// Strictly non-FMA (VMULPS + VADDPS) for bit-exact W4 == W8 determinism.
// All AVX2 kernels execute VZEROUPPER before RET.

//go:build amd64

#include "textflag.h"

DATA ·b3Eps4(SB)/4, $0x34000000
DATA ·b3Eps4+4(SB)/4, $0x34000000
DATA ·b3Eps4+8(SB)/4, $0x34000000
DATA ·b3Eps4+12(SB)/4, $0x34000000
GLOBL ·b3Eps4(SB), RODATA|NOPTR, $16

DATA ·b3Eps8(SB)/4, $0x34000000
DATA ·b3Eps8+4(SB)/4, $0x34000000
DATA ·b3Eps8+8(SB)/4, $0x34000000
DATA ·b3Eps8+12(SB)/4, $0x34000000
DATA ·b3Eps8+16(SB)/4, $0x34000000
DATA ·b3Eps8+20(SB)/4, $0x34000000
DATA ·b3Eps8+24(SB)/4, $0x34000000
DATA ·b3Eps8+28(SB)/4, $0x34000000
GLOBL ·b3Eps8(SB), RODATA|NOPTR, $32

// ===========================================================================
// SSE2 W4 Helper Macros
// ===========================================================================

#define TRANSPOSE4_INPLACE() \
	MOVAPS   X0, X4 \
	UNPCKLPS X2, X4 \
	MOVAPS   X1, X5 \
	UNPCKLPS X3, X5 \
	MOVAPS   X0, X6 \
	UNPCKHPS X2, X6 \
	MOVAPS   X1, X7 \
	UNPCKHPS X3, X7 \
	MOVAPS   X4, X0 \
	UNPCKLPS X5, X0 \
	MOVAPS   X4, X1 \
	UNPCKHPS X5, X1 \
	MOVAPS   X6, X2 \
	UNPCKLPS X7, X2 \
	MOVAPS   X6, X3 \
	UNPCKHPS X7, X3

#define GATHER_BODIES_W4(idxPtrReg, statesReg, bDstReg) \
	LEAQ  ·b3IdentityBodyState(SB), R11 \
	MOVQ  R11, R12 \
	MOVLQSX 0(idxPtrReg), AX \
	TESTQ AX, AX \
	JE    4(PC) \
	DECQ  AX \
	SHLQ  $6, AX \
	LEAQ  (statesReg)(AX*1), R12 \
	\
	MOVQ  R11, R13 \
	MOVLQSX 4(idxPtrReg), AX \
	TESTQ AX, AX \
	JE    4(PC) \
	DECQ  AX \
	SHLQ  $6, AX \
	LEAQ  (statesReg)(AX*1), R13 \
	\
	MOVQ  R11, R14 \
	MOVLQSX 8(idxPtrReg), AX \
	TESTQ AX, AX \
	JE    4(PC) \
	DECQ  AX \
	SHLQ  $6, AX \
	LEAQ  (statesReg)(AX*1), R14 \
	\
	MOVQ  R11, R15 \
	MOVLQSX 12(idxPtrReg), AX \
	TESTQ AX, AX \
	JE    4(PC) \
	DECQ  AX \
	SHLQ  $6, AX \
	LEAQ  (statesReg)(AX*1), R15 \
	\
	MOVUPS 0(R12), X0 \
	MOVUPS 0(R13), X1 \
	MOVUPS 0(R14), X2 \
	MOVUPS 0(R15), X3 \
	TRANSPOSE4_INPLACE() \
	MOVUPS X0, 0(bDstReg) \
	MOVUPS X1, 16(bDstReg) \
	MOVUPS X2, 32(bDstReg) \
	\
	MOVUPS 16(R12), X0 \
	MOVUPS 16(R13), X1 \
	MOVUPS 16(R14), X2 \
	MOVUPS 16(R15), X3 \
	TRANSPOSE4_INPLACE() \
	MOVUPS X0, 48(bDstReg) \
	MOVUPS X1, 64(bDstReg) \
	MOVUPS X2, 80(bDstReg) \
	\
	MOVUPS 32(R12), X0 \
	MOVUPS 32(R13), X1 \
	MOVUPS 32(R14), X2 \
	MOVUPS 32(R15), X3 \
	TRANSPOSE4_INPLACE() \
	MOVUPS X0, 96(bDstReg) \
	MOVUPS X1, 112(bDstReg) \
	MOVUPS X2, 128(bDstReg) \
	\
	MOVUPS 48(R12), X0 \
	MOVUPS 48(R13), X1 \
	MOVUPS 48(R14), X2 \
	MOVUPS 48(R15), X3 \
	TRANSPOSE4_INPLACE() \
	MOVUPS X0, 144(bDstReg) \
	MOVUPS X1, 160(bDstReg) \
	MOVUPS X2, 176(bDstReg) \
	MOVUPS X3, 192(bDstReg)

#define SCATTER_LANE_W4(idxOff, idxPtrReg, statesReg, Xv, Xw, skipLbl) \
	MOVLQSX idxOff(idxPtrReg), AX \
	TESTQ AX, AX \
	JE    skipLbl \
	DECQ  AX \
	SHLQ  $6, AX \
	LEAQ  (statesReg)(AX*1), R11 \
	MOVL  44(R11), BX \
	TESTL $0x80, BX \
	JE    skipLbl \
	MOVUPS Xv, 0(R11) \
	MOVUPS Xw, 16(R11) \
skipLbl:

#define SCATTER_BODIES_W4(idxPtrReg, statesReg, bSrcReg, l0, l1, l2, l3) \
	MOVUPS 0(bSrcReg), X0 \
	MOVUPS 16(bSrcReg), X1 \
	MOVUPS 32(bSrcReg), X2 \
	XORPS  X3, X3 \
	TRANSPOSE4_INPLACE() \
	MOVAPS X0, X8 \
	MOVAPS X1, X9 \
	MOVAPS X2, X10 \
	MOVAPS X3, X11 \
	\
	MOVUPS 48(bSrcReg), X0 \
	MOVUPS 64(bSrcReg), X1 \
	MOVUPS 80(bSrcReg), X2 \
	XORPS  X3, X3 \
	TRANSPOSE4_INPLACE() \
	\
	SCATTER_LANE_W4(0, idxPtrReg, statesReg, X8, X0, l0) \
	SCATTER_LANE_W4(4, idxPtrReg, statesReg, X9, X1, l1) \
	SCATTER_LANE_W4(8, idxPtrReg, statesReg, X10, X2, l2) \
	SCATTER_LANE_W4(12, idxPtrReg, statesReg, X11, X3, l3)

#define DOT4_MM(aBase, aOff, bBase, bOff, dst, t1, t2) \
	MOVUPS (aOff+0)(aBase), dst \
	MOVUPS (bOff+0)(bBase), t1 \
	MULPS  t1, dst \
	MOVUPS (aOff+16)(aBase), t1 \
	MOVUPS (bOff+16)(bBase), t2 \
	MULPS  t2, t1 \
	ADDPS  t1, dst \
	MOVUPS (aOff+32)(aBase), t1 \
	MOVUPS (bOff+32)(bBase), t2 \
	MULPS  t2, t1 \
	ADDPS  t1, dst

#define CROSS4_MM(aBase, aOff, bBase, bOff, dBase, dOff) \
	MOVUPS (aOff+16)(aBase), X0 \
	MOVUPS (bOff+32)(bBase), X1 \
	MULPS  X1, X0 \
	MOVUPS (aOff+32)(aBase), X2 \
	MOVUPS (bOff+16)(bBase), X3 \
	MULPS  X3, X2 \
	SUBPS  X2, X0 \
	\
	MOVUPS (aOff+32)(aBase), X4 \
	MOVUPS (bOff+0)(bBase), X5 \
	MULPS  X5, X4 \
	MOVUPS (aOff+0)(aBase), X6 \
	MOVUPS (bOff+32)(bBase), X7 \
	MULPS  X7, X6 \
	SUBPS  X6, X4 \
	\
	MOVUPS (aOff+0)(aBase), X1 \
	MOVUPS (bOff+16)(bBase), X2 \
	MULPS  X2, X1 \
	MOVUPS (aOff+16)(aBase), X3 \
	MOVUPS (bOff+0)(bBase), X5 \
	MULPS  X5, X3 \
	SUBPS  X3, X1 \
	\
	MOVUPS X0, (dOff+0)(dBase) \
	MOVUPS X4, (dOff+16)(dBase) \
	MOVUPS X1, (dOff+32)(dBase)

#define SYM3_SUB_MM4(outBase, outOff, mBase, mOff, vBase, vOff) \
	MOVUPS (vOff+0)(vBase), X9 \
	MOVUPS (vOff+16)(vBase), X10 \
	MOVUPS (vOff+32)(vBase), X11 \
	\
	MOVUPS (mOff+0)(mBase), X0;  MULPS X9, X0 \
	MOVUPS (mOff+16)(mBase), X1; MULPS X10, X1 \
	MOVUPS (mOff+32)(mBase), X2; MULPS X11, X2 \
	ADDPS  X2, X1 \
	ADDPS  X1, X0 \
	MOVUPS (outOff+0)(outBase), X3 \
	SUBPS  X0, X3 \
	MOVUPS X3, (outOff+0)(outBase) \
	\
	MOVUPS (mOff+16)(mBase), X0; MULPS X9, X0 \
	MOVUPS (mOff+48)(mBase), X1; MULPS X10, X1 \
	MOVUPS (mOff+64)(mBase), X2; MULPS X11, X2 \
	ADDPS  X2, X1 \
	ADDPS  X1, X0 \
	MOVUPS (outOff+16)(outBase), X3 \
	SUBPS  X0, X3 \
	MOVUPS X3, (outOff+16)(outBase) \
	\
	MOVUPS (mOff+32)(mBase), X0; MULPS X9, X0 \
	MOVUPS (mOff+64)(mBase), X1; MULPS X10, X1 \
	MOVUPS (mOff+80)(mBase), X2; MULPS X11, X2 \
	ADDPS  X2, X1 \
	ADDPS  X1, X0 \
	MOVUPS (outOff+32)(outBase), X3 \
	SUBPS  X0, X3 \
	MOVUPS X3, (outOff+32)(outBase)

#define SYM3_ADD_MM4(outBase, outOff, mBase, mOff, vBase, vOff) \
	MOVUPS (vOff+0)(vBase), X9 \
	MOVUPS (vOff+16)(vBase), X10 \
	MOVUPS (vOff+32)(vBase), X11 \
	\
	MOVUPS (mOff+0)(mBase), X0;  MULPS X9, X0 \
	MOVUPS (mOff+16)(mBase), X1; MULPS X10, X1 \
	MOVUPS (mOff+32)(mBase), X2; MULPS X11, X2 \
	ADDPS  X2, X1 \
	ADDPS  X1, X0 \
	MOVUPS (outOff+0)(outBase), X3 \
	ADDPS  X0, X3 \
	MOVUPS X3, (outOff+0)(outBase) \
	\
	MOVUPS (mOff+16)(mBase), X0; MULPS X9, X0 \
	MOVUPS (mOff+48)(mBase), X1; MULPS X10, X1 \
	MOVUPS (mOff+64)(mBase), X2; MULPS X11, X2 \
	ADDPS  X2, X1 \
	ADDPS  X1, X0 \
	MOVUPS (outOff+16)(outBase), X3 \
	ADDPS  X0, X3 \
	MOVUPS X3, (outOff+16)(outBase) \
	\
	MOVUPS (mOff+32)(mBase), X0; MULPS X9, X0 \
	MOVUPS (mOff+64)(mBase), X1; MULPS X10, X1 \
	MOVUPS (mOff+80)(mBase), X2; MULPS X11, X2 \
	ADDPS  X2, X1 \
	ADDPS  X1, X0 \
	MOVUPS (outOff+32)(outBase), X3 \
	ADDPS  X0, X3 \
	MOVUPS X3, (outOff+32)(outBase)

#define SYM3_MUL_MM4(outBase, outOff, mBase, mOff, vBase, vOff) \
	MOVUPS (vOff+0)(vBase), X9 \
	MOVUPS (vOff+16)(vBase), X10 \
	MOVUPS (vOff+32)(vBase), X11 \
	\
	MOVUPS (mOff+0)(mBase), X0;  MULPS X9, X0 \
	MOVUPS (mOff+16)(mBase), X1; MULPS X10, X1 \
	MOVUPS (mOff+32)(mBase), X2; MULPS X11, X2 \
	ADDPS  X2, X1 \
	ADDPS  X1, X0 \
	MOVUPS X0, (outOff+0)(outBase) \
	\
	MOVUPS (mOff+16)(mBase), X0; MULPS X9, X0 \
	MOVUPS (mOff+48)(mBase), X1; MULPS X10, X1 \
	MOVUPS (mOff+64)(mBase), X2; MULPS X11, X2 \
	ADDPS  X2, X1 \
	ADDPS  X1, X0 \
	MOVUPS X0, (outOff+16)(outBase) \
	\
	MOVUPS (mOff+32)(mBase), X0; MULPS X9, X0 \
	MOVUPS (mOff+64)(mBase), X1; MULPS X10, X1 \
	MOVUPS (mOff+80)(mBase), X2; MULPS X11, X2 \
	ADDPS  X2, X1 \
	ADDPS  X1, X0 \
	MOVUPS X0, (outOff+32)(outBase)

#define MULADD_SV4_M(outBase, outOff, Xs, vBase, vOff) \
	MOVUPS (vOff+0)(vBase), X0;  MULPS Xs, X0; MOVUPS (outOff+0)(outBase), X1;  ADDPS X0, X1; MOVUPS X1, (outOff+0)(outBase) \
	MOVUPS (vOff+16)(vBase), X0; MULPS Xs, X0; MOVUPS (outOff+16)(outBase), X1; ADDPS X0, X1; MOVUPS X1, (outOff+16)(outBase) \
	MOVUPS (vOff+32)(vBase), X0; MULPS Xs, X0; MOVUPS (outOff+32)(outBase), X1; ADDPS X0, X1; MOVUPS X1, (outOff+32)(outBase)

#define MULSUB_SV4_M(outBase, outOff, Xs, vBase, vOff) \
	MOVUPS (vOff+0)(vBase), X0;  MULPS Xs, X0; MOVUPS (outOff+0)(outBase), X1;  SUBPS X0, X1; MOVUPS X1, (outOff+0)(outBase) \
	MOVUPS (vOff+16)(vBase), X0; MULPS Xs, X0; MOVUPS (outOff+16)(outBase), X1; SUBPS X0, X1; MOVUPS X1, (outOff+16)(outBase) \
	MOVUPS (vOff+32)(vBase), X0; MULPS Xs, X0; MOVUPS (outOff+32)(outBase), X1; SUBPS X0, X1; MOVUPS X1, (outOff+32)(outBase)

#define INVROT4_MM(qBase, qOff, aBase, aOff, oBase, oOff, sc, tmpOff) \
	CROSS4_MM(qBase, qOff, aBase, aOff, sc, tmpOff) \
	MOVUPS (tmpOff+0)(sc), X0;  ADDPS X0, X0; MOVUPS X0, (tmpOff+0)(sc) \
	MOVUPS (tmpOff+16)(sc), X1; ADDPS X1, X1; MOVUPS X1, (tmpOff+16)(sc) \
	MOVUPS (tmpOff+32)(sc), X2; ADDPS X2, X2; MOVUPS X2, (tmpOff+32)(sc) \
	CROSS4_MM(qBase, qOff, sc, tmpOff, sc, tmpOff+48) \
	MOVUPS (qOff+48)(qBase), X8 \
	MOVUPS (aOff+0)(aBase), X0;  MOVUPS (tmpOff+0)(sc), X3;  MULPS X8, X3; SUBPS X3, X0; MOVUPS (tmpOff+48)(sc), X4; ADDPS X4, X0; MOVUPS X0, (oOff+0)(oBase) \
	MOVUPS (aOff+16)(aBase), X0; MOVUPS (tmpOff+16)(sc), X3; MULPS X8, X3; SUBPS X3, X0; MOVUPS (tmpOff+64)(sc), X4; ADDPS X4, X0; MOVUPS X0, (oOff+16)(oBase) \
	MOVUPS (aOff+32)(aBase), X0; MOVUPS (tmpOff+32)(sc), X3; MULPS X8, X3; SUBPS X3, X0; MOVUPS (tmpOff+80)(sc), X4; ADDPS X4, X0; MOVUPS X0, (oOff+32)(oBase)

#define BLEND4(Xa, Xb, Xmask, Xdst, Xtmp) \
	MOVAPS Xmask, Xdst \
	ANDPS  Xb, Xdst \
	MOVAPS Xmask, Xtmp \
	ANDNPS Xa, Xtmp \
	ORPS   Xtmp, Xdst

// ===========================================================================
// AVX2 W8 Helper Macros
// ===========================================================================

#define TRANSPOSE8_INPLACE() \
	VUNPCKLPS Y1, Y0, Y8 \
	VUNPCKHPS Y1, Y0, Y9 \
	VUNPCKLPS Y3, Y2, Y10 \
	VUNPCKHPS Y3, Y2, Y11 \
	VUNPCKLPS Y5, Y4, Y12 \
	VUNPCKHPS Y5, Y4, Y13 \
	VUNPCKLPS Y7, Y6, Y14 \
	VUNPCKHPS Y7, Y6, Y15 \
	\
	VSHUFPS $0x44, Y10, Y8, Y0 \
	VSHUFPS $0xEE, Y10, Y8, Y1 \
	VSHUFPS $0x44, Y11, Y9, Y2 \
	VSHUFPS $0xEE, Y11, Y9, Y3 \
	VSHUFPS $0x44, Y14, Y12, Y4 \
	VSHUFPS $0xEE, Y14, Y12, Y5 \
	VSHUFPS $0x44, Y15, Y13, Y6 \
	VSHUFPS $0xEE, Y15, Y13, Y7 \
	\
	VPERM2F128 $0x20, Y4, Y0, Y8 \
	VPERM2F128 $0x20, Y5, Y1, Y9 \
	VPERM2F128 $0x20, Y6, Y2, Y10 \
	VPERM2F128 $0x20, Y7, Y3, Y11 \
	VPERM2F128 $0x31, Y4, Y0, Y12 \
	VPERM2F128 $0x31, Y5, Y1, Y13 \
	VPERM2F128 $0x31, Y6, Y2, Y14 \
	VPERM2F128 $0x31, Y7, Y3, Y15 \
	VMOVAPS Y8, Y0 \
	VMOVAPS Y9, Y1 \
	VMOVAPS Y10, Y2 \
	VMOVAPS Y11, Y3 \
	VMOVAPS Y12, Y4 \
	VMOVAPS Y13, Y5 \
	VMOVAPS Y14, Y6 \
	VMOVAPS Y15, Y7

#define LOAD_PTR8(off, idxPtrReg, statesReg, idReg, dstReg) \
	MOVQ    idReg, dstReg \
	MOVLQSX off(idxPtrReg), AX \
	TESTQ   AX, AX \
	JE      4(PC) \
	DECQ    AX \
	SHLQ    $6, AX \
	LEAQ    (statesReg)(AX*1), dstReg

#define GATHER_BODIES_W8(idxPtrReg, statesReg, bDstReg) \
	LEAQ ·b3IdentityBodyState(SB), R11 \
	LOAD_PTR8(0, idxPtrReg, statesReg, R11, R12);  MOVQ R12, 0(SP) \
	LOAD_PTR8(4, idxPtrReg, statesReg, R11, R12);  MOVQ R12, 8(SP) \
	LOAD_PTR8(8, idxPtrReg, statesReg, R11, R12);  MOVQ R12, 16(SP) \
	LOAD_PTR8(12, idxPtrReg, statesReg, R11, R12); MOVQ R12, 24(SP) \
	LOAD_PTR8(16, idxPtrReg, statesReg, R11, R12); MOVQ R12, 32(SP) \
	LOAD_PTR8(20, idxPtrReg, statesReg, R11, R12); MOVQ R12, 40(SP) \
	LOAD_PTR8(24, idxPtrReg, statesReg, R11, R12); MOVQ R12, 48(SP) \
	LOAD_PTR8(28, idxPtrReg, statesReg, R11, R12); MOVQ R12, 56(SP) \
	\
	MOVQ 0(SP), AX;  VMOVUPS 0(AX), Y0 \
	MOVQ 8(SP), AX;  VMOVUPS 0(AX), Y1 \
	MOVQ 16(SP), AX; VMOVUPS 0(AX), Y2 \
	MOVQ 24(SP), AX; VMOVUPS 0(AX), Y3 \
	MOVQ 32(SP), AX; VMOVUPS 0(AX), Y4 \
	MOVQ 40(SP), AX; VMOVUPS 0(AX), Y5 \
	MOVQ 48(SP), AX; VMOVUPS 0(AX), Y6 \
	MOVQ 56(SP), AX; VMOVUPS 0(AX), Y7 \
	TRANSPOSE8_INPLACE() \
	VMOVUPS Y0, 0(bDstReg) \
	VMOVUPS Y1, 32(bDstReg) \
	VMOVUPS Y2, 64(bDstReg) \
	VMOVUPS Y4, 96(bDstReg) \
	VMOVUPS Y5, 128(bDstReg) \
	VMOVUPS Y6, 160(bDstReg) \
	\
	MOVQ 0(SP), AX;  VMOVUPS 32(AX), Y0 \
	MOVQ 8(SP), AX;  VMOVUPS 32(AX), Y1 \
	MOVQ 16(SP), AX; VMOVUPS 32(AX), Y2 \
	MOVQ 24(SP), AX; VMOVUPS 32(AX), Y3 \
	MOVQ 32(SP), AX; VMOVUPS 32(AX), Y4 \
	MOVQ 40(SP), AX; VMOVUPS 32(AX), Y5 \
	MOVQ 48(SP), AX; VMOVUPS 32(AX), Y6 \
	MOVQ 56(SP), AX; VMOVUPS 32(AX), Y7 \
	TRANSPOSE8_INPLACE() \
	VMOVUPS Y0, 192(bDstReg) \
	VMOVUPS Y1, 224(bDstReg) \
	VMOVUPS Y2, 256(bDstReg) \
	VMOVUPS Y4, 288(bDstReg) \
	VMOVUPS Y5, 320(bDstReg) \
	VMOVUPS Y6, 352(bDstReg) \
	VMOVUPS Y7, 384(bDstReg)

#define SCATTER_LANE_W8(idxOff, idxPtrReg, statesReg, Yrow, skipLbl) \
	MOVLQSX idxOff(idxPtrReg), AX \
	TESTQ AX, AX \
	JE    skipLbl \
	DECQ  AX \
	SHLQ  $6, AX \
	LEAQ  (statesReg)(AX*1), R11 \
	MOVL  44(R11), BX \
	TESTL $0x80, BX \
	JE    skipLbl \
	VMOVUPS Yrow, 0(R11) \
skipLbl:

#define SCATTER_BODIES_W8(idxPtrReg, statesReg, bSrcReg, l0, l1, l2, l3, l4, l5, l6, l7) \
	VMOVUPS 0(bSrcReg), Y0 \
	VMOVUPS 32(bSrcReg), Y1 \
	VMOVUPS 64(bSrcReg), Y2 \
	VXORPS  Y3, Y3, Y3 \
	VMOVUPS 96(bSrcReg), Y4 \
	VMOVUPS 128(bSrcReg), Y5 \
	VMOVUPS 160(bSrcReg), Y6 \
	VXORPS  Y7, Y7, Y7 \
	TRANSPOSE8_INPLACE() \
	SCATTER_LANE_W8(0, idxPtrReg, statesReg, Y0, l0) \
	SCATTER_LANE_W8(4, idxPtrReg, statesReg, Y1, l1) \
	SCATTER_LANE_W8(8, idxPtrReg, statesReg, Y2, l2) \
	SCATTER_LANE_W8(12, idxPtrReg, statesReg, Y3, l3) \
	SCATTER_LANE_W8(16, idxPtrReg, statesReg, Y4, l4) \
	SCATTER_LANE_W8(20, idxPtrReg, statesReg, Y5, l5) \
	SCATTER_LANE_W8(24, idxPtrReg, statesReg, Y6, l6) \
	SCATTER_LANE_W8(28, idxPtrReg, statesReg, Y7, l7)

#define DOT8_MM(aBase, aOff, bBase, bOff, dst, t1) \
	VMOVUPS (aOff+0)(aBase), dst \
	VMULPS  (bOff+0)(bBase), dst, dst \
	VMOVUPS (aOff+32)(aBase), t1 \
	VMULPS  (bOff+32)(bBase), t1, t1 \
	VADDPS  t1, dst, dst \
	VMOVUPS (aOff+64)(aBase), t1 \
	VMULPS  (bOff+64)(bBase), t1, t1 \
	VADDPS  t1, dst, dst

#define CROSS8_MM(aBase, aOff, bBase, bOff, dBase, dOff) \
	VMOVUPS (aOff+32)(aBase), Y0 \
	VMULPS  (bOff+64)(bBase), Y0, Y0 \
	VMOVUPS (aOff+64)(aBase), Y1 \
	VMULPS  (bOff+32)(bBase), Y1, Y1 \
	VSUBPS  Y1, Y0, Y0 \
	\
	VMOVUPS (aOff+64)(aBase), Y2 \
	VMULPS  (bOff+0)(bBase), Y2, Y2 \
	VMOVUPS (aOff+0)(aBase), Y3 \
	VMULPS  (bOff+64)(bBase), Y3, Y3 \
	VSUBPS  Y3, Y2, Y2 \
	\
	VMOVUPS (aOff+0)(aBase), Y4 \
	VMULPS  (bOff+32)(bBase), Y4, Y4 \
	VMOVUPS (aOff+32)(aBase), Y5 \
	VMULPS  (bOff+0)(bBase), Y5, Y5 \
	VSUBPS  Y5, Y4, Y4 \
	\
	VMOVUPS Y0, (dOff+0)(dBase) \
	VMOVUPS Y2, (dOff+32)(dBase) \
	VMOVUPS Y4, (dOff+64)(dBase)

#define SYM3_SUB_MM8(outBase, outOff, mBase, mOff, vBase, vOff) \
	VMOVUPS (vOff+0)(vBase), Y9 \
	VMOVUPS (vOff+32)(vBase), Y10 \
	VMOVUPS (vOff+64)(vBase), Y11 \
	\
	VMULPS (mOff+0)(mBase), Y9, Y0 \
	VMULPS (mOff+32)(mBase), Y10, Y1 \
	VMULPS (mOff+64)(mBase), Y11, Y2 \
	VADDPS Y2, Y1, Y1 \
	VADDPS Y1, Y0, Y0 \
	VMOVUPS (outOff+0)(outBase), Y3 \
	VSUBPS Y0, Y3, Y3 \
	VMOVUPS Y3, (outOff+0)(outBase) \
	\
	VMULPS (mOff+32)(mBase), Y9, Y0 \
	VMULPS (mOff+96)(mBase), Y10, Y1 \
	VMULPS (mOff+128)(mBase), Y11, Y2 \
	VADDPS Y2, Y1, Y1 \
	VADDPS Y1, Y0, Y0 \
	VMOVUPS (outOff+32)(outBase), Y3 \
	VSUBPS Y0, Y3, Y3 \
	VMOVUPS Y3, (outOff+32)(outBase) \
	\
	VMULPS (mOff+64)(mBase), Y9, Y0 \
	VMULPS (mOff+128)(mBase), Y10, Y1 \
	VMULPS (mOff+160)(mBase), Y11, Y2 \
	VADDPS Y2, Y1, Y1 \
	VADDPS Y1, Y0, Y0 \
	VMOVUPS (outOff+64)(outBase), Y3 \
	VSUBPS Y0, Y3, Y3 \
	VMOVUPS Y3, (outOff+64)(outBase)

#define SYM3_ADD_MM8(outBase, outOff, mBase, mOff, vBase, vOff) \
	VMOVUPS (vOff+0)(vBase), Y9 \
	VMOVUPS (vOff+32)(vBase), Y10 \
	VMOVUPS (vOff+64)(vBase), Y11 \
	\
	VMULPS (mOff+0)(mBase), Y9, Y0 \
	VMULPS (mOff+32)(mBase), Y10, Y1 \
	VMULPS (mOff+64)(mBase), Y11, Y2 \
	VADDPS Y2, Y1, Y1 \
	VADDPS Y1, Y0, Y0 \
	VADDPS (outOff+0)(outBase), Y0, Y3 \
	VMOVUPS Y3, (outOff+0)(outBase) \
	\
	VMULPS (mOff+32)(mBase), Y9, Y0 \
	VMULPS (mOff+96)(mBase), Y10, Y1 \
	VMULPS (mOff+128)(mBase), Y11, Y2 \
	VADDPS Y2, Y1, Y1 \
	VADDPS Y1, Y0, Y0 \
	VADDPS (outOff+32)(outBase), Y0, Y3 \
	VMOVUPS Y3, (outOff+32)(outBase) \
	\
	VMULPS (mOff+64)(mBase), Y9, Y0 \
	VMULPS (mOff+128)(mBase), Y10, Y1 \
	VMULPS (mOff+160)(mBase), Y11, Y2 \
	VADDPS Y2, Y1, Y1 \
	VADDPS Y1, Y0, Y0 \
	VADDPS (outOff+64)(outBase), Y0, Y3 \
	VMOVUPS Y3, (outOff+64)(outBase)

#define SYM3_MUL_MM8(outBase, outOff, mBase, mOff, vBase, vOff) \
	VMOVUPS (vOff+0)(vBase), Y9 \
	VMOVUPS (vOff+32)(vBase), Y10 \
	VMOVUPS (vOff+64)(vBase), Y11 \
	\
	VMULPS (mOff+0)(mBase), Y9, Y0 \
	VMULPS (mOff+32)(mBase), Y10, Y1 \
	VMULPS (mOff+64)(mBase), Y11, Y2 \
	VADDPS Y2, Y1, Y1 \
	VADDPS Y1, Y0, Y0 \
	VMOVUPS Y0, (outOff+0)(outBase) \
	\
	VMULPS (mOff+32)(mBase), Y9, Y0 \
	VMULPS (mOff+96)(mBase), Y10, Y1 \
	VMULPS (mOff+128)(mBase), Y11, Y2 \
	VADDPS Y2, Y1, Y1 \
	VADDPS Y1, Y0, Y0 \
	VMOVUPS Y0, (outOff+32)(outBase) \
	\
	VMULPS (mOff+64)(mBase), Y9, Y0 \
	VMULPS (mOff+128)(mBase), Y10, Y1 \
	VMULPS (mOff+160)(mBase), Y11, Y2 \
	VADDPS Y2, Y1, Y1 \
	VADDPS Y1, Y0, Y0 \
	VMOVUPS Y0, (outOff+64)(outBase)

#define MULADD_SV8_M(outBase, outOff, Ys, vBase, vOff) \
	VMULPS (vOff+0)(vBase), Ys, Y0;  VADDPS (outOff+0)(outBase), Y0, Y0;  VMOVUPS Y0, (outOff+0)(outBase) \
	VMULPS (vOff+32)(vBase), Ys, Y0; VADDPS (outOff+32)(outBase), Y0, Y0; VMOVUPS Y0, (outOff+32)(outBase) \
	VMULPS (vOff+64)(vBase), Ys, Y0; VADDPS (outOff+64)(outBase), Y0, Y0; VMOVUPS Y0, (outOff+64)(outBase)

#define MULSUB_SV8_M(outBase, outOff, Ys, vBase, vOff) \
	VMULPS (vOff+0)(vBase), Ys, Y0;  VMOVUPS (outOff+0)(outBase), Y1;  VSUBPS Y0, Y1, Y1; VMOVUPS Y1, (outOff+0)(outBase) \
	VMULPS (vOff+32)(vBase), Ys, Y0; VMOVUPS (outOff+32)(outBase), Y1; VSUBPS Y0, Y1, Y1; VMOVUPS Y1, (outOff+32)(outBase) \
	VMULPS (vOff+64)(vBase), Ys, Y0; VMOVUPS (outOff+64)(outBase), Y1; VSUBPS Y0, Y1, Y1; VMOVUPS Y1, (outOff+64)(outBase)

#define INVROT8_MM(qBase, qOff, aBase, aOff, oBase, oOff, sc, tmpOff) \
	CROSS8_MM(qBase, qOff, aBase, aOff, sc, tmpOff) \
	VMOVUPS (tmpOff+0)(sc), Y0;  VADDPS Y0, Y0, Y0; VMOVUPS Y0, (tmpOff+0)(sc) \
	VMOVUPS (tmpOff+32)(sc), Y1; VADDPS Y1, Y1, Y1; VMOVUPS Y1, (tmpOff+32)(sc) \
	VMOVUPS (tmpOff+64)(sc), Y2; VADDPS Y2, Y2, Y2; VMOVUPS Y2, (tmpOff+64)(sc) \
	CROSS8_MM(qBase, qOff, sc, tmpOff, sc, tmpOff+96) \
	VMOVUPS (qOff+96)(qBase), Y8 \
	VMULPS (tmpOff+0)(sc), Y8, Y3;  VMOVUPS (aOff+0)(aBase), Y0;  VSUBPS Y3, Y0, Y0; VADDPS (tmpOff+96)(sc), Y0, Y0;  VMOVUPS Y0, (oOff+0)(oBase) \
	VMULPS (tmpOff+32)(sc), Y8, Y3; VMOVUPS (aOff+32)(aBase), Y0; VSUBPS Y3, Y0, Y0; VADDPS (tmpOff+128)(sc), Y0, Y0; VMOVUPS Y0, (oOff+32)(oBase) \
	VMULPS (tmpOff+64)(sc), Y8, Y3; VMOVUPS (aOff+64)(aBase), Y0; VSUBPS Y3, Y0, Y0; VADDPS (tmpOff+160)(sc), Y0, Y0; VMOVUPS Y0, (oOff+64)(oBase)

#define BLEND8(Ya, Yb, Ymask, Ydst, Ytmp) \
	VANDPS  Yb, Ymask, Ydst \
	VANDNPS Ya, Ymask, Ytmp \
	VORPS   Ytmp, Ydst, Ydst

// ===========================================================================
// 1. b3WarmStartConstraintW4Asm (SSE2)
// ===========================================================================

// func b3WarmStartConstraintW4Asm(c *b3ContactConstraintWideW4, manifolds *b3ContactManifoldWideW4, manifoldCount int, states *b3BodyState, sc *b3SolverScratchW4)
TEXT ·b3WarmStartConstraintW4Asm(SB), NOSPLIT, $0-40
	MOVQ c+0(FP), R8
	MOVQ manifolds+8(FP), R9
	MOVQ manifoldCount+16(FP), R10
	MOVQ states+24(FP), SI
	MOVQ sc+32(FP), DI

	XORPS  X0, X0
	MOVUPS X0, 416(DI); MOVUPS X0, 432(DI); MOVUPS X0, 448(DI) // linearImpulse
	MOVUPS X0, 464(DI); MOVUPS X0, 480(DI); MOVUPS X0, 496(DI) // angularImpulseA
	MOVUPS X0, 512(DI); MOVUPS X0, 528(DI); MOVUPS X0, 544(DI) // angularImpulseB

	MOVUPS   368(R8), X1
	CMPPS    X0, X1, $0
	MOVMSKPS X1, AX
	XORQ     R15, R15
	CMPL     AX, $0xF
	SETNE    R15
	MOVL     R15, 880(DI)       // t[29] = anyRolling

	TESTQ R10, R10
	JLE   ws4_apply

ws4_man_loop:
	XORPS  X0, X0
	MOVUPS X0, 656(DI)                                       // totalNormalImpulse
	MOVUPS X0, 560(DI); MOVUPS X0, 576(DI); MOVUPS X0, 592(DI) // momentA
	MOVUPS X0, 608(DI); MOVUPS X0, 624(DI); MOVUPS X0, 640(DI) // momentB

	MOVLQSX 1280(R9), CX
	TESTQ   CX, CX
	JLE     ws4_man_after_pts
	LEAQ    448(R9), DX

ws4_pt_loop:
	MOVUPS 112(DX), X1
	MOVUPS 656(DI), X2
	ADDPS  X1, X2
	MOVUPS X2, 656(DI)

	MOVUPS 0(DX), X2;  MULPS X1, X2; MOVUPS 560(DI), X3; ADDPS X2, X3; MOVUPS X3, 560(DI)
	MOVUPS 16(DX), X2; MULPS X1, X2; MOVUPS 576(DI), X3; ADDPS X2, X3; MOVUPS X3, 576(DI)
	MOVUPS 32(DX), X2; MULPS X1, X2; MOVUPS 592(DI), X3; ADDPS X2, X3; MOVUPS X3, 592(DI)

	MOVUPS 48(DX), X2; MULPS X1, X2; MOVUPS 608(DI), X3; ADDPS X2, X3; MOVUPS X3, 608(DI)
	MOVUPS 64(DX), X2; MULPS X1, X2; MOVUPS 624(DI), X3; ADDPS X2, X3; MOVUPS X3, 624(DI)
	MOVUPS 80(DX), X2; MULPS X1, X2; MOVUPS 640(DI), X3; ADDPS X2, X3; MOVUPS X3, 640(DI)

	ADDQ $208, DX
	DECQ CX
	JNE  ws4_pt_loop

ws4_man_after_pts:
	// frictionImpulse t[16..18](672..719) = fx*tangent1 + fy*tangent2
	MOVUPS 320(R9), X10
	MOVUPS 336(R9), X11
	MOVUPS 48(R9), X0; MULPS X10, X0; MOVUPS 96(R9), X1;  MULPS X11, X1; ADDPS X1, X0; MOVUPS X0, 672(DI)
	MOVUPS 64(R9), X0; MULPS X10, X0; MOVUPS 112(R9), X1; MULPS X11, X1; ADDPS X1, X0; MOVUPS X0, 688(DI)
	MOVUPS 80(R9), X0; MULPS X10, X0; MOVUPS 128(R9), X1; MULPS X11, X1; ADDPS X1, X0; MOVUPS X0, 704(DI)

	// linearImpulse += frictionImpulse + totalNormalImpulse*normal
	MOVUPS 656(DI), X10
	MOVUPS 0(R9), X0;  MULPS X10, X0; MOVUPS 672(DI), X1; ADDPS X0, X1; MOVUPS 416(DI), X2; ADDPS X1, X2; MOVUPS X2, 416(DI)
	MOVUPS 16(R9), X0; MULPS X10, X0; MOVUPS 688(DI), X1; ADDPS X0, X1; MOVUPS 432(DI), X2; ADDPS X1, X2; MOVUPS X2, 432(DI)
	MOVUPS 32(R9), X0; MULPS X10, X0; MOVUPS 704(DI), X1; ADDPS X0, X1; MOVUPS 448(DI), X2; ADDPS X1, X2; MOVUPS X2, 448(DI)

	// angularA = (momentA x normal + centerA x frictionImpulse) + twistImpulse
	CROSS4_MM(DI, 560, R9, 0, DI, 720)
	CROSS4_MM(R9, 144, DI, 672, DI, 768)
	MOVUPS 256(R9), X10
	MOVUPS 0(R9), X0;  MULPS X10, X0; MOVUPS 720(DI), X1; MOVUPS 768(DI), X2; ADDPS X2, X1; ADDPS X0, X1; MOVUPS X1, 720(DI)
	MOVUPS 16(R9), X0; MULPS X10, X0; MOVUPS 736(DI), X1; MOVUPS 784(DI), X2; ADDPS X2, X1; ADDPS X0, X1; MOVUPS X1, 736(DI)
	MOVUPS 32(R9), X0; MULPS X10, X0; MOVUPS 752(DI), X1; MOVUPS 800(DI), X2; ADDPS X2, X1; ADDPS X0, X1; MOVUPS X1, 752(DI)

	// angularB = (momentB x normal + centerB x frictionImpulse) + twistImpulse
	CROSS4_MM(DI, 608, R9, 0, DI, 816)
	CROSS4_MM(R9, 192, DI, 672, DI, 768)
	MOVUPS 256(R9), X10
	MOVUPS 0(R9), X0;  MULPS X10, X0; MOVUPS 816(DI), X1; MOVUPS 768(DI), X2; ADDPS X2, X1; ADDPS X0, X1; MOVUPS X1, 816(DI)
	MOVUPS 16(R9), X0; MULPS X10, X0; MOVUPS 832(DI), X1; MOVUPS 784(DI), X2; ADDPS X2, X1; ADDPS X0, X1; MOVUPS X1, 832(DI)
	MOVUPS 32(R9), X0; MULPS X10, X0; MOVUPS 848(DI), X1; MOVUPS 800(DI), X2; ADDPS X2, X1; ADDPS X0, X1; MOVUPS X1, 848(DI)

	MOVL  880(DI), AX
	TESTL AX, AX
	JE    ws4_acc_ang
	MOVUPS 352(R9), X0; MOVUPS 720(DI), X1; ADDPS X0, X1; MOVUPS X1, 720(DI); MOVUPS 816(DI), X2; ADDPS X0, X2; MOVUPS X2, 816(DI)
	MOVUPS 368(R9), X0; MOVUPS 736(DI), X1; ADDPS X0, X1; MOVUPS X1, 736(DI); MOVUPS 832(DI), X2; ADDPS X0, X2; MOVUPS X2, 832(DI)
	MOVUPS 384(R9), X0; MOVUPS 752(DI), X1; ADDPS X0, X1; MOVUPS X1, 752(DI); MOVUPS 848(DI), X2; ADDPS X0, X2; MOVUPS X2, 848(DI)

ws4_acc_ang:
	MOVUPS 720(DI), X0; MOVUPS 464(DI), X1; ADDPS X0, X1; MOVUPS X1, 464(DI)
	MOVUPS 736(DI), X0; MOVUPS 480(DI), X1; ADDPS X0, X1; MOVUPS X1, 480(DI)
	MOVUPS 752(DI), X0; MOVUPS 496(DI), X1; ADDPS X0, X1; MOVUPS X1, 496(DI)
	MOVUPS 816(DI), X0; MOVUPS 512(DI), X1; ADDPS X0, X1; MOVUPS X1, 512(DI)
	MOVUPS 832(DI), X0; MOVUPS 528(DI), X1; ADDPS X0, X1; MOVUPS X1, 528(DI)
	MOVUPS 848(DI), X0; MOVUPS 544(DI), X1; ADDPS X0, X1; MOVUPS X1, 544(DI)

	ADDQ $1296, R9
	DECQ R10
	JNE  ws4_man_loop

ws4_apply:
	LEAQ 0(R8), CX
	LEAQ 0(DI), DX
	GATHER_BODIES_W4(CX, SI, DX)
	LEAQ 16(R8), CX
	LEAQ 208(DI), DX
	GATHER_BODIES_W4(CX, SI, DX)

	SYM3_SUB_MM4(DI, 48, R8, 64, DI, 464)  // bA.w -= invIA * angularImpulseA
	MOVUPS 32(R8), X8
	MULSUB_SV4_M(DI, 0, X8, DI, 416)       // bA.v -= invMassA * linearImpulse

	SYM3_ADD_MM4(DI, 256, R8, 160, DI, 512) // bB.w += invIB * angularImpulseB
	MOVUPS 48(R8), X8
	MULADD_SV4_M(DI, 208, X8, DI, 416)      // bB.v += invMassB * linearImpulse

	LEAQ 0(R8), CX
	LEAQ 0(DI), DX
	SCATTER_BODIES_W4(CX, SI, DX, ws4_sa0, ws4_sa1, ws4_sa2, ws4_sa3)
	LEAQ 16(R8), CX
	LEAQ 208(DI), DX
	SCATTER_BODIES_W4(CX, SI, DX, ws4_sb0, ws4_sb1, ws4_sb2, ws4_sb3)
	RET

// ===========================================================================
// 2. b3WarmStartConstraintW8Asm (AVX2)
// ===========================================================================

// func b3WarmStartConstraintW8Asm(c *b3ContactConstraintWideW8, manifolds *b3ContactManifoldWideW8, manifoldCount int, states *b3BodyState, sc *b3SolverScratchW8)
TEXT ·b3WarmStartConstraintW8Asm(SB), NOSPLIT, $64-40
	MOVQ c+0(FP), R8
	MOVQ manifolds+8(FP), R9
	MOVQ manifoldCount+16(FP), R10
	MOVQ states+24(FP), SI
	MOVQ sc+32(FP), DI

	VXORPS  Y0, Y0, Y0
	VMOVUPS Y0, 832(DI);  VMOVUPS Y0, 864(DI);  VMOVUPS Y0, 896(DI)
	VMOVUPS Y0, 928(DI);  VMOVUPS Y0, 960(DI);  VMOVUPS Y0, 992(DI)
	VMOVUPS Y0, 1024(DI); VMOVUPS Y0, 1056(DI); VMOVUPS Y0, 1088(DI)

	VMOVUPS   736(R8), Y1
	VCMPPS    $0, Y0, Y1, Y1
	VMOVMSKPS Y1, AX
	XORQ      R15, R15
	CMPL      AX, $0xFF
	SETNE     R15
	MOVL      R15, 1760(DI)

	TESTQ R10, R10
	JLE   ws8_apply

ws8_man_loop:
	VXORPS  Y0, Y0, Y0
	VMOVUPS Y0, 1312(DI)
	VMOVUPS Y0, 1120(DI); VMOVUPS Y0, 1152(DI); VMOVUPS Y0, 1184(DI)
	VMOVUPS Y0, 1216(DI); VMOVUPS Y0, 1248(DI); VMOVUPS Y0, 1280(DI)

	MOVLQSX 2560(R9), CX
	TESTQ   CX, CX
	JLE     ws8_man_after_pts
	LEAQ    896(R9), DX

ws8_pt_loop:
	VMOVUPS 224(DX), Y1
	VADDPS  1312(DI), Y1, Y2
	VMOVUPS Y2, 1312(DI)

	VMULPS 0(DX), Y1, Y2;  VADDPS 1120(DI), Y2, Y2; VMOVUPS Y2, 1120(DI)
	VMULPS 32(DX), Y1, Y2; VADDPS 1152(DI), Y2, Y2; VMOVUPS Y2, 1152(DI)
	VMULPS 64(DX), Y1, Y2; VADDPS 1184(DI), Y2, Y2; VMOVUPS Y2, 1184(DI)

	VMULPS 96(DX), Y1, Y2;  VADDPS 1216(DI), Y2, Y2; VMOVUPS Y2, 1216(DI)
	VMULPS 128(DX), Y1, Y2; VADDPS 1248(DI), Y2, Y2; VMOVUPS Y2, 1248(DI)
	VMULPS 160(DX), Y1, Y2; VADDPS 1280(DI), Y2, Y2; VMOVUPS Y2, 1280(DI)

	ADDQ $416, DX
	DECQ CX
	JNE  ws8_pt_loop

ws8_man_after_pts:
	VMOVUPS 640(R9), Y10
	VMOVUPS 672(R9), Y11
	VMULPS 96(R9), Y10, Y0;  VMULPS 192(R9), Y11, Y1; VADDPS Y1, Y0, Y0; VMOVUPS Y0, 1344(DI)
	VMULPS 128(R9), Y10, Y0; VMULPS 224(R9), Y11, Y1; VADDPS Y1, Y0, Y0; VMOVUPS Y0, 1376(DI)
	VMULPS 160(R9), Y10, Y0; VMULPS 256(R9), Y11, Y1; VADDPS Y1, Y0, Y0; VMOVUPS Y0, 1408(DI)

	VMOVUPS 1312(DI), Y10
	VMULPS 0(R9), Y10, Y0;  VADDPS 1344(DI), Y0, Y1; VADDPS 832(DI), Y1, Y2; VMOVUPS Y2, 832(DI)
	VMULPS 32(R9), Y10, Y0; VADDPS 1376(DI), Y0, Y1; VADDPS 864(DI), Y1, Y2; VMOVUPS Y2, 864(DI)
	VMULPS 64(R9), Y10, Y0; VADDPS 1408(DI), Y0, Y1; VADDPS 896(DI), Y1, Y2; VMOVUPS Y2, 896(DI)

	CROSS8_MM(DI, 1120, R9, 0, DI, 1440)
	CROSS8_MM(R9, 288, DI, 1344, DI, 1536)
	VMOVUPS 512(R9), Y10
	VMULPS 0(R9), Y10, Y0;  VMOVUPS 1440(DI), Y1; VADDPS 1536(DI), Y1, Y1; VADDPS Y0, Y1, Y1; VMOVUPS Y1, 1440(DI)
	VMULPS 32(R9), Y10, Y0; VMOVUPS 1472(DI), Y1; VADDPS 1568(DI), Y1, Y1; VADDPS Y0, Y1, Y1; VMOVUPS Y1, 1472(DI)
	VMULPS 64(R9), Y10, Y0; VMOVUPS 1504(DI), Y1; VADDPS 1600(DI), Y1, Y1; VADDPS Y0, Y1, Y1; VMOVUPS Y1, 1504(DI)

	CROSS8_MM(DI, 1216, R9, 0, DI, 1632)
	CROSS8_MM(R9, 384, DI, 1344, DI, 1536)
	VMOVUPS 512(R9), Y10
	VMULPS 0(R9), Y10, Y0;  VMOVUPS 1632(DI), Y1; VADDPS 1536(DI), Y1, Y1; VADDPS Y0, Y1, Y1; VMOVUPS Y1, 1632(DI)
	VMULPS 32(R9), Y10, Y0; VMOVUPS 1664(DI), Y1; VADDPS 1568(DI), Y1, Y1; VADDPS Y0, Y1, Y1; VMOVUPS Y1, 1664(DI)
	VMULPS 64(R9), Y10, Y0; VMOVUPS 1696(DI), Y1; VADDPS 1600(DI), Y1, Y1; VADDPS Y0, Y1, Y1; VMOVUPS Y1, 1696(DI)

	MOVL  1760(DI), AX
	TESTL AX, AX
	JE    ws8_acc_ang
	VMOVUPS 704(R9), Y0; VADDPS 1440(DI), Y0, Y1; VMOVUPS Y1, 1440(DI); VADDPS 1632(DI), Y0, Y2; VMOVUPS Y2, 1632(DI)
	VMOVUPS 736(R9), Y0; VADDPS 1472(DI), Y0, Y1; VMOVUPS Y1, 1472(DI); VADDPS 1664(DI), Y0, Y2; VMOVUPS Y2, 1664(DI)
	VMOVUPS 768(R9), Y0; VADDPS 1504(DI), Y0, Y1; VMOVUPS Y1, 1504(DI); VADDPS 1696(DI), Y0, Y2; VMOVUPS Y2, 1696(DI)

ws8_acc_ang:
	VMOVUPS 1440(DI), Y0; VADDPS 928(DI), Y0, Y1;  VMOVUPS Y1, 928(DI)
	VMOVUPS 1472(DI), Y0; VADDPS 960(DI), Y0, Y1;  VMOVUPS Y1, 960(DI)
	VMOVUPS 1504(DI), Y0; VADDPS 992(DI), Y0, Y1;  VMOVUPS Y1, 992(DI)
	VMOVUPS 1632(DI), Y0; VADDPS 1024(DI), Y0, Y1; VMOVUPS Y1, 1024(DI)
	VMOVUPS 1664(DI), Y0; VADDPS 1056(DI), Y0, Y1; VMOVUPS Y1, 1056(DI)
	VMOVUPS 1696(DI), Y0; VADDPS 1088(DI), Y0, Y1; VMOVUPS Y1, 1088(DI)

	ADDQ $2592, R9
	DECQ R10
	JNE  ws8_man_loop

ws8_apply:
	LEAQ 0(R8), CX
	LEAQ 0(DI), DX
	GATHER_BODIES_W8(CX, SI, DX)
	LEAQ 32(R8), CX
	LEAQ 416(DI), DX
	GATHER_BODIES_W8(CX, SI, DX)

	SYM3_SUB_MM8(DI, 96, R8, 128, DI, 928)
	VMOVUPS 64(R8), Y8
	MULSUB_SV8_M(DI, 0, Y8, DI, 832)

	SYM3_ADD_MM8(DI, 512, R8, 320, DI, 1024)
	VMOVUPS 96(R8), Y8
	MULADD_SV8_M(DI, 416, Y8, DI, 832)

	LEAQ 0(R8), CX
	LEAQ 0(DI), DX
	SCATTER_BODIES_W8(CX, SI, DX, ws8_sa0, ws8_sa1, ws8_sa2, ws8_sa3, ws8_sa4, ws8_sa5, ws8_sa6, ws8_sa7)
	LEAQ 32(R8), CX
	LEAQ 416(DI), DX
	SCATTER_BODIES_W8(CX, SI, DX, ws8_sb0, ws8_sb1, ws8_sb2, ws8_sb3, ws8_sb4, ws8_sb5, ws8_sb6, ws8_sb7)
	VZEROUPPER
	RET

// ===========================================================================
// 3. b3PushConstraintW4Asm (SSE2)
// ===========================================================================

// func b3PushConstraintW4Asm(c *b3ContactConstraintWideW4, manifolds *b3ContactManifoldWideW4, manifoldCount int, states *b3BodyState, p *b3PushParams, sc *b3SolverScratchW4)
TEXT ·b3PushConstraintW4Asm(SB), NOSPLIT, $0-48
	MOVQ c+0(FP), R8
	MOVQ manifolds+8(FP), R9
	MOVQ manifoldCount+16(FP), R10
	MOVQ states+24(FP), SI
	MOVQ p+32(FP), AX
	MOVQ sc+40(FP), DI

	// Splat push params and save in sc
	MOVSS 0(AX), X0;  SHUFPS $0x00, X0, X0; MOVUPS X0, 864(DI) // t[28]=invH
	MOVSS 4(AX), X1;  SHUFPS $0x00, X1, X1; MOVUPS X1, 880(DI) // t[29]=contactSpeed
	MOVSS 8(AX), X2;  SHUFPS $0x00, X2, X2
	MOVSS 12(AX), X3; SHUFPS $0x00, X3, X3
	MOVSS 16(AX), X4; SHUFPS $0x00, X4, X4
	MOVSS 20(AX), X5; SHUFPS $0x00, X5, X5
	MOVSS 24(AX), X6; SHUFPS $0x00, X6, X6
	MOVSS 28(AX), X7; SHUFPS $0x00, X7, X7

	// softMask = (indexA == 0) | (indexB == 0)
	PXOR   X8, X8
	MOVOU  0(R8), X9
	PCMPEQL X8, X9
	MOVOU  16(R8), X10
	PCMPEQL X8, X10
	POR    X10, X9              // softMask in X9

	BLEND4(X2, X5, X9, X10, X11); MOVUPS X10, 800(DI) // t[24]=biasRate
	BLEND4(X3, X6, X9, X10, X11); MOVUPS X10, 816(DI) // t[25]=massScale
	BLEND4(X4, X7, X9, X10, X11); MOVUPS X10, 832(DI) // t[26]=impulseScale

	LEAQ 0(R8), CX
	LEAQ 0(DI), DX
	GATHER_BODIES_W4(CX, SI, DX)
	LEAQ 16(R8), CX
	LEAQ 208(DI), DX
	GATHER_BODIES_W4(CX, SI, DX)

	// dp = bB.dp - bA.dp -> t[0..2](416..463)
	MOVUPS 304(DI), X0; MOVUPS 96(DI), X1;  SUBPS X1, X0; MOVUPS X0, 416(DI)
	MOVUPS 320(DI), X0; MOVUPS 112(DI), X1; SUBPS X1, X0; MOVUPS X0, 432(DI)
	MOVUPS 336(DI), X0; MOVUPS 128(DI), X1; SUBPS X1, X0; MOVUPS X0, 448(DI)

	// invMass -> t[27](848)
	MOVUPS 32(R8), X0; MOVUPS 48(R8), X1; ADDPS X1, X0; MOVUPS X0, 848(DI)

	TESTQ R10, R10
	JLE   push4_scatter

push4_man_loop:
	DOT4_MM(R9, 0, DI, 416, X0, X1, X2)
	MOVUPS X0, 752(DI)                                       // t[21] = normalSeparation

	INVROT4_MM(DI, 144, R9, 0, DI, 464, DI, 656)             // normalA -> t[3..5](464..511)
	INVROT4_MM(DI, 352, R9, 0, DI, 512, DI, 656)             // normalB -> t[6..8](512..559)

	// linearNormalVelocity = dot(normal, bB.v - bA.v) -> t[22](768)
	MOVUPS 208(DI), X0; MOVUPS 0(DI), X1;  SUBPS X1, X0; MOVUPS X0, 560(DI)
	MOVUPS 224(DI), X0; MOVUPS 16(DI), X1; SUBPS X1, X0; MOVUPS X0, 576(DI)
	MOVUPS 240(DI), X0; MOVUPS 32(DI), X1; SUBPS X1, X0; MOVUPS X0, 592(DI)
	DOT4_MM(R9, 0, DI, 560, X0, X1, X2)
	MOVUPS X0, 768(DI)

	XORPS  X0, X0
	MOVUPS X0, 784(DI)                                       // t[23] = manifoldImpulse

	MOVLQSX 1280(R9), CX
	TESTQ   CX, CX
	JLE     push4_man_done
	LEAQ    448(R9), DX

push4_pt_loop:
	DOT4_MM(DI, 512, DX, 48, X12, X1, X2)                   // dot(normalB, rB)
	DOT4_MM(DI, 464, DX, 0, X13, X1, X2)                    // dot(normalA, rA)
	SUBPS  X13, X12
	MOVUPS 752(DI), X14                                     // normalSeparation
	ADDPS  X12, X14
	MOVUPS 96(DX), X1                                       // cp.baseSeparations
	ADDPS  X1, X14                                          // s in X14

	// separated = s > 0 <=> 0 < s -> X13
	XORPS  X12, X12
	MOVAPS X12, X13
	CMPPS  X14, X13, $1

	// specBias = s * invH -> X15
	MOVUPS 864(DI), X15
	MULPS  X14, X15

	// overlapBias = max(biasRate * s, contactSpeed)
	MOVUPS 800(DI), X0
	MULPS  X14, X0
	MOVUPS 880(DI), X1
	MAXPS  X1, X0
	BLEND4(X0, X15, X13, X12, X1)                           // X12 = velocityBias

	MOVUPS 816(DI), X0
	MOVUPS ·b3One4(SB), X1
	BLEND4(X0, X1, X13, X14, X2)                            // X14 = pointMassScale

	MOVUPS 832(DI), X0
	XORPS  X1, X1
	BLEND4(X0, X1, X13, X15, X2)                            // X15 = pointImpulseScale

	// Save pointMassScale/pointImpulseScale/velocityBias across CROSS4 & SYM3 in stack? Wait: no stack needed, use X12, X14, X15?
	//Wait CROSS4 uses X0..X7, SYM3 uses X0..X3, X9..X11! Neither touches X12, X13, X14, X15!!
	CROSS4_MM(DX, 0, R9, 0, DI, 560)                        // uA -> t[9..11](560..607)
	CROSS4_MM(DX, 48, R9, 0, DI, 608)                       // uB -> t[12..14](608..655)
	SYM3_MUL_MM4(DI, 656, R8, 64, DI, 560)                  // gA -> t[15..17](656..703)
	SYM3_MUL_MM4(DI, 704, R8, 160, DI, 608)                 // gB -> t[18..20](704..751)

	// vn = linearNormalVelocity + (dot(uB, bB.w) - dot(uA, bA.w))
	DOT4_MM(DI, 608, DI, 256, X0, X1, X2)
	DOT4_MM(DI, 560, DI, 48, X3, X1, X2)
	SUBPS  X3, X0
	MOVUPS 768(DI), X1
	ADDPS  X0, X1                                           // X1 = vn

	// negImpulse = cp.normalMasses * (pointMassScale*vn + velocityBias) + pointImpulseScale * cp.normalImpulses
	MULPS  X14, X1
	ADDPS  X12, X1
	MOVUPS 144(DX), X2                                      // normalMasses
	MULPS  X2, X1
	MOVUPS 112(DX), X3                                      // cp.normalImpulses
	MULPS  X3, X15
	ADDPS  X15, X1                                          // negImpulse in X1

	// impulse = max(-negImpulse, -cp.normalImpulses)
	MOVUPS ·b3SignMask4(SB), X4
	XORPS  X4, X1
	XORPS  X4, X3
	MAXPS  X3, X1                                           // X12/X13 free! X1 = impulse
	MOVUPS 112(DX), X3
	ADDPS  X1, X3
	MOVUPS X3, 112(DX)                                      // cp.normalImpulses += impulse

	// linearNormalVelocity += invMass * impulse
	MOVUPS 848(DI), X4
	MULPS  X1, X4
	MOVUPS 768(DI), X5
	ADDPS  X4, X5
	MOVUPS X5, 768(DI)

	// manifoldImpulse += impulse
	MOVUPS 784(DI), X5
	ADDPS  X1, X5
	MOVUPS X5, 784(DI)

	// bA.w -= impulse * gA; bB.w += impulse * gB
	MOVAPS X1, X8
	MULSUB_SV4_M(DI, 48, X8, DI, 656)
	MULADD_SV4_M(DI, 256, X8, DI, 704)

	ADDQ $208, DX
	DECQ CX
	JNE  push4_pt_loop

push4_man_done:
	// P = manifoldImpulse * cm.normal -> t[9..11](560)
	MOVUPS 784(DI), X8
	MOVUPS 0(R9), X0;  MULPS X8, X0; MOVUPS X0, 560(DI)
	MOVUPS 16(R9), X1; MULPS X8, X1; MOVUPS X1, 576(DI)
	MOVUPS 32(R9), X2; MULPS X8, X2; MOVUPS X2, 592(DI)

	MOVUPS 32(R8), X8
	MULSUB_SV4_M(DI, 0, X8, DI, 560)
	MOVUPS 48(R8), X8
	MULADD_SV4_M(DI, 208, X8, DI, 560)

	ADDQ $1296, R9
	DECQ R10
	JNE  push4_man_loop

push4_scatter:
	LEAQ 0(R8), CX
	LEAQ 0(DI), DX
	SCATTER_BODIES_W4(CX, SI, DX, push4_sa0, push4_sa1, push4_sa2, push4_sa3)
	LEAQ 16(R8), CX
	LEAQ 208(DI), DX
	SCATTER_BODIES_W4(CX, SI, DX, push4_sb0, push4_sb1, push4_sb2, push4_sb3)
	RET

// ===========================================================================
// 4. b3PushConstraintW8Asm (AVX2)
// ===========================================================================

// func b3PushConstraintW8Asm(c *b3ContactConstraintWideW8, manifolds *b3ContactManifoldWideW8, manifoldCount int, states *b3BodyState, p *b3PushParams, sc *b3SolverScratchW8)
TEXT ·b3PushConstraintW8Asm(SB), NOSPLIT, $64-48
	MOVQ c+0(FP), R8
	MOVQ manifolds+8(FP), R9
	MOVQ manifoldCount+16(FP), R10
	MOVQ states+24(FP), SI
	MOVQ p+32(FP), AX
	MOVQ sc+40(FP), DI

	VBROADCASTSS 0(AX), Y0;  VMOVUPS Y0, 1728(DI) // t[28]=invH
	VBROADCASTSS 4(AX), Y1;  VMOVUPS Y1, 1760(DI) // t[29]=contactSpeed
	VBROADCASTSS 8(AX), Y2
	VBROADCASTSS 12(AX), Y3
	VBROADCASTSS 16(AX), Y4
	VBROADCASTSS 20(AX), Y5
	VBROADCASTSS 24(AX), Y6
	VBROADCASTSS 28(AX), Y7

	VPXOR    Y8, Y8, Y8
	VMOVDQU  0(R8), Y9
	VPCMPEQD Y8, Y9, Y9
	VMOVDQU  32(R8), Y10
	VPCMPEQD Y8, Y10, Y10
	VPOR     Y10, Y9, Y9       // softMask

	BLEND8(Y2, Y5, Y9, Y10, Y11); VMOVUPS Y10, 1600(DI) // t[24]=biasRate
	BLEND8(Y3, Y6, Y9, Y10, Y11); VMOVUPS Y10, 1632(DI) // t[25]=massScale
	BLEND8(Y4, Y7, Y9, Y10, Y11); VMOVUPS Y10, 1664(DI) // t[26]=impulseScale

	LEAQ 0(R8), CX
	LEAQ 0(DI), DX
	GATHER_BODIES_W8(CX, SI, DX)
	LEAQ 32(R8), CX
	LEAQ 416(DI), DX
	GATHER_BODIES_W8(CX, SI, DX)

	VMOVUPS 608(DI), Y0; VSUBPS 192(DI), Y0, Y0; VMOVUPS Y0, 832(DI)
	VMOVUPS 640(DI), Y0; VSUBPS 224(DI), Y0, Y0; VMOVUPS Y0, 864(DI)
	VMOVUPS 672(DI), Y0; VSUBPS 256(DI), Y0, Y0; VMOVUPS Y0, 896(DI)

	VMOVUPS 64(R8), Y0; VADDPS 96(R8), Y0, Y0; VMOVUPS Y0, 1696(DI) // invMass

	TESTQ R10, R10
	JLE   push8_scatter

push8_man_loop:
	DOT8_MM(R9, 0, DI, 832, Y0, Y1)
	VMOVUPS Y0, 1504(DI)

	INVROT8_MM(DI, 288, R9, 0, DI, 928, DI, 1312)
	INVROT8_MM(DI, 704, R9, 0, DI, 1024, DI, 1312)

	VMOVUPS 416(DI), Y0; VSUBPS 0(DI), Y0, Y0;  VMOVUPS Y0, 1120(DI)
	VMOVUPS 448(DI), Y0; VSUBPS 32(DI), Y0, Y0; VMOVUPS Y0, 1152(DI)
	VMOVUPS 480(DI), Y0; VSUBPS 64(DI), Y0, Y0; VMOVUPS Y0, 1184(DI)
	DOT8_MM(R9, 0, DI, 1120, Y0, Y1)
	VMOVUPS Y0, 1536(DI)

	VXORPS  Y0, Y0, Y0
	VMOVUPS Y0, 1568(DI)

	MOVLQSX 2560(R9), CX
	TESTQ   CX, CX
	JLE     push8_man_done
	LEAQ    896(R9), DX

push8_pt_loop:
	DOT8_MM(DI, 1024, DX, 96, Y12, Y1)
	DOT8_MM(DI, 928, DX, 0, Y13, Y1)
	VSUBPS  Y13, Y12, Y12
	VADDPS  1504(DI), Y12, Y14
	VADDPS  192(DX), Y14, Y14  // s in Y14

	VXORPS  Y12, Y12, Y12
	VCMPPS  $30, Y12, Y14, Y13 // separated = s > 0

	VMULPS  1728(DI), Y14, Y15 // specBias
	VMULPS  1600(DI), Y14, Y0
	VMAXPS  1760(DI), Y0, Y0   // overlapBias
	BLEND8(Y0, Y15, Y13, Y12, Y1) // velocityBias in Y12

	VMOVUPS ·b3One8(SB), Y1
	VMOVUPS 1632(DI), Y0
	BLEND8(Y0, Y1, Y13, Y14, Y2) // pointMassScale in Y14

	VXORPS  Y1, Y1, Y1
	VMOVUPS 1664(DI), Y0
	BLEND8(Y0, Y1, Y13, Y15, Y2) // pointImpulseScale in Y15

	CROSS8_MM(DX, 0, R9, 0, DI, 1120)
	CROSS8_MM(DX, 96, R9, 0, DI, 1216)
	SYM3_MUL_MM8(DI, 1312, R8, 128, DI, 1120)
	SYM3_MUL_MM8(DI, 1408, R8, 320, DI, 1216)

	DOT8_MM(DI, 1216, DI, 512, Y0, Y1)
	DOT8_MM(DI, 1120, DI, 96, Y3, Y1)
	VSUBPS  Y3, Y0, Y0
	VADDPS  1536(DI), Y0, Y1   // vn

	VMULPS  Y14, Y1, Y1
	VADDPS  Y12, Y1, Y1
	VMULPS  288(DX), Y1, Y1
	VMOVUPS 224(DX), Y3
	VMULPS  Y3, Y15, Y15
	VADDPS  Y15, Y1, Y1

	VMOVUPS ·b3SignMask8(SB), Y4
	VXORPS  Y4, Y1, Y1
	VXORPS  Y4, Y3, Y3
	VMAXPS  Y3, Y1, Y1
	VADDPS  224(DX), Y1, Y3
	VMOVUPS Y3, 224(DX)

	VMULPS  1696(DI), Y1, Y4
	VADDPS  1536(DI), Y4, Y5
	VMOVUPS Y5, 1536(DI)

	VADDPS  1568(DI), Y1, Y5
	VMOVUPS Y5, 1568(DI)

	VMOVAPS Y1, Y8
	MULSUB_SV8_M(DI, 96, Y8, DI, 1312)
	MULADD_SV8_M(DI, 512, Y8, DI, 1408)

	ADDQ $416, DX
	DECQ CX
	JNE  push8_pt_loop

push8_man_done:
	VMOVUPS 1568(DI), Y8
	VMULPS 0(R9), Y8, Y0;  VMOVUPS Y0, 1120(DI)
	VMULPS 32(R9), Y8, Y1; VMOVUPS Y1, 1152(DI)
	VMULPS 64(R9), Y8, Y2; VMOVUPS Y2, 1184(DI)

	VMOVUPS 64(R8), Y8
	MULSUB_SV8_M(DI, 0, Y8, DI, 1120)
	VMOVUPS 96(R8), Y8
	MULADD_SV8_M(DI, 416, Y8, DI, 1120)

	ADDQ $2592, R9
	DECQ R10
	JNE  push8_man_loop

push8_scatter:
	LEAQ 0(R8), CX
	LEAQ 0(DI), DX
	SCATTER_BODIES_W8(CX, SI, DX, push8_sa0, push8_sa1, push8_sa2, push8_sa3, push8_sa4, push8_sa5, push8_sa6, push8_sa7)
	LEAQ 32(R8), CX
	LEAQ 416(DI), DX
	SCATTER_BODIES_W8(CX, SI, DX, push8_sb0, push8_sb1, push8_sb2, push8_sb3, push8_sb4, push8_sb5, push8_sb6, push8_sb7)
	VZEROUPPER
	RET

// ===========================================================================
// 5. b3SolveConstraintW4Asm (SSE2)
// ===========================================================================

// func b3SolveConstraintW4Asm(c *b3ContactConstraintWideW4, manifolds *b3ContactManifoldWideW4, manifoldCount int, states *b3BodyState, invH float32, sc *b3SolverScratchW4)
TEXT ·b3SolveConstraintW4Asm(SB), NOSPLIT, $0-48
	MOVQ c+0(FP), R8
	MOVQ manifolds+8(FP), R9
	MOVQ manifoldCount+16(FP), R10
	MOVQ states+24(FP), SI
	MOVQ sc+40(FP), DI

	MOVSS invH+32(FP), X0
	SHUFPS $0x00, X0, X0
	MOVUPS X0, 864(DI)         // t[28] = invH

	LEAQ 0(R8), CX
	LEAQ 0(DI), DX
	GATHER_BODIES_W4(CX, SI, DX)
	LEAQ 16(R8), CX
	LEAQ 208(DI), DX
	GATHER_BODIES_W4(CX, SI, DX)

	// anyRolling -> 0 or 1 in 32-byte unused area? No, use DX/stack or t[24]? t[24],t[25] used!
	// Wait: we don't store anyRolling in t[24..29]; save in R15! Wait does any macro in man_loop clobber R15? NO! Only GATHER/SCATTER do!
	XORPS    X0, X0
	MOVUPS   368(R8), X1
	CMPPS    X0, X1, $0
	MOVMSKPS X1, AX
	XORQ     R15, R15
	CMPL     AX, $0xF
	SETNE    R15

	// dp = bB.dp - bA.dp -> t[0..2](416..463)
	MOVUPS 304(DI), X0; MOVUPS 96(DI), X1;  SUBPS X1, X0; MOVUPS X0, 416(DI)
	MOVUPS 320(DI), X0; MOVUPS 112(DI), X1; SUBPS X1, X0; MOVUPS X0, 432(DI)
	MOVUPS 336(DI), X0; MOVUPS 128(DI), X1; SUBPS X1, X0; MOVUPS X0, 448(DI)

	// invMass -> t[29](880)
	MOVUPS 32(R8), X0; MOVUPS 48(R8), X1; ADDPS X1, X0; MOVUPS X0, 880(DI)

	TESTQ R10, R10
	JLE   solve4_scatter

solve4_man_loop:
	DOT4_MM(R9, 0, DI, 416, X0, X1, X2)
	MOVUPS X0, 752(DI)                                       // t[21] = normalSeparation

	INVROT4_MM(DI, 144, R9, 0, DI, 464, DI, 656)             // normalA -> t[3..5](464..511)
	INVROT4_MM(DI, 352, R9, 0, DI, 512, DI, 656)             // normalB -> t[6..8](512..559)

	// dv -> t[9..11](560..607)
	MOVUPS 208(DI), X0; MOVUPS 0(DI), X1;  SUBPS X1, X0; MOVUPS X0, 560(DI)
	MOVUPS 224(DI), X0; MOVUPS 16(DI), X1; SUBPS X1, X0; MOVUPS X0, 576(DI)
	MOVUPS 240(DI), X0; MOVUPS 32(DI), X1; SUBPS X1, X0; MOVUPS X0, 592(DI)

	DOT4_MM(R9, 0, DI, 560, X0, X1, X2)
	MOVUPS X0, 768(DI)                                       // t[22] = linearNormalVelocity
	DOT4_MM(R9, 48, DI, 560, X0, X1, X2)
	MOVUPS 416(R9), X1; SUBPS X1, X0; MOVUPS X0, 800(DI)     // t[24] = linearTangentVelocity1
	DOT4_MM(R9, 96, DI, 560, X0, X1, X2)
	MOVUPS 432(R9), X1; SUBPS X1, X0; MOVUPS X0, 816(DI)     // t[25] = linearTangentVelocity2

	XORPS  X0, X0
	MOVUPS X0, 784(DI)                                       // t[23] = manifoldImpulse
	MOVUPS X0, 832(DI)                                       // t[26] = totalNormalImpulse
	MOVUPS X0, 848(DI)                                       // t[27] = totalTwistLimit

	MOVLQSX 1280(R9), CX
	TESTQ   CX, CX
	JLE     solve4_rolling
	LEAQ    448(R9), DX

solve4_pt_loop:
	DOT4_MM(DI, 512, DX, 48, X12, X1, X2)
	DOT4_MM(DI, 464, DX, 0, X13, X1, X2)
	SUBPS  X13, X12
	MOVUPS 752(DI), X14
	ADDPS  X12, X14
	MOVUPS 96(DX), X1
	ADDPS  X1, X14                                           // s in X14

	// velocityBias = max(0, s * invH) -> X12
	MOVUPS 864(DI), X1
	MULPS  X14, X1
	XORPS  X12, X12
	MAXPS  X1, X12

	CROSS4_MM(DX, 0, R9, 0, DI, 560)                         // uA
	CROSS4_MM(DX, 48, R9, 0, DI, 608)                        // uB
	SYM3_MUL_MM4(DI, 656, R8, 64, DI, 560)                   // gA
	SYM3_MUL_MM4(DI, 704, R8, 160, DI, 608)                  // gB

	DOT4_MM(DI, 608, DI, 256, X0, X1, X2)
	DOT4_MM(DI, 560, DI, 48, X3, X1, X2)
	SUBPS  X3, X0
	MOVUPS 768(DI), X1
	ADDPS  X0, X1                                            // vn in X1

	ADDPS  X12, X1
	MOVUPS 144(DX), X2
	MULPS  X2, X1                                            // negImpulse
	MOVUPS ·b3SignMask4(SB), X4
	XORPS  X4, X1
	MOVUPS 112(DX), X3                                       // cp.normalImpulses
	MOVAPS X3, X5
	XORPS  X4, X5
	MAXPS  X5, X1                                            // impulse in X1
	MOVAPS X3, X6
	ADDPS  X1, X6                                            // newImpulse in X6
	MOVUPS X6, 112(DX)
	MOVUPS 128(DX), X7
	ADDPS  X6, X7
	MOVUPS X7, 128(DX)                                       // cp.totalNormalImpulses += newImpulse

	MOVUPS 832(DI), X7; ADDPS X6, X7; MOVUPS X7, 832(DI)     // totalNormalImpulse
	MOVUPS 160(DX), X7; MULPS X6, X7; MOVUPS 848(DI), X2; ADDPS X7, X2; MOVUPS X2, 848(DI) // totalTwistLimit

	MOVUPS 880(DI), X4; MULPS X1, X4; MOVUPS 768(DI), X5; ADDPS X4, X5; MOVUPS X5, 768(DI)
	MOVUPS 784(DI), X5; ADDPS X1, X5; MOVUPS X5, 784(DI)

	MOVAPS X1, X8
	MULSUB_SV4_M(DI, 48, X8, DI, 656)
	MULADD_SV4_M(DI, 256, X8, DI, 704)

	ADDQ $208, DX
	DECQ CX
	JNE  solve4_pt_loop

solve4_rolling:
	TESTQ R15, R15
	JE    solve4_twist

	// bA.w - bB.w -> t[12..14](608..655)
	MOVUPS 48(DI), X0; MOVUPS 256(DI), X1; SUBPS X1, X0; MOVUPS X0, 608(DI)
	MOVUPS 64(DI), X0; MOVUPS 272(DI), X1; SUBPS X1, X0; MOVUPS X0, 624(DI)
	MOVUPS 80(DI), X0; MOVUPS 288(DI), X1; SUBPS X1, X0; MOVUPS X0, 640(DI)
	SYM3_MUL_MM4(DI, 560, R8, 256, DI, 608)                  // deltaImpulse -> t[9..11](560..607)

	MOVUPS 352(R9), X0; MOVUPS X0, 608(DI); MOVUPS 560(DI), X1; ADDPS X1, X0; MOVUPS X0, 352(R9)
	MOVUPS 368(R9), X0; MOVUPS X0, 624(DI); MOVUPS 576(DI), X1; ADDPS X1, X0; MOVUPS X0, 368(R9)
	MOVUPS 384(R9), X0; MOVUPS X0, 640(DI); MOVUPS 592(DI), X1; ADDPS X1, X0; MOVUPS X0, 384(R9)

	// maxImpulse = c.rollingResistance * totalNormalImpulse -> X12
	MOVUPS 368(R8), X12
	MOVUPS 832(DI), X0
	MULPS  X0, X12
	DOT4_MM(R9, 352, R9, 352, X13, X1, X2)                   // lengthSquared -> X13

	// mask = lengthSquared > (eps + maxImpulse*maxImpulse)
	MOVAPS X12, X1
	MULPS  X12, X1
	MOVUPS ·b3Eps4(SB), X14
	ADDPS  X14, X1
	MOVAPS X1, X15
	CMPPS  X13, X15, $1                                      // X15 = mask

	SQRTPS X13, X0
	ADDPS  X14, X0
	DIVPS  X0, X12                                           // normalize
	MOVUPS ·b3One4(SB), X1
	BLEND4(X1, X12, X15, X8, X2)                             // X8 = scale

	MOVUPS 400(R9), X9                                       // cm.rollingMask (1.0 or 0.0 in Go)
	XORPS  X10, X10
	CMPPS  X10, X9, $4                                       // != 0.0 -> 0xFFFFFFFF mask
	MOVUPS 352(R9), X0; MULPS X8, X0; BLEND4(X10, X0, X9, X1, X2); MOVUPS X1, 352(R9)
	MOVUPS 368(R9), X0; MULPS X8, X0; BLEND4(X10, X0, X9, X1, X2); MOVUPS X1, 368(R9)
	MOVUPS 384(R9), X0; MULPS X8, X0; BLEND4(X10, X0, X9, X1, X2); MOVUPS X1, 384(R9)

	// deltaImpulse = cm.rollingImpulse - oldImpulse -> t[9..11](560..607)
	MOVUPS 352(R9), X0; MOVUPS 608(DI), X1; SUBPS X1, X0; MOVUPS X0, 560(DI)
	MOVUPS 368(R9), X0; MOVUPS 624(DI), X1; SUBPS X1, X0; MOVUPS X0, 576(DI)
	MOVUPS 384(R9), X0; MOVUPS 640(DI), X1; SUBPS X1, X0; MOVUPS X0, 592(DI)

	SYM3_SUB_MM4(DI, 48, R8, 64, DI, 560)
	SYM3_ADD_MM4(DI, 256, R8, 160, DI, 560)

solve4_twist:
	// twistSpeed = dot(cm.normal, bB.w - bA.w)
	MOVUPS 256(DI), X0; MOVUPS 48(DI), X1; SUBPS X1, X0; MOVUPS X0, 560(DI)
	MOVUPS 272(DI), X0; MOVUPS 64(DI), X1; SUBPS X1, X0; MOVUPS X0, 576(DI)
	MOVUPS 288(DI), X0; MOVUPS 80(DI), X1; SUBPS X1, X0; MOVUPS X0, 592(DI)
	DOT4_MM(R9, 0, DI, 560, X0, X1, X2)                      // X0 = twistSpeed

	MOVUPS 352(R8), X1                                       // c.friction
	MOVUPS 848(DI), X2                                       // totalTwistLimit
	MULPS  X2, X1                                            // X1 = maxLambda
	MOVUPS 256(R9), X2                                       // X2 = oldImpulse
	MOVUPS 240(R9), X3                                       // cm.twistMass
	MULPS  X0, X3
	MOVUPS ·b3SignMask4(SB), X4
	XORPS  X4, X3                                            // impulse = -(twistMass*twistSpeed)

	MOVAPS X1, X5
	SUBPS  X2, X5                                            // maxLambda - oldImpulse
	MINPS  X5, X3
	XORPS  X4, X1                                            // -maxLambda
	SUBPS  X2, X1                                            // -maxLambda - oldImpulse
	MAXPS  X1, X3                                            // X3 = clamped impulse

	ADDPS  X3, X2
	MOVUPS X2, 256(R9)                                       // cm.twistImpulse = oldImpulse + impulse

	MOVAPS X3, X12
	SYM3_MUL_MM4(DI, 560, R8, 64, R9, 0)                     // invIA * normal
	MULSUB_SV4_M(DI, 48, X12, DI, 560)
	SYM3_MUL_MM4(DI, 560, R8, 160, R9, 0)                    // invIB * normal
	MULADD_SV4_M(DI, 256, X12, DI, 560)

	// Central friction: angularRelativeVelocity = cross(bB.w, centerB) - cross(bA.w, centerA)
	CROSS4_MM(DI, 256, R9, 192, DI, 608)                     // bB.w x centerB -> t[12..14]
	CROSS4_MM(DI, 48, R9, 144, DI, 656)                      // bA.w x centerA -> t[15..17]
	MOVUPS 608(DI), X0; MOVUPS 656(DI), X1; SUBPS X1, X0; MOVUPS X0, 704(DI)
	MOVUPS 624(DI), X0; MOVUPS 672(DI), X1; SUBPS X1, X0; MOVUPS X0, 720(DI)
	MOVUPS 640(DI), X0; MOVUPS 688(DI), X1; SUBPS X1, X0; MOVUPS X0, 736(DI)

	DOT4_MM(DI, 704, R9, 48, X0, X1, X2)
	MOVUPS 800(DI), X3; ADDPS X0, X3                         // vt.x in X3
	DOT4_MM(DI, 704, R9, 96, X0, X1, X2)
	MOVUPS 816(DI), X4; ADDPS X0, X4                         // vt.y in X4

	MOVUPS 272(R9), X0; MULPS X3, X0
	MOVUPS 288(R9), X1; MULPS X4, X1
	ADDPS  X1, X0                                            // deltaX
	MOVUPS 288(R9), X5; MULPS X3, X5
	MOVUPS 304(R9), X6; MULPS X4, X6
	ADDPS  X6, X5                                            // deltaY
	MOVUPS ·b3SignMask4(SB), X7
	XORPS  X7, X0
	XORPS  X7, X5

	MOVUPS 320(R9), X1                                       // cm.frictionImpulse.X
	MOVUPS 336(R9), X2                                       // cm.frictionImpulse.Y
	ADDPS  X1, X0                                            // newImpulse.X in X0
	ADDPS  X2, X5                                            // newImpulse.Y in X5

	MOVUPS 352(R8), X6
	MOVUPS 832(DI), X7
	MULPS  X7, X6                                            // maxImpulse in X6
	MOVAPS X0, X7; MULPS X0, X7
	MOVAPS X5, X8; MULPS X5, X8
	ADDPS  X8, X7                                            // len2 in X7

	MOVAPS X6, X8; MULPS X6, X8                              // maxImpulse^2 in X8
	CMPPS  X7, X8, $1                                        // mask = len2 > maxImpulse^2 in X8

	SQRTPS X7, X9
	MOVUPS ·b3Eps4(SB), X10
	ADDPS  X10, X9
	DIVPS  X9, X6                                            // normalize in X6
	MOVUPS ·b3One4(SB), X9
	BLEND4(X9, X6, X8, X10, X11)                             // scale in X10

	MULPS  X10, X0
	MULPS  X10, X5
	MOVAPS X0, X12
	SUBPS  X1, X12                                           // deltaImpulse.X in X12
	MOVAPS X5, X13
	SUBPS  X2, X13                                           // deltaImpulse.Y in X13
	MOVUPS X0, 320(R9)
	MOVUPS X5, 336(R9)

	// P = deltaImpulse.X*tangent1 + deltaImpulse.Y*tangent2 -> t[9..11](560..607)
	MOVUPS 48(R9), X0;  MULPS X12, X0; MOVUPS 96(R9), X1;  MULPS X13, X1; ADDPS X1, X0; MOVUPS X0, 560(DI)
	MOVUPS 64(R9), X0;  MULPS X12, X0; MOVUPS 112(R9), X1; MULPS X13, X1; ADDPS X1, X0; MOVUPS X0, 576(DI)
	MOVUPS 80(R9), X0;  MULPS X12, X0; MOVUPS 128(R9), X1; MULPS X13, X1; ADDPS X1, X0; MOVUPS X0, 592(DI)

	CROSS4_MM(R9, 144, DI, 560, DI, 608)
	SYM3_SUB_MM4(DI, 48, R8, 64, DI, 608)
	CROSS4_MM(R9, 192, DI, 560, DI, 608)
	SYM3_ADD_MM4(DI, 256, R8, 160, DI, 608)

	// P = b3MulAddSVW4(P, manifoldImpulse, cm.normal)
	MOVUPS 784(DI), X8
	MOVUPS 0(R9), X0;  MULPS X8, X0; MOVUPS 560(DI), X1; ADDPS X0, X1; MOVUPS X1, 560(DI)
	MOVUPS 16(R9), X0; MULPS X8, X0; MOVUPS 576(DI), X1; ADDPS X0, X1; MOVUPS X1, 576(DI)
	MOVUPS 32(R9), X0; MULPS X8, X0; MOVUPS 592(DI), X1; ADDPS X0, X1; MOVUPS X1, 592(DI)

	MOVUPS 32(R8), X8
	MULSUB_SV4_M(DI, 0, X8, DI, 560)
	MOVUPS 48(R8), X8
	MULADD_SV4_M(DI, 208, X8, DI, 560)

	ADDQ $1296, R9
	DECQ R10
	JNE  solve4_man_loop

solve4_scatter:
	LEAQ 0(R8), CX
	LEAQ 0(DI), DX
	SCATTER_BODIES_W4(CX, SI, DX, solve4_sa0, solve4_sa1, solve4_sa2, solve4_sa3)
	LEAQ 16(R8), CX
	LEAQ 208(DI), DX
	SCATTER_BODIES_W4(CX, SI, DX, solve4_sb0, solve4_sb1, solve4_sb2, solve4_sb3)
	RET

// ===========================================================================
// 6. b3SolveConstraintW8Asm (AVX2)
// ===========================================================================

// func b3SolveConstraintW8Asm(c *b3ContactConstraintWideW8, manifolds *b3ContactManifoldWideW8, manifoldCount int, states *b3BodyState, invH float32, sc *b3SolverScratchW8)
TEXT ·b3SolveConstraintW8Asm(SB), NOSPLIT, $64-48
	MOVQ c+0(FP), R8
	MOVQ manifolds+8(FP), R9
	MOVQ manifoldCount+16(FP), R10
	MOVQ states+24(FP), SI
	MOVQ sc+40(FP), DI

	VBROADCASTSS invH+32(FP), Y0
	VMOVUPS      Y0, 1728(DI)                                // t[28] = invH

	LEAQ 0(R8), CX
	LEAQ 0(DI), DX
	GATHER_BODIES_W8(CX, SI, DX)
	LEAQ 32(R8), CX
	LEAQ 416(DI), DX
	GATHER_BODIES_W8(CX, SI, DX)

	VXORPS    Y0, Y0, Y0
	VMOVUPS   736(R8), Y1
	VCMPPS    $0, Y0, Y1, Y1
	VMOVMSKPS Y1, AX
	XORQ      R15, R15
	CMPL      AX, $0xFF
	JE        solve8_no_rolling
	MOVQ      $1, R15
solve8_no_rolling:

	// dp = bB.dp - bA.dp -> t[0..2](832..927)
	VMOVUPS 608(DI), Y0; VSUBPS 192(DI), Y0, Y0; VMOVUPS Y0, 832(DI)
	VMOVUPS 640(DI), Y0; VSUBPS 224(DI), Y0, Y0; VMOVUPS Y0, 864(DI)
	VMOVUPS 672(DI), Y0; VSUBPS 256(DI), Y0, Y0; VMOVUPS Y0, 896(DI)

	// invMass -> t[29](1760)
	VMOVUPS 64(R8), Y0; VADDPS 96(R8), Y0, Y0; VMOVUPS Y0, 1760(DI)

	TESTQ R10, R10
	JLE   solve8_scatter

solve8_man_loop:
	DOT8_MM(R9, 0, DI, 832, Y0, Y1)
	VMOVUPS Y0, 1504(DI)                                     // t[21] = normalSeparation

	INVROT8_MM(DI, 288, R9, 0, DI, 928, DI, 1312)            // normalA -> t[3..5](928..1023)
	INVROT8_MM(DI, 704, R9, 0, DI, 1024, DI, 1312)           // normalB -> t[6..8](1024..1119)

	// dv -> t[9..11](1120..1215)
	VMOVUPS 416(DI), Y0; VSUBPS 0(DI), Y0, Y0;  VMOVUPS Y0, 1120(DI)
	VMOVUPS 448(DI), Y0; VSUBPS 32(DI), Y0, Y0; VMOVUPS Y0, 1152(DI)
	VMOVUPS 480(DI), Y0; VSUBPS 64(DI), Y0, Y0; VMOVUPS Y0, 1184(DI)

	DOT8_MM(R9, 0, DI, 1120, Y0, Y1)
	VMOVUPS Y0, 1536(DI)                                     // t[22] = linearNormalVelocity
	DOT8_MM(R9, 96, DI, 1120, Y0, Y1)
	VSUBPS  832(R9), Y0, Y0; VMOVUPS Y0, 1600(DI)            // t[24] = linearTangentVelocity1
	DOT8_MM(R9, 192, DI, 1120, Y0, Y1)
	VSUBPS  864(R9), Y0, Y0; VMOVUPS Y0, 1632(DI)            // t[25] = linearTangentVelocity2

	VXORPS  Y0, Y0, Y0
	VMOVUPS Y0, 1568(DI)                                     // t[23] = manifoldImpulse
	VMOVUPS Y0, 1664(DI)                                     // t[26] = totalNormalImpulse
	VMOVUPS Y0, 1696(DI)                                     // t[27] = totalTwistLimit

	MOVLQSX 2560(R9), CX
	TESTQ   CX, CX
	JLE     solve8_rolling
	LEAQ    896(R9), DX

solve8_pt_loop:
	DOT8_MM(DI, 1024, DX, 96, Y12, Y1)
	DOT8_MM(DI, 928, DX, 0, Y13, Y1)
	VSUBPS  Y13, Y12, Y12
	VADDPS  1504(DI), Y12, Y14
	VADDPS  192(DX), Y14, Y14                                // s in Y14

	// velocityBias = max(0, s * invH) -> Y12
	VMULPS  1728(DI), Y14, Y1
	VXORPS  Y12, Y12, Y12
	VMAXPS  Y1, Y12, Y12

	CROSS8_MM(DX, 0, R9, 0, DI, 1120)                        // uA
	CROSS8_MM(DX, 96, R9, 0, DI, 1216)                       // uB
	SYM3_MUL_MM8(DI, 1312, R8, 128, DI, 1120)                // gA
	SYM3_MUL_MM8(DI, 1408, R8, 320, DI, 1216)                // gB

	DOT8_MM(DI, 1216, DI, 512, Y0, Y1)
	DOT8_MM(DI, 1120, DI, 96, Y3, Y1)
	VSUBPS  Y3, Y0, Y0
	VADDPS  1536(DI), Y0, Y1                                 // vn in Y1

	VADDPS  Y12, Y1, Y1
	VMULPS  288(DX), Y1, Y1                                  // negImpulse
	VMOVUPS ·b3SignMask8(SB), Y4
	VXORPS  Y4, Y1, Y1
	VMOVUPS 224(DX), Y3                                      // cp.normalImpulses
	VXORPS  Y3, Y4, Y5
	VMAXPS  Y5, Y1, Y1                                       // impulse in Y1
	VADDPS  Y1, Y3, Y6                                       // newImpulse in Y6
	VMOVUPS Y6, 224(DX)
	VADDPS  256(DX), Y6, Y7
	VMOVUPS Y7, 256(DX)                                      // cp.totalNormalImpulses += newImpulse

	VADDPS 1664(DI), Y6, Y7; VMOVUPS Y7, 1664(DI)            // totalNormalImpulse
	VMULPS 320(DX), Y6, Y7;  VADDPS 1696(DI), Y7, Y2; VMOVUPS Y2, 1696(DI) // totalTwistLimit

	VMULPS 1760(DI), Y1, Y4; VADDPS 1536(DI), Y4, Y5; VMOVUPS Y5, 1536(DI)
	VADDPS 1568(DI), Y1, Y5; VMOVUPS Y5, 1568(DI)

	VMOVAPS Y1, Y8
	MULSUB_SV8_M(DI, 96, Y8, DI, 1312)
	MULADD_SV8_M(DI, 512, Y8, DI, 1408)

	ADDQ $416, DX
	DECQ CX
	JNE  solve8_pt_loop

solve8_rolling:
	TESTQ R15, R15
	JE    solve8_twist

	// bA.w - bB.w -> t[12..14](1216..1311)
	VMOVUPS 96(DI), Y0;  VSUBPS 512(DI), Y0, Y0; VMOVUPS Y0, 1216(DI)
	VMOVUPS 128(DI), Y0; VSUBPS 544(DI), Y0, Y0; VMOVUPS Y0, 1248(DI)
	VMOVUPS 160(DI), Y0; VSUBPS 576(DI), Y0, Y0; VMOVUPS Y0, 1280(DI)
	SYM3_MUL_MM8(DI, 1120, R8, 512, DI, 1216)                // deltaImpulse -> t[9..11](1120..1215)

	VMOVUPS 704(R9), Y0; VMOVUPS Y0, 1216(DI); VADDPS 1120(DI), Y0, Y0; VMOVUPS Y0, 704(R9)
	VMOVUPS 736(R9), Y0; VMOVUPS Y0, 1248(DI); VADDPS 1152(DI), Y0, Y0; VMOVUPS Y0, 736(R9)
	VMOVUPS 768(R9), Y0; VMOVUPS Y0, 1280(DI); VADDPS 1184(DI), Y0, Y0; VMOVUPS Y0, 768(R9)

	// maxImpulse = c.rollingResistance * totalNormalImpulse -> Y12
	VMOVUPS 736(R8), Y12
	VMULPS  1664(DI), Y12, Y12
	DOT8_MM(R9, 704, R9, 704, Y13, Y1)                       // lengthSquared -> Y13

	VMULPS  Y12, Y12, Y1
	VMOVUPS ·b3Eps8(SB), Y14
	VADDPS  Y1, Y14, Y1
	VCMPPS  $30, Y1, Y13, Y15                                // mask = lengthSquared > (eps + maxImpulse^2)

	VSQRTPS Y13, Y0
	VADDPS  Y14, Y0, Y0
	VDIVPS  Y0, Y12, Y12                                     // normalize
	VMOVUPS ·b3One8(SB), Y1
	BLEND8(Y1, Y12, Y15, Y8, Y2)                             // Y8 = scale

	VMOVUPS 800(R9), Y9                                      // cm.rollingMask (1.0 or 0.0 in Go)
	VXORPS  Y10, Y10, Y10
	VCMPPS  $4, Y10, Y9, Y9                                  // != 0.0 -> 0xFFFFFFFF mask
	VMULPS  704(R9), Y8, Y0; BLEND8(Y10, Y0, Y9, Y1, Y2); VMOVUPS Y1, 704(R9)
	VMULPS  736(R9), Y8, Y0; BLEND8(Y10, Y0, Y9, Y1, Y2); VMOVUPS Y1, 736(R9)
	VMULPS  768(R9), Y8, Y0; BLEND8(Y10, Y0, Y9, Y1, Y2); VMOVUPS Y1, 768(R9)

	// deltaImpulse = cm.rollingImpulse - oldImpulse -> t[9..11](1120..1215)
	VMOVUPS 704(R9), Y0; VSUBPS 1216(DI), Y0, Y0; VMOVUPS Y0, 1120(DI)
	VMOVUPS 736(R9), Y0; VSUBPS 1248(DI), Y0, Y0; VMOVUPS Y0, 1152(DI)
	VMOVUPS 768(R9), Y0; VSUBPS 1280(DI), Y0, Y0; VMOVUPS Y0, 1184(DI)

	SYM3_SUB_MM8(DI, 96, R8, 128, DI, 1120)
	SYM3_ADD_MM8(DI, 512, R8, 320, DI, 1120)

solve8_twist:
	// twistSpeed = dot(cm.normal, bB.w - bA.w)
	VMOVUPS 512(DI), Y0; VSUBPS 96(DI), Y0, Y0;  VMOVUPS Y0, 1120(DI)
	VMOVUPS 544(DI), Y0; VSUBPS 128(DI), Y0, Y0; VMOVUPS Y0, 1152(DI)
	VMOVUPS 576(DI), Y0; VSUBPS 160(DI), Y0, Y0; VMOVUPS Y0, 1184(DI)
	DOT8_MM(R9, 0, DI, 1120, Y0, Y1)                         // Y0 = twistSpeed

	VMOVUPS 704(R8), Y1                                      // c.friction
	VMULPS  1696(DI), Y1, Y1                                 // Y1 = maxLambda
	VMOVUPS 512(R9), Y2                                      // Y2 = oldImpulse
	VMULPS  480(R9), Y0, Y3
	VMOVUPS ·b3SignMask8(SB), Y4
	VXORPS  Y4, Y3, Y3                                       // impulse = -(twistMass*twistSpeed)

	VSUBPS  Y2, Y1, Y5                                       // maxLambda - oldImpulse
	VMINPS  Y5, Y3, Y3
	VXORPS  Y4, Y1, Y1                                       // -maxLambda
	VSUBPS  Y2, Y1, Y1                                       // -maxLambda - oldImpulse
	VMAXPS  Y1, Y3, Y3                                       // Y3 = clamped impulse

	VADDPS  Y3, Y2, Y2
	VMOVUPS Y2, 512(R9)                                      // cm.twistImpulse = oldImpulse + impulse

	VMOVAPS Y3, Y12
	SYM3_MUL_MM8(DI, 1120, R8, 128, R9, 0)                   // invIA * normal
	MULSUB_SV8_M(DI, 96, Y12, DI, 1120)
	SYM3_MUL_MM8(DI, 1120, R8, 320, R9, 0)                   // invIB * normal
	MULADD_SV8_M(DI, 512, Y12, DI, 1120)

	// Central friction: angularRelativeVelocity = cross(bB.w, centerB) - cross(bA.w, centerA)
	CROSS8_MM(DI, 512, R9, 384, DI, 1216)                    // bB.w x centerB -> t[12..14]
	CROSS8_MM(DI, 96, R9, 288, DI, 1312)                     // bA.w x centerA -> t[15..17]
	VMOVUPS 1216(DI), Y0; VSUBPS 1312(DI), Y0, Y0; VMOVUPS Y0, 1408(DI)
	VMOVUPS 1248(DI), Y0; VSUBPS 1344(DI), Y0, Y0; VMOVUPS Y0, 1440(DI)
	VMOVUPS 1280(DI), Y0; VSUBPS 1376(DI), Y0, Y0; VMOVUPS Y0, 1472(DI)

	DOT8_MM(DI, 1408, R9, 96, Y0, Y1)
	VADDPS  1600(DI), Y0, Y3                                 // vt.x in Y3
	DOT8_MM(DI, 1408, R9, 192, Y0, Y1)
	VADDPS  1632(DI), Y0, Y4                                 // vt.y in Y4

	VMULPS  544(R9), Y3, Y0
	VMULPS  576(R9), Y4, Y1
	VADDPS  Y1, Y0, Y0                                       // deltaX
	VMULPS  576(R9), Y3, Y5
	VMULPS  608(R9), Y4, Y6
	VADDPS  Y6, Y5, Y5                                       // deltaY
	VMOVUPS ·b3SignMask8(SB), Y7
	VXORPS  Y7, Y0, Y0
	VXORPS  Y7, Y5, Y5

	VMOVUPS 640(R9), Y1                                      // cm.frictionImpulse.X
	VMOVUPS 672(R9), Y2                                      // cm.frictionImpulse.Y
	VADDPS  Y1, Y0, Y0                                       // newImpulse.X in Y0
	VADDPS  Y2, Y5, Y5                                       // newImpulse.Y in Y5

	VMOVUPS 704(R8), Y6
	VMULPS  1664(DI), Y6, Y6                                 // maxImpulse in Y6
	VMULPS  Y0, Y0, Y7
	VMULPS  Y5, Y5, Y8
	VADDPS  Y8, Y7, Y7                                       // len2 in Y7

	VMULPS  Y6, Y6, Y8                                       // maxImpulse^2 in Y8
	VCMPPS  $30, Y8, Y7, Y8                                  // mask = len2 > maxImpulse^2 in Y8

	VSQRTPS Y7, Y9
	VMOVUPS ·b3Eps8(SB), Y10
	VADDPS  Y10, Y9, Y9
	VDIVPS  Y9, Y6, Y6                                       // normalize in Y6
	VMOVUPS ·b3One8(SB), Y9
	BLEND8(Y9, Y6, Y8, Y10, Y11)                             // scale in Y10

	VMULPS  Y10, Y0, Y0
	VMULPS  Y10, Y5, Y5
	VSUBPS  Y1, Y0, Y12                                      // deltaImpulse.X in Y12
	VSUBPS  Y2, Y5, Y13                                      // deltaImpulse.Y in Y13
	VMOVUPS Y0, 640(R9)
	VMOVUPS Y5, 672(R9)

	// P = deltaImpulse.X*tangent1 + deltaImpulse.Y*tangent2 -> t[9..11](1120..1215)
	VMULPS  96(R9), Y12, Y0;  VMULPS 192(R9), Y13, Y1; VADDPS Y1, Y0, Y0; VMOVUPS Y0, 1120(DI)
	VMULPS  128(R9), Y12, Y0; VMULPS 224(R9), Y13, Y1; VADDPS Y1, Y0, Y0; VMOVUPS Y0, 1152(DI)
	VMULPS  160(R9), Y12, Y0; VMULPS 256(R9), Y13, Y1; VADDPS Y1, Y0, Y0; VMOVUPS Y0, 1184(DI)

	CROSS8_MM(R9, 288, DI, 1120, DI, 1216)
	SYM3_SUB_MM8(DI, 96, R8, 128, DI, 1216)
	CROSS8_MM(R9, 384, DI, 1120, DI, 1216)
	SYM3_ADD_MM8(DI, 512, R8, 320, DI, 1216)

	VMOVUPS 1568(DI), Y8
	VMULPS  0(R9), Y8, Y0;  VADDPS 1120(DI), Y0, Y1; VMOVUPS Y1, 1120(DI)
	VMULPS  32(R9), Y8, Y0; VADDPS 1152(DI), Y0, Y1; VMOVUPS Y1, 1152(DI)
	VMULPS  64(R9), Y8, Y0; VADDPS 1184(DI), Y0, Y1; VMOVUPS Y1, 1184(DI)

	VMOVUPS 64(R8), Y8
	MULSUB_SV8_M(DI, 0, Y8, DI, 1120)
	VMOVUPS 96(R8), Y8
	MULADD_SV8_M(DI, 416, Y8, DI, 1120)

	ADDQ $2592, R9
	DECQ R10
	JNE  solve8_man_loop

solve8_scatter:
	LEAQ 0(R8), CX
	LEAQ 0(DI), DX
	SCATTER_BODIES_W8(CX, SI, DX, solve8_sa0, solve8_sa1, solve8_sa2, solve8_sa3, solve8_sa4, solve8_sa5, solve8_sa6, solve8_sa7)
	LEAQ 32(R8), CX
	LEAQ 416(DI), DX
	SCATTER_BODIES_W8(CX, SI, DX, solve8_sb0, solve8_sb1, solve8_sb2, solve8_sb3, solve8_sb4, solve8_sb5, solve8_sb6, solve8_sb7)
	VZEROUPPER
	RET

// ===========================================================================
// 7. b3ApplyRestitutionConstraintW4Asm (SSE2)
// ===========================================================================

// func b3ApplyRestitutionConstraintW4Asm(c *b3ContactConstraintWideW4, manifolds *b3ContactManifoldWideW4, manifoldCount int, states *b3BodyState, invH, negThreshold float32, propagate bool, sc *b3SolverScratchW4)
TEXT ·b3ApplyRestitutionConstraintW4Asm(SB), NOSPLIT, $0-56
	MOVQ c+0(FP), R8
	MOVQ manifolds+8(FP), R9
	MOVQ manifoldCount+16(FP), R10
	MOVQ states+24(FP), SI
	MOVQ sc+48(FP), DI

	XORQ  R15, R15
	TESTB $1, propagate+40(FP)
	JE    rest4_check_zero
	MOVQ  $1, R15
	JMP   rest4_start

rest4_check_zero:
	XORPS    X0, X0
	MOVUPS   384(R8), X1
	CMPPS    X0, X1, $0
	MOVMSKPS X1, AX
	CMPL     AX, $0xF
	JE       rest4_ret

rest4_start:
	MOVL R15, 816(DI)                                        // t[25] = propagate
	MOVSS  invH+32(FP), X0
	SHUFPS $0x00, X0, X0
	MOVUPS X0, 768(DI)                                       // t[22] = invH

	MOVSS  negThreshold+36(FP), X0
	SHUFPS $0x00, X0, X0
	MOVUPS X0, 784(DI)                                       // t[23] = negRestitutionThreshold

	LEAQ 0(R8), CX
	LEAQ 0(DI), DX
	GATHER_BODIES_W4(CX, SI, DX)
	LEAQ 16(R8), CX
	LEAQ 208(DI), DX
	GATHER_BODIES_W4(CX, SI, DX)

	XORPS  X0, X0
	MOVUPS 384(R8), X1
	CMPPS  X1, X0, $1                                        // 0 < c.restitution
	MOVUPS X0, 800(DI)                                       // t[24] = restitutionMask

	// dp -> t[0..2](416..463)
	MOVUPS 304(DI), X0; MOVUPS 96(DI), X1;  SUBPS X1, X0; MOVUPS X0, 416(DI)
	MOVUPS 320(DI), X0; MOVUPS 112(DI), X1; SUBPS X1, X0; MOVUPS X0, 432(DI)
	MOVUPS 336(DI), X0; MOVUPS 128(DI), X1; SUBPS X1, X0; MOVUPS X0, 448(DI)

	TESTQ R10, R10
	JLE   rest4_scatter

rest4_man_loop:
	DOT4_MM(R9, 0, DI, 416, X0, X1, X2)
	MOVUPS X0, 752(DI)                                       // t[21] = normalSeparation

	INVROT4_MM(DI, 144, R9, 0, DI, 464, DI, 656)             // normalA -> t[3..5](464..511)
	INVROT4_MM(DI, 352, R9, 0, DI, 512, DI, 656)             // normalB -> t[6..8](512..559)

	MOVLQSX 1280(R9), CX
	TESTQ   CX, CX
	JLE     rest4_man_done
	LEAQ    448(R9), DX

rest4_pt_loop:
	DOT4_MM(DI, 512, DX, 48, X12, X1, X2)
	DOT4_MM(DI, 464, DX, 0, X13, X1, X2)
	SUBPS  X13, X12
	MOVUPS 752(DI), X14
	ADDPS  X12, X14
	MOVUPS 96(DX), X1
	ADDPS  X1, X14                                           // s in X14

	MOVUPS 144(DX), X13                                      // cp.normalMasses
	MOVL   816(DI), AX
	TESTL  AX, AX
	JNE    rest4_pt_armed
	XORPS  X0, X0
	MOVUPS 800(DI), X1
	BLEND4(X0, X13, X1, X2, X3)
	MOVAPS X2, X13                                           // X13 = normalMass

rest4_pt_armed:
	MOVUPS 128(DX), X12
	MOVUPS 192(DX), X0
	SUBPS  X0, X12                                           // X12 = compressionImpulse

	MOVUPS 176(DX), X0
	MOVUPS 784(DI), X1
	CMPPS  X1, X0, $1                                        // relativeVelocities < negThreshold
	XORPS  X1, X1
	MOVAPS X12, X2
	CMPPS  X2, X1, $1                                        // 0 < compressionImpulse
	ANDPS  X1, X0
	MOVUPS 800(DI), X15
	ANDPS  X0, X15                                           // X15 = armed

	MOVUPS 768(DI), X0
	MULPS  X14, X0
	XORPS  X1, X1
	MAXPS  X1, X0                                            // X0 = specBias = max(s*invH, 0)

	MOVUPS 384(R8), X2
	MOVUPS 176(DX), X3
	MULPS  X3, X2                                            // X2 = restBias
	BLEND4(X0, X2, X15, X14, X1)                             // X14 = velocityBias

	// vrA = bA.v + cross(bA.w, rA) -> t[9..11](560..607)
	CROSS4_MM(DI, 48, DX, 0, DI, 560)
	MOVUPS 560(DI), X0; MOVUPS 0(DI), X1;  ADDPS X1, X0; MOVUPS X0, 560(DI)
	MOVUPS 576(DI), X0; MOVUPS 16(DI), X1; ADDPS X1, X0; MOVUPS X0, 576(DI)
	MOVUPS 592(DI), X0; MOVUPS 32(DI), X1; ADDPS X1, X0; MOVUPS X0, 592(DI)

	// vrB = bB.v + cross(bB.w, rB) -> t[12..14](608..655)
	CROSS4_MM(DI, 256, DX, 48, DI, 608)
	MOVUPS 608(DI), X0; MOVUPS 208(DI), X1; ADDPS X1, X0; MOVUPS 560(DI), X2; SUBPS X2, X0; MOVUPS X0, 560(DI)
	MOVUPS 624(DI), X0; MOVUPS 224(DI), X1; ADDPS X1, X0; MOVUPS 576(DI), X2; SUBPS X2, X0; MOVUPS X0, 576(DI)
	MOVUPS 640(DI), X0; MOVUPS 240(DI), X1; ADDPS X1, X0; MOVUPS 592(DI), X2; SUBPS X2, X0; MOVUPS X0, 592(DI)

	DOT4_MM(DI, 560, R9, 0, X0, X1, X2)                      // X0 = vn

	MOVAPS X0, X1
	ADDPS  X14, X1
	MULPS  X13, X1                                           // X1 = negImpulse

	MOVUPS 112(DX), X2                                       // X2 = cp.normalImpulses
	MOVAPS X2, X3
	SUBPS  X1, X3
	XORPS  X4, X4
	MAXPS  X4, X3                                            // X3 = newImpulse
	SUBPS  X2, X3                                            // X3 = impulse

	MULPS  X0, X13
	MOVUPS ·b3SignMask4(SB), X5
	XORPS  X5, X13
	MAXPS  X4, X13
	MOVAPS X3, X6
	MAXPS  X4, X6
	MINPS  X6, X13                                           // X13 = approachImpulse

	ADDPS  X13, X12
	MOVUPS 384(R8), X7
	MULPS  X7, X12
	MOVUPS 192(DX), X8                                       // X8 = cp.restitutionImpulses
	SUBPS  X8, X12                                           // X12 = allowance

	MAXPS  X4, X12
	ADDPS  X13, X12                                          // X12 = maxImpulse
	MOVAPS X3, X9
	MINPS  X12, X9
	BLEND4(X3, X9, X15, X10, X11)                            // X10 = clamped impulse

	ADDPS  X10, X2
	MOVUPS X2, 112(DX)
	MOVAPS X10, X11
	SUBPS  X13, X11
	ADDPS  X11, X8
	MOVUPS X8, 192(DX)
	MOVUPS 128(DX), X9
	ADDPS  X10, X9
	MOVUPS X9, 128(DX)

	MOVAPS X10, X8
	MOVUPS 0(R9), X0;  MULPS X8, X0; MOVUPS X0, 560(DI)
	MOVUPS 16(R9), X1; MULPS X8, X1; MOVUPS X1, 576(DI)
	MOVUPS 32(R9), X2; MULPS X8, X2; MOVUPS X2, 592(DI)

	CROSS4_MM(DX, 0, DI, 560, DI, 608)
	SYM3_SUB_MM4(DI, 48, R8, 64, DI, 608)
	MOVUPS 32(R8), X8
	MULSUB_SV4_M(DI, 0, X8, DI, 560)

	CROSS4_MM(DX, 48, DI, 560, DI, 608)
	SYM3_ADD_MM4(DI, 256, R8, 160, DI, 608)
	MOVUPS 48(R8), X8
	MULADD_SV4_M(DI, 208, X8, DI, 560)

	ADDQ $208, DX
	DECQ CX
	JNE  rest4_pt_loop

rest4_man_done:
	ADDQ $1296, R9
	DECQ R10
	JNE  rest4_man_loop

rest4_scatter:
	LEAQ 0(R8), CX
	LEAQ 0(DI), DX
	SCATTER_BODIES_W4(CX, SI, DX, rest4_sa0, rest4_sa1, rest4_sa2, rest4_sa3)
	LEAQ 16(R8), CX
	LEAQ 208(DI), DX
	SCATTER_BODIES_W4(CX, SI, DX, rest4_sb0, rest4_sb1, rest4_sb2, rest4_sb3)
rest4_ret:
	RET

// ===========================================================================
// 8. b3ApplyRestitutionConstraintW8Asm (AVX2)
// ===========================================================================

// func b3ApplyRestitutionConstraintW8Asm(c *b3ContactConstraintWideW8, manifolds *b3ContactManifoldWideW8, manifoldCount int, states *b3BodyState, invH, negThreshold float32, propagate bool, sc *b3SolverScratchW8)
TEXT ·b3ApplyRestitutionConstraintW8Asm(SB), NOSPLIT, $64-56
	MOVQ c+0(FP), R8
	MOVQ manifolds+8(FP), R9
	MOVQ manifoldCount+16(FP), R10
	MOVQ states+24(FP), SI
	MOVQ sc+48(FP), DI

	XORQ  R15, R15
	TESTB $1, propagate+40(FP)
	JE    rest8_check_zero
	MOVQ  $1, R15
	JMP   rest8_start

rest8_check_zero:
	VXORPS    Y0, Y0, Y0
	VCMPPS    $0, 768(R8), Y0, Y1
	VMOVMSKPS Y1, AX
	CMPL      AX, $0xFF
	JE        rest8_ret

rest8_start:
	MOVL R15, 1632(DI)                                       // t[25] = propagate
	VBROADCASTSS invH+32(FP), Y0
	VMOVUPS      Y0, 1536(DI)                                // t[22] = invH

	VBROADCASTSS negThreshold+36(FP), Y0
	VMOVUPS      Y0, 1568(DI)                                // t[23] = negRestitutionThreshold

	LEAQ 0(R8), CX
	LEAQ 0(DI), DX
	GATHER_BODIES_W8(CX, SI, DX)
	LEAQ 32(R8), CX
	LEAQ 416(DI), DX
	GATHER_BODIES_W8(CX, SI, DX)

	VXORPS  Y0, Y0, Y0
	VMOVUPS 768(R8), Y1
	VCMPPS  $30, Y0, Y1, Y0                                  // c.restitution > 0
	VMOVUPS Y0, 1600(DI)                                     // t[24] = restitutionMask

	// dp -> t[0..2](832..927)
	VMOVUPS 608(DI), Y0; VSUBPS 192(DI), Y0, Y0; VMOVUPS Y0, 832(DI)
	VMOVUPS 640(DI), Y0; VSUBPS 224(DI), Y0, Y0; VMOVUPS Y0, 864(DI)
	VMOVUPS 672(DI), Y0; VSUBPS 256(DI), Y0, Y0; VMOVUPS Y0, 896(DI)

	TESTQ R10, R10
	JLE   rest8_scatter

rest8_man_loop:
	DOT8_MM(R9, 0, DI, 832, Y0, Y1)
	VMOVUPS Y0, 1504(DI)                                     // t[21] = normalSeparation

	INVROT8_MM(DI, 288, R9, 0, DI, 928, DI, 1312)            // normalA -> t[3..5](928..1023)
	INVROT8_MM(DI, 704, R9, 0, DI, 1024, DI, 1312)           // normalB -> t[6..8](1024..1119)

	MOVLQSX 2560(R9), CX
	TESTQ   CX, CX
	JLE     rest8_man_done
	LEAQ    896(R9), DX

rest8_pt_loop:
	DOT8_MM(DI, 1024, DX, 96, Y12, Y1)
	DOT8_MM(DI, 928, DX, 0, Y13, Y1)
	VSUBPS  Y13, Y12, Y12
	VADDPS  1504(DI), Y12, Y14
	VADDPS  192(DX), Y14, Y14                                // s in Y14

	VMOVUPS 288(DX), Y13                                     // cp.normalMasses
	MOVL    1632(DI), AX
	TESTL   AX, AX
	JNE     rest8_pt_armed
	VXORPS  Y0, Y0, Y0
	VMOVUPS 1600(DI), Y1
	BLEND8(Y0, Y13, Y1, Y2, Y3)
	VMOVAPS Y2, Y13                                          // Y13 = normalMass

rest8_pt_armed:
	VMOVUPS 256(DX), Y12
	VSUBPS  384(DX), Y12, Y12                                // Y12 = compressionImpulse

	VMOVUPS 352(DX), Y0
	VCMPPS  $1, 1568(DI), Y0, Y0                             // relativeVelocities < negThreshold
	VXORPS  Y1, Y1, Y1
	VCMPPS  $30, Y1, Y12, Y1                                 // compressionImpulse > 0
	VANDPS  Y1, Y0, Y0
	VANDPS  1600(DI), Y0, Y15                                // Y15 = armed

	VMULPS  1536(DI), Y14, Y0
	VXORPS  Y1, Y1, Y1
	VMAXPS  Y1, Y0, Y0                                       // Y0 = specBias = max(s*invH, 0)

	VMOVUPS 768(R8), Y2
	VMULPS  352(DX), Y2, Y2                                  // Y2 = restBias
	BLEND8(Y0, Y2, Y15, Y14, Y1)                             // Y14 = velocityBias

	// vrA -> t[9..11](1120..1215)
	CROSS8_MM(DI, 96, DX, 0, DI, 1120)
	VMOVUPS 1120(DI), Y0; VADDPS 0(DI), Y0, Y0;  VMOVUPS Y0, 1120(DI)
	VMOVUPS 1152(DI), Y0; VADDPS 32(DI), Y0, Y0; VMOVUPS Y0, 1152(DI)
	VMOVUPS 1184(DI), Y0; VADDPS 64(DI), Y0, Y0; VMOVUPS Y0, 1184(DI)

	// vrB - vrA -> t[9..11](1120..1215)
	CROSS8_MM(DI, 512, DX, 96, DI, 1216)
	VMOVUPS 1216(DI), Y0; VADDPS 416(DI), Y0, Y0; VSUBPS 1120(DI), Y0, Y0; VMOVUPS Y0, 1120(DI)
	VMOVUPS 1248(DI), Y0; VADDPS 448(DI), Y0, Y0; VSUBPS 1152(DI), Y0, Y0; VMOVUPS Y0, 1152(DI)
	VMOVUPS 1280(DI), Y0; VADDPS 480(DI), Y0, Y0; VSUBPS 1184(DI), Y0, Y0; VMOVUPS Y0, 1184(DI)

	DOT8_MM(DI, 1120, R9, 0, Y0, Y1)                         // Y0 = vn

	VADDPS  Y14, Y0, Y1
	VMULPS  Y13, Y1, Y1                                      // Y1 = negImpulse

	VMOVUPS 224(DX), Y2                                      // Y2 = cp.normalImpulses
	VSUBPS  Y1, Y2, Y3
	VXORPS  Y4, Y4, Y4
	VMAXPS  Y4, Y3, Y3                                       // Y3 = newImpulse
	VSUBPS  Y2, Y3, Y3                                       // Y3 = impulse

	VMULPS  Y0, Y13, Y13
	VMOVUPS ·b3SignMask8(SB), Y5
	VXORPS  Y5, Y13, Y13
	VMAXPS  Y4, Y13, Y13
	VMAXPS  Y4, Y3, Y6
	VMINPS  Y6, Y13, Y13                                     // Y13 = approachImpulse

	VADDPS  Y13, Y12, Y12
	VMULPS  768(R8), Y12, Y12
	VMOVUPS 384(DX), Y8                                      // Y8 = cp.restitutionImpulses
	VSUBPS  Y8, Y12, Y12                                     // Y12 = allowance

	VMAXPS  Y4, Y12, Y12
	VADDPS  Y13, Y12, Y12                                    // Y12 = maxImpulse
	VMINPS  Y12, Y3, Y9
	BLEND8(Y3, Y9, Y15, Y10, Y11)                            // Y10 = clamped impulse

	VADDPS  Y10, Y2, Y2
	VMOVUPS Y2, 224(DX)
	VSUBPS  Y13, Y10, Y11
	VADDPS  Y11, Y8, Y8
	VMOVUPS Y8, 384(DX)
	VADDPS  256(DX), Y10, Y9
	VMOVUPS Y9, 256(DX)

	VMOVAPS Y10, Y8
	VMULPS  0(R9), Y8, Y0;  VMOVUPS Y0, 1120(DI)
	VMULPS  32(R9), Y8, Y1; VMOVUPS Y1, 1152(DI)
	VMULPS  64(R9), Y8, Y2; VMOVUPS Y2, 1184(DI)

	CROSS8_MM(DX, 0, DI, 1120, DI, 1216)
	SYM3_SUB_MM8(DI, 96, R8, 128, DI, 1216)
	VMOVUPS 64(R8), Y8
	MULSUB_SV8_M(DI, 0, Y8, DI, 1120)

	CROSS8_MM(DX, 96, DI, 1120, DI, 1216)
	SYM3_ADD_MM8(DI, 512, R8, 320, DI, 1216)
	VMOVUPS 96(R8), Y8
	MULADD_SV8_M(DI, 416, Y8, DI, 1120)

	ADDQ $416, DX
	DECQ CX
	JNE  rest8_pt_loop

rest8_man_done:
	ADDQ $2592, R9
	DECQ R10
	JNE  rest8_man_loop

rest8_scatter:
	LEAQ 0(R8), CX
	LEAQ 0(DI), DX
	SCATTER_BODIES_W8(CX, SI, DX, rest8_sa0, rest8_sa1, rest8_sa2, rest8_sa3, rest8_sa4, rest8_sa5, rest8_sa6, rest8_sa7)
	LEAQ 32(R8), CX
	LEAQ 416(DI), DX
	SCATTER_BODIES_W8(CX, SI, DX, rest8_sb0, rest8_sb1, rest8_sb2, rest8_sb3, rest8_sb4, rest8_sb5, rest8_sb6, rest8_sb7)
rest8_ret:
	VZEROUPPER
	RET
