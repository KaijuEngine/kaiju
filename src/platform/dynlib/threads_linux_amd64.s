//go:build !cgo

#include "textflag.h"

TEXT kaijuThreadInit(SB), NOSPLIT|NOFRAME, $0
	MOVQ SI, ·setG(SB)
	RET

TEXT kaijuNotify(SB), NOSPLIT|NOFRAME, $0
	RET

TEXT kaijuSetenv(SB), NOSPLIT|NOFRAME, $0
	MOVQ 8(DI), SI
	MOVQ (DI), DI
	MOVL $1, DX
	JMP kd_setenv(SB)
TEXT kaijuUnsetenv(SB), NOSPLIT|NOFRAME, $0
	MOVQ (DI), DI
	JMP kd_unsetenv(SB)

// runtime.cgothreadstart contains g0, tls, mstart. Copy g0 and mstart
// before returning to the parent. pthread sets up TLS itself. Block signals
// until mstart installs the Go signal stack and restores the inherited mask.
TEXT kaijuThreadStart(SB), NOSPLIT|NOFRAME, $0
	PUSHQ BX
	PUSHQ R12
	PUSHQ R13
	SUBQ $336, SP // two sigsets, pthread_attr_t, pthread_t, stack size
	MOVQ (DI), R12
	MOVQ 16(DI), R13
	MOVL $16, DI
	CALL kd_malloc(SB)
	TESTQ AX, AX
	JE failed
	MOVQ AX, BX
	MOVQ R12, 0(BX)
	MOVQ R13, 8(BX)
	MOVQ SP, DI
	CALL kd_sigfillset(SB)
	MOVL $2, DI
	MOVQ SP, SI
	LEAQ 128(SP), DX
	CALL kd_mask(SB)
	LEAQ 256(SP), DI
	CALL kd_attr_init(SB)
	LEAQ 256(SP), DI
	MOVL $1, SI
	CALL kd_detach(SB)
	LEAQ 256(SP), DI
	LEAQ 328(SP), SI
	CALL kd_attr_size(SB)
	MOVQ 328(SP), AX
	MOVQ AX, 8(R12) // mstart derives stack.lo from this size
	LEAQ 320(SP), DI
	LEAQ 256(SP), SI
	LEAQ threadEntry<>(SB), DX
	MOVQ BX, CX
	CALL kd_create(SB)
	TESTL AX, AX
	JNE failed
	LEAQ 256(SP), DI
	CALL kd_attr_destroy(SB)
	MOVL $2, DI
	LEAQ 128(SP), SI
	XORL DX, DX
	CALL kd_mask(SB)
	ADDQ $336, SP
	POPQ R13
	POPQ R12
	POPQ BX
	RET
failed:
	CALL kd_abort(SB)
	UNDEF

TEXT threadEntry<>(SB), NOSPLIT|NOFRAME, $0
	PUSHQ BX
	PUSHQ BP
	PUSHQ R12
	PUSHQ R13
	PUSHQ R14
	PUSHQ R15
	SUBQ $8, SP
	MOVQ (DI), BX
	MOVQ 8(DI), R12
	CALL kd_free(SB)
	MOVQ BX, DI
	MOVQ ·setG(SB), AX
	CALL AX
	CALL R12
	ADDQ $8, SP
	POPQ R15
	POPQ R14
	POPQ R13
	POPQ R12
	POPQ BP
	POPQ BX
	XORL AX, AX
	RET
