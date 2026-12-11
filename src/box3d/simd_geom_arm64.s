// SPDX-FileCopyrightText: 2026 Erin Catto
// SPDX-License-Identifier: MIT
//
// ARM64 NEON 3-vector (b3V32) geometry kernels matching src/simd_neon.h and src/simd.c.

//go:build arm64 && go1.27

#include "textflag.h"

// Load 3 floats from (ptr) into Vd = {x, y, z, 0.0f} without over-reading past byte 11.
#define LOADV(ptr, Fd, Vd, Rtmp) \
	FMOVD (ptr), Fd      \
	MOVWU 8(ptr), Rtmp   \
	VMOV  Rtmp, Vd.S[2]

// Cross product using tbl3021 (VtblA) and tbl3102 (VtblB): dst = a x b.
#define CROSSV(Va, Vb, Vdst, Vt1, Vt2, Vt3, VtblA, VtblB) \
	VTBL  VtblA.B16, [Va.B16], Vdst.B16 \
	VTBL  VtblB.B16, [Vb.B16], Vt1.B16  \
	VFMUL Vt1.S4, Vdst.S4, Vdst.S4      \
	VTBL  VtblB.B16, [Va.B16], Vt2.B16  \
	VTBL  VtblA.B16, [Vb.B16], Vt3.B16  \
	VFMUL Vt3.S4, Vt2.S4, Vt2.S4        \
	VFSUB Vt2.S4, Vdst.S4, Vdst.S4

// Modified cross product: dst = {ay*bz + az*by, az*bx + ax*bz, ax*by + ay*bx, ...}
#define MODCROSSV(Va, Vb, Vdst, Vt1, Vt2, Vt3, VtblA, VtblB) \
	VTBL  VtblA.B16, [Va.B16], Vdst.B16 \
	VTBL  VtblB.B16, [Vb.B16], Vt1.B16  \
	VFMUL Vt1.S4, Vdst.S4, Vdst.S4      \
	VTBL  VtblB.B16, [Va.B16], Vt2.B16  \
	VTBL  VtblA.B16, [Vb.B16], Vt3.B16  \
	VFMUL Vt3.S4, Vt2.S4, Vt2.S4        \
	VFADD Vt2.S4, Vdst.S4, Vdst.S4

// Dot3 splat: dst = splat((a.x*b.x + a.y*b.y) + a.z*b.z), exact left-to-right IEEE-754 order.
#define DOT3V(Va, Vb, Vdst, Vt1, Vt2) \
	VFMUL Va.S4, Vb.S4, Vdst.S4    \
	VDUP  Vdst.S[1], Vt1.S4        \
	VDUP  Vdst.S[2], Vt2.S4        \
	VDUP  Vdst.S[0], Vdst.S4       \
	VFADD Vt1.S4, Vdst.S4, Vdst.S4 \
	VFADD Vt2.S4, Vdst.S4, Vdst.S4

// Abs: max(0 - src, src), exact match to simd_sse2/neon b3AbsV.
#define ABSV(Vsrc, Vzero, Vdst, Vtmp) \
	VFSUB Vsrc.S4, Vzero.S4, Vtmp.S4 \
	VFMAX Vtmp.S4, Vsrc.S4, Vdst.S4

DATA ·b3Half4(SB)/4, $0x3f000000
DATA ·b3Half4+4(SB)/4, $0x3f000000
DATA ·b3Half4+8(SB)/4, $0x3f000000
DATA ·b3Half4+12(SB)/4, $0x3f000000
GLOBL ·b3Half4(SB), RODATA|NOPTR, $16

DATA ·b3One4(SB)/4, $0x3f800000
DATA ·b3One4+4(SB)/4, $0x3f800000
DATA ·b3One4+8(SB)/4, $0x3f800000
DATA ·b3One4+12(SB)/4, $0x3f800000
GLOBL ·b3One4(SB), RODATA|NOPTR, $16

