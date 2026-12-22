//go:build amd64 && !F64 && !purego && !gilab_local_go

#include "textflag.h"

// X8 holds one donor's [old A, new A, old B, new B]. Broadcast each
// weight across its four lanes, retaining donor order for every sum.
#define ADVANCE(OFF, A, B, C, D) \
	MOVUPS OFF(DI), X9; \
	MOVAPS X9, X10; \
	MOVAPS X9, X11; \
	MOVAPS X9, X12; \
	SHUFPS $0x00, X9, X9; \
	SHUFPS $0x55, X10, X10; \
	SHUFPS $0xaa, X11, X11; \
	SHUFPS $0xff, X12, X12; \
	MULPS X8, X9; \
	MULPS X8, X10; \
	MULPS X8, X11; \
	MULPS X8, X12; \
	ADDPS X9, A; \
	ADDPS X10, B; \
	ADDPS X11, C; \
	ADDPS X12, D

TEXT ·transferSplitNative(SB), NOSPLIT, $0-72
	MOVQ dst_base+0(FP), AX
	MOVQ src_base+24(FP), BX
	MOVQ src_len+32(FP), CX
	MOVQ weights_base+48(FP), DX
	MOVQ CX, R8
	SHLQ $2, R8
	MOVQ CX, R9
	CMPQ R9, $8
	JL tail

// Keep eight receivers in registers for the full donor traversal.
block:
	MOVUPS 0(AX), X0
	MOVUPS 16(AX), X1
	MOVUPS 32(AX), X2
	MOVUPS 48(AX), X3
	MOVUPS 64(AX), X4
	MOVUPS 80(AX), X5
	MOVUPS 96(AX), X6
	MOVUPS 112(AX), X7
	MOVQ BX, SI
	MOVQ DX, DI
	MOVQ CX, R10
donor:
	MOVUPS (SI), X8
	ADVANCE(0, X0, X1, X2, X3)
	ADVANCE(16, X4, X5, X6, X7)
	ADDQ R8, DI
	ADDQ $16, SI
	DECQ R10
	JNZ donor
	MOVUPS X0, 0(AX)
	MOVUPS X1, 16(AX)
	MOVUPS X2, 32(AX)
	MOVUPS X3, 48(AX)
	MOVUPS X4, 64(AX)
	MOVUPS X5, 80(AX)
	MOVUPS X6, 96(AX)
	MOVUPS X7, 112(AX)
	ADDQ $128, AX
	ADDQ $32, DX
	SUBQ $8, R9
	CMPQ R9, $8
	JGE block

// For a partial block visit donors in order, loading only valid weights.
tail:
	TESTQ R9, R9
	JZ done
tailDonor:
	MOVUPS (BX), X8
	MOVQ AX, SI
	MOVQ DX, DI
	MOVQ R9, R10
receiver:
	MOVSS (DI), X9
	SHUFPS $0, X9, X9
	MULPS X8, X9
	MOVUPS (SI), X0
	ADDPS X9, X0
	MOVUPS X0, (SI)
	ADDQ $4, DI
	ADDQ $16, SI
	DECQ R10
	JNZ receiver
	ADDQ R8, DX
	ADDQ $16, BX
	DECQ CX
	JNZ tailDonor
done:
	RET
