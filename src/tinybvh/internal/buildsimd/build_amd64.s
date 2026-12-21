//go:build amd64 && !purego && !F64

#include "textflag.h"

#define CLASSIFY_ARGS \
    MOVQ boxes+0(FP), SI \
    MOVQ n+8(FP), CX \
    MOVQ base+16(FP), AX \
    MOVQ scale+24(FP), BX \
    MOVQ dst+32(FP), DI \
    MOVQ (AX), X0 \
    MOVL 8(AX), X5 \
    MOVLHPS X5, X0 \
    MOVQ (BX), X1 \
    MOVL 8(BX), X5 \
    MOVLHPS X5, X1 \
    MOVSS last+40(FP), X2 \
    SHUFPS $0, X2, X2 \
    MOVL $0x3f000000, AX \
    MOVL AX, X3 \
    SHUFPS $0, X3, X3 \
    XORPS X4, X4 \
    MOVUPS xyz<>(SB), X7

// Avoid a branch per fragment. A left fragment stays in boxes; a right
// fragment goes to the end of scratch. No input is overwritten before use.
#define PARTITION_ARGS \
    MOVQ boxes+0(FP), SI \
    MOVQ n+8(FP), CX \
    MOVQ id+16(FP), DX \
    MOVQ scratch+24(FP), BX \
    MOVL split+32(FP), AX \
    MOVQ SI, DI \
    MOVQ CX, R8 \
    SHLQ $5, R8 \
    LEAQ -32(BX)(R8*1), BX
#define PARTITION_STEP \
    MOVQ DI, R9 \
    LEAQ 32(DI), R10 \
    LEAQ -32(BX), R11 \
    CMPL AX, (DX) \
    CMOVQCS BX, R9 \
    CMOVQCS R11, BX \
    CMOVQCC R10, DI
#define PARTITION_END \
    ADDQ $12, DX \
    ADDQ $32, SI \
    DECQ CX \
    JNZ loop \
    SUBQ boxes+0(FP), DI \
    SHRQ $5, DI


// Take minima and maxima along two independent reduction chains.
TEXT ·reduceSSE2(SB), NOSPLIT, $0-24
    MOVQ boxes+0(FP), SI
    MOVQ n+8(FP), CX
    MOVQ out+16(FP), DI
    MOVUPS (SI), X0
    MOVUPS 16(SI), X1
    MOVAPS X0, X2
    MOVAPS X1, X3
    ADDQ $32, SI
    DECQ CX
    JMP check
pairs:
    MOVUPS (SI), X4
    MOVUPS 16(SI), X5
    MOVUPS 32(SI), X6
    MOVUPS 48(SI), X7
    MINPS X4, X0
    MAXPS X5, X1
    MINPS X6, X2
    MAXPS X7, X3
    ADDQ $64, SI
    SUBQ $2, CX
check:
    CMPQ CX, $2
    JGE pairs
    MINPS X2, X0
    MAXPS X3, X1
    TESTQ CX, CX
    JE done
    MOVUPS (SI), X4
    MOVUPS 16(SI), X5
    MINPS X4, X0
    MAXPS X5, X1
done:
    MOVUPS X0, (DI)
    MOVUPS X1, 16(DI)
    RET

// Negating min lanes makes a single VMAXPS reduce both halves.
DATA sign<>+0(SB)/8, $0x8000000080000000
DATA sign<>+8(SB)/8, $0x0000000080000000
GLOBL sign<>(SB), RODATA|NOPTR, $32

TEXT ·reduceAVX2(SB), NOSPLIT, $0-24
    MOVQ boxes+0(FP), SI
    MOVQ n+8(FP), CX
    MOVQ out+16(FP), DI
    VMOVUPS sign<>(SB), Y4
    VXORPS (SI), Y4, Y0
    VMOVAPS Y0, Y1
    VMOVAPS Y0, Y2
    VMOVAPS Y0, Y3
    ADDQ $32, SI
    DECQ CX
    JMP check
quads:
    VXORPS (SI), Y4, Y5
    VXORPS 32(SI), Y4, Y6
    VXORPS 64(SI), Y4, Y7
    VXORPS 96(SI), Y4, Y8
    VMAXPS Y5, Y0, Y0
    VMAXPS Y6, Y1, Y1
    VMAXPS Y7, Y2, Y2
    VMAXPS Y8, Y3, Y3
    ADDQ $128, SI
    SUBQ $4, CX
check:
    CMPQ CX, $4
    JGE quads
    VMAXPS Y2, Y0, Y0
    VMAXPS Y3, Y1, Y1
    VMAXPS Y1, Y0, Y0
    TESTQ CX, CX
    JE done