DATA ·b3Two4(SB)/4, $0x40000000
DATA ·b3Two4+4(SB)/4, $0x40000000
DATA ·b3Two4+8(SB)/4, $0x40000000
DATA ·b3Two4+12(SB)/4, $0x40000000
GLOBL ·b3Two4(SB), RODATA|NOPTR, $16

// Swizzle byte tables: 3021 = {y,z,x,w}, 3102 = {z,x,y,w}
DATA ·b3Tbl3021(SB)/4, $0x07060504
DATA ·b3Tbl3021+4(SB)/4, $0x0b0a0908
DATA ·b3Tbl3021+8(SB)/4, $0x03020100
DATA ·b3Tbl3021+12(SB)/4, $0x0f0e0d0c
GLOBL ·b3Tbl3021(SB), RODATA|NOPTR, $16

DATA ·b3Tbl3102(SB)/4, $0x0b0a0908
DATA ·b3Tbl3102+4(SB)/4, $0x03020100
DATA ·b3Tbl3102+8(SB)/4, $0x07060504
DATA ·b3Tbl3102+12(SB)/4, $0x0f0e0d0c
GLOBL ·b3Tbl3102(SB), RODATA|NOPTR, $16

// func b3OverlapAABBVAsm(a, b *AABB) bool
TEXT ·b3OverlapAABBVAsm(SB), NOSPLIT, $0-17
	MOVD a+0(FP), R0
	MOVD b+8(FP), R1

	LOADV(R0, F0, V0, R2)
	ADD   $12, R0, R3
	LOADV(R3, F1, V1, R2)
	LOADV(R1, F2, V2, R2)
	ADD   $12, R1, R3
	LOADV(R3, F3, V3, R2)

	// (aMin <= bMax) & (bMin <= aMax) -> FCMGE(lhs=bMax, rhs=aMin)
	VFCMGE V0.S4, V3.S4, V0.S4
	VFCMGE V2.S4, V1.S4, V2.S4
	VAND   V2.B16, V0.B16, V0.B16

	VMOV  V0.D[0], R4
	VMOV  V0.D[1], R5
	MOVWU R5, R5
	CMP   $-1, R4
	CSET  EQ, R6
	MOVD  $0xFFFFFFFF, R7
	CMP   R7, R5
	CSET  EQ, R8
	AND   R8, R6
	MOVB  R6, ret+16(FP)
	RET

// func b3TestBoundsOverlapAsm(min1, max1, min2, max2 *Vec3) bool
TEXT ·b3TestBoundsOverlapAsm(SB), NOSPLIT, $0-33
	MOVD min1+0(FP), R0
	MOVD max1+8(FP), R1
	MOVD min2+16(FP), R2
	MOVD max2+24(FP), R3

	LOADV(R0, F0, V0, R4)
	LOADV(R1, F1, V1, R4)
	LOADV(R2, F2, V2, R4)
	LOADV(R3, F3, V3, R4)

	VFSUB  V1.S4, V2.S4, V2.S4
	VFSUB  V3.S4, V0.S4, V0.S4
	VFMAX  V0.S4, V2.S4, V2.S4
	VEOR   V4.B16, V4.B16, V4.B16
	VFCMGE V2.S4, V4.S4, V2.S4

	VMOV  V2.D[0], R4
	VMOV  V2.D[1], R5
	MOVWU R5, R5
	CMP   $-1, R4
	CSET  EQ, R6
	MOVD  $0xFFFFFFFF, R7
	CMP   R7, R5
	CSET  EQ, R8
	AND   R8, R6
	MOVB  R6, ret+32(FP)
	RET

