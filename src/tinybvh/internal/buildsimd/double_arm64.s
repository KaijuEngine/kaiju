//go:build arm64 && !purego && F64

#include "textflag.h"

TEXT ·reduceNEON(SB), NOSPLIT, $0-24
    MOVD boxes+0(FP), R0
    MOVD n+8(FP), R1
    MOVD out+16(FP), R2
    VLD1.P 64(R0), [V0.D2, V1.D2, V2.D2, V3.D2]
    SUBS $1, R1
    BEQ done
loop:
    VLD1.P 64(R0), [V4.D2, V5.D2, V6.D2, V7.D2]
    VFMIN V4.D2, V0.D2, V0.D2
    VFMIN V5.D2, V1.D2, V1.D2
    VFMAX V6.D2, V2.D2, V2.D2
    VFMAX V7.D2, V3.D2, V3.D2
    SUBS $1, R1
    BNE loop
done:
    VST1 [V0.D2, V1.D2, V2.D2, V3.D2], (R2)
    RET

#define CLASSIFY(lo,hi,base,scale) \
    VFMUL V5.D2, lo.D2, lo.D2 \
    VFMUL V5.D2, hi.D2, hi.D2 \
    VFADD hi.D2, lo.D2, lo.D2 \
    VFSUB base.D2, lo.D2, lo.D2 \
    VFMUL scale.D2, lo.D2, lo.D2 \
    VFMAX V6.D2, lo.D2, lo.D2 \
    VFMIN V4.D2, lo.D2, lo.D2 \
    VFCVTZS lo.D2, lo.D2

TEXT ·classifyNEON(SB), NOSPLIT, $0-48
    MOVD boxes+0(FP), R0
    MOVD n+8(FP), R1
    MOVD base+16(FP), R2
    MOVD scale+24(FP), R3
    MOVD dst+32(FP), R4
    MOVD last+40(FP), R5
    MOVD $0x3fe0000000000000, R6
    VLD1.P 16(R2), [V0.D2]
    FMOVD (R2), F1
    VLD1.P 16(R3), [V2.D2]
    FMOVD (R3), F3
    VDUP R5, V4.D2
    VDUP R6, V5.D2
    VEOR V6.B16, V6.B16, V6.B16
loop:
    VLD1.P 64(R0), [V7.D2, V8.D2, V9.D2, V10.D2]
    VMOV ZR, V8.D[1]
    VMOV ZR, V10.D[1]
    CLASSIFY(V7,V9,V0,V2)
    CLASSIFY(V8,V10,V1,V3)
    VST1.P V7.S[0], 4(R4)
    VST1.P V7.S[2], 4(R4)
    VST1.P V8.S[0], 4(R4)
    SUBS $1, R1
    BNE loop
    RET

#define BIN(idx,base) \
    AND $63, idx \
    ADD idx<<6, base, R12 \
    VLD1 (R12), [V4.D2, V5.D2, V6.D2, V7.D2] \
    VADD V8.S4, V5.S4, V9.S4 \
    VFMIN V0.D2, V4.D2, V4.D2 \
    VFMIN V1.D2, V5.D2, V5.D2 \
    VFMAX V2.D2, V6.D2, V6.D2 \
    VFMAX V3.D2, V7.D2, V7.D2 \
    VMOV V9.D[1], V5.D[1] \
    VST1 [V4.D2, V5.D2, V6.D2, V7.D2], (R12)

TEXT ·histogramNEON(SB), NOSPLIT, $0-32
    MOVD boxes+0(FP), R0
    MOVD n+8(FP), R1
    MOVD ids+16(FP), R2
    MOVD bins+24(FP), R3
    ADD $4096, R3, R4
    ADD $8192, R3, R5
    MOVD $1, R7
    VEOR V8.B16, V8.B16, V8.B16
    VMOV R7, V8.S[2]
loop:
    VLD1.P 64(R0), [V0.D2, V1.D2, V2.D2, V3.D2]
    MOVWU (R2), R8
    MOVWU 4(R2), R9
    MOVWU 8(R2), R10
    VMOV ZR, V1.D[1]
    VMOV ZR, V3.D[1]
    BIN(R8,R3)
    BIN(R9,R4)
    BIN(R10,R5)
    ADD $12, R2
    SUBS $1, R1
    BNE loop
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
    ADD R1<<6, R3
    SUB $64, R3
loop:
    VLD1.P 64(R0), [V0.D2, V1.D2, V2.D2, V3.D2]
    MOVWU.P 12(R2), R6
    ADD $64, R5, R7
    SUB $64, R3, R8
    CMPW R4, R6
    CSEL LS, R5, R3, R9
    CSEL LS, R7, R5, R5
    CSEL LS, R3, R8, R3
    VST1 [V0.D2, V1.D2, V2.D2, V3.D2], (R9)
    SUBS $1, R1
    BNE loop
    MOVD boxes+0(FP), R0
    SUB R0, R5
    LSR $6, R5
    MOVD R5, ret+40(FP)
    RET
