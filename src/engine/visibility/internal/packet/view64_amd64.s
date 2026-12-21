//go:build F64 && !purego

#include "textflag.h"
#include "go_asm.h"

DATA inf64<>+0(SB)/8, $0x7ff0000000000000
GLOBL inf64<>(SB), RODATA|NOPTR, $8

// Shared origin. Prepare one signed infinity per axis for all parallel
// lanes, then intersect both four-lane groups with that slab.
#define HALF(offset, near, far) \
    VMOVUPD offset(AX), Y7 \
    VMULPD Y4, Y7, Y8 \
    VMULPD Y5, Y7, Y9 \
    VCMPPD $0, Y0, Y7, Y7 \
    VMINPD Y8, Y9, Y14 \
    VMAXPD Y8, Y9, Y8 \
    VBLENDVPD Y7, Y6, Y8, Y8 \
    VMAXPD Y14, near, near \
    VMINPD Y8, far, far

#define AXIS(offset, lo, hi) \
    VBROADCASTSD lo, Y4 \
    VBROADCASTSD hi, Y5 \
    VCMPPD $30, Y0, Y4, Y6 \
    VCMPPD $17, Y0, Y5, Y7 \
    VORPD Y7, Y6, Y6 \
    VPSLLQ $63, Y6, Y6 \
    VORPD Y1, Y6, Y6 \
    HALF(offset, Y2, Y3) \
    HALF(offset+32, Y10, Y11)

#define TWO(offset, near, far) \
    MOVUPD offset(AX), X7 \
    MOVAPD X7, X8 \
    MOVAPD X7, X9 \
    MULPD X4, X8 \
    MULPD X5, X9 \
    CMPPD X0, X7, $0 \
    MOVAPD X8, X14 \
    MINPD X9, X14 \
    MAXPD X9, X8 \
    MOVAPD X6, X9 \
    ANDPD X7, X9 \
    ANDNPD X8, X7 \
    ORPD X9, X7 \
    MAXPD X14, near \
    MINPD X7, far

#define SSEAXIS(offset, lo, hi) \
    MOVSD lo, X4 \
    MOVSD hi, X5 \
    UNPCKLPD X4, X4 \
    UNPCKLPD X5, X5 \
    XORPD X6, X6 \
    CMPPD X4, X6, $1 \
    MOVAPD X5, X7 \
    CMPPD X0, X7, $1 \
    ORPD X7, X6 \
    PSLLQ $63, X6 \
    ORPD X1, X6 \
    TWO(offset, X2, X3) \
    TWO(offset+16, X10, X11)

TEXT ·mask64(SB), NOSPLIT, $0-57
    MOVQ p+0(FP), AX
    CMPB ·hasAVX2(SB), $0
    JE sse
    VXORPD Y0, Y0, Y0
    VBROADCASTSD inf64<>(SB), Y1
    VXORPD Y2, Y2, Y2
    VXORPD Y10, Y10, Y10
    VMOVUPD ViewRays_Limit(AX), Y3
    VMOVUPD ViewRays_Limit+32(AX), Y11
    AXIS(ViewRays_X, minX+8(FP), maxX+32(FP))
    AXIS(ViewRays_Y, minY+16(FP), maxY+40(FP))
    AXIS(ViewRays_Z, minZ+24(FP), maxZ+48(FP))
    VMOVUPD Y2, ViewRays_Near(AX)
    VMOVUPD Y10, ViewRays_Near+32(AX)
    VCMPPD $18, Y3, Y2, Y2
    VCMPPD $18, Y11, Y10, Y10
    VMOVMSKPD Y2, AX
    VMOVMSKPD Y10, CX
    VZEROUPPER
    SHLL $4, CX
    ORL CX, AX
    MOVB AX, ret+56(FP)
    RET
sse:
    XORPD X0, X0
    MOVSD inf64<>(SB), X1
    UNPCKLPD X1, X1
    XORL DX, DX
    MOVL $2, BX
again:
    XORPD X2, X2
    XORPD X10, X10
    MOVUPD ViewRays_Limit(AX), X3
    MOVUPD ViewRays_Limit+16(AX), X11
    SSEAXIS(ViewRays_X, minX+8(FP), maxX+32(FP))
    SSEAXIS(ViewRays_Y, minY+16(FP), maxY+40(FP))
    SSEAXIS(ViewRays_Z, minZ+24(FP), maxZ+48(FP))
    MOVUPD X2, ViewRays_Near(AX)
    MOVUPD X10, ViewRays_Near+16(AX)
    CMPPD X3, X2, $2
    CMPPD X11, X10, $2
    MOVMSKPD X2, CX
    MOVMSKPD X10, SI
    SHLL $2, SI
    ORL SI, CX
    SHLL $4, CX
    SHRL $4, DX
    ORL CX, DX
    ADDQ $32, AX
    DECL BX
    JNZ again
    MOVB DX, ret+56(FP)
    RET
