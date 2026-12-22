//go:build amd64 && !F64 && !purego && !gilab_local_go

#include "textflag.h"

// Visit one donor row at a time. X0 repeats [old, now] twice. Each
// unpack replicates two weights to multiply both observations together.
TEXT ·transferPairsSSE2(SB), NOSPLIT, $0-72
	MOVQ dst_base+0(FP), AX
	MOVQ src_base+24(FP), BX
	MOVQ src_len+32(FP), CX
	MOVQ weights_base+48(FP), DX
	TESTQ CX, CX
	JZ done
	MOVQ CX, R8
donor:
	MOVQ (BX), X0
	SHUFPS $0x44, X0, X0
	MOVQ AX, DI
	MOVQ CX, SI
	CMPQ SI, $4
	JL tail
packed:
	MOVUPS (DX), X1
	MOVAPS X1, X2
	UNPCKLPS X1, X1
	UNPCKHPS X2, X2
	MOVUPS (DI), X3
	MOVUPS 16(DI), X4
	MULPS X0, X1
	MULPS X0, X2
	ADDPS X1, X3
	ADDPS X2, X4
	MOVUPS X3, (DI)
	MOVUPS X4, 16(DI)
	ADDQ $16, DX
	ADDQ $32, DI
	SUBQ $4, SI
	CMPQ SI, $4
	JGE packed
tail:
	TESTQ SI, SI
	JZ next
single:
	MOVSS (DX), X1
	UNPCKLPS X1, X1
	MOVQ (DI), X3
	MULPS X0, X1
	ADDPS X1, X3
	MOVQ X3, (DI)
	ADDQ $4, DX
	ADDQ $8, DI
	DECQ SI
	JNZ single
next:
	ADDQ $8, BX
	DECQ R8
	JNZ donor
done:
	RET