// func b3TestBoundsRayOverlapAsm(nodeMin, nodeMax, rayStart, rayDelta *Vec3) bool
TEXT ·b3TestBoundsRayOverlapAsm(SB), NOSPLIT, $0-33
	MOVD nodeMin+0(FP), R0
	MOVD nodeMax+8(FP), R1
	MOVD rayStart+16(FP), R2
	MOVD rayDelta+24(FP), R3

	LOADV(R0, F0, V0, R4)
	LOADV(R1, F1, V1, R4)
	LOADV(R2, F2, V2, R4)
	LOADV(R3, F3, V3, R4)

	MOVD $·b3Tbl3021(SB), R4
	VLD1 (R4), [V20.B16]
	MOVD $·b3Tbl3102(SB), R4
	VLD1 (R4), [V21.B16]
	MOVD $·b3Half4(SB), R4
	VLD1 (R4), [V12.S4]

	VFADD V1.S4, V0.S4, V4.S4
	VFMUL V12.S4, V4.S4, V4.S4
	VFSUB V4.S4, V1.S4, V1.S4
	VFSUB V4.S4, V2.S4, V2.S4

	VEOR V10.B16, V10.B16, V10.B16
	CROSSV(V3, V2, V5, V6, V7, V8, V20, V21)
	ABSV(V5, V10, V5, V13)

	ABSV(V3, V10, V9, V13)
	MODCROSSV(V9, V1, V6, V7, V8, V11, V20, V21)

	VFSUB  V6.S4, V5.S4, V5.S4
	VFCMGE V5.S4, V10.S4, V5.S4

	VMOV  V5.D[0], R4
	VMOV  V5.D[1], R5
	MOVWU R5, R5
	CMP   $-1, R4
	CSET  EQ, R6
	MOVD  $0xFFFFFFFF, R7
	CMP   R7, R5
	CSET  EQ, R8
	AND   R8, R6
	MOVB  R6, ret+32(FP)
	RET

