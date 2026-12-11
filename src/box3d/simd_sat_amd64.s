// SPDX-FileCopyrightText: 2026 Erin Catto
// SPDX-License-Identifier: MIT
//
// SSE2 (4-wide) and AVX2 (8-wide) SAT, Hull, and Mesh batch kernels for amd64.
// All AVX2 kernels use strictly non-FMA VMULPS+VADDPS for bit-exact W4 == W8 determinism
// and execute VZEROUPPER before RET.
// Note: Go's linker aligns RODATA globals to 8 bytes, so all legacy SSE2 memory loads
// use MOVUPS/MOVOU (never MOVAPS/MOVO or direct SSE2 ALU memory operands).

//go:build amd64

#include "textflag.h"

// ---- Shared RODATA constants ----

DATA ·b3SignMask4(SB)/4, $0x80000000
DATA ·b3SignMask4+4(SB)/4, $0x80000000
DATA ·b3SignMask4+8(SB)/4, $0x80000000
DATA ·b3SignMask4+12(SB)/4, $0x80000000
GLOBL ·b3SignMask4(SB), RODATA|NOPTR, $16

DATA ·b3SignMask8(SB)/4, $0x80000000
DATA ·b3SignMask8+4(SB)/4, $0x80000000
DATA ·b3SignMask8+8(SB)/4, $0x80000000
DATA ·b3SignMask8+12(SB)/4, $0x80000000
DATA ·b3SignMask8+16(SB)/4, $0x80000000
DATA ·b3SignMask8+20(SB)/4, $0x80000000
DATA ·b3SignMask8+24(SB)/4, $0x80000000
DATA ·b3SignMask8+28(SB)/4, $0x80000000
GLOBL ·b3SignMask8(SB), RODATA|NOPTR, $32

DATA ·b3PosInf4(SB)/4, $0x7f800000
DATA ·b3PosInf4+4(SB)/4, $0x7f800000
DATA ·b3PosInf4+8(SB)/4, $0x7f800000
DATA ·b3PosInf4+12(SB)/4, $0x7f800000
GLOBL ·b3PosInf4(SB), RODATA|NOPTR, $16

DATA ·b3PosInf8(SB)/4, $0x7f800000
DATA ·b3PosInf8+4(SB)/4, $0x7f800000
DATA ·b3PosInf8+8(SB)/4, $0x7f800000
DATA ·b3PosInf8+12(SB)/4, $0x7f800000
DATA ·b3PosInf8+16(SB)/4, $0x7f800000
DATA ·b3PosInf8+20(SB)/4, $0x7f800000
DATA ·b3PosInf8+24(SB)/4, $0x7f800000
DATA ·b3PosInf8+28(SB)/4, $0x7f800000
GLOBL ·b3PosInf8(SB), RODATA|NOPTR, $32

DATA ·b3FltMax4(SB)/4, $0x7f7fffff
DATA ·b3FltMax4+4(SB)/4, $0x7f7fffff
DATA ·b3FltMax4+8(SB)/4, $0x7f7fffff
DATA ·b3FltMax4+12(SB)/4, $0x7f7fffff
GLOBL ·b3FltMax4(SB), RODATA|NOPTR, $16

DATA ·b3NegFltMax4(SB)/4, $0xff7fffff
DATA ·b3NegFltMax4+4(SB)/4, $0xff7fffff
DATA ·b3NegFltMax4+8(SB)/4, $0xff7fffff
DATA ·b3NegFltMax4+12(SB)/4, $0xff7fffff
GLOBL ·b3NegFltMax4(SB), RODATA|NOPTR, $16

DATA ·b3ClearLow7_4(SB)/4, $0xffffff80
DATA ·b3ClearLow7_4+4(SB)/4, $0xffffff80
DATA ·b3ClearLow7_4+8(SB)/4, $0xffffff80
DATA ·b3ClearLow7_4+12(SB)/4, $0xffffff80
GLOBL ·b3ClearLow7_4(SB), RODATA|NOPTR, $16

DATA ·b3ClearLow7_8(SB)/4, $0xffffff80
DATA ·b3ClearLow7_8+4(SB)/4, $0xffffff80
DATA ·b3ClearLow7_8+8(SB)/4, $0xffffff80
DATA ·b3ClearLow7_8+12(SB)/4, $0xffffff80
DATA ·b3ClearLow7_8+16(SB)/4, $0xffffff80
DATA ·b3ClearLow7_8+20(SB)/4, $0xffffff80
DATA ·b3ClearLow7_8+24(SB)/4, $0xffffff80
DATA ·b3ClearLow7_8+28(SB)/4, $0xffffff80
GLOBL ·b3ClearLow7_8(SB), RODATA|NOPTR, $32

DATA ·b3LaneIdx4(SB)/4, $0
DATA ·b3LaneIdx4+4(SB)/4, $1
DATA ·b3LaneIdx4+8(SB)/4, $2
DATA ·b3LaneIdx4+12(SB)/4, $3
GLOBL ·b3LaneIdx4(SB), RODATA|NOPTR, $16

DATA ·b3LaneStep4(SB)/4, $4
DATA ·b3LaneStep4+4(SB)/4, $4
DATA ·b3LaneStep4+8(SB)/4, $4
DATA ·b3LaneStep4+12(SB)/4, $4
GLOBL ·b3LaneStep4(SB), RODATA|NOPTR, $16

DATA ·b3LaneIdx8(SB)/4, $0
DATA ·b3LaneIdx8+4(SB)/4, $1
DATA ·b3LaneIdx8+8(SB)/4, $2
DATA ·b3LaneIdx8+12(SB)/4, $3
DATA ·b3LaneIdx8+16(SB)/4, $4
DATA ·b3LaneIdx8+20(SB)/4, $5
DATA ·b3LaneIdx8+24(SB)/4, $6
DATA ·b3LaneIdx8+28(SB)/4, $7
GLOBL ·b3LaneIdx8(SB), RODATA|NOPTR, $32

DATA ·b3LaneStep8(SB)/4, $8
DATA ·b3LaneStep8+4(SB)/4, $8
DATA ·b3LaneStep8+8(SB)/4, $8
DATA ·b3LaneStep8+12(SB)/4, $8
DATA ·b3LaneStep8+16(SB)/4, $8
DATA ·b3LaneStep8+20(SB)/4, $8
DATA ·b3LaneStep8+24(SB)/4, $8
DATA ·b3LaneStep8+28(SB)/4, $8
GLOBL ·b3LaneStep8(SB), RODATA|NOPTR, $32

DATA ·b3One8(SB)/4, $0x3f800000
DATA ·b3One8+4(SB)/4, $0x3f800000
DATA ·b3One8+8(SB)/4, $0x3f800000
DATA ·b3One8+12(SB)/4, $0x3f800000
DATA ·b3One8+16(SB)/4, $0x3f800000
DATA ·b3One8+20(SB)/4, $0x3f800000
DATA ·b3One8+24(SB)/4, $0x3f800000
DATA ·b3One8+28(SB)/4, $0x3f800000
GLOBL ·b3One8(SB), RODATA|NOPTR, $32

DATA ·b3NegOne4(SB)/4, $0xbf800000
DATA ·b3NegOne4+4(SB)/4, $0xbf800000
DATA ·b3NegOne4+8(SB)/4, $0xbf800000
DATA ·b3NegOne4+12(SB)/4, $0xbf800000
GLOBL ·b3NegOne4(SB), RODATA|NOPTR, $16

DATA ·b3FourF4(SB)/4, $0x40800000
DATA ·b3FourF4+4(SB)/4, $0x40800000
DATA ·b3FourF4+8(SB)/4, $0x40800000
DATA ·b3FourF4+12(SB)/4, $0x40800000
GLOBL ·b3FourF4(SB), RODATA|NOPTR, $16

