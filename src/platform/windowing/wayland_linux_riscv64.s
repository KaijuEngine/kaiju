//go:build !android

#include "textflag.h"

// wl_dispatcher_func_t. Called synchronously inside libwayland dispatch.
// implementation is the ABIInternal PC of dispatchWayland. Pass the other
// four arguments in a frame on the host stack and preserve the host ABI.
TEXT kaijuWaylandDispatch(SB), NOSPLIT|NOFRAME, $0
	SUB $272, X2
	MOV A0, 8(X2)
	ADD $32, X2, T0
	MOV T0, 16(X2)
	MOV ZERO, 24(X2)
	MOV A1, 32(X2)
	MOV A2, 40(X2)
	MOV A3, 48(X2)
	MOV A4, 56(X2)
	MOV X8, 64(X2)
	MOVD F8, 160(X2)
	MOV X9, 72(X2)
	MOVD F9, 168(X2)
	MOV X18, 80(X2)
	MOVD F18, 176(X2)
	MOV X19, 88(X2)
	MOVD F19, 184(X2)
	MOV X20, 96(X2)
	MOVD F20, 192(X2)
	MOV X21, 104(X2)
	MOVD F21, 200(X2)
	MOV X22, 112(X2)
	MOVD F22, 208(X2)
	MOV X23, 120(X2)
	MOVD F23, 216(X2)
	MOV X24, 128(X2)
	MOVD F24, 224(X2)
	MOV X25, 136(X2)
	MOVD F25, 232(X2)
	MOV X26, 144(X2)
	MOVD F26, 240(X2)
	MOV g, 152(X2)
	MOVD F27, 248(X2)
	MOV RA, 256(X2)
	CALL runtime·load_g(SB)
	CALL runtime·cgocallback(SB)
	MOV 64(X2), X8
	MOVD 160(X2), F8
	MOV 72(X2), X9
	MOVD 168(X2), F9
	MOV 80(X2), X18
	MOVD 176(X2), F18
	MOV 88(X2), X19
	MOVD 184(X2), F19
	MOV 96(X2), X20
	MOVD 192(X2), F20
	MOV 104(X2), X21
	MOVD 200(X2), F21
	MOV 112(X2), X22
	MOVD 208(X2), F22
	MOV 120(X2), X23
	MOVD 216(X2), F23
	MOV 128(X2), X24
	MOVD 224(X2), F24
	MOV 136(X2), X25
	MOVD 232(X2), F25
	MOV 144(X2), X26
	MOVD 240(X2), F26
	MOV 152(X2), g
	MOVD 248(X2), F27
	MOV 256(X2), RA
	ADD $272, X2
	MOV ZERO, A0
	RET
