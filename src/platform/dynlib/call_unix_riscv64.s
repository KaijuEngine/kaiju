//go:build linux && !android

#include "textflag.h"
#include "go_asm.h"

// LP64D passes the first eight integer arguments in A0..A7 and the
// remainder at SP. Go can enter with only 8-byte alignment. Preserve
// its exact SP while aligning to the 16 bytes required by native code.
TEXT kaijuNativeCall(SB), NOSPLIT|NOFRAME, $0
	MOV X2, T0
	AND $-16, X2
	SUB $64, X2
	MOV T0, 48(X2)
	MOV X8, 32(X2)
	MOV RA, 40(X2)
	MOV A0, X8
	MOV frame_args+64(X8), T0
	MOV frame_args+72(X8), T1
	MOV frame_args+80(X8), T2
	MOV frame_args+88(X8), T3
	MOV T0, 0(X2)
	MOV T1, 8(X2)
	MOV T2, 16(X2)
	MOV T3, 24(X2)
	MOV frame_args+0(X8), A0
	MOV frame_args+8(X8), A1
	MOV frame_args+16(X8), A2
	MOV frame_args+24(X8), A3
	MOV frame_args+32(X8), A4
	MOV frame_args+40(X8), A5
	MOV frame_args+48(X8), A6
	MOV frame_args+56(X8), A7

	// CallFloats uses a handle and up to three NaN-boxed float32s.
	FMVWX A1, F10
	FMVWX A2, F11
	FMVWX A3, F12
	MOV frame_fn(X8), T0
	JALR RA, T0
	MOV A0, frame_result(X8)
	MOV 32(X2), X8
	MOV 40(X2), RA
	MOV 48(X2), X2
	RET
