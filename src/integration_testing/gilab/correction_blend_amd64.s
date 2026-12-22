//go:build amd64 && !F64 && !purego && !gilab_local_go

#include "textflag.h"

// Four RGB triples occupy three consecutive four-lane vectors. Use
// unaligned loads, keeping both additions in the same order as Go.
#define BLEND(OFF) \
	MOVUPS OFF(AX), X0; \
	MOVUPS OFF(BX), X1; \
	MOVUPS OFF(CX), X2; \
	MULPS X3, X0; \
	MULPS X4, X1; \
	MULPS X5, X2; \
	ADDPS X1, X0; \
	ADDPS X2, X0; \
	MOVUPS X0, OFF(AX)

TEXT ·correctionBlend(SB), NOSPLIT, $0-36
	MOVQ dst+0(FP), AX
	MOVQ prev+8(FP), BX
	MOVQ fresh+16(FP), CX
	MOVSS oldWeight+24(FP), X3
	SHUFPS $0, X3, X3
	MOVSS resolvedWeight+28(FP), X4
	SHUFPS $0, X4, X4
	MOVSS freshWeight+32(FP), X5
	SHUFPS $0, X5, X5
	BLEND(24)
	BLEND(40)
	BLEND(56)
	RET
