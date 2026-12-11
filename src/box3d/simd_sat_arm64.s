// SPDX-FileCopyrightText: 2026 Erin Catto
// SPDX-License-Identifier: MIT
//
// ARM64 NEON 4-wide kernels for Convex SAT, Hull support, and Mesh preprocessing/culling.

//go:build arm64 && go1.27

#include "textflag.h"

DATA ·b3SignMask4(SB)/4, $0x80000000
DATA ·b3SignMask4+4(SB)/4, $0x80000000
DATA ·b3SignMask4+8(SB)/4, $0x80000000
DATA ·b3SignMask4+12(SB)/4, $0x80000000
GLOBL ·b3SignMask4(SB), RODATA|NOPTR, $16

DATA ·b3PosInf4(SB)/4, $0x7f800000
DATA ·b3PosInf4+4(SB)/4, $0x7f800000
DATA ·b3PosInf4+8(SB)/4, $0x7f800000
DATA ·b3PosInf4+12(SB)/4, $0x7f800000
GLOBL ·b3PosInf4(SB), RODATA|NOPTR, $16

DATA ·b3ClearLow7_4(SB)/4, $0xffffff80
DATA ·b3ClearLow7_4+4(SB)/4, $0xffffff80
DATA ·b3ClearLow7_4+8(SB)/4, $0xffffff80
DATA ·b3ClearLow7_4+12(SB)/4, $0xffffff80
GLOBL ·b3ClearLow7_4(SB), RODATA|NOPTR, $16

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

DATA ·b3BitMask4(SB)/4, $1
DATA ·b3BitMask4+4(SB)/4, $2
DATA ·b3BitMask4+8(SB)/4, $4
DATA ·b3BitMask4+12(SB)/4, $8
GLOBL ·b3BitMask4(SB), RODATA|NOPTR, $16

DATA ·b3AtanC0(SB)/4, $0x3e3f4c37
DATA ·b3AtanC0+4(SB)/4, $0x3e3f4c37
DATA ·b3AtanC0+8(SB)/4, $0x3e3f4c37
DATA ·b3AtanC0+12(SB)/4, $0x3e3f4c37
GLOBL ·b3AtanC0(SB), RODATA|NOPTR, $16

DATA ·b3AtanC1(SB)/4, $0x3ccb7dda
DATA ·b3AtanC1+4(SB)/4, $0x3ccb7dda
DATA ·b3AtanC1+8(SB)/4, $0x3ccb7dda
DATA ·b3AtanC1+12(SB)/4, $0x3ccb7dda
GLOBL ·b3AtanC1(SB), RODATA|NOPTR, $16

DATA ·b3AtanC2(SB)/4, $0xbdc0b66d
DATA ·b3AtanC2+4(SB)/4, $0xbdc0b66d
DATA ·b3AtanC2+8(SB)/4, $0xbdc0b66d
DATA ·b3AtanC2+12(SB)/4, $0xbdc0b66d
GLOBL ·b3AtanC2(SB), RODATA|NOPTR, $16

DATA ·b3AtanC3(SB)/4, $0x3eaa0d0a
DATA ·b3AtanC3+4(SB)/4, $0x3eaa0d0a
DATA ·b3AtanC3+8(SB)/4, $0x3eaa0d0a
DATA ·b3AtanC3+12(SB)/4, $0x3eaa0d0a
GLOBL ·b3AtanC3(SB), RODATA|NOPTR, $16

DATA ·b3HalfPi4(SB)/4, $0x3fc90fdb
DATA ·b3HalfPi4+4(SB)/4, $0x3fc90fdb
DATA ·b3HalfPi4+8(SB)/4, $0x3fc90fdb
DATA ·b3HalfPi4+12(SB)/4, $0x3fc90fdb
GLOBL ·b3HalfPi4(SB), RODATA|NOPTR, $16

DATA ·b3Pi4(SB)/4, $0x40490fdb
DATA ·b3Pi4+4(SB)/4, $0x40490fdb
DATA ·b3Pi4+8(SB)/4, $0x40490fdb
DATA ·b3Pi4+12(SB)/4, $0x40490fdb
GLOBL ·b3Pi4(SB), RODATA|NOPTR, $16

#define BLEND4(Va, Vb, Vmask, Vdst, Vtmp) \
	VAND Vmask.B16, Vb.B16, Vdst.B16  \
	VBIC Vmask.B16, Va.B16, Vtmp.B16  \
	VORR Vtmp.B16, Vdst.B16, Vdst.B16

#define LOADV3(ptr, Fd, Vd, Rtmp) \
	FMOVD (ptr), Fd    \
	MOVWU 8(ptr), Rtmp \
	VMOV  Rtmp, Vd.S[2]

// ===========================================================================
// 1. b3NegativeTransformFromSoAW4Asm
// ===========================================================================

// func b3NegativeTransformFromSoAW4Asm(R *Matrix3, p *Vec3, inX, inY, inZ *float32, n int, outX, outY, outZ *float32, isPoint bool)
TEXT ·b3NegativeTransformFromSoAW4Asm(SB), NOSPLIT, $0-73
	MOVD n+40(FP), R10
	CMP  $0, R10
	BLE  nt4_done
	LSL  $2, R10, R10

	MOVD  R+0(FP), R0
	MOVWU 0(R0), R11;  VDUP R11, V0.S4
	MOVWU 12(R0), R11; VDUP R11, V1.S4
	MOVWU 24(R0), R11; VDUP R11, V2.S4
	MOVWU 4(R0), R11;  VDUP R11, V3.S4
	MOVWU 16(R0), R11; VDUP R11, V4.S4
	MOVWU 28(R0), R11; VDUP R11, V5.S4
	MOVWU 8(R0), R11;  VDUP R11, V6.S4
	MOVWU 20(R0), R11; VDUP R11, V7.S4
	MOVWU 32(R0), R11; VDUP R11, V8.S4

	MOVD inX+16(FP), R1
	MOVD inY+24(FP), R2
	MOVD inZ+32(FP), R3
	MOVD outX+48(FP), R4
	MOVD outY+56(FP), R5
	MOVD outZ+64(FP), R6
	MOVD $0, R9

	MOVBU isPoint+72(FP), R11
	CBNZ  R11, nt4_point_setup

	MOVD $·b3SignMask4(SB), R11
	VLD1 (R11), [V9.B16]