DATA ·b3IdxF4(SB)/4, $0x00000000
DATA ·b3IdxF4+4(SB)/4, $0x3f800000
DATA ·b3IdxF4+8(SB)/4, $0x40000000
DATA ·b3IdxF4+12(SB)/4, $0x40400000
GLOBL ·b3IdxF4(SB), RODATA|NOPTR, $16

DATA ·b3OctScale4(SB)/4, $0x42ff0000
DATA ·b3OctScale4+4(SB)/4, $0x42ff0000
DATA ·b3OctScale4+8(SB)/4, $0x42ff0000
DATA ·b3OctScale4+12(SB)/4, $0x42ff0000
GLOBL ·b3OctScale4(SB), RODATA|NOPTR, $16

// Atan2W4 constants matching simd.h:44-50
DATA ·b3AtanC0(SB)/4, $0x3e3f4c37 // 0.18681418f
DATA ·b3AtanC0+4(SB)/4, $0x3e3f4c37
DATA ·b3AtanC0+8(SB)/4, $0x3e3f4c37
DATA ·b3AtanC0+12(SB)/4, $0x3e3f4c37
GLOBL ·b3AtanC0(SB), RODATA|NOPTR, $16

DATA ·b3AtanC1(SB)/4, $0x3ccb7dda // 0.024840285f
DATA ·b3AtanC1+4(SB)/4, $0x3ccb7dda
DATA ·b3AtanC1+8(SB)/4, $0x3ccb7dda
DATA ·b3AtanC1+12(SB)/4, $0x3ccb7dda
GLOBL ·b3AtanC1(SB), RODATA|NOPTR, $16

DATA ·b3AtanC2(SB)/4, $0xbdc0b66d // -0.094097948f
DATA ·b3AtanC2+4(SB)/4, $0xbdc0b66d
DATA ·b3AtanC2+8(SB)/4, $0xbdc0b66d
DATA ·b3AtanC2+12(SB)/4, $0xbdc0b66d
GLOBL ·b3AtanC2(SB), RODATA|NOPTR, $16

DATA ·b3AtanC3(SB)/4, $0x3eaa0d0a // 0.33213072f
DATA ·b3AtanC3+4(SB)/4, $0x3eaa0d0a
DATA ·b3AtanC3+8(SB)/4, $0x3eaa0d0a
DATA ·b3AtanC3+12(SB)/4, $0x3eaa0d0a
GLOBL ·b3AtanC3(SB), RODATA|NOPTR, $16

DATA ·b3HalfPi4(SB)/4, $0x3fc90fdb // 1.57079637f
DATA ·b3HalfPi4+4(SB)/4, $0x3fc90fdb
DATA ·b3HalfPi4+8(SB)/4, $0x3fc90fdb
DATA ·b3HalfPi4+12(SB)/4, $0x3fc90fdb
GLOBL ·b3HalfPi4(SB), RODATA|NOPTR, $16

DATA ·b3Pi4(SB)/4, $0x40490fdb // 3.14159274f
DATA ·b3Pi4+4(SB)/4, $0x40490fdb
DATA ·b3Pi4+8(SB)/4, $0x40490fdb
DATA ·b3Pi4+12(SB)/4, $0x40490fdb
GLOBL ·b3Pi4(SB), RODATA|NOPTR, $16

// ===========================================================================
// 1. b3NegativeTransformFromSoAW4Asm (SSE2) & W8Asm (AVX2)
// ===========================================================================

// func b3NegativeTransformFromSoAW4Asm(R *Matrix3, p *Vec3, inX, inY, inZ *float32, n int, outX, outY, outZ *float32, isPoint bool)
TEXT ·b3NegativeTransformFromSoAW4Asm(SB), NOSPLIT, $0-73
	MOVQ  n+40(FP), R10
	TESTQ R10, R10
	JLE   nt4_done
	SHLQ  $2, R10

	MOVQ  R+0(FP), AX
	MOVSS 0(AX), X0
	SHUFPS $0x00, X0, X0
	MOVSS 12(AX), X1
	SHUFPS $0x00, X1, X1
	MOVSS 24(AX), X2
	SHUFPS $0x00, X2, X2
	MOVSS 4(AX), X3
	SHUFPS $0x00, X3, X3
	MOVSS 16(AX), X4
	SHUFPS $0x00, X4, X4
	MOVSS 28(AX), X5
	SHUFPS $0x00, X5, X5
	MOVSS 8(AX), X6
	SHUFPS $0x00, X6, X6
	MOVSS 20(AX), X7
	SHUFPS $0x00, X7, X7
	MOVSS 32(AX), X8
	SHUFPS $0x00, X8, X8

	MOVQ  inX+16(FP), SI
	MOVQ  inY+24(FP), DI
	MOVQ  inZ+32(FP), R8
	MOVQ  outX+48(FP), BX
	MOVQ  outY+56(FP), CX
	MOVQ  outZ+64(FP), DX
	XORQ  R9, R9

	MOVBLZX isPoint+72(FP), AX
	TESTL   AX, AX
	JNE     nt4_point_setup

	MOVUPS ·b3SignMask4(SB), X9
nt4_vec_loop:
	MOVUPS (SI)(R9*1), X12
	MOVUPS (DI)(R9*1), X13
	MOVUPS (R8)(R9*1), X14

	MOVAPS X0, X15
	MULPS  X12, X15
	MOVAPS X1, X10
	MULPS  X13, X10
	ADDPS  X10, X15
	MOVAPS X2, X10
	MULPS  X14, X10
	ADDPS  X10, X15
	XORPS  X9, X15
	MOVUPS X15, (BX)(R9*1)

	MOVAPS X3, X15
	MULPS  X12, X15
	MOVAPS X4, X10
	MULPS  X13, X10
	ADDPS  X10, X15
	MOVAPS X5, X10
	MULPS  X14, X10
	ADDPS  X10, X15
	XORPS  X9, X15
	MOVUPS X15, (CX)(R9*1)

	MOVAPS X6, X15
	MULPS  X12, X15
	MOVAPS X7, X10
	MULPS  X13, X10
	ADDPS  X10, X15
	MOVAPS X8, X10
	MULPS  X14, X10
	ADDPS  X10, X15
	XORPS  X9, X15
	MOVUPS X15, (DX)(R9*1)

	ADDQ $16, R9
	CMPQ R9, R10
	JL   nt4_vec_loop
	RET

nt4_point_setup:
	MOVQ  p+8(FP), AX
	MOVSS 0(AX), X9
	SHUFPS $0x00, X9, X9
	MOVSS 4(AX), X10
	SHUFPS $0x00, X10, X10
	MOVSS 8(AX), X11
	SHUFPS $0x00, X11, X11
	MOVUPS ·b3SignMask4(SB), X15

nt4_pt_loop_body:
	// outX = -((r0x*vx + r0y*vy + r0z*vz) + px)
	MOVUPS (SI)(R9*1), X12
	MULPS  X0, X12
	MOVUPS (DI)(R9*1), X13
	MULPS  X1, X13
	ADDPS  X13, X12
	MOVUPS (R8)(R9*1), X14
	MULPS  X2, X14
	ADDPS  X14, X12
	ADDPS  X9, X12
	XORPS  X15, X12
	MOVUPS X12, (BX)(R9*1)

	// outY
	MOVUPS (SI)(R9*1), X12
	MULPS  X3, X12
	MOVUPS (DI)(R9*1), X13
	MULPS  X4, X13
	ADDPS  X13, X12
	MOVUPS (R8)(R9*1), X14
	MULPS  X5, X14
	ADDPS  X14, X12
	ADDPS  X10, X12
	XORPS  X15, X12
	MOVUPS X12, (CX)(R9*1)

	// outZ
	MOVUPS (SI)(R9*1), X12
	MULPS  X6, X12
	MOVUPS (DI)(R9*1), X13
	MULPS  X7, X13
	ADDPS  X13, X12
	MOVUPS (R8)(R9*1), X14
	MULPS  X8, X14
	ADDPS  X14, X12
	ADDPS  X11, X12
	XORPS  X15, X12
	MOVUPS X12, (DX)(R9*1)

	ADDQ $16, R9
	CMPQ R9, R10
	JL   nt4_pt_loop_body

