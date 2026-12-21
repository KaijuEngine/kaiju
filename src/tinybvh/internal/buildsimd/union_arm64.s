//go:build arm64 && !purego

#include "textflag.h"

TEXT ·union(SB), NOSPLIT, $0-24
    MOVD dst+0(FP), R0
    MOVD left+8(FP), R1
    MOVD right+16(FP), R2
    VLD1 (R1), [V0.S4, V1.S4]
    VLD1 (R2), [V2.S4, V3.S4]
    VFMIN V2.S4, V0.S4, V0.S4
    VFMAX V3.S4, V1.S4, V1.S4
    VST1.P [V0.S2], 8(R0)
    VST1.P V0.S[2], 4(R0)
    ADD $4, R0
    VST1.P [V1.S2], 8(R0)
    VST1 V1.S[2], (R0)
    RET


TEXT ·union64(SB), NOSPLIT, $0-24
    MOVD dst+0(FP), R0
    MOVD left+8(FP), R1
    MOVD right+16(FP), R2
    VLD1 (R1), [V0.D2, V1.D2, V2.D2, V3.D2]
    VLD1 (R2), [V4.D2, V5.D2, V6.D2, V7.D2]
    VFMIN V4.D2, V0.D2, V0.D2
    VFMIN V5.D2, V1.D2, V1.D2
    VFMAX V6.D2, V2.D2, V2.D2
    VFMAX V7.D2, V3.D2, V3.D2
    VST1.P [V0.D2], 16(R0)
    VST1.P V1.D[0], 8(R0)
    ADD $8, R0
    VST1.P [V2.D2], 16(R0)
    VST1 V3.D[0], (R0)
    RET