nt4_vec_loop:
	ADD  R9, R1, R12; VLD1 (R12), [V12.S4]
	ADD  R9, R2, R12; VLD1 (R12), [V13.S4]
	ADD  R9, R3, R12; VLD1 (R12), [V14.S4]

	VFMUL V12.S4, V0.S4, V15.S4
	VFMUL V13.S4, V1.S4, V10.S4
	VFADD V10.S4, V15.S4, V15.S4
	VFMUL V14.S4, V2.S4, V10.S4
	VFADD V10.S4, V15.S4, V15.S4
	VEOR  V9.B16, V15.B16, V15.B16
	ADD   R9, R4, R12; VST1 [V15.S4], (R12)

	VFMUL V12.S4, V3.S4, V15.S4
	VFMUL V13.S4, V4.S4, V10.S4
	VFADD V10.S4, V15.S4, V15.S4
	VFMUL V14.S4, V5.S4, V10.S4
	VFADD V10.S4, V15.S4, V15.S4
	VEOR  V9.B16, V15.B16, V15.B16
	ADD   R9, R5, R12; VST1 [V15.S4], (R12)

	VFMUL V12.S4, V6.S4, V15.S4
	VFMUL V13.S4, V7.S4, V10.S4
	VFADD V10.S4, V15.S4, V15.S4
	VFMUL V14.S4, V8.S4, V10.S4
	VFADD V10.S4, V15.S4, V15.S4
	VEOR  V9.B16, V15.B16, V15.B16
	ADD   R9, R6, R12; VST1 [V15.S4], (R12)

	ADD $16, R9
	CMP R10, R9
	BLT nt4_vec_loop
	RET

nt4_point_setup:
	MOVD  p+8(FP), R0
	MOVWU 0(R0), R11; VDUP R11, V9.S4
	MOVWU 4(R0), R11; VDUP R11, V10.S4
	MOVWU 8(R0), R11; VDUP R11, V11.S4
	MOVD  $·b3SignMask4(SB), R11
	VLD1  (R11), [V15.B16]

nt4_pt_loop:
	ADD  R9, R1, R12; VLD1 (R12), [V16.S4]
	ADD  R9, R2, R12; VLD1 (R12), [V17.S4]
	ADD  R9, R3, R12; VLD1 (R12), [V18.S4]

	VFMUL V0.S4, V16.S4, V12.S4
	VFMUL V1.S4, V17.S4, V13.S4
	VFADD V13.S4, V12.S4, V12.S4
	VFMUL V2.S4, V18.S4, V14.S4
	VFADD V14.S4, V12.S4, V12.S4
	VFADD V9.S4, V12.S4, V12.S4
	VEOR  V15.B16, V12.B16, V12.B16
	ADD   R9, R4, R12; VST1 [V12.S4], (R12)

	VFMUL V3.S4, V16.S4, V12.S4
	VFMUL V4.S4, V17.S4, V13.S4
	VFADD V13.S4, V12.S4, V12.S4
	VFMUL V5.S4, V18.S4, V14.S4
	VFADD V14.S4, V12.S4, V12.S4
	VFADD V10.S4, V12.S4, V12.S4
	VEOR  V15.B16, V12.B16, V12.B16
	ADD   R9, R5, R12; VST1 [V12.S4], (R12)

	VFMUL V6.S4, V16.S4, V12.S4
	VFMUL V7.S4, V17.S4, V13.S4
	VFADD V13.S4, V12.S4, V12.S4
	VFMUL V8.S4, V18.S4, V14.S4
	VFADD V14.S4, V12.S4, V12.S4
	VFADD V11.S4, V12.S4, V12.S4
	VEOR  V15.B16, V12.B16, V12.B16
	ADD   R9, R6, R12; VST1 [V12.S4], (R12)

	ADD $16, R9
	CMP R10, R9
	BLT nt4_pt_loop

nt4_done:
	RET

// ===========================================================================
// 2. b3GetSupportWideW4Asm
// ===========================================================================

// func b3GetSupportWideW4Asm(normal *Vec3, vx, vy, vz *float32, n int, bias float32) int
TEXT ·b3GetSupportWideW4Asm(SB), NOSPLIT, $0-56
	MOVD  normal+0(FP), R0
	MOVWU 0(R0), R11; VDUP R11, V0.S4
	MOVWU 4(R0), R11; VDUP R11, V1.S4
	MOVWU 8(R0), R11; VDUP R11, V2.S4

	MOVWU bias+40(FP), R11; VDUP R11, V3.S4

	MOVD $·b3PosInf4(SB), R11;    VLD1 (R11), [V4.S4]
	MOVD $·b3LaneIdx4(SB), R11;   VLD1 (R11), [V5.S4]
	MOVD $·b3LaneStep4(SB), R11;  VLD1 (R11), [V6.S4]
	MOVD $·b3ClearLow7_4(SB), R11; VLD1 (R11), [V7.B16]

	MOVD vx+8(FP), R1
	MOVD vy+16(FP), R2
	MOVD vz+24(FP), R3
	MOVD n+32(FP), R10
	LSL  $2, R10, R10
	MOVD $0, R9
	CMP  R10, R9
	BGE  sup4_reduce