nt4_done:
	RET

// func b3NegativeTransformFromSoAW8Asm(R *Matrix3, p *Vec3, inX, inY, inZ *float32, n int, outX, outY, outZ *float32, isPoint bool)
TEXT ·b3NegativeTransformFromSoAW8Asm(SB), NOSPLIT, $0-73
	MOVQ  n+40(FP), R10
	TESTQ R10, R10
	JLE   nt8_done
	SHLQ  $2, R10

	MOVQ  R+0(FP), AX
	VBROADCASTSS 0(AX), Y0
	VBROADCASTSS 12(AX), Y1
	VBROADCASTSS 24(AX), Y2
	VBROADCASTSS 4(AX), Y3
	VBROADCASTSS 16(AX), Y4
	VBROADCASTSS 28(AX), Y5
	VBROADCASTSS 8(AX), Y6
	VBROADCASTSS 20(AX), Y7
	VBROADCASTSS 32(AX), Y8

	MOVQ  inX+16(FP), SI
	MOVQ  inY+24(FP), DI
	MOVQ  inZ+32(FP), R8
	MOVQ  outX+48(FP), BX
	MOVQ  outY+56(FP), CX
	MOVQ  outZ+64(FP), DX
	XORQ  R9, R9

	MOVBLZX isPoint+72(FP), AX
	TESTL   AX, AX
	JNE     nt8_point_setup

	VMOVUPS ·b3SignMask8(SB), Y9
nt8_vec_loop:
	VMOVUPS (SI)(R9*1), Y12
	VMOVUPS (DI)(R9*1), Y13
	VMOVUPS (R8)(R9*1), Y14

	VMULPS Y12, Y0, Y15
	VMULPS Y13, Y1, Y10
	VADDPS Y10, Y15, Y15
	VMULPS Y14, Y2, Y10
	VADDPS Y10, Y15, Y15
	VXORPS Y9, Y15, Y15
	VMOVUPS Y15, (BX)(R9*1)

	VMULPS Y12, Y3, Y15
	VMULPS Y13, Y4, Y10
	VADDPS Y10, Y15, Y15
	VMULPS Y14, Y5, Y10
	VADDPS Y10, Y15, Y15
	VXORPS Y9, Y15, Y15
	VMOVUPS Y15, (CX)(R9*1)

	VMULPS Y12, Y6, Y15
	VMULPS Y13, Y7, Y10
	VADDPS Y10, Y15, Y15
	VMULPS Y14, Y8, Y10
	VADDPS Y10, Y15, Y15
	VXORPS Y9, Y15, Y15
	VMOVUPS Y15, (DX)(R9*1)

	ADDQ $32, R9
	CMPQ R9, R10
	JL   nt8_vec_loop
	VZEROUPPER
	RET

nt8_point_setup:
	MOVQ p+8(FP), AX
	VBROADCASTSS 0(AX), Y9
	VBROADCASTSS 4(AX), Y10
	VBROADCASTSS 8(AX), Y11

nt8_pt_loop:
	VMOVUPS (SI)(R9*1), Y12
	VMOVUPS (DI)(R9*1), Y13
	VMOVUPS (R8)(R9*1), Y14

	VMULPS Y12, Y0, Y15
	VMULPS Y13, Y1, Y12
	VADDPS Y12, Y15, Y15
	VMULPS Y14, Y2, Y12
	VADDPS Y12, Y15, Y15
	VADDPS Y9, Y15, Y15
	VXORPS ·b3SignMask8(SB), Y15, Y15
	VMOVUPS Y15, (BX)(R9*1)

	VMOVUPS (SI)(R9*1), Y12
	VMULPS Y12, Y3, Y15
	VMULPS Y13, Y4, Y12
	VADDPS Y12, Y15, Y15
	VMULPS Y14, Y5, Y12
	VADDPS Y12, Y15, Y15
	VADDPS Y10, Y15, Y15
	VXORPS ·b3SignMask8(SB), Y15, Y15
	VMOVUPS Y15, (CX)(R9*1)

	VMOVUPS (SI)(R9*1), Y12
	VMULPS Y12, Y6, Y15
	VMULPS Y13, Y7, Y12
	VADDPS Y12, Y15, Y15
	VMULPS Y14, Y8, Y12
	VADDPS Y12, Y15, Y15
	VADDPS Y11, Y15, Y15
	VXORPS ·b3SignMask8(SB), Y15, Y15
	VMOVUPS Y15, (DX)(R9*1)

	ADDQ $32, R9
	CMPQ R9, R10
	JL   nt8_pt_loop
	VZEROUPPER
nt8_done:
	RET

// ===========================================================================
// 2. b3GetSupportWideW4Asm (SSE2) & W8Asm (AVX2)
// ===========================================================================

// func b3GetSupportWideW4Asm(normal *Vec3, vx, vy, vz *float32, n int, bias float32) int
TEXT ·b3GetSupportWideW4Asm(SB), NOSPLIT, $0-56
	MOVQ  normal+0(FP), AX
	MOVSS 0(AX), X0
	SHUFPS $0x00, X0, X0
	MOVSS 4(AX), X1
	SHUFPS $0x00, X1, X1
	MOVSS 8(AX), X2
	SHUFPS $0x00, X2, X2

	MOVSS bias+40(FP), X3
	SHUFPS $0x00, X3, X3

	MOVUPS ·b3PosInf4(SB), X4
	MOVOU  ·b3LaneIdx4(SB), X5
	MOVOU  ·b3LaneStep4(SB), X6
	MOVUPS ·b3ClearLow7_4(SB), X7

	MOVQ  vx+8(FP), SI
	MOVQ  vy+16(FP), DI
	MOVQ  vz+24(FP), R8
	MOVQ  n+32(FP), R10
	SHLQ  $2, R10
	XORQ  R9, R9
	CMPQ  R9, R10
	JGE   sup4_reduce

sup4_loop:
	MOVUPS (SI)(R9*1), X8
	MULPS  X0, X8
	MOVUPS (DI)(R9*1), X9
	MULPS  X1, X9
	ADDPS  X9, X8
	MOVUPS (R8)(R9*1), X10
	MULPS  X2, X10
	ADDPS  X10, X8

	MOVAPS X3, X9
	SUBPS  X8, X9
	ANDPS  X7, X9
	ORPS   X5, X9
	MINPS  X9, X4

	PADDD  X6, X5
	ADDQ   $16, R9
	CMPQ   R9, R10
	JL     sup4_loop

sup4_reduce:
	MOVAPS X4, X8
	SHUFPS $0xB1, X8, X8
	MINPS  X8, X4
	MOVAPS X4, X8
	SHUFPS $0x4E, X8, X8
	MINPS  X8, X4
	MOVD   X4, AX
	ANDL   $0x7F, AX
	MOVQ   AX, ret+48(FP)
	RET