tail:
    VXORPS (SI), Y4, Y5
    VMAXPS Y5, Y0, Y0
    ADDQ $32, SI
    DECQ CX
    JNZ tail
done:
    VXORPS Y4, Y0, Y0
    VMOVUPS Y0, (DI)
    VZEROUPPER
    RET

// Do not operate on ID or Spare as floats. Small integer IDs interpreted as
// subnormals would turn an otherwise vectorized multiply into a slow assist.
DATA xyz<>+0(SB)/8, $0xffffffffffffffff
DATA xyz<>+8(SB)/8, $0x00000000ffffffff
GLOBL xyz<>(SB), RODATA|NOPTR, $16

TEXT ·classifySSE2(SB), NOSPLIT, $0-44
    CLASSIFY_ARGS
loop:
    MOVUPS (SI), X5
    MOVUPS 16(SI), X6
    ANDPS X7, X5
    ANDPS X7, X6
    MULPS X3, X5
    MULPS X3, X6
    ADDPS X6, X5
    SUBPS X0, X5
    MULPS X1, X5
    MAXPS X4, X5
    MINPS X2, X5
    CVTTPS2PL X5, X5
    MOVQ X5, (DI)
    PSRLDQ $8, X5
    MOVL X5, 8(DI)
    ADDQ $32, SI
    ADDQ $12, DI
    DECQ CX
    JNZ loop
    RET

// Compact two triples for a 16 + 8-byte store, including at the end of dst.
DATA triples<>+0(SB)/8, $0x0000000100000000
DATA triples<>+8(SB)/8, $0x0000000400000002
DATA triples<>+16(SB)/8, $0x0000000600000005
GLOBL triples<>(SB), RODATA|NOPTR, $32

TEXT ·classifyAVX2(SB), NOSPLIT, $0-44
    CLASSIFY_ARGS
    VINSERTF128 $1, X0, Y0, Y0
    VINSERTF128 $1, X1, Y1, Y1
    VINSERTF128 $1, X2, Y2, Y2
    VINSERTF128 $1, X3, Y3, Y3
    VINSERTF128 $1, X7, Y7, Y7
    VXORPS Y4, Y4, Y4
    VMOVUPS triples<>(SB), Y8
    JMP check
pairs:
    VMOVUPS (SI), Y9
    VMOVUPS 32(SI), Y10
    VPERM2F128 $0x20, Y10, Y9, Y5
    VPERM2F128 $0x31, Y10, Y9, Y6
    VANDPS Y7, Y5, Y5
    VANDPS Y7, Y6, Y6
    VMULPS Y3, Y5, Y5
    VMULPS Y3, Y6, Y6
    VADDPS Y6, Y5, Y5
    VSUBPS Y0, Y5, Y5
    VMULPS Y1, Y5, Y5
    VMAXPS Y4, Y5, Y5
    VMINPS Y2, Y5, Y5
    VCVTTPS2DQ Y5, Y5
    VPERMD Y5, Y8, Y5
    VMOVUPS X5, (DI)
    VEXTRACTI128 $1, Y5, X6
    VMOVQ X6, 16(DI)
    ADDQ $64, SI
    ADDQ $24, DI
    SUBQ $2, CX
check:
    CMPQ CX, $2
    JGE pairs
    TESTQ CX, CX
    JE done
    VANDPS (SI), X7, X5
    VANDPS 16(SI), X7, X6
    VMULPS X3, X5, X5
    VMULPS X3, X6, X6
    VADDPS X6, X5, X5
    VSUBPS X0, X5, X5
    VMULPS X1, X5, X5
    VMAXPS X4, X5, X5
    VMINPS X2, X5, X5
    VCVTTPS2DQ X5, X5
    VMOVQ X5, (DI)
    VPEXTRD $2, X5, 8(DI)
done:
    VZEROUPPER
    RET

TEXT ·partitionSSE2(SB), NOSPLIT, $0-48
    PARTITION_ARGS
loop:
    MOVUPS (SI), X0
    MOVUPS 16(SI), X1
    PARTITION_STEP
    MOVUPS X0, (R9)
    MOVUPS X1, 16(R9)
    PARTITION_END
    MOVQ DI, ret+40(FP)
    RET

TEXT ·partitionAVX2(SB), NOSPLIT, $0-48
    PARTITION_ARGS
loop:
    VMOVUPS (SI), Y0
    PARTITION_STEP
    VMOVUPS Y0, (R9)
    PARTITION_END
    MOVQ DI, ret+40(FP)
    VZEROUPPER
    RET
