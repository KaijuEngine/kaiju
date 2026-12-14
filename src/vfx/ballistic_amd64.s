//go:build !F64 && !purego

#include "textflag.h"
#include "go_asm.h"

// Constant acceleration path, one cache line per sprite. Each 3D integration
// occupies XYZ in a packed vector. A zero W step preserves phase and spin.
// Mirror updateScalar's operation order, including unordered swap removal.
TEXT ·ballisticSSE2(SB), NOSPLIT, $0-56
    MOVQ sprites+0(FP), SI
    MOVQ life+8(FP), DI
    MOVQ n+16(FP), CX
    MOVQ curve+24(FP), R8
    MOVQ sim+32(FP), AX
    MOVL now+40(FP), R9
    MOVQ simulation_dv(AX), X8
    MOVSS simulation_dv+8(AX), X0
    MOVLHPS X0, X8
    MOVQ simulation_half(AX), X9
    MOVSS simulation_half+8(AX), X0
    MOVLHPS X0, X9
    MOVL $const_tickRate, AX
    CVTSQ2SS AX, X1
    MOVSS $(1.0), X10
    DIVSS X1, X10
    SHUFPS $0x40, X10, X10
    MOVL $(const_samples-1), AX
    CVTSQ2SS AX, X11
    XORQ DX, DX
next:
    CMPQ DX, CX
    JGE done
    MOVL R9, AX
    SUBL lifetime_born(DI), AX
    XORPS X0, X0
    CVTSQ2SS AX, X0
    MOVSS lifetime_duration(DI), X1
    UCOMISS X1, X0
    JCC retire
    DIVSS X1, X0

    MOVUPS Sprite_Velocity(SI), X2
    MOVUPS Sprite_Position(SI), X3
    MOVAPS X2, X4
    ADDPS X9, X4
    MULPS X10, X4
    ADDPS X4, X3
    ADDPS X8, X2
    MOVUPS X3, Sprite_Position(SI)
    MOVUPS X2, Sprite_Velocity(SI)

    MOVSS X0, Sprite_Age(SI)
    MULSS X11, X0
    CVTTSS2SQ X0, AX
    IMULQ $sample__size, AX
    MOVUPS sample_color(R8)(AX*1), X5
    MOVQ sample_width(R8)(AX*1), X6
    MOVUPS X5, Sprite_Color(SI)
    MOVQ X6, Sprite_Width(SI)
    ADDQ $Sprite__size, SI
    ADDQ $lifetime__size, DI
    INCQ DX
    JMP next

retire:
    DECQ CX
    MOVQ CX, AX
    SUBQ DX, AX
    MOVQ (DI)(AX*8), R10
    MOVQ R10, (DI)
    IMULQ $Sprite__size, AX
    MOVUPS 0(SI)(AX*1), X1
    MOVUPS 16(SI)(AX*1), X2
    MOVUPS 32(SI)(AX*1), X3
    MOVUPS 48(SI)(AX*1), X4
    MOVUPS X1, 0(SI)
    MOVUPS X2, 16(SI)
    MOVUPS X3, 32(SI)
    MOVUPS X4, 48(SI)
    JMP next
done:
    MOVQ CX, ret+48(FP)
    RET
