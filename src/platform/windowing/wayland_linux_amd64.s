//go:build !android

#include "textflag.h"

// wl_dispatcher_func_t. Called synchronously inside libwayland dispatch.
// implementation is the ABIInternal PC of dispatchWayland. Pass the other
// four arguments in a frame on the host stack and preserve the host ABI.
TEXT kaijuWaylandDispatch(SB), NOSPLIT|NOFRAME, $0
	PUSHQ BX
	PUSHQ BP
	PUSHQ R12
	PUSHQ R13
	PUSHQ R14
	PUSHQ R15
	SUBQ $56, SP
	MOVQ DI, 0(SP)
	LEAQ 24(SP), AX
	MOVQ AX, 8(SP)
	MOVQ $0, 16(SP)
	MOVQ SI, 24(SP)
	MOVL DX, 32(SP)
	MOVQ CX, 40(SP)
	MOVQ R8, 48(SP)
	CALL runtime·cgocallback(SB)
	ADDQ $56, SP
	POPQ R15
	POPQ R14
	POPQ R13
	POPQ R12
	POPQ BP
	POPQ BX
	XORL AX, AX
	RET