sup4_loop:
	ADD R9, R1, R12; VLD1 (R12), [V8.S4]
	VFMUL V0.S4, V8.S4, V8.S4
	ADD R9, R2, R12; VLD1 (R12), [V9.S4]
	VFMUL V1.S4, V9.S4, V9.S4
	VFADD V9.S4, V8.S4, V8.S4
	ADD R9, R3, R12; VLD1 (R12), [V10.S4]
	VFMUL V2.S4, V10.S4, V10.S4
	VFADD V10.S4, V8.S4, V8.S4

	VFSUB V8.S4, V3.S4, V9.S4
	VAND  V7.B16, V9.B16, V9.B16
	VORR  V5.B16, V9.B16, V9.B16
	VFMIN V9.S4, V4.S4, V4.S4

	VADD V6.S4, V5.S4, V5.S4
	ADD  $16, R9
	CMP  R10, R9
	BLT  sup4_loop

sup4_reduce:
	VREV64 V4.S4, V8.S4            // {l1, l0, l3, l2}
	VFMIN  V8.S4, V4.S4, V4.S4     // min(l0,l1), ..., min(l2,l3)
	VEXT   $8, V4.B16, V4.B16, V8.B16
	VFMIN  V8.S4, V4.S4, V4.S4
	VMOV   V4.S[0], R0
	AND    $0x7F, R0, R0
	MOVD   R0, ret+48(FP)
	RET

// ===========================================================================
// 3. b3GetFaceDotsW4Asm
// ===========================================================================

// func b3GetFaceDotsW4Asm(nx, ny, nz *float32, n int, d *Vec3, out *float32)
TEXT ·b3GetFaceDotsW4Asm(SB), NOSPLIT, $0-48
	MOVD n+24(FP), R10
	CMP  $0, R10
	BLE  fd4_done
	LSL  $2, R10, R10

	MOVD  d+32(FP), R0
	MOVWU 0(R0), R11; VDUP R11, V0.S4
	MOVWU 4(R0), R11; VDUP R11, V1.S4
	MOVWU 8(R0), R11; VDUP R11, V2.S4

	MOVD nx+0(FP), R1
	MOVD ny+8(FP), R2
	MOVD nz+16(FP), R3
	MOVD out+40(FP), R4
	MOVD $0, R9

fd4_loop:
	ADD R9, R1, R12; VLD1 (R12), [V3.S4]
	VFMUL V0.S4, V3.S4, V3.S4
	ADD R9, R2, R12; VLD1 (R12), [V4.S4]
	VFMUL V1.S4, V4.S4, V4.S4
	VFADD V4.S4, V3.S4, V3.S4
	ADD R9, R3, R12; VLD1 (R12), [V5.S4]
	VFMUL V2.S4, V5.S4, V5.S4
	VFADD V5.S4, V3.S4, V3.S4
	ADD R9, R4, R12; VST1 [V3.S4], (R12)

	ADD $16, R9
	CMP R10, R9
	BLT fd4_loop

fd4_done:
	RET

// ===========================================================================
// 4. b3SATEdgeInnerLoopW4Asm
// ===========================================================================

#define SAT4_CHECK_LANE(lane, lblTake, lblNext) \
	VDUP  V10.S[lane], V2.S4 \
	FCMPS F0, F2             \
	BGT   lblTake            \
	B     lblNext            \
lblTake: \
	FMOVS F2, F0             \
	FMOVS F2, 168(R8)        \
	VMOV  V7.S[lane], R12    \
	MOVW  R12, 172(R8)       \
	VMOV  V8.S[lane], R12    \
	MOVW  R12, 176(R8)       \
	VMOV  V9.S[lane], R12    \
	MOVW  R12, 180(R8)       \
	LSR   $2, R9, R12        \
	ADD   $lane, R12, R12    \
	MOVW  R12, 184(R8)       \
	CBZ   R14, lblNext       \
	FCMPS F1, F2             \
	BLE   lblNext            \
	MOVD  $1, R12            \
	MOVW  R12, 188(R8)       \
	RET

// func b3SATEdgeInnerLoopW4Asm(p *b3SATEdgeLoopParams)
TEXT ·b3SATEdgeInnerLoopW4Asm(SB), NOSPLIT, $0-8
	MOVD p+0(FP), R8
	MOVW $-1, R11
	MOVW R11, 184(R8)
	MOVW ZR, 188(R8)

	MOVW 152(R8), R10
	CMP  $0, R10
	BLE  sat4_done
	LSL  $2, R10, R10

	MOVWU 160(R8), R11; VDUP R11, V15.S4
	MOVD  $·b3SignMask4(SB), R11; VLD1 (R11), [V14.B16]
	MOVD  $·b3One4(SB), R11;      VLD1 (R11), [V16.S4]
	MOVD  $·b3PosInf4(SB), R11;   VLD1 (R11), [V17.S4]

	MOVWU 104(R8), R11; VDUP R11, V18.S4 // nC.X
	MOVWU 108(R8), R11; VDUP R11, V19.S4 // nC.Y
	MOVWU 112(R8), R11; VDUP R11, V20.S4 // nC.Z
	MOVWU 116(R8), R11; VDUP R11, V21.S4 // nD.X
	MOVWU 120(R8), R11; VDUP R11, V22.S4 // nD.Y
	MOVWU 124(R8), R11; VDUP R11, V23.S4 // nD.Z
	MOVWU 128(R8), R11; VDUP R11, V24.S4 // dc.X
	MOVWU 132(R8), R11; VDUP R11, V25.S4 // dc.Y
	MOVWU 136(R8), R11; VDUP R11, V26.S4 // dc.Z
	MOVWU 140(R8), R11; VDUP R11, V27.S4 // pB.X
	MOVWU 144(R8), R11; VDUP R11, V28.S4 // pB.Y
	MOVWU 148(R8), R11; VDUP R11, V29.S4 // pB.Z

	MOVD $0, R9

