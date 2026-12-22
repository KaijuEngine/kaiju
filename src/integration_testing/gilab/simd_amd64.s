//go:build amd64 && !purego && !F64

#include "textflag.h"
#include "go_asm.h"

// One ray against four padded rectangle bounds per iteration. Load ray
// components individually: a vec is only 12 bytes. All six packed loads
// stay inside the 96-byte slab4 and require no alignment.
#define BROADCAST(OFF, BASE, REG) \
	MOVSS OFF(BASE), REG; \
	SHUFPS $0, REG, REG

#define SLAB(OFF, ORIGIN, INV) \
	MOVUPS slab4_lo+OFF(SI), X8; \
	MOVUPS slab4_hi+OFF(SI), X9; \
	SUBPS ORIGIN, X8; \
	SUBPS ORIGIN, X9; \
	MULPS INV, X8; \
	MULPS INV, X9; \
	MOVAPS X8, X10; \
	MINPS X9, X8; \
	MAXPS X9, X10; \
	MAXPS X8, X6; \
	MINPS X10, X7

TEXT ·intersectPackets(SB), NOSPLIT, $0-48
	MOVQ start+0(FP), SI
	MOVQ count+8(FP), CX
	MOVQ p+16(FP), AX
	MOVQ inv+24(FP), BX
	BROADCAST(0, AX, X0)
	BROADCAST(4, AX, X1)
	BROADCAST(8, AX, X2)
	BROADCAST(0, BX, X3)
	BROADCAST(4, BX, X4)
	BROADCAST(8, BX, X5)
	MOVSS limit+32(FP), X11
	SHUFPS $0, X11, X11
	// Iterate backwards so lane zero of the first packet ends at bit 0.
	IMULQ $slab4__size, CX
	ADDQ CX, SI
	XORQ AX, AX
loop:
	SUBQ $slab4__size, SI
	XORPS X6, X6
	MOVAPS X11, X7
	SLAB(0, X0, X3)
	SLAB(16, X1, X4)
	SLAB(32, X2, X5)
	CMPPS X7, X6, $2 // near <= far
	MOVMSKPS X6, DX
	SHLQ $4, AX
	ORQ DX, AX
	SUBQ $slab4__size, CX
	JNZ loop
	MOVQ AX, ret+40(FP)
	RET
