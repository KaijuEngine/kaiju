// SPDX-FileCopyrightText: 2026 Erin Catto
// SPDX-License-Identifier: MIT
//
// SSE2 3-vector (b3V32) geometry kernels matching src/simd_sse2.h and src/simd.c.
// Note: Go's linker aligns 16-byte RODATA symbols to 8 bytes by default, so all
// SSE2 memory loads use MOVUPS (never MOVAPS or direct SSE2 ALU memory operands).

//go:build amd64

#include "textflag.h"

// Load 3 floats from (ptr) into reg = {x, y, z, 0.0f} without over-reading past byte 11.
#define LOADV(ptr, reg, tmp) \
	MOVQ    0(ptr), reg      \
	MOVSS   8(ptr), tmp      \
	MOVLHPS tmp, reg

// Cross product: dst = a x b (clobbers t1, t2, t3).
#define CROSSV(a, b, dst, t1, t2, t3) \
	MOVAPS a, dst                     \
	SHUFPS $0xC9, dst, dst            \
	MOVAPS b, t1                      \
	SHUFPS $0xD2, t1, t1              \
	MULPS  t1, dst                    \
	MOVAPS a, t2                      \
	SHUFPS $0xD2, t2, t2              \
	MOVAPS b, t3                      \
	SHUFPS $0xC9, t3, t3              \
	MULPS  t3, t2                     \
	SUBPS  t2, dst

// Modified cross product: dst = {ay*bz + az*by, az*bx + ax*bz, ax*by + ay*bx, ...}
#define MODCROSSV(a, b, dst, t1, t2, t3) \
	MOVAPS a, dst                        \
	SHUFPS $0xC9, dst, dst               \
	MOVAPS b, t1                         \
	SHUFPS $0xD2, t1, t1                 \
	MULPS  t1, dst                       \
	MOVAPS a, t2                         \
	SHUFPS $0xD2, t2, t2                 \
	MOVAPS b, t3                         \
	SHUFPS $0xC9, t3, t3                 \
	MULPS  t3, t2                        \
	ADDPS  t2, dst

// Dot3 splat: dst = splat((a.x*b.x + a.y*b.y) + a.z*b.z), exact left-to-right IEEE-754 order.
#define DOT3V(a, b, dst, t1, t2) \
	MOVAPS a, dst                \
	MULPS  b, dst                \
	MOVAPS dst, t1               \
	SHUFPS $0x55, t1, t1         \
	MOVAPS dst, t2               \
	SHUFPS $0xAA, t2, t2         \
	SHUFPS $0x00, dst, dst       \
	ADDPS  t1, dst               \
	ADDPS  t2, dst

// Abs: dst = max(0 - src, src), safe when dst == src, exact match to simd_sse2.h:b3AbsV.
#define ABSV(src, zero, dst, tmp) \
	MOVAPS zero, tmp              \
	SUBPS  src, tmp               \
	MOVAPS src, dst               \
	MAXPS  tmp, dst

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

// func b3OverlapAABBVAsm(a, b *AABB) bool
TEXT ·b3OverlapAABBVAsm(SB), NOSPLIT, $0-17
	MOVQ   a+0(FP), AX
	MOVQ   b+8(FP), BX

	MOVUPS 0(AX), X0
	MOVUPS 8(AX), X1
	SHUFPS $0xF9, X1, X1

	MOVUPS 0(BX), X2
	MOVUPS 8(BX), X3
	SHUFPS $0xF9, X3, X3

	CMPPS  X3, X0, $2
	CMPPS  X1, X2, $2
	ANDPS  X2, X0
	MOVMSKPS X0, AX
	ANDL   $7, AX
	CMPL   AX, $7
	SETEQ  ret+16(FP)
	RET

// func b3TestBoundsOverlapAsm(min1, max1, min2, max2 *Vec3) bool
TEXT ·b3TestBoundsOverlapAsm(SB), NOSPLIT, $0-33
	MOVQ  min1+0(FP), AX
	MOVQ  max1+8(FP), BX
	MOVQ  min2+16(FP), CX
	MOVQ  max2+24(FP), DX

	LOADV(AX, X0, X4)
	LOADV(BX, X1, X4)
	LOADV(CX, X2, X4)
	LOADV(DX, X3, X4)

	SUBPS X1, X2
	SUBPS X3, X0
	MAXPS X0, X2
	XORPS X4, X4
	CMPPS X4, X2, $2
	MOVMSKPS X2, AX
	ANDL  $7, AX
	CMPL  AX, $7
	SETEQ ret+32(FP)
	RET

