//go:build !android

#include "textflag.h"

// wl_dispatcher_func_t. Called synchronously inside libwayland dispatch.
// implementation is the ABIInternal PC of dispatchWayland. Pass the other
// four arguments in a frame on the host stack and preserve the host ABI.
TEXT kaijuWaylandDispatch(SB), NOSPLIT|NOFRAME, $0
	SUB $224, RSP
	MOVD R0, 8(RSP)
	ADD $32, RSP, R5
	STP (R5, ZR), 16(RSP)
	STP (R1, R2), 32(RSP)
	STP (R3, R4), 48(RSP)
	STP (R19, R20), 64(RSP)
	FSTPD (F8, F9), 144(RSP)
	STP (R21, R22), 80(RSP)
	FSTPD (F10, F11), 160(RSP)
	STP (R23, R24), 96(RSP)
	FSTPD (F12, F13), 176(RSP)
	STP (R25, R26), 112(RSP)
	FSTPD (F14, F15), 192(RSP)
	STP (R27, g), 128(RSP)
	STP (R29, R30), 208(RSP)
	CALL runtime·load_g(SB)
	CALL runtime·cgocallback(SB)
	LDP 64(RSP), (R19, R20)
	FLDPD 144(RSP), (F8, F9)
	LDP 80(RSP), (R21, R22)
	FLDPD 160(RSP), (F10, F11)
	LDP 96(RSP), (R23, R24)
	FLDPD 176(RSP), (F12, F13)
	LDP 112(RSP), (R25, R26)
	FLDPD 192(RSP), (F14, F15)
	LDP 128(RSP), (R27, g)
	LDP 208(RSP), (R29, R30)
	ADD $224, RSP
	MOVD ZR, R0
	RET
