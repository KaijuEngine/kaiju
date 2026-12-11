//go:build linux || darwin || freebsd

#include "textflag.h"
#include "go_asm.h"

// SysV ABI. Preserve the frame across the call and align SP to 16 bytes.
TEXT kaijuNativeCall(SB), NOSPLIT|NOFRAME, $0
	PUSHQ BX
	MOVQ DI, BX
	SUBQ $48, SP
	MOVOU frame_args+48(BX), X4
	MOVOU X4, 0(SP)
	MOVOU frame_args+64(BX), X4
	MOVOU X4, 16(SP)
	MOVOU frame_args+80(BX), X4
	MOVOU X4, 32(SP)
	MOVQ frame_args+0(BX), DI
	MOVQ frame_args+8(BX), SI
	MOVQ frame_args+16(BX), DX
	MOVQ frame_args+24(BX), CX
	MOVQ frame_args+32(BX), R8
	MOVQ frame_args+40(BX), R9
	MOVQ SI, X0
	MOVQ DX, X1
	MOVQ CX, X2
	CALL frame_fn(BX)
	MOVQ AX, frame_result(BX)
	ADDQ $48, SP
	POPQ BX
	RET
