//go:build amd64 && !purego

#include "textflag.h"
#include "go_asm.h"

DATA ·infinity(SB)/4, $0x7f800000
GLOBL ·infinity(SB), RODATA|NOPTR, $4

// Intersect [near,far] with one slab. For parallel lanes, both products
// are zero, so near already clips correctly. Replace the far distance by
// +Inf if the slab contains the origin and -Inf otherwise. This also handles
// an origin exactly on a face, where the usual 0 * Inf would be NaN.
#define AXIS8(offset, lo, hi) \
    VMOVUPS offset(AX), Y4 \
    VBROADCASTSS lo, Y5 \
    VBROADCASTSS hi, Y6 \
    VMULPS Y4, Y5, Y7 \
    VMULPS Y4, Y6, Y8 \
    VCMPPS $0, Y0, Y4, Y4 \
    VCMPPS $30, Y0, Y5, Y5 \
    VCMPPS $17, Y0, Y6, Y6 \
    VORPS Y5, Y6, Y5 \
    VPSLLD $31, Y5, Y5 \
    VORPS Y1, Y5, Y5 \
    VMINPS Y7, Y8, Y6 \
    VMAXPS Y7, Y8, Y7 \
    VBLENDVPS Y4, Y5, Y7, Y7 \
    VMAXPS Y6, Y2, Y2 \
    VMINPS Y7, Y3, Y3

TEXT ·Mask2(SB), NOSPLIT, $0-25
    CMPB ·hasAVX2(SB), $0
    JE sse2
    MOVQ p+0(FP), AX
    VXORPS Y0, Y0, Y0
    VBROADCASTSS ·infinity(SB), Y1
    VXORPS Y2, Y2, Y2
    VMOVUPS Rays2_Limit(AX), Y3
    AXIS8(Rays2_X, minX+8(FP), maxX+16(FP))
    AXIS8(Rays2_Y, minY+12(FP), maxY+20(FP))
    VCMPPS $18, Y3, Y2, Y2
    VMOVMSKPS Y2, AX
    VZEROUPPER
    MOVB AX, ret+24(FP)
    RET
sse2:
    JMP ·mask2SSE2(SB)

TEXT ·Mask3(SB), NOSPLIT, $0-33
    CMPB ·hasAVX2(SB), $0
    JE sse2
    MOVQ p+0(FP), AX
    VXORPS Y0, Y0, Y0
    VBROADCASTSS ·infinity(SB), Y1
    VXORPS Y2, Y2, Y2
    VMOVUPS Rays3_Limit(AX), Y3
    AXIS8(Rays3_X, minX+8(FP), maxX+20(FP))
    AXIS8(Rays3_Y, minY+12(FP), maxY+24(FP))
    AXIS8(Rays3_Z, minZ+16(FP), maxZ+28(FP))
    VMOVUPS Y2, Rays3_Near(AX)
    VCMPPS $18, Y3, Y2, Y2
    VMOVMSKPS Y2, AX
    VZEROUPPER
    MOVB AX, ret+32(FP)
    RET
sse2:
    JMP ·mask3SSE2(SB)

// SSE2 works on two four-ray halves. Share the bound broadcasts and
// the parallel replacement in X6 across both halves.
#define HALF4(address, near, far) \
    MOVUPS address, X7 \
    MOVAPS X7, X8 \
    MOVAPS X7, X9 \
    MULPS X4, X8 \
    MULPS X5, X9 \
    CMPPS X0, X7, $0 \
    MOVAPS X8, X14 \
    MINPS X9, X14 \
    MAXPS X9, X8 \
    MOVAPS X6, X9 \
    ANDPS X7, X9 \
    ANDNPS X8, X7 \
    ORPS X9, X7 \
    MAXPS X14, near \
    MINPS X7, far

#define AXIS4(offset, lo, hi) \
    MOVSS lo, X4 \
    MOVSS hi, X5 \
    SHUFPS $0, X4, X4 \
    SHUFPS $0, X5, X5 \
    XORPS X6, X6 \
    CMPPS X4, X6, $1 \
    MOVAPS X5, X7 \
    CMPPS X0, X7, $1 \
    ORPS X7, X6 \
    PSLLL $31, X6 \
    ORPS X1, X6 \
    HALF4(offset(AX), X2, X3) \
    HALF4(offset+16(AX), X10, X11)

#define INIT4(limits) \
    MOVQ p+0(FP), AX \
    XORPS X0, X0 \
    MOVSS ·infinity(SB), X1 \
    SHUFPS $0, X1, X1 \
    XORPS X2, X2 \
    XORPS X10, X10 \
    MOVUPS limits(AX), X3 \
    MOVUPS limits+16(AX), X11

#define PACK4 \
    CMPPS X3, X2, $2 \
    CMPPS X11, X10, $2 \
    MOVMSKPS X2, AX \
    MOVMSKPS X10, CX \
    SHLL $4, CX \
    ORL CX, AX

TEXT ·mask2SSE2(SB), NOSPLIT, $0-25
    INIT4(Rays2_Limit)
    AXIS4(Rays2_X, minX+8(FP), maxX+16(FP))
    AXIS4(Rays2_Y, minY+12(FP), maxY+20(FP))
    PACK4
    MOVB AX, ret+24(FP)
    RET

TEXT ·mask3SSE2(SB), NOSPLIT, $0-33
    INIT4(Rays3_Limit)
    AXIS4(Rays3_X, minX+8(FP), maxX+20(FP))
    AXIS4(Rays3_Y, minY+12(FP), maxY+24(FP))
    AXIS4(Rays3_Z, minZ+16(FP), maxZ+28(FP))
    MOVUPS X2, Rays3_Near(AX)
    MOVUPS X10, Rays3_Near+16(AX)
    PACK4
    MOVB AX, ret+32(FP)
    RET
