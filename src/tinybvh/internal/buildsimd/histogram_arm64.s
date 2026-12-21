//go:build arm64 && !purego && !F64

#include "textflag.h"

// Keep the integer count independent of floating point operations.
#define BIN(idx,base) \
    AND $63, idx \
    ADD idx<<5, base, R12 \
    VLD1 (R12), [V2.S4, V3.S4] \
    VADD V4.S4, V2.S4, V5.S4 \
    VFMIN V0.S4, V2.S4, V2.S4 \
    VFMAX V1.S4, V3.S4, V3.S4 \
    VMOV V5.S[3], V2.S[3] \
    VST1 [V2.S4, V3.S4], (R12)

TEXT ·histogramNEON(SB), NOSPLIT, $0-32
    MOVD boxes+0(FP), R0
    MOVD n+8(FP), R1
    MOVD ids+16(FP), R2
    MOVD bins+24(FP), R3
    ADD $2048, R3, R4
    ADD $4096, R3, R5
    MOVD $1, R7
    VEOR V4.B16, V4.B16, V4.B16
    VMOV R7, V4.S[3]
loop:
    VLD1.P 32(R0), [V0.S4, V1.S4]
    MOVWU (R2), R8
    MOVWU 4(R2), R9
    MOVWU 8(R2), R10
    VMOV ZR, V0.S[3]
    VMOV ZR, V1.S[3]
    BIN(R8,R3)
    BIN(R9,R4)
    BIN(R10,R5)
    ADD $12, R2
    SUBS $1, R1
    BNE loop
    RET
