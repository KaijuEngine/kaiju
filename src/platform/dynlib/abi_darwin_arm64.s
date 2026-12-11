#include "textflag.h"
#include "go_asm.h"

TEXT kaijuDarwinCall(SB), NOSPLIT|NOFRAME, $0
 STP.W (R19,R30), -16(RSP)
 MOVD R0, R19
 LDP DarwinCall_Integer+0(R19), (R0,R1)
 LDP DarwinCall_Integer+16(R19), (R2,R3)
 LDP DarwinCall_Integer+32(R19), (R4,R5)
 FMOVD DarwinCall_Float+0(R19), F0
 FMOVD DarwinCall_Float+8(R19), F1
 FMOVD DarwinCall_Float+16(R19), F2
 FMOVD DarwinCall_Float+24(R19), F3
 MOVD DarwinCall_Function(R19), R9
 CALL (R9)
 MOVD R0, DarwinCall_Result(R19)
 FMOVD F0, DarwinCall_Returned+0(R19)
 FMOVD F1, DarwinCall_Returned+8(R19)
 FMOVD F2, DarwinCall_Returned+16(R19)
 FMOVD F3, DarwinCall_Returned+24(R19)
 LDP.P 16(RSP), (R19,R30)
 RET
