//go:build amd64 && !purego && F64

#include "textflag.h"

// In the double precision layout each half is 3 float64s and one
// metadata word with alignment padding. Keep metadata out of the arithmetic.
TEXT ·reduceAVX2(SB), NOSPLIT, $0-24
    MOVQ boxes+0(FP), SI
    MOVQ n+8(FP), CX
    MOVQ out+16(FP), DI
    VMOVUPD (SI), Y0
    VMOVUPD 32(SI), Y1
    VMOVAPD Y0, Y2
    VMOVAPD Y1, Y3
    ADDQ $64, SI
    DECQ CX
    JMP check
pairs:
    VMINPD (SI), Y0, Y0
    VMAXPD 32(SI), Y1, Y1
    VMINPD 64(SI), Y2, Y2
    VMAXPD 96(SI), Y3, Y3
    ADDQ $128, SI
    SUBQ $2, CX
check:
    CMPQ CX, $2
    JGE pairs
    VMINPD Y2, Y0, Y0
    VMAXPD Y3, Y1, Y1
    TESTQ CX, CX
    JE done
    VMINPD (SI), Y0, Y0
    VMAXPD 32(SI), Y1, Y1
done:
    VMOVUPD Y0, (DI)
    VMOVUPD Y1, 32(DI)
    VZEROUPPER
    RET

TEXT ·reduceSSE2(SB), NOSPLIT, $0-24
    MOVQ boxes+0(FP), SI
    MOVQ n+8(FP), CX
    MOVQ out+16(FP), DI
    MOVUPD (SI), X0
    MOVSD 16(SI), X1
    MOVUPD 32(SI), X2
    MOVSD 48(SI), X3
    DECQ CX
    JE done
loop:
    ADDQ $64, SI
    MOVUPD (SI), X4
    MOVUPD 32(SI), X5
    MINPD X4, X0
    MINSD 16(SI), X1
    MAXPD X5, X2
    MAXSD 48(SI), X3
    DECQ CX
    JNZ loop
done:
    MOVUPD X0, (DI)
    MOVSD X1, 16(DI)
    MOVUPD X2, 32(DI)
    MOVSD X3, 48(DI)
    RET

DATA half<>+0(SB)/8, $0x3fe0000000000000
DATA half<>+8(SB)/8, $0x3fe0000000000000
GLOBL half<>(SB), RODATA|NOPTR, $16

#define SETUP \
    MOVQ boxes+0(FP), SI \
    MOVQ n+8(FP), CX \
    MOVQ base+16(FP), AX \
    MOVQ scale+24(FP), BX \
    MOVQ dst+32(FP), DI

TEXT ·classifyAVX2(SB), NOSPLIT, $0-48
    SETUP
    VMOVUPD (AX), X0
    VMOVSD 16(AX), X5
    VINSERTF128 $1, X5, Y0, Y0
    VMOVUPD (BX), X1
    VMOVSD 16(BX), X5
    VINSERTF128 $1, X5, Y1, Y1
    VBROADCASTSD last+40(FP), Y2
    VBROADCASTSD half<>(SB), Y3
    VXORPD Y4, Y4, Y4
loop:
    VBLENDPD $7, (SI), Y4, Y5
    VBLENDPD $7, 32(SI), Y4, Y6
    VMULPD Y3, Y5, Y5
    VMULPD Y3, Y6, Y6
    VADDPD Y6, Y5, Y5
    VSUBPD Y0, Y5, Y5
    VMULPD Y1, Y5, Y5
    VMAXPD Y4, Y5, Y5
    VMINPD Y2, Y5, Y5
    VCVTTPD2DQY Y5, X5
    VMOVQ X5, (DI)
    VPEXTRD $2, X5, 8(DI)
    ADDQ $64, SI
    ADDQ $12, DI
    DECQ CX
    JNZ loop
    VZEROUPPER
    RET

