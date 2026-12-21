//go:build F64 && !purego

#include "textflag.h"
#include "go_asm.h"

DATA lanes<>+0(SB)/8, $1
DATA lanes<>+8(SB)/8, $2
GLOBL lanes<>(SB), RODATA|NOPTR, $16

// All lanes share the same origin and bounds. Compute the parallel
// replacement (+Inf inside the slab, -Inf outside) once per axis.
#define BOUNDS(lo, hi, a, b, inf) \
    MOVD lo, R2 \
    MOVD hi, R3 \
    VDUP R2, a.D2 \
    VDUP R3, b.D2 \
    VFCMGT V0.D2, a.D2, inf.D2 \
    VFCMGT b.D2, V0.D2, V9.D2 \
    VORR V9.B16, inf.B16, inf.B16 \
    VSHL $63, inf.D2, inf.D2 \
    VORR V1.B16, inf.B16, inf.B16

#define SLAB(off, a, b, inf) \
    ADD $off, R0, R1 \
    VLD1 (R1), [V4.D2] \
    VFMUL a.D2, V4.D2, V5.D2 \
    VFMUL b.D2, V4.D2, V6.D2 \
    VFCMEQ V0.D2, V4.D2, V4.D2 \
    VFMIN V5.D2, V6.D2, V7.D2 \
    VFMAX V5.D2, V6.D2, V8.D2 \
    VBIT V4.B16, inf.B16, V8.B16 \
    VFMAX V7.D2, V2.D2, V2.D2 \
    VFMIN V8.D2, V3.D2, V3.D2

TEXT ·mask64(SB), NOSPLIT, $0-57
    MOVD p+0(FP), R0
    MOVD $0x7ff0000000000000, R4
    VDUP R4, V1.D2
    VEOR V0.B16, V0.B16, V0.B16
    BOUNDS(minX+8(FP), maxX+32(FP), V10, V11, V12)
    BOUNDS(minY+16(FP), maxY+40(FP), V13, V14, V15)
    BOUNDS(minZ+24(FP), maxZ+48(FP), V16, V17, V18)
    MOVD $lanes<>(SB), R1
    VLD1 (R1), [V19.D2]
    VEOR V20.B16, V20.B16, V20.B16
    MOVD $4, R4
again:
    VEOR V2.B16, V2.B16, V2.B16
    ADD $ViewRays_Limit, R0, R1
    VLD1 (R1), [V3.D2]
    SLAB(ViewRays_X, V10, V11, V12)
    SLAB(ViewRays_Y, V13, V14, V15)
    SLAB(ViewRays_Z, V16, V17, V18)
    ADD $ViewRays_Near, R0, R1
    VST1 [V2.D2], (R1)
    VFCMGE V2.D2, V3.D2, V2.D2
    VAND V19.B16, V2.B16, V2.B16
    VORR V2.B16, V20.B16, V20.B16
    VSHL $2, V19.D2, V19.D2
    ADD $16, R0
    SUBS $1, R4
    BNE again
    VADDV V20.S4, V20
    VMOV V20.S[0], R2
    MOVB R2, ret+56(FP)
    RET