// func b3TestBoundsTriangleOverlapAsm(nodeCenter, nodeExtent, v1, v2, v3 *Vec3) bool
TEXT ·b3TestBoundsTriangleOverlapAsm(SB), NOSPLIT, $0-41
	MOVD nodeCenter+0(FP), R0
	MOVD nodeExtent+8(FP), R1
	MOVD v1+16(FP), R2
	MOVD v2+24(FP), R3
	MOVD v3+32(FP), R4

	LOADV(R0, F0, V0, R5)
	LOADV(R1, F1, V1, R5)
	LOADV(R2, F2, V2, R5)
	LOADV(R3, F3, V3, R5)
	LOADV(R4, F4, V4, R5)

	MOVD $·b3Tbl3021(SB), R5
	VLD1 (R5), [V20.B16]
	MOVD $·b3Tbl3102(SB), R5
	VLD1 (R5), [V21.B16]

	VFSUB V0.S4, V2.S4, V2.S4
	VFSUB V0.S4, V3.S4, V3.S4
	VFSUB V0.S4, V4.S4, V4.S4

	VEOR V15.B16, V15.B16, V15.B16

	VFMIN V4.S4, V3.S4, V5.S4
	VFMIN V2.S4, V5.S4, V5.S4
	VFSUB V1.S4, V5.S4, V5.S4

	VFMAX V4.S4, V3.S4, V6.S4
	VFMAX V2.S4, V6.S4, V6.S4
	VFADD V1.S4, V6.S4, V6.S4
	VFSUB V6.S4, V15.S4, V7.S4
	VFMAX V7.S4, V5.S4, V5.S4

	VFCMGT V15.S4, V5.S4, V7.S4
	VMOV   V7.D[0], R6
	VMOV   V7.D[1], R7
	MOVWU  R7, R7
	ORR    R6, R7, R8
	CBNZ   R8, tri_false

	VFSUB V2.S4, V3.S4, V5.S4
	VFSUB V3.S4, V4.S4, V6.S4
	VFSUB V4.S4, V2.S4, V7.S4

	CROSSV(V5, V6, V8, V9, V10, V11, V20, V21)
	DOT3V(V8, V2, V9, V10, V11)
	ABSV(V9, V15, V9, V12)
	ABSV(V8, V15, V10, V12)
	DOT3V(V10, V1, V11, V12, V13)
	VFSUB  V11.S4, V9.S4, V9.S4
	VFCMGT V15.S4, V9.S4, V10.S4
	VMOV   V10.D[0], R6
	VMOV   V10.D[1], R7
	MOVWU  R7, R7
	ORR    R6, R7, R8
	CBNZ   R8, tri_false

	MOVD $·b3Two4(SB), R5
	VLD1 (R5), [V14.S4]

	// SAT Edge 1
	VFADD V4.S4, V2.S4, V8.S4
	CROSSV(V5, V8, V9, V10, V11, V12, V20, V21)
	ABSV(V9, V15, V9, V13)
	CROSSV(V5, V7, V10, V11, V12, V13, V20, V21)
	ABSV(V10, V15, V10, V13)
	VFSUB V10.S4, V9.S4, V9.S4
	ABSV(V5, V15, V10, V13)
	MODCROSSV(V10, V1, V11, V12, V13, V8, V20, V21)
	VFMUL  V14.S4, V11.S4, V11.S4
	VFSUB  V11.S4, V9.S4, V9.S4
	VFCMGT V15.S4, V9.S4, V10.S4
	VMOV   V10.D[0], R6
	VMOV   V10.D[1], R7
	MOVWU  R7, R7
	ORR    R6, R7, R8
	CBNZ   R8, tri_false

	// SAT Edge 2
	VFADD V3.S4, V2.S4, V8.S4
	CROSSV(V6, V8, V9, V10, V11, V12, V20, V21)
	ABSV(V9, V15, V9, V13)
	CROSSV(V6, V5, V10, V11, V12, V13, V20, V21)
	ABSV(V10, V15, V10, V13)
	VFSUB V10.S4, V9.S4, V9.S4
	ABSV(V6, V15, V10, V13)
	MODCROSSV(V10, V1, V11, V12, V13, V8, V20, V21)
	VFMUL  V14.S4, V11.S4, V11.S4
	VFSUB  V11.S4, V9.S4, V9.S4
	VFCMGT V15.S4, V9.S4, V10.S4
	VMOV   V10.D[0], R6
	VMOV   V10.D[1], R7
	MOVWU  R7, R7
	ORR    R6, R7, R8
	CBNZ   R8, tri_false

	// SAT Edge 3
	VFADD V4.S4, V3.S4, V8.S4
	CROSSV(V7, V8, V9, V10, V11, V12, V20, V21)
	ABSV(V9, V15, V9, V13)
	CROSSV(V7, V6, V10, V11, V12, V13, V20, V21)
	ABSV(V10, V15, V10, V13)
	VFSUB V10.S4, V9.S4, V9.S4
	ABSV(V7, V15, V10, V13)
	MODCROSSV(V10, V1, V11, V12, V13, V8, V20, V21)
	VFMUL  V14.S4, V11.S4, V11.S4
	VFSUB  V11.S4, V9.S4, V9.S4
	VFCMGT V15.S4, V9.S4, V10.S4
	VMOV   V10.D[0], R6
	VMOV   V10.D[1], R7
	MOVWU  R7, R7
	ORR    R6, R7, R8
	CBNZ   R8, tri_false

	MOVD $1, R0
	MOVB R0, ret+40(FP)
	RET

tri_false:
	MOVB ZR, ret+40(FP)
	RET

