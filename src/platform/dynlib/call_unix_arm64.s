//go:build linux || darwin || freebsd

#include "textflag.h"
#include "go_asm.h"

// AAPCS64. Vulkan's stack arguments alternate pointers and counts, so
// the pointer alignment also gives the correct offsets on Apple arm64.
TEXT kaijuNativeCall(SB), NOSPLIT|NOFRAME, $0
	SUB $48, RSP
	STP (R19, R30), 32(RSP)
	MOVD R0, R19
	LDP frame_args+64(R19), (R8, R9)
	LDP frame_args+80(R19), (R10, R11)
	STP (R8, R9), 0(RSP)
	STP (R10, R11), 16(RSP)
	LDP frame_args+0(R19), (R0, R1)
	LDP frame_args+16(R19), (R2, R3)
	LDP frame_args+32(R19), (R4, R5)
	LDP frame_args+48(R19), (R6, R7)
	FMOVS R1, F0
	FMOVS R2, F1
	FMOVS R3, F2
	MOVD frame_fn(R19), R9
	CALL (R9)
	MOVD R0, frame_result(R19)
	LDP 32(RSP), (R19, R30)
	ADD $48, RSP
	RET