// func b3GetSupportWideW8Asm(normal *Vec3, vx, vy, vz *float32, n int, bias float32) int
TEXT ·b3GetSupportWideW8Asm(SB), NOSPLIT, $0-56
	MOVQ normal+0(FP), AX
	VBROADCASTSS 0(AX), Y0
	VBROADCASTSS 4(AX), Y1
	VBROADCASTSS 8(AX), Y2
	VBROADCASTSS bias+40(FP), Y3

	VMOVUPS ·b3PosInf8(SB), Y4
	VMOVDQU ·b3LaneIdx8(SB), Y5
	VMOVDQU ·b3LaneStep8(SB), Y6
	VMOVUPS ·b3ClearLow7_8(SB), Y7

	MOVQ  vx+8(FP), SI
	MOVQ  vy+16(FP), DI
	MOVQ  vz+24(FP), R8
	MOVQ  n+32(FP), R10
	SHLQ  $2, R10
	XORQ  R9, R9
	CMPQ  R9, R10
	JGE   sup8_reduce

sup8_loop:
	VMOVUPS (SI)(R9*1), Y8
	VMULPS  Y0, Y8, Y8
	VMOVUPS (DI)(R9*1), Y9
	VMULPS  Y1, Y9, Y9
	VADDPS  Y9, Y8, Y8
	VMOVUPS (R8)(R9*1), Y10
	VMULPS  Y2, Y10, Y10
	VADDPS  Y10, Y8, Y8

	VSUBPS  Y8, Y3, Y9
	VANDPS  Y7, Y9, Y9
	VORPS   Y5, Y9, Y9
	VMINPS  Y9, Y4, Y4

	VPADDD  Y6, Y5, Y5
	ADDQ    $32, R9
	CMPQ    R9, R10
	JL      sup8_loop

sup8_reduce:
	VEXTRACTF128 $1, Y4, X8
	VMINPS  X8, X4, X4
	VSHUFPS $0xB1, X4, X4, X8
	VMINPS  X8, X4, X4
	VSHUFPS $0x4E, X4, X4, X8
	VMINPS  X8, X4, X4
	VMOVD   X4, AX
	ANDL    $0x7F, AX
	MOVQ    AX, ret+48(FP)
	VZEROUPPER
	RET

// ===========================================================================
// 3. b3GetFaceDotsW4Asm (SSE2) & W8Asm (AVX2)
// ===========================================================================

// func b3GetFaceDotsW4Asm(nx, ny, nz *float32, n int, d *Vec3, out *float32)
TEXT ·b3GetFaceDotsW4Asm(SB), NOSPLIT, $0-48
	MOVQ  n+24(FP), R10
	TESTQ R10, R10
	JLE   fd4_done
	SHLQ  $2, R10

	MOVQ  d+32(FP), AX
	MOVSS 0(AX), X0
	SHUFPS $0x00, X0, X0
	MOVSS 4(AX), X1
	SHUFPS $0x00, X1, X1
	MOVSS 8(AX), X2
	SHUFPS $0x00, X2, X2

	MOVQ  nx+0(FP), SI
	MOVQ  ny+8(FP), DI
	MOVQ  nz+16(FP), R8
	MOVQ  out+40(FP), DX
	XORQ  R9, R9

fd4_loop:
	MOVUPS (SI)(R9*1), X3
	MULPS  X0, X3
	MOVUPS (DI)(R9*1), X4
	MULPS  X1, X4
	ADDPS  X4, X3
	MOVUPS (R8)(R9*1), X5
	MULPS  X2, X5
	ADDPS  X5, X3
	MOVUPS X3, (DX)(R9*1)

	ADDQ $16, R9
	CMPQ R9, R10
	JL   fd4_loop

fd4_done:
	RET

// func b3GetFaceDotsW8Asm(nx, ny, nz *float32, n int, d *Vec3, out *float32)
TEXT ·b3GetFaceDotsW8Asm(SB), NOSPLIT, $0-48
	MOVQ  n+24(FP), R10
	TESTQ R10, R10
	JLE   fd8_done
	SHLQ  $2, R10

	MOVQ d+32(FP), AX
	VBROADCASTSS 0(AX), Y0
	VBROADCASTSS 4(AX), Y1
	VBROADCASTSS 8(AX), Y2

	MOVQ  nx+0(FP), SI
	MOVQ  ny+8(FP), DI
	MOVQ  nz+16(FP), R8
	MOVQ  out+40(FP), DX
	XORQ  R9, R9

fd8_loop:
	VMOVUPS (SI)(R9*1), Y3
	VMULPS  Y0, Y3, Y3
	VMOVUPS (DI)(R9*1), Y4
	VMULPS  Y1, Y4, Y4
	VADDPS  Y4, Y3, Y3
	VMOVUPS (R8)(R9*1), Y5
	VMULPS  Y2, Y5, Y5
	VADDPS  Y5, Y3, Y3
	VMOVUPS Y3, (DX)(R9*1)

	ADDQ $32, R9
	CMPQ R9, R10
	JL   fd8_loop
	VZEROUPPER
fd8_done:
	RET

// ===========================================================================
// 4. b3SATEdgeInnerLoopW4Asm (SSE2) & W8Asm (AVX2)
// ===========================================================================

// func b3SATEdgeInnerLoopW4Asm(p *b3SATEdgeLoopParams)
TEXT ·b3SATEdgeInnerLoopW4Asm(SB), NOSPLIT, $64-8
	MOVQ  p+0(FP), R8
	MOVL  $-1, 184(R8)
	MOVL  $0, 188(R8)

	MOVLQSX 152(R8), R10
	TESTQ R10, R10
	JLE   sat4_done
	SHLQ  $2, R10

	MOVSS 160(R8), X15
	SHUFPS $0x00, X15, X15
	MOVUPS ·b3SignMask4(SB), X14

	XORQ  R9, R9

