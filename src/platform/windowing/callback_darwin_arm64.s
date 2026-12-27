//go:build !ios

#include "textflag.h"

TEXT kaijuShouldClose(SB),NOSPLIT|NOFRAME,$0
 MOVD R0,·closedView(SB)
 MOVD $0,R0
 RET
// touches*WithEvent: tail-call [touchEvents addObject:event]. R2 holds event.
TEXT kaijuTouchEvent(SB),NOSPLIT|NOFRAME,$0
 MOVD ·touchEvents(SB),R0
 MOVD ·addObjectSEL(SB),R1
 MOVD ·objcSend(SB),R9
 JMP (R9)
TEXT kaijuDragYes(SB),NOSPLIT|NOFRAME,$0
 MOVD $1,R0
 RET
TEXT kaijuPerformDrag(SB),NOSPLIT|NOFRAME,$0
 STP.W (R19,R30),-16(RSP)
 MOVD R0,·dropView(SB)
 MOVD R2,R19
 MOVD R2,R0
 MOVD ·locationSEL(SB),R1
 MOVD ·objcSend(SB),R9
 CALL (R9)
 FMOVD F0,·dropX(SB)
 FMOVD F1,·dropY(SB)
 MOVD R19,R0
 MOVD ·pasteboardSEL(SB),R1
 MOVD ·objcSend(SB),R9
 CALL (R9)
 MOVD ·readSEL(SB),R1
 MOVD ·urlClasses(SB),R2
 MOVD $0,R3
 MOVD ·objcSend(SB),R9
 CALL (R9)
 MOVD ·retainSEL(SB),R1
 MOVD ·objcSend(SB),R9
 CALL (R9)
 MOVD R0,·dropURLs(SB)
 MOVD $1,R0
 LDP.P 16(RSP),(R19,R30)
 RET
