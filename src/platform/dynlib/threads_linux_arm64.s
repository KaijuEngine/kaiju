//go:build !cgo

#include "textflag.h"

// The runtime gives us its native-ABI TLS setter at startup.
TEXT kaijuThreadInit(SB), NOSPLIT|NOFRAME, $0
	MOVD R1, ·setG(SB)
	RET
TEXT kaijuNotify(SB), NOSPLIT|NOFRAME, $0
	RET
TEXT kaijuSetenv(SB), NOSPLIT|NOFRAME, $0
	LDP 0(R0), (R0, R1)
	MOVD $1, R2
	JMP kd_setenv(SB)
TEXT kaijuUnsetenv(SB), NOSPLIT|NOFRAME, $0
	MOVD (R0), R0
	JMP kd_unsetenv(SB)

// As on amd64, start a detached pthread with signals blocked, and copy
// the two live fields of runtime.cgothreadstart before returning.
TEXT kaijuThreadStart(SB), NOSPLIT|NOFRAME, $0
	SUB $368, RSP
	STP (R19, R20), 336(RSP)
	STP (R21, R30), 352(RSP)
	MOVD 0(R0), R19
	MOVD 16(R0), R20
	MOVD $16, R0
	CALL kd_malloc(SB)
	CBZ R0, failed
	MOVD R0, R21
	STP (R19, R20), 0(R21)
	MOVD RSP, R0
	CALL kd_sigfillset(SB)
	MOVD $2, R0
	MOVD RSP, R1
	ADD $128, RSP, R2
	CALL kd_mask(SB)
	ADD $256, RSP, R0
	CALL kd_attr_init(SB)
	ADD $256, RSP, R0
	MOVD $1, R1
	CALL kd_detach(SB)
	ADD $256, RSP, R0
	ADD $328, RSP, R1
	CALL kd_attr_size(SB)
	MOVD 328(RSP), R0
	MOVD R0, 8(R19)
	ADD $320, RSP, R0
	ADD $256, RSP, R1
	MOVD $threadEntry<>(SB), R2
	MOVD R21, R3
	CALL kd_create(SB)
	CBNZW R0, failed
	ADD $256, RSP, R0
	CALL kd_attr_destroy(SB)
	MOVD $2, R0
	ADD $128, RSP, R1
	MOVD ZR, R2
	CALL kd_mask(SB)
	LDP 336(RSP), (R19, R20)
	LDP 352(RSP), (R21, R30)
	ADD $368, RSP
	RET
failed:
	CALL kd_abort(SB)
	UNDEF

TEXT threadEntry<>(SB), NOSPLIT|NOFRAME, $0
	SUB $160, RSP
	STP (R19, R20), 0(RSP)
	STP (R21, R22), 16(RSP)
	STP (R23, R24), 32(RSP)
	STP (R25, R26), 48(RSP)
	STP (R27, g), 64(RSP)
	STP (R29, R30), 80(RSP)
	FSTPD (F8, F9), 96(RSP)
	FSTPD (F10, F11), 112(RSP)
	FSTPD (F12, F13), 128(RSP)
	FSTPD (F14, F15), 144(RSP)
	LDP 0(R0), (R19, R20)
	CALL kd_free(SB)
	MOVD R19, R0
	MOVD ·setG(SB), R9
	CALL (R9)
	CALL (R20)
	FLDPD 96(RSP), (F8, F9)
	FLDPD 112(RSP), (F10, F11)
	FLDPD 128(RSP), (F12, F13)
	FLDPD 144(RSP), (F14, F15)
	LDP 0(RSP), (R19, R20)
	LDP 16(RSP), (R21, R22)
	LDP 32(RSP), (R23, R24)
	LDP 48(RSP), (R25, R26)
	LDP 64(RSP), (R27, g)
	LDP 80(RSP), (R29, R30)
	ADD $160, RSP
	MOVD ZR, R0
	RET