// func b3TestBoundsRayOverlapAsm(nodeMin, nodeMax, rayStart, rayDelta *Vec3) bool
TEXT ·b3TestBoundsRayOverlapAsm(SB), NOSPLIT, $0-33
	MOVQ  nodeMin+0(FP), AX
	MOVQ  nodeMax+8(FP), BX
	MOVQ  rayStart+16(FP), CX
	MOVQ  rayDelta+24(FP), DX

	LOADV(AX, X0, X4)
	LOADV(BX, X1, X4)
	LOADV(CX, X2, X4)
	LOADV(DX, X3, X4)

	MOVAPS X0, X4
	ADDPS  X1, X4
	MOVUPS ·b3Half4(SB), X12
	MULPS  X12, X4

	SUBPS  X4, X1
	SUBPS  X4, X2

	XORPS  X10, X10

	CROSSV(X3, X2, X5, X6, X7, X8)
	ABSV(X5, X10, X5, X13)

	ABSV(X3, X10, X9, X13)
	MODCROSSV(X9, X1, X6, X7, X8, X11)

	SUBPS  X6, X5
	CMPPS  X10, X5, $2
	MOVMSKPS X5, AX
	ANDL   $7, AX
	CMPL   AX, $7
	SETEQ  ret+32(FP)
	RET

// func b3TestBoundsTriangleOverlapAsm(nodeCenter, nodeExtent, v1, v2, v3 *Vec3) bool
TEXT ·b3TestBoundsTriangleOverlapAsm(SB), NOSPLIT, $0-41
	MOVQ  nodeCenter+0(FP), AX
	MOVQ  nodeExtent+8(FP), BX
	MOVQ  v1+16(FP), CX
	MOVQ  v2+24(FP), DX
	MOVQ  v3+32(FP), SI

	LOADV(AX, X0, X5)
	LOADV(BX, X1, X5)
	LOADV(CX, X2, X5)
	LOADV(DX, X3, X5)
	LOADV(SI, X4, X5)

	SUBPS X0, X2
	SUBPS X0, X3
	SUBPS X0, X4

	XORPS X15, X15

	MOVAPS X3, X5
	MINPS  X4, X5
	MINPS  X2, X5
	SUBPS  X1, X5

	MOVAPS X3, X6
	MAXPS  X4, X6
	MAXPS  X2, X6
	ADDPS  X1, X6
	MOVAPS X15, X7
	SUBPS  X6, X7
	MAXPS  X7, X5

	MOVAPS X15, X7
	CMPPS  X5, X7, $1
	MOVMSKPS X7, AX
	TESTL  $7, AX
	JNE    tri_false

	MOVAPS X3, X5
	SUBPS  X2, X5
	MOVAPS X4, X6
	SUBPS  X3, X6
	MOVAPS X2, X7
	SUBPS  X4, X7

	CROSSV(X5, X6, X8, X9, X10, X11)

	DOT3V(X8, X2, X9, X10, X11)
	ABSV(X9, X15, X9, X12)
	ABSV(X8, X15, X10, X12)
	DOT3V(X10, X1, X11, X12, X13)
	SUBPS  X11, X9
	MOVAPS X15, X10
	CMPPS  X9, X10, $1
	MOVMSKPS X10, AX
	TESTL  $7, AX
	JNE    tri_false

	MOVUPS ·b3Two4(SB), X14

	// SAT Edge 1
	MOVAPS X2, X8
	ADDPS  X4, X8
	CROSSV(X5, X8, X9, X10, X11, X12)
	ABSV(X9, X15, X9, X13)
	CROSSV(X5, X7, X10, X11, X12, X13)
	ABSV(X10, X15, X10, X13)
	SUBPS  X10, X9
	ABSV(X5, X15, X10, X13)
	MODCROSSV(X10, X1, X11, X12, X13, X8)
	MULPS  X14, X11
	SUBPS  X11, X9
	MOVAPS X15, X10
	CMPPS  X9, X10, $1
	MOVMSKPS X10, AX
	TESTL  $7, AX
	JNE    tri_false

	// SAT Edge 2
	MOVAPS X2, X8
	ADDPS  X3, X8
	CROSSV(X6, X8, X9, X10, X11, X12)
	ABSV(X9, X15, X9, X13)
	CROSSV(X6, X5, X10, X11, X12, X13)
	ABSV(X10, X15, X10, X13)
	SUBPS  X10, X9
	ABSV(X6, X15, X10, X13)
	MODCROSSV(X10, X1, X11, X12, X13, X8)
	MULPS  X14, X11
	SUBPS  X11, X9
	MOVAPS X15, X10
	CMPPS  X9, X10, $1
	MOVMSKPS X10, AX
	TESTL  $7, AX
	JNE    tri_false

	// SAT Edge 3
	MOVAPS X3, X8
	ADDPS  X4, X8
	CROSSV(X7, X8, X9, X10, X11, X12)
	ABSV(X9, X15, X9, X13)
	CROSSV(X7, X6, X10, X11, X12, X13)
	ABSV(X10, X15, X10, X13)
	SUBPS  X10, X9
	ABSV(X7, X15, X10, X13)
	MODCROSSV(X10, X1, X11, X12, X13, X8)
	MULPS  X14, X11
	SUBPS  X11, X9
	MOVAPS X15, X10
	CMPPS  X9, X10, $1
	MOVMSKPS X10, AX
	TESTL  $7, AX
	JNE    tri_false

	MOVB   $1, ret+40(FP)
	RET