sat4_loop:
	MOVQ   48(R8), AX
	MOVUPS (AX)(R9*1), X0
	MOVQ   56(R8), AX
	MOVUPS (AX)(R9*1), X1
	MOVQ   64(R8), AX
	MOVUPS (AX)(R9*1), X2

	// CBA = C.d -> X3
	MOVSS  104(R8), X3
	SHUFPS $0x00, X3, X3
	MULPS  X0, X3
	MOVSS  108(R8), X4
	SHUFPS $0x00, X4, X4
	MULPS  X1, X4
	ADDPS  X4, X3
	MOVSS  112(R8), X4
	SHUFPS $0x00, X4, X4
	MULPS  X2, X4
	ADDPS  X4, X3

	// DBA = D.d -> X4
	MOVSS  116(R8), X4
	SHUFPS $0x00, X4, X4
	MULPS  X0, X4
	MOVSS  120(R8), X5
	SHUFPS $0x00, X5, X5
	MULPS  X1, X5
	ADDPS  X5, X4
	MOVSS  124(R8), X5
	SHUFPS $0x00, X5, X5
	MULPS  X2, X5
	ADDPS  X5, X4

	// m1 = (CBA*DBA < EPS) -> X5
	MOVAPS X3, X5
	MULPS  X4, X5
	CMPPS  X15, X5, $1

	// DC -> X10, X11, X12
	MOVSS  128(R8), X10
	SHUFPS $0x00, X10, X10
	MOVSS  132(R8), X11
	SHUFPS $0x00, X11, X11
	MOVSS  136(R8), X12
	SHUFPS $0x00, X12, X12

	// ADC = n0.DC -> X6
	MOVQ   0(R8), AX
	MOVUPS (AX)(R9*1), X6
	MULPS  X10, X6
	MOVQ   8(R8), AX
	MOVUPS (AX)(R9*1), X7
	MULPS  X11, X7
	ADDPS  X7, X6
	MOVQ   16(R8), AX
	MOVUPS (AX)(R9*1), X7
	MULPS  X12, X7
	ADDPS  X7, X6

	// BDC = n1.DC -> X7
	MOVQ   24(R8), AX
	MOVUPS (AX)(R9*1), X7
	MULPS  X10, X7
	MOVQ   32(R8), AX
	MOVUPS (AX)(R9*1), X8
	MULPS  X11, X8
	ADDPS  X8, X7
	MOVQ   40(R8), AX
	MOVUPS (AX)(R9*1), X8
	MULPS  X12, X8
	ADDPS  X8, X7

	// m2 = (ADC*BDC < EPS)
	MULPS  X7, X6
	CMPPS  X15, X6, $1
	ANDPS  X6, X5

	// m3 = (CBA*BDC < EPS)
	MULPS  X3, X7
	CMPPS  X15, X7, $1

	// notParallel = max(CBA*CBA, DBA*DBA) > tol <=> tol < maxCD
	MOVAPS X3, X8
	MULPS  X3, X8
	MOVAPS X4, X9
	MULPS  X4, X9
	MAXPS  X9, X8
	MOVQ   96(R8), AX
	MOVUPS (AX)(R9*1), X9
	CMPPS  X8, X9, $1

	ANDPS  X9, X7
	ANDPS  X7, X5
	MOVMSKPS X5, AX
	TESTL  AX, AX
	JE     sat4_next

	// t = -CBA / (DBA - CBA) -> X6
	MOVAPS X4, X7
	SUBPS  X3, X7
	MOVAPS X3, X6
	XORPS  X14, X6
	DIVPS  X7, X6

	// n = C + t*(D - C) -> X7, X8, X9
	MOVSS  104(R8), X0
	SHUFPS $0x00, X0, X0
	MOVSS  116(R8), X7
	SHUFPS $0x00, X7, X7
	SUBPS  X0, X7
	MULPS  X6, X7
	ADDPS  X0, X7

	MOVSS  108(R8), X1
	SHUFPS $0x00, X1, X1
	MOVSS  120(R8), X8
	SHUFPS $0x00, X8, X8
	SUBPS  X1, X8
	MULPS  X6, X8
	ADDPS  X1, X8

	MOVSS  112(R8), X2
	SHUFPS $0x00, X2, X2
	MOVSS  124(R8), X9
	SHUFPS $0x00, X9, X9
	SUBPS  X2, X9
	MULPS  X6, X9
	ADDPS  X2, X9

	// inv = 1.0 / sqrt(len2)
	MOVAPS X7, X10
	MULPS  X7, X10
	MOVAPS X8, X11
	MULPS  X8, X11
	ADDPS  X11, X10
	MOVAPS X9, X11
	MULPS  X9, X11
	ADDPS  X11, X10
	SQRTPS X10, X10
	MOVUPS ·b3One4(SB), X11
	DIVPS  X10, X11
	MULPS  X11, X7
	MULPS  X11, X8
	MULPS  X11, X9

	// support = dot(av0 + bv0, n) -> X10
	MOVQ   72(R8), AX
	MOVUPS (AX)(R9*1), X10
	MOVSS  140(R8), X11
	SHUFPS $0x00, X11, X11
	ADDPS  X11, X10
	MULPS  X7, X10

	MOVQ   80(R8), AX
	MOVUPS (AX)(R9*1), X11
	MOVSS  144(R8), X12
	SHUFPS $0x00, X12, X12
	ADDPS  X12, X11
	MULPS  X8, X11
	ADDPS  X11, X10

	MOVQ   88(R8), AX
	MOVUPS (AX)(R9*1), X11
	MOVSS  148(R8), X12
	SHUFPS $0x00, X12, X12
	ADDPS  X12, X11
	MULPS  X9, X11
	ADDPS  X11, X10

	// support = blend(INF, support, mask)
	ANDPS  X5, X10
	MOVUPS ·b3PosInf4(SB), X12
	MOVAPS X5, X11
	ANDNPS X12, X11
	ORPS   X11, X10
	XORPS  X14, X10

	// improves = separation > bestSep <=> bestSep < separation
	MOVSS  168(R8), X11
	SHUFPS $0x00, X11, X11
	CMPPS  X10, X11, $1
	MOVMSKPS X11, AX
	TESTL  AX, AX
	JE     sat4_next

	MOVUPS X10, 0(SP)
	MOVUPS X7, 16(SP)
	MOVUPS X8, 32(SP)
	MOVUPS X9, 48(SP)

	MOVSS  168(R8), X0
	MOVSS  164(R8), X1
	MOVL   156(R8), BX
	XORQ   CX, CX

sat4_lane_loop:
	MOVSS  0(SP)(CX*4), X2
	UCOMISS X0, X2
	JBE    sat4_lane_next
	MOVSS  X2, X0
	MOVSS  X2, 168(R8)
	MOVSS  16(SP)(CX*4), X3
	MOVSS  X3, 172(R8)
	MOVSS  32(SP)(CX*4), X3
	MOVSS  X3, 176(R8)
	MOVSS  48(SP)(CX*4), X3
	MOVSS  X3, 180(R8)
	MOVQ   R9, DX
	SHRQ   $2, DX
	ADDQ   CX, DX
	MOVL   DX, 184(R8)
	TESTL  BX, BX
	JE     sat4_lane_next
	UCOMISS X1, X2
	JBE    sat4_lane_next
	MOVL   $1, 188(R8)
	RET

sat4_lane_next:
	INCQ   CX
	CMPQ   CX, $4
	JL     sat4_lane_loop

sat4_next:
	ADDQ $16, R9
	CMPQ R9, R10
	JL   sat4_loop

sat4_done:
	RET

// func b3SATEdgeInnerLoopW8Asm(p *b3SATEdgeLoopParams)
TEXT ·b3SATEdgeInnerLoopW8Asm(SB), NOSPLIT, $128-8
	MOVQ  p+0(FP), R8
	MOVL  $-1, 184(R8)
	MOVL  $0, 188(R8)

	MOVLQSX 152(R8), R10
	TESTQ R10, R10
	JLE   sat8_done
	SHLQ  $2, R10

	VBROADCASTSS 160(R8), Y15
	XORQ  R9, R9