// func b3IntersectRayTriangleAsm(rayStart, rayDelta, v1, v2, v3 *Vec3) float32
TEXT ·b3IntersectRayTriangleAsm(SB), NOSPLIT, $0-44
	MOVD rayStart+0(FP), R0
	MOVD rayDelta+8(FP), R1
	MOVD v1+16(FP), R2
	MOVD v2+24(FP), R3
	MOVD v3+32(FP), R4

	LOADV(R0, F0, V0, R5)
	LOADV(R1, F1, V1, R5)
	LOADV(R2, F2, V2, R5)
	LOADV(R3, F3, V3, R5)
	LOADV(R4, F4, V4, R5)

	MOVD $·b3Tbl3021(SB), R5
	VLD1 (R5), [V20.B16]
	MOVD $·b3Tbl3102(SB), R5
	VLD1 (R5), [V21.B16]
	MOVD $·b3Half4(SB), R5
	VLD1 (R5), [V14.S4]
	VEOR V15.B16, V15.B16, V15.B16

	// normal1 in V5
	VFSUB V3.S4, V4.S4, V8.S4
	VFADD V4.S4, V3.S4, V9.S4
	VFMUL V14.S4, V9.S4, V9.S4
	VFSUB V0.S4, V9.S4, V9.S4
	CROSSV(V8, V9, V5, V10, V11, V12, V20, V21)

	// normal2 in V6
	VFSUB V4.S4, V2.S4, V8.S4
	VFADD V2.S4, V4.S4, V9.S4
	VFMUL V14.S4, V9.S4, V9.S4
	VFSUB V0.S4, V9.S4, V9.S4
	CROSSV(V8, V9, V6, V10, V11, V12, V20, V21)

	// normal3 in V7
	VFSUB V2.S4, V3.S4, V8.S4
	VFADD V3.S4, V2.S4, V9.S4
	VFMUL V14.S4, V9.S4, V9.S4
	VFSUB V0.S4, V9.S4, V9.S4
	CROSSV(V8, V9, V7, V10, V11, V12, V20, V21)

	// Transpose 3x3 from rows V5, V6, V7 -> cols V5(x), V6(y), V7(z)
	VZIP1 V6.S4, V5.S4, V8.S4          // {n1.x, n2.x, n1.y, n2.y}
	VZIP2 V6.S4, V5.S4, V9.S4          // {n1.z, n2.z, ...}
	VEXT  $8, V8.B16, V8.B16, V10.B16  // {n1.y, n2.y, n1.x, n2.x}
	VMOV  V7.S[0], V8.S[2]
	VMOV  V7.S[1], V10.S[2]
	VMOV  V7.S[2], V9.S[2]
	VMOV  V8.B16, V5.B16
	VMOV  V10.B16, V6.B16
	VMOV  V9.B16, V7.B16

	VDUP  V1.S[0], V8.S4
	VFMUL V8.S4, V5.S4, V5.S4
	VDUP  V1.S[1], V9.S4
	VFMUL V9.S4, V6.S4, V6.S4
	VFADD V6.S4, V5.S4, V5.S4
	VDUP  V1.S[2], V10.S4
	VFMUL V10.S4, V7.S4, V7.S4
	VFADD V7.S4, V5.S4, V5.S4

	VFCMGT V5.S4, V15.S4, V8.S4   // volumes < 0 <=> 0 > volumes
	VMOV   V8.D[0], R6
	VMOV   V8.D[1], R7
	MOVWU  R7, R7
	ORR    R6, R7, R8
	CBNZ   R8, ray_miss

	VFSUB V2.S4, V3.S4, V5.S4
	VFSUB V2.S4, V4.S4, V6.S4
	CROSSV(V5, V6, V7, V8, V9, V10, V20, V21)

	DOT3V(V7, V1, V8, V9, V10)
	VFCMGE V15.S4, V8.S4, V9.S4   // denom >= 0: back-facing or parallel
	VMOV   V9.D[0], R6
	VMOV   V9.D[1], R7
	MOVWU  R7, R7
	ORR    R6, R7, R8
	CBNZ   R8, ray_miss

	VFSUB V0.S4, V2.S4, V2.S4
	DOT3V(V7, V2, V9, V10, V11)
	VFDIV V8.S4, V9.S4, V9.S4

	VFCMGE V9.S4, V15.S4, V10.S4  // 0 >= t
	VMOV   V10.D[0], R6
	VMOV   V10.D[1], R7
	MOVWU  R7, R7
	ORR    R6, R7, R8
	CBNZ   R8, ray_miss

	MOVD  $·b3One4(SB), R5
	VLD1  (R5), [V10.S4]
	VFMIN V10.S4, V9.S4, V9.S4
	FMOVS F9, ret+40(FP)
	RET

ray_miss:
	FMOVS $1.0, F0
	FMOVS F0, ret+40(FP)
	RET
