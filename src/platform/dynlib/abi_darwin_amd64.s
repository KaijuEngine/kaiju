#include "textflag.h"
#include "go_asm.h"

TEXT kaijuDarwinCall(SB), NOSPLIT|NOFRAME, $0
 PUSHQ BX
 MOVQ DI, BX
 SUBQ $32, SP
 MOVOU DarwinCall_Float+0(BX), X4
 MOVOU DarwinCall_Float+16(BX), X5
 MOVOU X4, 0(SP)
 MOVOU X5, 16(SP)
 MOVSD DarwinCall_Float+0(BX), X0
 MOVSD DarwinCall_Float+8(BX), X1
 MOVSD DarwinCall_Float+16(BX), X2
 MOVSD DarwinCall_Float+24(BX), X3
 MOVQ DarwinCall_Integer+0(BX), DI
 MOVQ DarwinCall_Integer+8(BX), SI
 MOVQ DarwinCall_Integer+16(BX), DX
 MOVQ DarwinCall_Integer+24(BX), CX
 MOVQ DarwinCall_Integer+32(BX), R8
 MOVQ DarwinCall_Integer+40(BX), R9
 CALL DarwinCall_Function(BX)
 MOVQ AX, DarwinCall_Result(BX)
 MOVSD X0, DarwinCall_Returned+0(BX)
 MOVSD X1, DarwinCall_Returned+8(BX)
 ADDQ $32, SP
 POPQ BX
 RET