sat8_loop:
	MOVQ    48(R8), AX
	VMOVUPS (AX)(R9*1), Y0
	MOVQ    56(R8), AX
	VMOVUPS (AX)(R9*1), Y1
	MOVQ    64(R8), AX
	VMOVUPS (AX)(R9*1), Y2

	// CBA = C.d -> Y3
	VBROADCASTSS 104(R8), Y3
	VMULPS  Y0, Y3, Y3
	VBROADCASTSS 108(R8), Y4
	VMULPS  Y1, Y4, Y4
	VADDPS  Y4, Y3, Y3
	VBROADCASTSS 112(R8), Y4
	VMULPS  Y2, Y4, Y4
	VADDPS  Y4, Y3, Y3

	// DBA = D.d -> Y4
	VBROADCASTSS 116(R8), Y4
	VMULPS  Y0, Y4, Y4
	VBROADCASTSS 120(R8), Y5
	VMULPS  Y1, Y5, Y5
	VADDPS  Y5, Y4, Y4
	VBROADCASTSS 124(R8), Y5
	VMULPS  Y2, Y5, Y5
	VADDPS  Y5, Y4, Y4

	// m1 = (CBA*DBA < EPS) -> Y5
	VMULPS  Y4, Y3, Y5
	VCMPPS  $17, Y15, Y5, Y5

	VBROADCASTSS 128(R8), Y10
	VBROADCASTSS 132(R8), Y11
	VBROADCASTSS 136(R8), Y12

	// ADC = n0.DC -> Y6
	MOVQ    0(R8), AX
	VMULPS  (AX)(R9*1), Y10, Y6
	MOVQ    8(R8), AX
	VMULPS  (AX)(R9*1), Y11, Y7
	VADDPS  Y7, Y6, Y6
	MOVQ    16(R8), AX
	VMULPS  (AX)(R9*1), Y12, Y7
	VADDPS  Y7, Y6, Y6

	// BDC = n1.DC -> Y7
	MOVQ    24(R8), AX
	VMULPS  (AX)(R9*1), Y10, Y7
	MOVQ    32(R8), AX
	VMULPS  (AX)(R9*1), Y11, Y8
	VADDPS  Y8, Y7, Y7
	MOVQ    40(R8), AX
	VMULPS  (AX)(R9*1), Y12, Y8
	VADDPS  Y8, Y7, Y7

	// m2 = (ADC*BDC < EPS)
	VMULPS  Y7, Y6, Y6
	VCMPPS  $17, Y15, Y6, Y6
	VANDPS  Y6, Y5, Y5

	// m3 = (CBA*BDC < EPS)
	VMULPS  Y3, Y7, Y7
	VCMPPS  $17, Y15, Y7, Y7

	// notParallel = max(CBA*CBA, DBA*DBA) > tol
	VMULPS  Y3, Y3, Y8
	VMULPS  Y4, Y4, Y9
	VMAXPS  Y9, Y8, Y8
	MOVQ    96(R8), AX
	VMOVUPS (AX)(R9*1), Y9
	VCMPPS  $30, Y9, Y8, Y9

	VANDPS  Y9, Y7, Y7
	VANDPS  Y7, Y5, Y5
	VMOVMSKPS Y5, AX
	TESTL   AX, AX
	JE      sat8_next

	// t = -CBA / (DBA - CBA) -> Y6
	VSUBPS  Y3, Y4, Y7
	VXORPS  ·b3SignMask8(SB), Y3, Y6
	VDIVPS  Y7, Y6, Y6

	// n = C + t*(D - C) -> Y7, Y8, Y9
	VBROADCASTSS 104(R8), Y0
	VBROADCASTSS 116(R8), Y7
	VSUBPS  Y0, Y7, Y7
	VMULPS  Y6, Y7, Y7
	VADDPS  Y0, Y7, Y7

	VBROADCASTSS 108(R8), Y1
	VBROADCASTSS 120(R8), Y8
	VSUBPS  Y1, Y8, Y8
	VMULPS  Y6, Y8, Y8
	VADDPS  Y1, Y8, Y8

	VBROADCASTSS 112(R8), Y2
	VBROADCASTSS 124(R8), Y9
	VSUBPS  Y2, Y9, Y9
	VMULPS  Y6, Y9, Y9
	VADDPS  Y2, Y9, Y9

	// inv = 1.0 / sqrt(len2)
	VMULPS  Y7, Y7, Y10
	VMULPS  Y8, Y8, Y11
	VADDPS  Y11, Y10, Y10
	VMULPS  Y9, Y9, Y11
	VADDPS  Y11, Y10, Y10
	VSQRTPS Y10, Y10
	VMOVUPS ·b3One8(SB), Y11
	VDIVPS  Y10, Y11, Y11
	VMULPS  Y11, Y7, Y7
	VMULPS  Y11, Y8, Y8
	VMULPS  Y11, Y9, Y9

	// support = dot(av0 + bv0, n) -> Y10
	MOVQ    72(R8), AX
	VBROADCASTSS 140(R8), Y11
	VADDPS  (AX)(R9*1), Y11, Y10
	VMULPS  Y7, Y10, Y10

	MOVQ    80(R8), AX
	VBROADCASTSS 144(R8), Y12
	VADDPS  (AX)(R9*1), Y12, Y11
	VMULPS  Y8, Y11, Y11
	VADDPS  Y11, Y10, Y10

	MOVQ    88(R8), AX
	VBROADCASTSS 148(R8), Y12
	VADDPS  (AX)(R9*1), Y12, Y11
	VMULPS  Y9, Y11, Y11
	VADDPS  Y11, Y10, Y10

	// support = blend(INF, support, mask)
	VANDPS  Y5, Y10, Y10
	VANDNPS ·b3PosInf8(SB), Y5, Y11
	VORPS   Y11, Y10, Y10
	VXORPS  ·b3SignMask8(SB), Y10, Y10

	// improves = separation > bestSep
	VBROADCASTSS 168(R8), Y11
	VCMPPS  $30, Y11, Y10, Y11
	VMOVMSKPS Y11, AX
	TESTL   AX, AX
	JE      sat8_next

	VMOVUPS Y10, 0(SP)
	VMOVUPS Y7, 32(SP)
	VMOVUPS Y8, 64(SP)
	VMOVUPS Y9, 96(SP)

	VMOVSS  168(R8), X0
	VMOVSS  164(R8), X1
	MOVL    156(R8), BX
	XORQ    CX, CX

sat8_lane_loop:
	VMOVSS  0(SP)(CX*4), X2
	VUCOMISS X0, X2
	JBE     sat8_lane_next
	VMOVAPS X2, X0
	VMOVSS  X2, 168(R8)
	VMOVSS  32(SP)(CX*4), X3
	VMOVSS  X3, 172(R8)
	VMOVSS  64(SP)(CX*4), X3
	VMOVSS  X3, 176(R8)
	VMOVSS  96(SP)(CX*4), X3
	VMOVSS  X3, 180(R8)
	MOVQ    R9, DX
	SHRQ    $2, DX
	ADDQ    CX, DX
	MOVL    DX, 184(R8)
	TESTL   BX, BX
	JE      sat8_lane_next
	VUCOMISS X1, X2
	JBE     sat8_lane_next
	MOVL    $1, 188(R8)
	VZEROUPPER
	RET

sat8_lane_next:
	INCQ    CX
	CMPQ    CX, $8
	JL      sat8_lane_loop

sat8_next:
	ADDQ $32, R9
	CMPQ R9, R10
	JL   sat8_loop

sat8_done:
	VZEROUPPER
	RET

// ===========================================================================
// 5. b3FindHullSupportVertexW4Asm (SSE2, hull.go:1900)
// ===========================================================================

// func b3FindHullSupportVertexW4Asm(vx, vy, vz *float32, loopCount int, dir *Vec3) int
TEXT ·b3FindHullSupportVertexW4Asm(SB), NOSPLIT, $32-48
	MOVQ  dir+32(FP), AX
	MOVSS 0(AX), X0
	SHUFPS $0x00, X0, X0
	MOVSS 4(AX), X1
	SHUFPS $0x00, X1, X1
	MOVSS 8(AX), X2
	SHUFPS $0x00, X2, X2

	MOVUPS ·b3FourF4(SB), X3
	MOVUPS ·b3IdxF4(SB), X4
	MOVUPS ·b3NegFltMax4(SB), X5
	MOVUPS ·b3NegOne4(SB), X6

	MOVQ  vx+0(FP), SI
	MOVQ  vy+8(FP), DI
	MOVQ  vz+16(FP), R8
	MOVQ  loopCount+24(FP), R10
	SHLQ  $2, R10
	XORQ  R9, R9
	CMPQ  R9, R10
	JGE   hsup_reduce