tri_false:
	MOVB   $0, ret+40(FP)
	RET

// func b3IntersectRayTriangleAsm(rayStart, rayDelta, v1, v2, v3 *Vec3) float32
TEXT ·b3IntersectRayTriangleAsm(SB), NOSPLIT, $0-44
	MOVQ  rayStart+0(FP), AX
	MOVQ  rayDelta+8(FP), BX
	MOVQ  v1+16(FP), CX
	MOVQ  v2+24(FP), DX
	MOVQ  v3+32(FP), SI

	LOADV(AX, X0, X5)
	LOADV(BX, X1, X5)
	LOADV(CX, X2, X5)
	LOADV(DX, X3, X5)
	LOADV(SI, X4, X5)

	MOVUPS ·b3Half4(SB), X14
	XORPS  X15, X15

	// normal1 in X5
	MOVAPS X4, X8
	SUBPS  X3, X8
	MOVAPS X3, X9
	ADDPS  X4, X9
	MULPS  X14, X9
	SUBPS  X0, X9
	CROSSV(X8, X9, X5, X10, X11, X12)

	// normal2 in X6
	MOVAPS X2, X8
	SUBPS  X4, X8
	MOVAPS X4, X9
	ADDPS  X2, X9
	MULPS  X14, X9
	SUBPS  X0, X9
	CROSSV(X8, X9, X6, X10, X11, X12)

	// normal3 in X7
	MOVAPS X3, X8
	SUBPS  X2, X8
	MOVAPS X2, X9
	ADDPS  X3, X9
	MULPS  X14, X9
	SUBPS  X0, X9
	CROSSV(X8, X9, X7, X10, X11, X12)

	// B3_TRANSPOSE3(X5, X6, X7)
	MOVAPS   X5, X8
	UNPCKLPS X6, X8
	MOVAPS   X5, X9
	UNPCKHPS X6, X9
	MOVAPS   X8, X5
	SHUFPS   $0x04, X7, X5
	MOVAPS   X8, X6
	SHUFPS   $0x5E, X7, X6
	SHUFPS   $0xA4, X7, X9
	MOVAPS   X9, X7

	// volumes
	MOVAPS X1, X8
	SHUFPS $0x00, X8, X8
	MULPS  X8, X5
	MOVAPS X1, X9
	SHUFPS $0x55, X9, X9
	MULPS  X9, X6
	ADDPS  X6, X5
	MOVAPS X1, X10
	SHUFPS $0xAA, X10, X10
	MULPS  X10, X7
	ADDPS  X7, X5

	CMPPS  X15, X5, $1
	MOVMSKPS X5, AX
	TESTL  $7, AX
	JNE    ray_miss

	MOVAPS X3, X5
	SUBPS  X2, X5
	MOVAPS X4, X6
	SUBPS  X2, X6
	CROSSV(X5, X6, X7, X8, X9, X10)

	DOT3V(X7, X1, X8, X9, X10)

	MOVAPS X15, X9
	CMPPS  X8, X9, $2
	MOVMSKPS X9, AX
	TESTL  $7, AX
	JNE    ray_miss

	SUBPS  X0, X2
	DOT3V(X7, X2, X9, X10, X11)
	DIVPS  X8, X9

	MOVAPS X9, X10
	CMPPS  X15, X10, $2
	MOVMSKPS X10, AX
	TESTL  $7, AX
	JNE    ray_miss

	MOVUPS ·b3One4(SB), X10
	MINPS  X10, X9
	MOVSS  X9, ret+40(FP)
	RET

ray_miss:
	MOVSS  ·b3One4(SB), X0
	MOVSS  X0, ret+40(FP)
	RET
