//go:build amd64 && !purego && F64

#include "textflag.h"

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
    SHLQ $6, R8 \
    LEAQ -64(BX)(R8*1), BX
#define PARTITION_STEP \
    MOVQ DI, R9 \
    LEAQ 64(DI), R10 \
    LEAQ -64(BX), R11 \
    CMPL AX, (DX) \
    CMOVQCS BX, R9 \
    CMOVQCS R11, BX \
    CMOVQCC R10, DI
#define PARTITION_END \
    ADDQ $12, DX \
    ADDQ $64, SI \
    DECQ CX \
    JNZ loop \
    SUBQ boxes+0(FP), DI \
    SHRQ $6, DI

TEXT ·partitionSSE2(SB), NOSPLIT, $0-48
    PARTITION_ARGS
loop:
    MOVUPS (SI), X0
    MOVUPS 16(SI), X1
    MOVUPS 32(SI), X2
    MOVUPS 48(SI), X3
    PARTITION_STEP
    MOVUPS X0, (R9)
    MOVUPS X1, 16(R9)
    MOVUPS X2, 32(R9)
    MOVUPS X3, 48(R9)
    PARTITION_END
    MOVQ DI, ret+40(FP)
    RET

TEXT ·partitionAVX2(SB), NOSPLIT, $0-48
    PARTITION_ARGS
loop:
    VMOVUPS (SI), Y0
    VMOVUPS 32(SI), Y1
    PARTITION_STEP
    VMOVUPS Y0, (R9)
    VMOVUPS Y1, 32(R9)
    PARTITION_END
    MOVQ DI, ret+40(FP)
    VZEROUPPER
    RET