hsup_loop:
	MOVUPS (SI)(R9*1), X7
	MULPS  X0, X7
	MOVUPS (DI)(R9*1), X8
	MULPS  X1, X8
	ADDPS  X8, X7
	MOVUPS (R8)(R9*1), X9
	MULPS  X2, X9
	ADDPS  X9, X7

	MOVAPS X5, X8
	CMPPS  X7, X8, $1

	MOVAPS X8, X9
	ANDPS  X7, X9
	MOVAPS X8, X10
	ANDNPS X5, X10
	ORPS   X10, X9
	MOVAPS X9, X5

	MOVAPS X8, X9
	ANDPS  X4, X9
	ANDNPS X6, X8
	ORPS   X8, X9
	MOVAPS X9, X6

	ADDPS  X3, X4
	ADDQ   $16, R9
	CMPQ   R9, R10
	JL     hsup_loop

hsup_reduce:
	MOVUPS X5, 0(SP)
	MOVUPS X6, 16(SP)

	MOVQ   $-1, AX
	MOVSS  ·b3NegFltMax4(SB), X0
	XORQ   CX, CX

hsup_lane:
	CVTTSS2SL 16(SP)(CX*4), DX
	TESTL  DX, DX
	JL     hsup_next
	MOVSS  0(SP)(CX*4), X1
	UCOMISS X0, X1
	JA     hsup_take
	JNE    hsup_next
	JP     hsup_next
	CMPQ   DX, AX
	JGE    hsup_next
hsup_take:
	MOVQ   DX, AX
	MOVSS  X1, X0
hsup_next:
	INCQ   CX
	CMPQ   CX, $4
	JL     hsup_lane

	MOVQ   AX, ret+40(FP)
	RET

// ===========================================================================
// 6. b3MeshEncodeRingEntriesW4Asm (SSE2, mesh.go:1089)
// ===========================================================================

// func b3MeshEncodeRingEntriesW4Asm(xs, ys, zs *float32, count int)
TEXT ·b3MeshEncodeRingEntriesW4Asm(SB), NOSPLIT, $0-32
	MOVQ  count+24(FP), R10
	TESTQ R10, R10
	JLE   oct_done
	SHLQ  $2, R10

	MOVQ  xs+0(FP), SI
	MOVQ  ys+8(FP), DI
	MOVQ  zs+16(FP), R8
	XORQ  R9, R9

	XORPS  X11, X11
	MOVUPS ·b3One4(SB), X12
	MOVUPS ·b3NegOne4(SB), X13
	MOVUPS ·b3SignMask4(SB), X14
	MOVUPS ·b3OctScale4(SB), X15
	MOVUPS ·b3Half4(SB), X10

oct_loop:
	MOVUPS (SI)(R9*1), X0
	MOVUPS (DI)(R9*1), X1
	MOVUPS (R8)(R9*1), X2

	MOVAPS X14, X3
	ANDNPS X0, X3
	MOVAPS X14, X4
	ANDNPS X1, X4
	ADDPS  X4, X3
	MOVAPS X14, X4
	ANDNPS X2, X4
	ADDPS  X4, X3

	DIVPS  X3, X0
	DIVPS  X3, X1

	MOVAPS X14, X4
	ANDNPS X1, X4
	MOVAPS X12, X5
	SUBPS  X4, X5
	MOVAPS X0, X6
	CMPPS  X11, X6, $1
	MOVAPS X6, X7
	ANDPS  X13, X7
	ANDNPS X12, X6
	ORPS   X6, X7
	MULPS  X7, X5

	MOVAPS X14, X4
	ANDNPS X0, X4
	MOVAPS X12, X6
	SUBPS  X4, X6
	MOVAPS X1, X7
	CMPPS  X11, X7, $1
	MOVAPS X7, X8
	ANDPS  X13, X8
	ANDNPS X12, X7
	ORPS   X7, X8
	MULPS  X8, X6

	CMPPS  X11, X2, $1
	MOVAPS X2, X7
	ANDPS  X5, X7
	MOVAPS X2, X8
	ANDNPS X0, X8
	ORPS   X8, X7
	MOVAPS X2, X8
	ANDPS  X6, X8
	ANDNPS X1, X2
	ORPS   X2, X8

	ADDPS  X12, X7
	MULPS  X15, X7
	ADDPS  X10, X7
	MOVUPS X7, (SI)(R9*1)

	ADDPS  X12, X8
	MULPS  X15, X8
	ADDPS  X10, X8
	MOVUPS X8, (DI)(R9*1)

	ADDQ $16, R9
	CMPQ R9, R10
	JL   oct_loop

oct_done:
	RET

// ===========================================================================
// 7. b3MeshComputeDihedralAnglesW4Asm (SSE2, mesh.go:1501, simd.h:b3Atan2W4)
// ===========================================================================

// func b3MeshComputeDihedralAnglesW4Asm(ys, xs, lenSqs *float32, count int)
TEXT ·b3MeshComputeDihedralAnglesW4Asm(SB), NOSPLIT, $0-32
	MOVQ  count+24(FP), R10
	TESTQ R10, R10
	JLE   dih_done
	SHLQ  $2, R10

	MOVQ  ys+0(FP), SI
	MOVQ  xs+8(FP), DI
	MOVQ  lenSqs+16(FP), R8
	XORQ  R9, R9

	XORPS  X14, X14
	MOVUPS ·b3SignMask4(SB), X15

dih_loop:
	MOVUPS (R8)(R9*1), X1
	SQRTPS X1, X1
	MOVUPS (DI)(R9*1), X2
	MULPS  X2, X1
	MOVUPS (SI)(R9*1), X0

	MOVAPS X15, X2
	ANDNPS X1, X2
	MOVAPS X15, X3
	ANDNPS X0, X3

	MOVAPS X3, X4
	MAXPS  X2, X4
	MOVAPS X3, X5
	MINPS  X2, X5
	DIVPS  X4, X5

	MOVAPS X5, X6
	MULPS  X5, X6
	MOVAPS X6, X7
	MULPS  X5, X7
	MOVAPS X6, X8
	MULPS  X6, X8

	MOVUPS ·b3AtanC1(SB), X9
	MULPS  X8, X9
	MOVUPS ·b3AtanC0(SB), X13
	ADDPS  X13, X9

	MOVUPS ·b3AtanC2(SB), X10
	MULPS  X8, X10
	MOVUPS ·b3AtanC3(SB), X13
	SUBPS  X13, X10

	MULPS  X6, X9
	ADDPS  X10, X9
	MULPS  X7, X9
	ADDPS  X5, X9

	MOVUPS ·b3HalfPi4(SB), X10
	SUBPS  X9, X10
	MOVAPS X2, X11
	CMPPS  X3, X11, $1
	MOVAPS X11, X12
	ANDPS  X10, X12
	ANDNPS X9, X11
	ORPS   X11, X12
	MOVAPS X12, X9

	MOVUPS ·b3Pi4(SB), X10
	SUBPS  X9, X10
	MOVAPS X1, X11
	CMPPS  X14, X11, $1
	MOVAPS X11, X12
	ANDPS  X10, X12
	ANDNPS X9, X11
	ORPS   X11, X12
	MOVAPS X12, X9

	MOVAPS X9, X10
	XORPS  X15, X10
	MOVAPS X0, X11
	CMPPS  X14, X11, $1
	MOVAPS X11, X12
	ANDPS  X10, X12
	ANDNPS X9, X11
	ORPS   X11, X12
	MOVAPS X12, X9

	ADDPS  X3, X2
	CMPPS  X14, X2, $0
	ANDNPS X9, X2
	MOVUPS X2, (SI)(R9*1)

	ADDQ $16, R9
	CMPQ R9, R10
	JL   dih_loop

dih_done:
	RET

// ===========================================================================
// 8. b3MeshPrimitiveBoundsW4Asm & b3MeshPrimitiveCenterBoundsW4Asm (SSE2)
// ===========================================================================

