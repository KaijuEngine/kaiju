//go:build arm64 && !purego && !F64

#include "textflag.h"


TEXT ·reduceNEON(SB), NOSPLIT, $0-24
    MOVD boxes+0(FP), R0
    MOVD n+8(FP), R1
    MOVD out+16(FP), R2
    VLD1.P 32(R0), [V0.S4, V1.S4]
    VMOV V0.B16, V2.B16
    VMOV V1.B16, V3.B16
    SUB $1, R1
    B check
pairs:
    VLD1.P 64(R0), [V4.S4, V5.S4, V6.S4, V7.S4]
    VFMIN V4.S4, V0.S4, V0.S4
    VFMAX V5.S4, V1.S4, V1.S4
    VFMIN V6.S4, V2.S4, V2.S4
    VFMAX V7.S4, V3.S4, V3.S4
    SUB $2, R1
check:
    CMP $2, R1
    BGE pairs
    VFMIN V2.S4, V0.S4, V0.S4
    VFMAX V3.S4, V1.S4, V1.S4
    CBZ R1, done
    VLD1 (R0), [V4.S4, V5.S4]
    VFMIN V4.S4, V0.S4, V0.S4
    VFMAX V5.S4, V1.S4, V1.S4
done:
    VST1 [V0.S4, V1.S4], (R2)
    RET

// Multiply before adding to avoid overflow. FCVTZS yields zero for NaN,
// including the 0 * Inf case on a collapsed axis.
#define CLASSIFY(lo,hi) \
    VMOV ZR, lo.S[3] \
    VMOV ZR, hi.S[3] \
    VFMUL V3.S4, lo.S4, lo.S4 \
    VFMUL V3.S4, hi.S4, hi.S4 \
    VFADD hi.S4, lo.S4, lo.S4 \
    VFSUB V0.S4, lo.S4, lo.S4 \
    VFMUL V1.S4, lo.S4, lo.S4 \
    VFMAX V4.S4, lo.S4, lo.S4 \
    VFMIN V2.S4, lo.S4, lo.S4 \
    VFCVTZS lo.S4, lo.S4 \
    VST1.P [lo.S2], 8(R4) \
    VST1.P lo.S[2], 4(R4)

TEXT ·classifyNEON(SB), NOSPLIT, $0-44
    MOVD boxes+0(FP), R0
    MOVD n+8(FP), R1
    MOVD base+16(FP), R2
    MOVD scale+24(FP), R3
    MOVD dst+32(FP), R4
    MOVWU last+40(FP), R5
    MOVD $0x3f000000, R6
    VLD1.P 8(R2), [V0.S2]
    VLD1 (R2), V0.S[2]
    VLD1.P 8(R3), [V1.S2]
    VLD1 (R3), V1.S[2]
    VDUP R5, V2.S4
    VDUP R6, V3.S4
    VEOR V4.B16, V4.B16, V4.B16
    B check
pairs:
    VLD1.P 64(R0), [V5.S4, V6.S4, V7.S4, V8.S4]
    CLASSIFY(V5,V6)
    CLASSIFY(V7,V8)
    SUB $2, R1
check:
    CMP $2, R1
    BGE pairs
    CBZ R1, done
    VLD1 (R0), [V5.S4, V6.S4]
    CLASSIFY(V5,V6)
done:
    RET

// Compare bin ID to the cut with an unsigned comparison. Select one of
// two store cursors then advance only that cursor.
TEXT ·partitionNEON(SB), NOSPLIT, $0-48
    MOVD boxes+0(FP), R0
    MOVD n+8(FP), R1
    MOVD id+16(FP), R2
    MOVD scratch+24(FP), R3
    MOVWU split+32(FP), R4
    MOVD R0, R5
    ADD R1<<5, R3
    SUB $32, R3
loop:
    VLD1.P 32(R0), [V0.S4, V1.S4]
    MOVWU.P 12(R2), R6
    ADD $32, R5, R7
    SUB $32, R3, R8
    CMPW R4, R6
    CSEL LS, R5, R3, R9
    CSEL LS, R7, R5, R5
    CSEL LS, R3, R8, R3
    VST1 [V0.S4, V1.S4], (R9)
    SUBS $1, R1
    BNE loop
    MOVD boxes+0(FP), R0
    SUB R0, R5
    LSR $5, R5
    MOVD R5, ret+40(FP)
    RET