sat4_loop:
	MOVD 48(R8), R0; ADD R9, R0, R0; VLD1 (R0), [V0.S4]
	MOVD 56(R8), R0; ADD R9, R0, R0; VLD1 (R0), [V1.S4]
	MOVD 64(R8), R0; ADD R9, R0, R0; VLD1 (R0), [V2.S4]

	// CBA = C.d -> V3
	VFMUL V0.S4, V18.S4, V3.S4
	VFMUL V1.S4, V19.S4, V4.S4; VFADD V4.S4, V3.S4, V3.S4
	VFMUL V2.S4, V20.S4, V4.S4; VFADD V4.S4, V3.S4, V3.S4

	// DBA = D.d -> V4
	VFMUL V0.S4, V21.S4, V4.S4
	VFMUL V1.S4, V22.S4, V5.S4; VFADD V5.S4, V4.S4, V4.S4
	VFMUL V2.S4, V23.S4, V5.S4; VFADD V5.S4, V4.S4, V4.S4

	// m1 = (CBA*DBA < EPS) -> V5
	VFMUL  V4.S4, V3.S4, V5.S4
	VFCMGT V5.S4, V15.S4, V5.S4

	// ADC = n0.DC -> V6
	MOVD 0(R8), R0;  ADD R9, R0, R0; VLD1 (R0), [V6.S4]; VFMUL V24.S4, V6.S4, V6.S4
	MOVD 8(R8), R0;  ADD R9, R0, R0; VLD1 (R0), [V7.S4]; VFMUL V25.S4, V7.S4, V7.S4; VFADD V7.S4, V6.S4, V6.S4
	MOVD 16(R8), R0; ADD R9, R0, R0; VLD1 (R0), [V7.S4]; VFMUL V26.S4, V7.S4, V7.S4; VFADD V7.S4, V6.S4, V6.S4

	// BDC = n1.DC -> V7
	MOVD 24(R8), R0; ADD R9, R0, R0; VLD1 (R0), [V7.S4]; VFMUL V24.S4, V7.S4, V7.S4
	MOVD 32(R8), R0; ADD R9, R0, R0; VLD1 (R0), [V8.S4]; VFMUL V25.S4, V8.S4, V8.S4; VFADD V8.S4, V7.S4, V7.S4
	MOVD 40(R8), R0; ADD R9, R0, R0; VLD1 (R0), [V8.S4]; VFMUL V26.S4, V8.S4, V8.S4; VFADD V8.S4, V7.S4, V7.S4

	// m2 = (ADC*BDC < EPS)
	VFMUL  V7.S4, V6.S4, V6.S4
	VFCMGT V6.S4, V15.S4, V6.S4
	VAND   V6.B16, V5.B16, V5.B16

	// m3 = (CBA*BDC < EPS)
	VFMUL  V3.S4, V7.S4, V7.S4
	VFCMGT V7.S4, V15.S4, V7.S4

	// notParallel = max(CBA*CBA, DBA*DBA) > tol
	VFMUL  V3.S4, V3.S4, V8.S4
	VFMUL  V4.S4, V4.S4, V9.S4
	VFMAX  V9.S4, V8.S4, V8.S4
	MOVD   96(R8), R0; ADD R9, R0, R0; VLD1 (R0), [V9.S4]
	VFCMGT V9.S4, V8.S4, V9.S4

	VAND V9.B16, V7.B16, V7.B16
	VAND V7.B16, V5.B16, V5.B16
	VMOV V5.D[0], R11
	VMOV V5.D[1], R12
	ORR  R11, R12, R13
	CBZ  R13, sat4_next

	// t = -CBA / (DBA - CBA) -> V6
	VFSUB V3.S4, V4.S4, V7.S4
	VEOR  V14.B16, V3.B16, V6.B16
	VFDIV V7.S4, V6.S4, V6.S4

	// n = C + t*(D - C) -> V7, V8, V9
	VFSUB V18.S4, V21.S4, V7.S4; VFMUL V6.S4, V7.S4, V7.S4; VFADD V18.S4, V7.S4, V7.S4
	VFSUB V19.S4, V22.S4, V8.S4; VFMUL V6.S4, V8.S4, V8.S4; VFADD V19.S4, V8.S4, V8.S4
	VFSUB V20.S4, V23.S4, V9.S4; VFMUL V6.S4, V9.S4, V9.S4; VFADD V20.S4, V9.S4, V9.S4

	VFMUL  V7.S4, V7.S4, V10.S4
	VFMUL  V8.S4, V8.S4, V11.S4; VFADD V11.S4, V10.S4, V10.S4
	VFMUL  V9.S4, V9.S4, V11.S4; VFADD V11.S4, V10.S4, V10.S4
	VFSQRT V10.S4, V10.S4
	VFDIV  V10.S4, V16.S4, V11.S4
	VFMUL  V11.S4, V7.S4, V7.S4
	VFMUL  V11.S4, V8.S4, V8.S4
	VFMUL  V11.S4, V9.S4, V9.S4

	// support = dot(av0 + pB, n) -> V10
	MOVD 72(R8), R0; ADD R9, R0, R0; VLD1 (R0), [V10.S4]; VFADD V27.S4, V10.S4, V10.S4; VFMUL V7.S4, V10.S4, V10.S4
	MOVD 80(R8), R0; ADD R9, R0, R0; VLD1 (R0), [V11.S4]; VFADD V28.S4, V11.S4, V11.S4; VFMUL V8.S4, V11.S4, V11.S4; VFADD V11.S4, V10.S4, V10.S4
	MOVD 88(R8), R0; ADD R9, R0, R0; VLD1 (R0), [V11.S4]; VFADD V29.S4, V11.S4, V11.S4; VFMUL V9.S4, V11.S4, V11.S4; VFADD V11.S4, V10.S4, V10.S4

	// separation = -blend(INF, support, mask)
	BLEND4(V17, V10, V5, V10, V11)
	VEOR V14.B16, V10.B16, V10.B16

	MOVWU  168(R8), R11; VDUP R11, V11.S4
	VFCMGT V11.S4, V10.S4, V11.S4
	VMOV   V11.D[0], R11
	VMOV   V11.D[1], R12
	ORR    R11, R12, R13
	CBZ    R13, sat4_next

	FMOVS 168(R8), F0
	FMOVS 164(R8), F1
	MOVW  156(R8), R14

