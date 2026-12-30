//go:build !cgo && !android

#include "textflag.h"

// Capture the runtime's native TLS setter during rt0_go.
TEXT kaijuThreadInit(SB), NOSPLIT|NOFRAME, $0
	MOV A1, ·setG(SB)
	RET
TEXT kaijuNotify(SB), NOSPLIT|NOFRAME, $0
	RET

// Hooks entered from Go must realign the native stack as in kaijuNativeCall.
#define ENV_CALL(fn) \
	MOV X2, T0; \
	AND $-16, X2; \
	SUB $16, X2; \
	MOV T0, 0(X2); \
	MOV RA, 8(X2); \
	CALL fn(SB); \
	MOV 8(X2), RA; \
	MOV 0(X2), X2; \
	RET

TEXT kaijuSetenv(SB), NOSPLIT|NOFRAME, $0
	MOV 8(A0), A1
	MOV 0(A0), A0
	MOV $1, A2
	ENV_CALL(kd_setenv)
TEXT kaijuUnsetenv(SB), NOSPLIT|NOFRAME, $0
	MOV 0(A0), A0
	ENV_CALL(kd_unsetenv)

// As on arm64, copy g and the entry point before returning to Go.
// The frame holds two sigset_t values followed by the attributes,
// pthread ID, stack size and saved registers.
TEXT kaijuThreadStart(SB), NOSPLIT|NOFRAME, $0
	MOV X2, T0
	AND $-16, X2
	SUB $384, X2
	MOV T0, 368(X2)
	MOV X8, 336(X2)
	MOV X9, 344(X2)
	MOV X18, 352(X2)
	MOV RA, 360(X2)
	MOV 0(A0), X8
	MOV 16(A0), X9
	MOV $16, A0
	CALL kd_malloc(SB)
	BEQZ A0, failed
	MOV A0, X18
	MOV X8, 0(X18)
	MOV X9, 8(X18)
	MOV X2, A0
	CALL kd_sigfillset(SB)
	MOV $2, A0
	MOV X2, A1
	ADD $128, X2, A2
	CALL kd_mask(SB)
	BNEZ A0, failed
	ADD $256, X2, A0
	CALL kd_attr_init(SB)
	BNEZ A0, failed
	ADD $256, X2, A0
	MOV $1, A1
	CALL kd_detach(SB)
	BNEZ A0, failed
	ADD $256, X2, A0
	ADD $328, X2, A1
	CALL kd_attr_size(SB)
	BNEZ A0, failed
	MOV 328(X2), A0
	MOV A0, 8(X8)
	ADD $320, X2, A0
	ADD $256, X2, A1
	MOV $threadEntry<>(SB), A2
	MOV X18, A3
	CALL kd_create(SB)
	BNEZ A0, failed
	ADD $256, X2, A0
	CALL kd_attr_destroy(SB)
	MOV $2, A0
	ADD $128, X2, A1
	MOV ZERO, A2
	CALL kd_mask(SB)
	BNEZ A0, failed
	MOV 336(X2), X8
	MOV 344(X2), X9
	MOV 352(X2), X18
	MOV 360(X2), RA
	MOV 368(X2), X2
	RET
failed:
	CALL kd_abort(SB)
	UNDEF

// The native caller expects s0..s11 and fs0..fs11 to survive Go mstart.
// X27 is Go's g register.
TEXT threadEntry<>(SB), NOSPLIT|NOFRAME, $0
	SUB $208, X2
	MOV RA, 192(X2)
	MOV X8, 0(X2)
	MOV X9, 8(X2)
	MOV X18, 16(X2)
	MOV X19, 24(X2)
	MOV X20, 32(X2)
	MOV X21, 40(X2)
	MOV X22, 48(X2)
	MOV X23, 56(X2)
	MOV X24, 64(X2)
	MOV X25, 72(X2)
	MOV X26, 80(X2)
	MOV g, 88(X2)
	MOVD F8, 96(X2)
	MOVD F9, 104(X2)
	MOVD F18, 112(X2)
	MOVD F19, 120(X2)
	MOVD F20, 128(X2)
	MOVD F21, 136(X2)
	MOVD F22, 144(X2)
	MOVD F23, 152(X2)
	MOVD F24, 160(X2)
	MOVD F25, 168(X2)
	MOVD F26, 176(X2)
	MOVD F27, 184(X2)
	MOV 0(A0), X8
	MOV 8(A0), X9
	CALL kd_free(SB)
	MOV X8, A0
	MOV ·setG(SB), T0
	JALR RA, T0
	JALR RA, X9
	MOV 0(X2), X8
	MOV 8(X2), X9
	MOV 16(X2), X18
	MOV 24(X2), X19
	MOV 32(X2), X20
	MOV 40(X2), X21
	MOV 48(X2), X22
	MOV 56(X2), X23
	MOV 64(X2), X24
	MOV 72(X2), X25
	MOV 80(X2), X26
	MOV 88(X2), g
	MOVD 96(X2), F8
	MOVD 104(X2), F9
	MOVD 112(X2), F18
	MOVD 120(X2), F19
	MOVD 128(X2), F20
	MOVD 136(X2), F21
	MOVD 144(X2), F22
	MOVD 152(X2), F23
	MOVD 160(X2), F24
	MOVD 168(X2), F25
	MOVD 176(X2), F26
	MOVD 184(X2), F27
	MOV 192(X2), RA
	ADD $208, X2
	MOV ZERO, A0
	RET
