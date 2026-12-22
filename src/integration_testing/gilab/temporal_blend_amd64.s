//go:build amd64 && gilab_temporal_sse && !purego && !F64

#include "textflag.h"

// The four RGB triples at depths 2 through 5 occupy exactly 48 bytes.
// Blend them as three adjacent groups of four floats. No padded read.
#define BLEND(OFF) \
	MOVUPS OFF(AX), X0; \
	MOVUPS OFF(BX), X1; \
	MOVUPS OFF(CX), X2; \
	SUBPS X0, X1; \
	MULPS X3, X1; \
	ADDPS X0, X1; \
	SUBPS X1, X2; \
	MULPS X4, X2; \
	ADDPS X1, X2; \
	MOVUPS X2, OFF(AX)

TEXT ·blendHigher(SB), NOSPLIT, $0-32
	MOVQ dst+0(FP), AX
	MOVQ prev+8(FP), BX
	MOVQ fresh+16(FP), CX
	MOVSS mix+24(FP), X3
	SHUFPS $0, X3, X3
	MOVSS alpha+28(FP), X4
	SHUFPS $0, X4, X4
	BLEND(24)
	BLEND(40)
	BLEND(56)
	RET
