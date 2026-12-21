//go:build amd64 && !purego

#include "textflag.h"

// Refit one binary node. Avoid writing either metadata word, even when
// dst aliases a child. MOVUPS because 32-byte nodes can be unaligned.
TEXT ·union(SB), NOSPLIT, $0-24
    MOVQ dst+0(FP), AX
    MOVQ left+8(FP), BX
    MOVQ right+16(FP), DX
    MOVUPS (BX), X0
    MOVUPS 16(BX), X1
    MOVUPS (DX), X2
    MOVUPS 16(DX), X3
    MINPS X2, X0
    MAXPS X3, X1
    MOVQ X0, (AX)
    MOVQ X1, 16(AX)
    PSRLDQ $8, X0
    PSRLDQ $8, X1
    MOVL X0, 8(AX)
    MOVL X1, 24(AX)
    RET


TEXT ·union64(SB), NOSPLIT, $0-24
    MOVQ dst+0(FP), AX
    MOVQ left+8(FP), BX
    MOVQ right+16(FP), DX
    MOVUPD (BX), X0
    MOVSD 16(BX), X1
    MOVUPD 32(BX), X2
    MOVSD 48(BX), X3
    MOVUPD (DX), X4
    MOVUPD 32(DX), X5
    MINPD X4, X0
    MINSD 16(DX), X1
    MAXPD X5, X2
    MAXSD 48(DX), X3
    MOVUPD X0, (AX)
    MOVSD X1, 16(AX)
    MOVUPD X2, 32(AX)
    MOVSD X3, 48(AX)
    RET