sat4_lane0:
	SAT4_CHECK_LANE(0, sat4_t0, sat4_lane1)
sat4_lane1:
	SAT4_CHECK_LANE(1, sat4_t1, sat4_lane2)
sat4_lane2:
	SAT4_CHECK_LANE(2, sat4_t2, sat4_lane3)
sat4_lane3:
	SAT4_CHECK_LANE(3, sat4_t3, sat4_next)

sat4_next:
	ADD $16, R9
	CMP R10, R9
	BLT sat4_loop

sat4_done:
	RET

// ===========================================================================
// 5. b3FindHullSupportVertexW4Asm
// ===========================================================================

#define HSUP_LANE(lane, lblTake, lblNext) \
	VDUP     V6.S[lane], V2.S4 \
	FCVTZSSW F2, R11           \
	CMPW     $0, R11           \
	BLT      lblNext           \
	VDUP     V5.S[lane], V1.S4 \
	FCMPS    F0, F1            \
	BGT      lblTake           \
	BNE      lblNext           \
	BVS      lblNext           \
	CMPW     R0, R11           \
	BGE      lblNext           \
lblTake: \
	MOVW  R11, R0              \
	FMOVS F1, F0

// func b3FindHullSupportVertexW4Asm(vx, vy, vz *float32, loopCount int, dir *Vec3) int
TEXT ·b3FindHullSupportVertexW4Asm(SB), NOSPLIT, $0-48
	MOVD  dir+32(FP), R0
	MOVWU 0(R0), R11; VDUP R11, V0.S4
	MOVWU 4(R0), R11; VDUP R11, V1.S4
	MOVWU 8(R0), R11; VDUP R11, V2.S4

	MOVD $·b3FourF4(SB), R11;    VLD1 (R11), [V3.S4]
	MOVD $·b3IdxF4(SB), R11;     VLD1 (R11), [V4.S4]
	MOVD $·b3NegFltMax4(SB), R11; VLD1 (R11), [V5.S4]
	MOVD $·b3NegOne4(SB), R11;   VLD1 (R11), [V6.S4]

	MOVD vx+0(FP), R1
	MOVD vy+8(FP), R2
	MOVD vz+16(FP), R3
	MOVD loopCount+24(FP), R10
	LSL  $2, R10, R10
	MOVD $0, R9
	CMP  R10, R9
	BGE  hsup_reduce

hsup_loop:
	ADD R9, R1, R12; VLD1 (R12), [V7.S4];  VFMUL V0.S4, V7.S4, V7.S4
	ADD R9, R2, R12; VLD1 (R12), [V8.S4];  VFMUL V1.S4, V8.S4, V8.S4; VFADD V8.S4, V7.S4, V7.S4
	ADD R9, R3, R12; VLD1 (R12), [V9.S4];  VFMUL V2.S4, V9.S4, V9.S4; VFADD V9.S4, V7.S4, V7.S4

	VFCMGT V5.S4, V7.S4, V8.S4
	BLEND4(V5, V7, V8, V9, V10)
	VMOV   V9.B16, V5.B16
	BLEND4(V6, V4, V8, V9, V10)
	VMOV   V9.B16, V6.B16

	VFADD V3.S4, V4.S4, V4.S4
	ADD   $16, R9
	CMP   R10, R9
	BLT   hsup_loop

hsup_reduce:
	MOVD  $-1, R0
	MOVD  $·b3NegFltMax4(SB), R11
	FMOVS (R11), F0

	HSUP_LANE(0, hsup_t0, hsup_l1)
hsup_l1:
	HSUP_LANE(1, hsup_t1, hsup_l2)
hsup_l2:
	HSUP_LANE(2, hsup_t2, hsup_l3)
hsup_l3:
	HSUP_LANE(3, hsup_t3, hsup_done)
hsup_done:
	MOVW R0, R0
	MOVD R0, ret+40(FP)
	RET

// ===========================================================================
// 6. b3MeshEncodeRingEntriesW4Asm
// ===========================================================================

