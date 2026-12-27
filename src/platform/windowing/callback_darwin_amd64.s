//go:build !ios

#include "textflag.h"

// IMP(self, _cmd, sender). The engine owns the close sequence, including
// waiting for Vulkan before it releases the view.
TEXT kaijuShouldClose(SB),NOSPLIT|NOFRAME,$0
 MOVQ DI, ·closedView(SB)
 XORL AX,AX
 RET
// touches*WithEvent: tail-call [touchEvents addObject:event]. DX holds event.
TEXT kaijuTouchEvent(SB),NOSPLIT|NOFRAME,$0
 MOVQ ·touchEvents(SB),DI
 MOVQ ·addObjectSEL(SB),SI
 MOVQ ·objcSend(SB),AX
 JMP AX
TEXT kaijuDragYes(SB),NOSPLIT|NOFRAME,$0
 MOVL $1,AX
 RET
TEXT kaijuPerformDrag(SB),NOSPLIT|NOFRAME,$0
 PUSHQ BX
 MOVQ DI,·dropView(SB)
 MOVQ DX,BX
 MOVQ BX,DI
 MOVQ ·locationSEL(SB),SI
 MOVQ ·objcSend(SB),AX
 CALL AX
 MOVSD X0,·dropX(SB)
 MOVSD X1,·dropY(SB)
 MOVQ BX,DI
 MOVQ ·pasteboardSEL(SB),SI
 MOVQ ·objcSend(SB),AX
 CALL AX
 MOVQ AX,DI
 MOVQ ·readSEL(SB),SI
 MOVQ ·urlClasses(SB),DX
 XORQ CX,CX
 MOVQ ·objcSend(SB),AX
 CALL AX
 MOVQ AX,DI
 MOVQ ·retainSEL(SB),SI
 MOVQ ·objcSend(SB),AX
 CALL AX
 MOVQ AX,·dropURLs(SB)
 MOVL $1,AX
 POPQ BX
 RET
