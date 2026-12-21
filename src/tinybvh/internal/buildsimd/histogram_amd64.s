//go:build amd64 && !purego && !F64

#include "textflag.h"

// The fourth lane contains an integer count. Keep it independent of the
// result of MINPS, even on threads that flush subnormal floats to zero.
DATA xyz<>+0(SB)/8, $0xffffffffffffffff
DATA xyz<>+8(SB)/8, $0x00000000ffffffff
DATA xyz<>+16(SB)/8, $0xffffffffffffffff
DATA xyz<>+24(SB)/8, $0x00000000ffffffff
GLOBL xyz<>(SB), RODATA|NOPTR, $32
DATA inc<>+12(SB)/4, $1
GLOBL inc<>(SB), RODATA|NOPTR, $32

#define INIT \
    MOVQ boxes+0(FP), SI \
    MOVQ n+8(FP), CX \
    MOVQ ids+16(FP), DX \
    MOVQ bins+24(FP), DI
#define OFFSETS \
    MOVL (DX), AX \
    MOVL 4(DX), BX \
    MOVL 8(DX), R8 \
    ANDL $63, AX \
    ANDL $63, BX \
    ANDL $63, R8 \
    SHLQ $5, AX \
    SHLQ $5, BX \
    SHLQ $5, R8
#define STEP \
    ADDQ $32, SI \
    ADDQ $12, DX \
    DECQ CX \
    JNZ loop
#define BIN_SSE(idx,off) \
    MOVUPS off(DI)(idx*1), X2 \
    MOVUPS off+16(DI)(idx*1), X3 \
    MOVAPS X4, X5 \
    ANDNPS X2, X5 \
    MINPS X0, X2 \
    MAXPS X1, X3 \
    PADDL X6, X5 \
    ANDPS X4, X2 \
    ORPS X5, X2 \
    MOVUPS X2, off(DI)(idx*1) \
    MOVUPS X3, off+16(DI)(idx*1)

TEXT ·histogramSSE2(SB), NOSPLIT, $0-32
    INIT
    MOVUPS xyz<>(SB), X4
    MOVUPS inc<>(SB), X6
loop:
    MOVUPS (SI), X0
    MOVUPS 16(SI), X1
    ANDPS X4, X0
    ANDPS X4, X1
    OFFSETS
    BIN_SSE(AX,0)
    BIN_SSE(BX,2048)
    BIN_SSE(R8,4096)
    STEP
    RET

#define BIN_AVX(idx,off) \
    VMOVUPS off(DI)(idx*1), Y1 \
    VMINPS Y0, Y1, Y2 \
    VMAXPS Y0, Y1, Y3 \
    VPADDD Y6, Y1, Y1 \
    VBLENDPS $0xf0, Y3, Y2, Y2 \
    VBLENDPS $8, Y1, Y2, Y2 \
    VMOVUPS Y2, off(DI)(idx*1)

TEXT ·histogramAVX2(SB), NOSPLIT, $0-32
    INIT
    VMOVUPS xyz<>(SB), Y4
    VMOVUPS inc<>(SB), Y6
loop:
    VANDPS (SI), Y4, Y0
    OFFSETS
    BIN_AVX(AX,0)
    BIN_AVX(BX,2048)
    BIN_AVX(R8,4096)
    STEP
    VZEROUPPER
    RET