// func b3MeshEncodeRingEntriesW4Asm(xs, ys, zs *float32, count int)
TEXT ·b3MeshEncodeRingEntriesW4Asm(SB), NOSPLIT, $0-32
	MOVD count+24(FP), R10
	CMP  $0, R10
	BLE  oct_done
	LSL  $2, R10, R10

	MOVD xs+0(FP), R1
	MOVD ys+8(FP), R2
	MOVD zs+16(FP), R3
	MOVD $0, R9

	VEOR V11.B16, V11.B16, V11.B16
	MOVD $·b3One4(SB), R11;      VLD1 (R11), [V12.S4]
	MOVD $·b3NegOne4(SB), R11;   VLD1 (R11), [V13.S4]
	MOVD $·b3SignMask4(SB), R11; VLD1 (R11), [V14.B16]
	MOVD $·b3OctScale4(SB), R11; VLD1 (R11), [V15.S4]
	MOVD $·b3Half4(SB), R11;     VLD1 (R11), [V10.S4]

oct_loop:
	ADD R9, R1, R12; VLD1 (R12), [V0.S4]
	ADD R9, R2, R12; VLD1 (R12), [V1.S4]
	ADD R9, R3, R12; VLD1 (R12), [V2.S4]

	VBIC  V14.B16, V0.B16, V3.B16
	VBIC  V14.B16, V1.B16, V4.B16
	VFADD V4.S4, V3.S4, V3.S4
	VBIC  V14.B16, V2.B16, V4.B16
	VFADD V4.S4, V3.S4, V3.S4

	VFDIV V3.S4, V0.S4, V0.S4
	VFDIV V3.S4, V1.S4, V1.S4

	VBIC   V14.B16, V1.B16, V4.B16
	VFSUB  V4.S4, V12.S4, V5.S4
	VFCMGT V0.S4, V11.S4, V6.S4 // 0 > ox <=> ox < 0
	BLEND4(V12, V13, V6, V7, V8)
	VFMUL  V7.S4, V5.S4, V5.S4

	VBIC   V14.B16, V0.B16, V4.B16
	VFSUB  V4.S4, V12.S4, V6.S4
	VFCMGT V1.S4, V11.S4, V7.S4
	BLEND4(V12, V13, V7, V8, V9)
	VFMUL  V8.S4, V6.S4, V6.S4

	VFCMGT V2.S4, V11.S4, V2.S4 // nz < 0
	BLEND4(V0, V5, V2, V7, V9)
	BLEND4(V1, V6, V2, V8, V9)

	VFADD V12.S4, V7.S4, V7.S4
	VFMUL V15.S4, V7.S4, V7.S4
	VFADD V10.S4, V7.S4, V7.S4
	ADD   R9, R1, R12; VST1 [V7.S4], (R12)

	VFADD V12.S4, V8.S4, V8.S4
	VFMUL V15.S4, V8.S4, V8.S4
	VFADD V10.S4, V8.S4, V8.S4
	ADD   R9, R2, R12; VST1 [V8.S4], (R12)

	ADD $16, R9
	CMP R10, R9
	BLT oct_loop

oct_done:
	RET

// ===========================================================================
// 7. b3MeshComputeDihedralAnglesW4Asm
// ===========================================================================

// func b3MeshComputeDihedralAnglesW4Asm(ys, xs, lenSqs *float32, count int)
TEXT ·b3MeshComputeDihedralAnglesW4Asm(SB), NOSPLIT, $0-32
	MOVD count+24(FP), R10
	CMP  $0, R10
	BLE  dih_done
	LSL  $2, R10, R10

	MOVD ys+0(FP), R1
	MOVD xs+8(FP), R2
	MOVD lenSqs+16(FP), R3
	MOVD $0, R9

	VEOR V14.B16, V14.B16, V14.B16
	MOVD $·b3SignMask4(SB), R11; VLD1 (R11), [V15.B16]
	MOVD $·b3AtanC0(SB), R11;    VLD1 (R11), [V16.S4]
	MOVD $·b3AtanC1(SB), R11;    VLD1 (R11), [V17.S4]
	MOVD $·b3AtanC2(SB), R11;    VLD1 (R11), [V18.S4]
	MOVD $·b3AtanC3(SB), R11;    VLD1 (R11), [V19.S4]
	MOVD $·b3HalfPi4(SB), R11;   VLD1 (R11), [V20.S4]
	MOVD $·b3Pi4(SB), R11;       VLD1 (R11), [V21.S4]

dih_loop:
	ADD    R9, R3, R12; VLD1 (R12), [V1.S4]
	VFSQRT V1.S4, V1.S4
	ADD    R9, R2, R12; VLD1 (R12), [V2.S4]
	VFMUL  V2.S4, V1.S4, V1.S4
	ADD    R9, R1, R12; VLD1 (R12), [V0.S4]

	VBIC V15.B16, V1.B16, V2.B16 // ax
	VBIC V15.B16, V0.B16, V3.B16 // ay

	VFMAX V2.S4, V3.S4, V4.S4
	VFMIN V2.S4, V3.S4, V5.S4
	VFDIV V4.S4, V5.S4, V5.S4    // a = min/max

	VFMUL V5.S4, V5.S4, V6.S4    // a2
	VFMUL V5.S4, V6.S4, V7.S4    // a3
	VFMUL V6.S4, V6.S4, V8.S4    // a4

	VFMUL V8.S4, V17.S4, V9.S4
	VFADD V16.S4, V9.S4, V9.S4   // r = c1*a4 + c0

	VFMUL V8.S4, V18.S4, V10.S4
	VFSUB V19.S4, V10.S4, V10.S4 // c2*a4 - c3

	VFMUL V6.S4, V9.S4, V9.S4
	VFADD V10.S4, V9.S4, V9.S4
	VFMUL V7.S4, V9.S4, V9.S4
	VFADD V5.S4, V9.S4, V9.S4

	VFSUB  V9.S4, V20.S4, V10.S4
	VFCMGT V2.S4, V3.S4, V11.S4  // ay > ax
	BLEND4(V9, V10, V11, V12, V13)
	VMOV   V12.B16, V9.B16

	VFSUB  V9.S4, V21.S4, V10.S4
	VFCMGT V1.S4, V14.S4, V11.S4 // x < 0
	BLEND4(V9, V10, V11, V12, V13)
	VMOV   V12.B16, V9.B16

	VEOR   V15.B16, V9.B16, V10.B16
	VFCMGT V0.S4, V14.S4, V11.S4 // y < 0
	BLEND4(V9, V10, V11, V12, V13)
	VMOV   V12.B16, V9.B16

	VFADD  V3.S4, V2.S4, V2.S4
	VFCMGT V14.S4, V2.S4, V2.S4  // nonZero = ax + ay > 0
	VAND   V2.B16, V9.B16, V2.B16
	ADD    R9, R1, R12; VST1 [V2.S4], (R12)

	ADD $16, R9
	CMP R10, R9
	BLT dih_loop

