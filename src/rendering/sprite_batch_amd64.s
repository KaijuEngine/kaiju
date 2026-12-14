//go:build !F64 && !purego

#include "textflag.h"
#include "go_asm.h"

// The two vector reductions read position and the adjacent alpha/width/
// height fields. Source and output need only float alignment.
TEXT ·spriteBoundsSSE2(SB), NOSPLIT, $0-24
	MOVQ sprites+0(FP), SI
	MOVQ n+8(FP), CX
	MOVQ out+16(FP), DI
	MOVUPS (SI), X0
	MOVAPS X0, X1
	MOVUPS const_spriteAlpha(SI), X2
	MOVAPS X2, X3
	DECQ CX
	JZ done
loop:
	ADDQ $const_spriteStep, SI
	MOVUPS (SI), X4
	MOVUPS const_spriteAlpha(SI), X5
	MINPS X4, X0
	MAXPS X4, X1
	MINPS X5, X2
	MAXPS X5, X3
	DECQ CX
	JNZ loop
done:
	MOVUPS X0, spriteBounds_lo(DI)
	MOVUPS X1, spriteBounds_hi(DI)
	MOVUPS X2, spriteBounds_minAttr(DI)
	MOVUPS X3, spriteBounds_maxAttr(DI)
	RET