// func b3MeshPrimitiveBoundsW4Asm(prims *b3Primitive, count int, out *AABB)
TEXT ·b3MeshPrimitiveBoundsW4Asm(SB), NOSPLIT, $0-24
	MOVQ   prims+0(FP), SI
	MOVQ   count+8(FP), CX
	MOVQ   out+16(FP), DI

	MOVUPS ·b3FltMax4(SB), X0
	MOVUPS ·b3NegFltMax4(SB), X1

	TESTQ  CX, CX
	JLE    pb_store

pb_loop:
	MOVUPS 0(SI), X2
	MOVUPS 8(SI), X3
	MINPS  X2, X0
	MAXPS  X3, X1
	ADDQ   $56, SI
	DECQ   CX
	JNE    pb_loop

pb_store:
	MOVQ   X0, 0(DI)
	MOVAPS X0, X2
	SHUFPS $0xAA, X2, X2
	MOVSS  X2, 8(DI)
	SHUFPS $0xF9, X1, X1
	MOVQ   X1, 12(DI)
	SHUFPS $0xAA, X1, X1
	MOVSS  X1, 20(DI)
	RET

// func b3MeshPrimitiveCenterBoundsW4Asm(prims *b3Primitive, count int, out *AABB)
TEXT ·b3MeshPrimitiveCenterBoundsW4Asm(SB), NOSPLIT, $0-24
	MOVQ   prims+0(FP), SI
	MOVQ   count+8(FP), CX
	MOVQ   out+16(FP), DI

	MOVUPS 20(SI), X0
	MOVAPS X0, X1
	ADDQ   $56, SI
	DECQ   CX
	JLE    pcb_store

pcb_loop:
	MOVUPS 20(SI), X2
	MINPS  X2, X0
	MAXPS  X2, X1
	ADDQ   $56, SI
	DECQ   CX
	JNE    pcb_loop

pcb_store:
	SHUFPS $0xF9, X0, X0
	MOVQ   X0, 0(DI)
	SHUFPS $0xAA, X0, X0
	MOVSS  X0, 8(DI)
	SHUFPS $0xF9, X1, X1
	MOVQ   X1, 12(DI)
	SHUFPS $0xAA, X1, X1
	MOVSS  X1, 20(DI)
	RET

// ===========================================================================
// 9. b3MeshTransformCull4Asm (SSE2, mesh_contact.go:1170)
// ===========================================================================

// func b3MeshTransformCull4Asm(p *b3MeshCullParams) uint32
TEXT ·b3MeshTransformCull4Asm(SB), NOSPLIT, $0-12
	MOVQ  p+0(FP), SI

	XORQ  CX, CX
	LEAQ  80(SI), DI
	LEAQ  224(SI), R8

mc_loop:
	MOVSS  0(DI), X0
	MOVSS  12(DI), X3
	UNPCKLPS X3, X0
	MOVSS  24(DI), X4
	MOVSS  36(DI), X5
	UNPCKLPS X5, X4
	MOVLHPS X4, X0

	MOVSS  4(DI), X1
	MOVSS  16(DI), X3
	UNPCKLPS X3, X1
	MOVSS  28(DI), X4
	MOVSS  40(DI), X5
	UNPCKLPS X5, X4
	MOVLHPS X4, X1

	MOVSS  8(DI), X2
	MOVSS  20(DI), X3
	UNPCKLPS X3, X2
	MOVSS  32(DI), X4
	MOVSS  44(DI), X5
	UNPCKLPS X5, X4
	MOVLHPS X4, X2

	MOVSS  0(SI), X3
	SHUFPS $0x00, X3, X3
	MULPS  X0, X3
	MOVSS  12(SI), X4
	SHUFPS $0x00, X4, X4
	MULPS  X1, X4
	ADDPS  X4, X3
	MOVSS  24(SI), X4
	SHUFPS $0x00, X4, X4
	MULPS  X2, X4
	ADDPS  X4, X3
	MOVSS  36(SI), X4
	SHUFPS $0x00, X4, X4
	ADDPS  X4, X3
	MOVUPS X3, 0(R8)

	MOVSS  4(SI), X3
	SHUFPS $0x00, X3, X3
	MULPS  X0, X3
	MOVSS  16(SI), X4
	SHUFPS $0x00, X4, X4
	MULPS  X1, X4
	ADDPS  X4, X3
	MOVSS  28(SI), X4
	SHUFPS $0x00, X4, X4
	MULPS  X2, X4
	ADDPS  X4, X3
	MOVSS  40(SI), X4
	SHUFPS $0x00, X4, X4
	ADDPS  X4, X3
	MOVUPS X3, 48(R8)

	MOVSS  8(SI), X3
	SHUFPS $0x00, X3, X3
	MULPS  X0, X3
	MOVSS  20(SI), X4
	SHUFPS $0x00, X4, X4
	MULPS  X1, X4
	ADDPS  X4, X3
	MOVSS  32(SI), X4
	SHUFPS $0x00, X4, X4
	MULPS  X2, X4
	ADDPS  X4, X3
	MOVSS  44(SI), X4
	SHUFPS $0x00, X4, X4
	ADDPS  X4, X3
	MOVUPS X3, 96(R8)

	ADDQ   $48, DI
	ADDQ   $16, R8
	INCQ   CX
	CMPQ   CX, $3
	JL     mc_loop

	MOVL   76(SI), AX
	TESTL  AX, AX
	JE     mc_no_hull

	MOVSS  72(SI), X10
	SHUFPS $0x00, X10, X10

	// X axis
	MOVUPS 224(SI), X0
	MOVUPS 240(SI), X1
	MOVUPS 256(SI), X2
	MOVAPS X1, X3
	MINPS  X2, X3
	MINPS  X0, X3
	SUBPS  X10, X3
	MOVAPS X1, X4
	MAXPS  X2, X4
	MAXPS  X0, X4
	ADDPS  X10, X4

	MOVSS  48(SI), X5
	SHUFPS $0x00, X5, X5
	CMPPS  X5, X4, $1
	MOVSS  60(SI), X5
	SHUFPS $0x00, X5, X5
	CMPPS  X3, X5, $1
	ORPS   X5, X4

	// Y axis
	MOVUPS 272(SI), X0
	MOVUPS 288(SI), X1
	MOVUPS 304(SI), X2
	MOVAPS X1, X3
	MINPS  X2, X3
	MINPS  X0, X3
	SUBPS  X10, X3
	MOVAPS X1, X5
	MAXPS  X2, X5
	MAXPS  X0, X5
	ADDPS  X10, X5

	MOVSS  52(SI), X6
	SHUFPS $0x00, X6, X6
	CMPPS  X6, X5, $1
	MOVSS  64(SI), X6
	SHUFPS $0x00, X6, X6
	CMPPS  X3, X6, $1
	ORPS   X6, X5
	ORPS   X5, X4

	// Z axis
	MOVUPS 320(SI), X0
	MOVUPS 336(SI), X1
	MOVUPS 352(SI), X2
	MOVAPS X1, X3
	MINPS  X2, X3
	MINPS  X0, X3
	SUBPS  X10, X3
	MOVAPS X1, X5
	MAXPS  X2, X5
	MAXPS  X0, X5
	ADDPS  X10, X5

	MOVSS  56(SI), X6
	SHUFPS $0x00, X6, X6
	CMPPS  X6, X5, $1
	MOVSS  68(SI), X6
	SHUFPS $0x00, X6, X6
	CMPPS  X3, X6, $1
	ORPS   X6, X5
	ORPS   X5, X4

	MOVMSKPS X4, AX
	MOVL   AX, ret+8(FP)
	RET

mc_no_hull:
	MOVL   $0, ret+8(FP)
	RET