dih_done:
	RET

// ===========================================================================
// 8. b3MeshPrimitiveBoundsW4Asm & b3MeshPrimitiveCenterBoundsW4Asm
// ===========================================================================

// func b3MeshPrimitiveBoundsW4Asm(prims *b3Primitive, count int, out *AABB)
TEXT ·b3MeshPrimitiveBoundsW4Asm(SB), NOSPLIT, $0-24
	MOVD prims+0(FP), R1
	MOVD count+8(FP), R2
	MOVD out+16(FP), R3

	MOVD $·b3FltMax4(SB), R11;    VLD1 (R11), [V0.S4]
	MOVD $·b3NegFltMax4(SB), R11; VLD1 (R11), [V1.S4]

	CMP $0, R2
	BLE pb_store

pb_loop:
	LOADV3(R1, F2, V2, R10)
	ADD   $12, R1, R11
	LOADV3(R11, F3, V3, R10)
	VFMIN V2.S4, V0.S4, V0.S4
	VFMAX V3.S4, V1.S4, V1.S4
	ADD   $56, R1
	SUB   $1, R2
	CBNZ  R2, pb_loop

pb_store:
	FMOVD F0, (R3)
	VMOV  V0.S[2], R10; MOVW R10, 8(R3)
	FMOVD F1, 12(R3)
	VMOV  V1.S[2], R10; MOVW R10, 20(R3)
	RET

// func b3MeshPrimitiveCenterBoundsW4Asm(prims *b3Primitive, count int, out *AABB)
TEXT ·b3MeshPrimitiveCenterBoundsW4Asm(SB), NOSPLIT, $0-24
	MOVD prims+0(FP), R1
	MOVD count+8(FP), R2
	MOVD out+16(FP), R3

	CMP $0, R2
	BLE pcb_empty
	ADD $24, R1, R11
	LOADV3(R11, F0, V0, R10)
	VMOV V0.B16, V1.B16
	ADD  $56, R1
	SUB  $1, R2
	BLE  pcb_store

pcb_loop:
	ADD   $24, R1, R11
	LOADV3(R11, F2, V2, R10)
	VFMIN V2.S4, V0.S4, V0.S4
	VFMAX V2.S4, V1.S4, V1.S4
	ADD   $56, R1
	SUB   $1, R2
	CBNZ  R2, pcb_loop

pcb_store:
	FMOVD F0, (R3)
	VMOV  V0.S[2], R10; MOVW R10, 8(R3)
	FMOVD F1, 12(R3)
	VMOV  V1.S[2], R10; MOVW R10, 20(R3)
	RET

pcb_empty:
	MOVD  $·b3FltMax4(SB), R11;    VLD1 (R11), [V0.S4]
	MOVD  $·b3NegFltMax4(SB), R11; VLD1 (R11), [V1.S4]
	B     pcb_store

// ===========================================================================
// 9. b3MeshTransformCull4Asm
// ===========================================================================

// func b3MeshTransformCull4Asm(p *b3MeshCullParams) uint32
TEXT ·b3MeshTransformCull4Asm(SB), NOSPLIT, $0-12
	MOVD p+0(FP), R0

	MOVWU 0(R0), R11;  VDUP R11, V10.S4
	MOVWU 12(R0), R11; VDUP R11, V11.S4
	MOVWU 24(R0), R11; VDUP R11, V12.S4
	MOVWU 36(R0), R11; VDUP R11, V13.S4
	MOVWU 4(R0), R11;  VDUP R11, V14.S4
	MOVWU 16(R0), R11; VDUP R11, V15.S4
	MOVWU 28(R0), R11; VDUP R11, V16.S4
	MOVWU 40(R0), R11; VDUP R11, V17.S4
	MOVWU 8(R0), R11;  VDUP R11, V18.S4
	MOVWU 20(R0), R11; VDUP R11, V19.S4
	MOVWU 32(R0), R11; VDUP R11, V20.S4
	MOVWU 44(R0), R11; VDUP R11, V21.S4

	MOVD $0, R1
	ADD  $80, R0, R2
	ADD  $224, R0, R3

