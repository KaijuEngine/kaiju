//go:build arm64 && gilab_neon && !purego && !F64

#include "textflag.h"
#include "go_asm.h"

// Opt-in until the packed trace has passed on real ARM hardware.
DATA laneBits<>+0(SB)/4, $1
DATA laneBits<>+4(SB)/4, $2
DATA laneBits<>+8(SB)/4, $4
DATA laneBits<>+12(SB)/4, $8
GLOBL laneBits<>(SB), RODATA|NOPTR, $16

#define SLAB(LOW, HIGH, POS, INV) \
	VFSUB POS, LOW, LOW; \
	VFSUB POS, HIGH, HIGH; \
	VFMUL INV, LOW, LOW; \
	VFMUL INV, HIGH, HIGH; \
	VFMIN LOW, HIGH, V16.S4; \
	VFMAX LOW, HIGH, V17.S4; \
	VFMAX V16.S4, V6.S4, V6.S4; \
	VFMIN V17.S4, V7.S4, V7.S4

TEXT ·intersectPackets(SB), NOSPLIT, $0-48
	MOVD start+0(FP), R0
	MOVD count+8(FP), R1
	MOVD p+16(FP), R2
	MOVD inv+24(FP), R3
	VLD1R.P 4(R2), [V0.S4]
	VLD1R.P 4(R2), [V1.S4]
	VLD1R (R2), [V2.S4]
	VLD1R.P 4(R3), [V3.S4]
	VLD1R.P 4(R3), [V4.S4]
	VLD1R (R3), [V5.S4]
	FMOVS limit+32(FP), F8
	VDUP V8.S[0], V8.S4
	MOVD $laneBits<>(SB), R4
	VLD1 (R4), [V9.S4]
	MOVD $0, R5
	MOVD $slab4__size, R6
	MUL R6, R1, R1
loop:
	SUB $slab4__size, R1
	ADD R1, R0, R2
	VLD1.P 48(R2), [V10.S4, V11.S4, V12.S4]
	VLD1 (R2), [V13.S4, V14.S4, V15.S4]
	VEOR V6.B16, V6.B16, V6.B16
	VMOV V8.B16, V7.B16
	SLAB(V10.S4, V13.S4, V0.S4, V3.S4)
	SLAB(V11.S4, V14.S4, V1.S4, V4.S4)
	SLAB(V12.S4, V15.S4, V2.S4, V5.S4)
	// Match the amd64 movemask: combine passing lanes as 1, 2, 4, 8.
	VFCMGE V6.S4, V7.S4, V6.S4
	VAND V9.B16, V6.B16, V6.B16
	VADDV V6.S4, V6
	VMOV V6.S[0], R7
	ORR R5<<4, R7, R5
	CBNZ R1, loop
	MOVD R5, ret+40(FP)
	RET