TEXT ·classifySSE2(SB), NOSPLIT, $0-48
    SETUP
    MOVUPD (AX), X0
    MOVSD 16(AX), X1
    MOVUPD (BX), X2
    MOVSD 16(BX), X3
    MOVSD last+40(FP), X4
    UNPCKLPD X4, X4
    MOVUPD half<>(SB), X5
    XORPD X6, X6
loop:
    MOVUPD (SI), X7
    MOVSD 16(SI), X8
    MOVUPD 32(SI), X9
    MOVSD 48(SI), X10
    MULPD X5, X7
    MULSD X5, X8
    MULPD X5, X9
    MULSD X5, X10
    ADDPD X9, X7
    ADDSD X10, X8
    SUBPD X0, X7
    SUBSD X1, X8
    MULPD X2, X7
    MULSD X3, X8
    MAXPD X6, X7
    MAXSD X6, X8
    MINPD X4, X7
    MINSD X4, X8
    CVTTPD2PL X7, X7
    CVTTSD2SL X8, AX
    MOVQ X7, (DI)
    MOVL AX, 8(DI)
    ADDQ $64, SI
    ADDQ $12, DI
    DECQ CX
    JNZ loop
    RET

// Keep the integer count independent of floating point operations.
DATA inc<>+24(SB)/8, $1
GLOBL inc<>(SB), RODATA|NOPTR, $32

#define OFFSETS \
    MOVL (DX), AX \
    MOVL 4(DX), BX \
    MOVL 8(DX), R8 \
    ANDL $63, AX \
    ANDL $63, BX \
    ANDL $63, R8 \
    SHLQ $6, AX \
    SHLQ $6, BX \
    SHLQ $6, R8
#define STEP \
    ADDQ $64, SI \
    ADDQ $12, DX \
    DECQ CX \
    JNZ loop
#define BIN_AVX(idx,off) \
    VMOVUPD off(DI)(idx*1), Y5 \
    VMINPD Y5, Y0, Y2 \
    VMAXPD off+32(DI)(idx*1), Y1, Y3 \
    VPADDD Y6, Y5, Y5 \
    VBLENDPD $8, Y5, Y2, Y2 \
    VMOVUPD Y2, off(DI)(idx*1) \
    VMOVUPD Y3, off+32(DI)(idx*1)

TEXT ·histogramAVX2(SB), NOSPLIT, $0-32
    MOVQ boxes+0(FP), SI
    MOVQ n+8(FP), CX
    MOVQ ids+16(FP), DX
    MOVQ bins+24(FP), DI
    VXORPD Y4, Y4, Y4
    VMOVUPD inc<>(SB), Y6
loop:
    VBLENDPD $7, (SI), Y4, Y0
    VBLENDPD $7, 32(SI), Y4, Y1
    OFFSETS
    BIN_AVX(AX,0)
    BIN_AVX(BX,4096)
    BIN_AVX(R8,8192)
    STEP
    VZEROUPPER
    RET

#define BIN_SSE(idx,off) \
    MOVUPD off(DI)(idx*1), X4 \
    MOVSD off+16(DI)(idx*1), X5 \
    MOVUPD off+32(DI)(idx*1), X6 \
    MOVSD off+48(DI)(idx*1), X7 \
    MINPD X0, X4 \
    MINSD X1, X5 \
    MAXPD X2, X6 \
    MAXSD X3, X7 \
    MOVUPD X4, off(DI)(idx*1) \
    MOVSD X5, off+16(DI)(idx*1) \
    MOVUPD X6, off+32(DI)(idx*1) \
    MOVSD X7, off+48(DI)(idx*1) \
    INCL off+24(DI)(idx*1)

TEXT ·histogramSSE2(SB), NOSPLIT, $0-32
    MOVQ boxes+0(FP), SI
    MOVQ n+8(FP), CX
    MOVQ ids+16(FP), DX
    MOVQ bins+24(FP), DI
loop:
    MOVUPD (SI), X0
    MOVSD 16(SI), X1
    MOVUPD 32(SI), X2
    MOVSD 48(SI), X3
    OFFSETS
    BIN_SSE(AX,0)
    BIN_SSE(BX,4096)
    BIN_SSE(R8,8192)
    STEP
    RET