mc_loop:
	MOVWU 0(R2), R11;  VMOV R11, V0.S[0]
	MOVWU 12(R2), R11; VMOV R11, V0.S[1]
	MOVWU 24(R2), R11; VMOV R11, V0.S[2]
	MOVWU 36(R2), R11; VMOV R11, V0.S[3]

	MOVWU 4(R2), R11;  VMOV R11, V1.S[0]
	MOVWU 16(R2), R11; VMOV R11, V1.S[1]
	MOVWU 28(R2), R11; VMOV R11, V1.S[2]
	MOVWU 40(R2), R11; VMOV R11, V1.S[3]

	MOVWU 8(R2), R11;  VMOV R11, V2.S[0]
	MOVWU 20(R2), R11; VMOV R11, V2.S[1]
	MOVWU 32(R2), R11; VMOV R11, V2.S[2]
	MOVWU 44(R2), R11; VMOV R11, V2.S[3]

	VFMUL V10.S4, V0.S4, V3.S4
	VFMUL V11.S4, V1.S4, V4.S4; VFADD V4.S4, V3.S4, V3.S4
	VFMUL V12.S4, V2.S4, V4.S4; VFADD V4.S4, V3.S4, V3.S4
	VFADD V13.S4, V3.S4, V3.S4
	VST1  [V3.S4], (R3)

	VFMUL V14.S4, V0.S4, V3.S4
	VFMUL V15.S4, V1.S4, V4.S4; VFADD V4.S4, V3.S4, V3.S4
	VFMUL V16.S4, V2.S4, V4.S4; VFADD V4.S4, V3.S4, V3.S4
	VFADD V17.S4, V3.S4, V3.S4
	ADD   $48, R3, R4; VST1 [V3.S4], (R4)

	VFMUL V18.S4, V0.S4, V3.S4
	VFMUL V19.S4, V1.S4, V4.S4; VFADD V4.S4, V3.S4, V3.S4
	VFMUL V20.S4, V2.S4, V4.S4; VFADD V4.S4, V3.S4, V3.S4
	VFADD V21.S4, V3.S4, V3.S4
	ADD   $96, R3, R4; VST1 [V3.S4], (R4)

	ADD $48, R2
	ADD $16, R3
	ADD $1, R1
	CMP $3, R1
	BLT mc_loop

	MOVW 76(R0), R11
	CBZ  R11, mc_no_hull

	MOVWU 72(R0), R11; VDUP R11, V10.S4

	// X axis
	ADD   $224, R0, R4; VLD1 (R4), [V0.S4]
	ADD   $240, R0, R4; VLD1 (R4), [V1.S4]
	ADD   $256, R0, R4; VLD1 (R4), [V2.S4]
	VFMIN V2.S4, V1.S4, V3.S4; VFMIN V0.S4, V3.S4, V3.S4; VFSUB V10.S4, V3.S4, V3.S4
	VFMAX V2.S4, V1.S4, V4.S4; VFMAX V0.S4, V4.S4, V4.S4; VFADD V10.S4, V4.S4, V4.S4
	MOVWU  48(R0), R11; VDUP R11, V5.S4; VFCMGT V4.S4, V5.S4, V4.S4 // maxX < hullLower.X
	MOVWU  60(R0), R11; VDUP R11, V5.S4; VFCMGT V5.S4, V3.S4, V5.S4 // hullUpper.X < minX
	VORR   V5.B16, V4.B16, V4.B16

	// Y axis
	ADD   $272, R0, R4; VLD1 (R4), [V0.S4]
	ADD   $288, R0, R4; VLD1 (R4), [V1.S4]
	ADD   $304, R0, R4; VLD1 (R4), [V2.S4]
	VFMIN V2.S4, V1.S4, V3.S4; VFMIN V0.S4, V3.S4, V3.S4; VFSUB V10.S4, V3.S4, V3.S4
	VFMAX V2.S4, V1.S4, V5.S4; VFMAX V0.S4, V5.S4, V5.S4; VFADD V10.S4, V5.S4, V5.S4
	MOVWU  52(R0), R11; VDUP R11, V6.S4; VFCMGT V5.S4, V6.S4, V5.S4
	MOVWU  64(R0), R11; VDUP R11, V6.S4; VFCMGT V6.S4, V3.S4, V6.S4
	VORR   V6.B16, V5.B16, V5.B16
	VORR   V5.B16, V4.B16, V4.B16

	// Z axis
	ADD   $320, R0, R4; VLD1 (R4), [V0.S4]
	ADD   $336, R0, R4; VLD1 (R4), [V1.S4]
	ADD   $352, R0, R4; VLD1 (R4), [V2.S4]
	VFMIN V2.S4, V1.S4, V3.S4; VFMIN V0.S4, V3.S4, V3.S4; VFSUB V10.S4, V3.S4, V3.S4
	VFMAX V2.S4, V1.S4, V5.S4; VFMAX V0.S4, V5.S4, V5.S4; VFADD V10.S4, V5.S4, V5.S4
	MOVWU  56(R0), R11; VDUP R11, V6.S4; VFCMGT V5.S4, V6.S4, V5.S4
	MOVWU  68(R0), R11; VDUP R11, V6.S4; VFCMGT V6.S4, V3.S4, V6.S4
	VORR   V6.B16, V5.B16, V5.B16
	VORR   V5.B16, V4.B16, V4.B16

	MOVD $·b3BitMask4(SB), R11
	VLD1 (R11), [V6.S4]
	VAND V6.B16, V4.B16, V4.B16
	VMOV V4.D[0], R10
	VMOV V4.D[1], R11
	LSR  $32, R10, R12
	ORR  R10, R12, R10
	LSR  $32, R11, R12
	ORR  R11, R12, R11
	ORR  R11, R10, R10
	AND  $0xF, R10, R10
	MOVW R10, ret+8(FP)
	RET

mc_no_hull:
	MOVW ZR, ret+8(FP)
	RET
