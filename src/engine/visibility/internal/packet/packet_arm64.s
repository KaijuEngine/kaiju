//go:build arm64 && !purego

#include "textflag.h"
#include "go_asm.h"

DATA ·bits(SB)/8, $0x0000000200000001
DATA ·bits+8(SB)/8, $0x0000000800000004
GLOBL ·bits(SB), RODATA|NOPTR, $16

// NEON uses two sets of four lanes. Keep the parallel far distances in
// V6: +Inf for a slab containing zero, -Inf otherwise. The near distance
// for parallel lanes is already zero because the inputs are finite.
#define AXIS(offset, lo, hi) \
    ADD $offset, R0, R1 \
    VLD1 (R1), [V7.S4, V8.S4] \
    MOVWU lo, R2 \
    MOVWU hi, R3 \
    VDUP R2, V4.S4 \
    VDUP R3, V5.S4 \
    VFCMGT V0.S4, V4.S4, V6.S4 \
    VFCMGT V5.S4, V0.S4, V9.S4 \
    VORR V9.B16, V6.B16, V6.B16 \
    VSHL $31, V6.S4, V6.S4 \
    VORR V1.B16, V6.B16, V6.B16 \
    VFMUL V4.S4, V7.S4, V12.S4 \
    VFMUL V5.S4, V7.S4, V13.S4 \
    VFMUL V4.S4, V8.S4, V14.S4 \
    VFMUL V5.S4, V8.S4, V15.S4 \
    VFCMEQ V0.S4, V7.S4, V7.S4 \
    VFCMEQ V0.S4, V8.S4, V8.S4 \
    VFMIN V12.S4, V13.S4, V16.S4 \
    VFMAX V12.S4, V13.S4, V17.S4 \
    VFMIN V14.S4, V15.S4, V18.S4 \
    VFMAX V14.S4, V15.S4, V19.S4 \
    VBIT V7.B16, V6.B16, V17.B16 \
    VBIT V8.B16, V6.B16, V19.B16 \
    VFMAX V16.S4, V2.S4, V2.S4 \
    VFMAX V18.S4, V3.S4, V3.S4 \
    VFMIN V17.S4, V10.S4, V10.S4 \
    VFMIN V19.S4, V11.S4, V11.S4

#define BEGIN(limits) \
    MOVD p+0(FP), R0 \
    ADD $limits, R0, R1 \
    VLD1 (R1), [V10.S4, V11.S4] \
    VEOR V0.B16, V0.B16, V0.B16 \
    MOVD $0x7f800000, R4 \
    VDUP R4, V1.S4 \
    VEOR V2.B16, V2.B16, V2.B16 \
    VEOR V3.B16, V3.B16, V3.B16

// Convert true lanes to powers of two and sum both halves.
#define PACK \
    MOVD $·bits(SB), R1 \
    VLD1 (R1), [V4.S4] \
    VFCMGE V2.S4, V10.S4, V2.S4 \
    VFCMGE V3.S4, V11.S4, V3.S4 \
    VSHL $4, V4.S4, V5.S4 \
    VAND V4.B16, V2.B16, V2.B16 \
    VAND V5.B16, V3.B16, V3.B16 \
    VORR V2.B16, V3.B16, V2.B16 \
    VADDV V2.S4, V2 \
    VMOV V2.S[0], R2

TEXT ·Mask2(SB), NOSPLIT, $0-25
    BEGIN(Rays2_Limit)
    AXIS(Rays2_X, minX+8(FP), maxX+16(FP))
    AXIS(Rays2_Y, minY+12(FP), maxY+20(FP))
    PACK
    MOVB R2, ret+24(FP)
    RET

TEXT ·Mask3(SB), NOSPLIT, $0-33
    BEGIN(Rays3_Limit)
    AXIS(Rays3_X, minX+8(FP), maxX+20(FP))
    AXIS(Rays3_Y, minY+12(FP), maxY+24(FP))
    AXIS(Rays3_Z, minZ+16(FP), maxZ+28(FP))
    ADD $Rays3_Near, R0, R1
    VST1 [V2.S4, V3.S4], (R1)
    PACK
    MOVB R2, ret+32(FP)
    RET
