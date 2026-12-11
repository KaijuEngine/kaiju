// drmp3_arm64.s — NEON kernels for the dr_mp3 port (dr_mp3.h v0.5.5).
//
// Keep per-lane operation order and PCM rounding consistent with the SIMD
// reference fixtures used on both amd64 and arm64.

//go:build arm64

#include "textflag.h"

// Go 1.26 lacks mnemonics for these Advanced SIMD instructions. Encode the
// four-lane forms directly. Register numbers follow Go operand order (Rm,
// Rn, Rd), so FSUB4S(m, n, d) computes Vd.4S = Vn.4S - Vm.4S.
#define FADD4S(m, n, d)   WORD $(0x4e20d400 | ((m) << 16) | ((n) << 5) | (d))
#define FSUB4S(m, n, d)   WORD $(0x4ea0d400 | ((m) << 16) | ((n) << 5) | (d))
#define FMUL4S(m, n, d)   WORD $(0x6e20dc00 | ((m) << 16) | ((n) << 5) | (d))
#define FMINNM4S(m, n, d) WORD $(0x4ea0c400 | ((m) << 16) | ((n) << 5) | (d))
#define FCVTNS4S(n, d)    WORD $(0x4e21a800 | ((n) << 5) | (d))
#define SQXTN4S4H(n, d)   WORD $(0x0e614800 | ((n) << 5) | (d))

// Broadcast pool (float32 little-endian):
//   0: 0.70710677   4: 0.198912367   8: 0.382683432  12: 0.50979561
//  16: 0.54119611  20: 0.60134488   24: 0.89997619  28: 1.30656302
//  32: 2.56291556  36: 32768.0      40: 32767.0
GLOBL drmp3__simd_consts(SB), RODATA, $44
DATA drmp3__simd_consts+0(SB)/4, $0.70710677
DATA drmp3__simd_consts+4(SB)/4, $0.198912367
DATA drmp3__simd_consts+8(SB)/4, $0.382683432
DATA drmp3__simd_consts+12(SB)/4, $0.50979561
DATA drmp3__simd_consts+16(SB)/4, $0.54119611
DATA drmp3__simd_consts+20(SB)/4, $0.60134488
DATA drmp3__simd_consts+24(SB)/4, $0.89997619
DATA drmp3__simd_consts+28(SB)/4, $1.30656302
DATA drmp3__simd_consts+32(SB)/4, $2.56291556
DATA drmp3__simd_consts+36(SB)/4, $32768.0
DATA drmp3__simd_consts+40(SB)/4, $32767.0

// func drmp3__simd_midside(left []float32, right []float32, n int) int
// C drmp3_L3_midside_stereo: for (; i < n - 3; i += 4) { vl=VLD(left+i);
// vr=VLD(right+i); VSTORE(left+i, VADD(vl,vr)); VSTORE(right+i, VSUB(vl,vr)); }
// Returns the number of elements covered (n & ^3).
TEXT ·drmp3__simd_midside(SB), NOSPLIT, $0-64
	MOVD left+0(FP), R8
	MOVD right+24(FP), R9
	MOVD n+48(FP), R10
	AND $-4, R10, R10
	MOVD R10, ret+56(FP)
	MOVD $0, R11
midside_loop:
	CMP R10, R11
	BGE midside_done
	ADD R11<<2, R8, R12
	ADD R11<<2, R9, R13
	VLD1 (R12), [V0.S4]
	VLD1 (R13), [V1.S4]
	FADD4S(0, 1, 2)
	FSUB4S(1, 0, 3)
	VST1 [V2.S4], (R12)
	VST1 [V3.S4], (R13)
	ADD $4, R11, R11
	B midside_loop
midside_done:
	RET

// func drmp3__simd_antialias_band(grbuf []float32, aa *[2][8]float32)
// C drmp3_L3_antialias body, one band: two 4-wide iterations (i = 0 and 4).
//	vu = VLD(grbuf+18+i); vd = VLD(grbuf+14-i); vc0 = VLD(g_aa[0]+i); vc1 = VLD(g_aa[1]+i)
//	vd = VREV(vd)
//	VSTORE(grbuf+18+i, VSUB(VMUL(vu,vc0), VMUL(vd,vc1)))
//	vd = VADD(VMUL(vu,vc1), VMUL(vd,vc0))
//	VSTORE(grbuf+14-i, VREV(vd))
TEXT ·drmp3__simd_antialias_band(SB), NOSPLIT, $0-32
	MOVD grbuf+0(FP), R8
	MOVD aa+24(FP), R9
	// i = 0
	ADD $72, R8, R12
	VLD1 (R12), [V0.S4]
	ADD $56, R8, R13
	VLD1 (R13), [V1.S4]
	VLD1 (R9), [V2.S4]
	ADD $32, R9, R14
	VLD1 (R14), [V3.S4]
	VREV64 V1.S4, V4.S4
	VEXT $8, V4.B16, V4.B16, V1.B16
	FMUL4S(2, 0, 5)
	FMUL4S(3, 1, 6)
	FSUB4S(6, 5, 7)
	VST1 [V7.S4], (R12)
	FMUL4S(3, 0, 5)
	FMUL4S(2, 1, 6)
	FADD4S(6, 5, 5)
	VREV64 V5.S4, V6.S4
	VEXT $8, V6.B16, V6.B16, V5.B16
	VST1 [V5.S4], (R13)
	// i = 4
	ADD $88, R8, R12
	VLD1 (R12), [V0.S4]
	ADD $40, R8, R13
	VLD1 (R13), [V1.S4]
	ADD $16, R9, R14
	VLD1 (R14), [V2.S4]
	ADD $48, R9, R14
	VLD1 (R14), [V3.S4]
	VREV64 V1.S4, V4.S4
	VEXT $8, V4.B16, V4.B16, V1.B16
	FMUL4S(2, 0, 5)
	FMUL4S(3, 1, 6)
	FSUB4S(6, 5, 7)
	VST1 [V7.S4], (R12)
	FMUL4S(3, 0, 5)
	FMUL4S(2, 1, 6)
	FADD4S(6, 5, 5)
	VREV64 V5.S4, V6.S4
	VEXT $8, V6.B16, V6.B16, V5.B16
	VST1 [V5.S4], (R13)
	RET

// func drmp3__simd_imdct36_tail(grbuf, overlap, window, co, si, twid []float32)
// C drmp3_L3_imdct36 tail, one band, two 4-wide iterations (i = 0 and 4):
//	vsum = VADD(VMUL(vc,vr1), VMUL(vs,vr0))
//	VSTORE(overlap+i, VSUB(VMUL(vc,vr0), VMUL(vs,vr1)))
//	VSTORE(grbuf+i, VSUB(VMUL(vovl,vw0), VMUL(vsum,vw1)))
//	vsum = VADD(VMUL(vovl,vw1), VMUL(vsum,vw0))
//	VSTORE(grbuf+14-i, VREV(vsum))
TEXT ·drmp3__simd_imdct36_tail(SB), NOSPLIT, $0-144
	MOVD grbuf+0(FP), R8
	MOVD overlap+24(FP), R9
	MOVD window+48(FP), R10
	MOVD co+72(FP), R11
	MOVD si+96(FP), R12
	MOVD twid+120(FP), R13
	// i = 0
	VLD1 (R9), [V0.S4]
	VLD1 (R11), [V1.S4]
	VLD1 (R12), [V2.S4]
	VLD1 (R13), [V3.S4]
	ADD $36, R13, R14
	VLD1 (R14), [V4.S4]
	VLD1 (R10), [V5.S4]
	ADD $36, R10, R14
	VLD1 (R14), [V6.S4]
	// vsum = vc*vr1 + vs*vr0 → V7
	FMUL4S(4, 1, 7)
	FMUL4S(3, 2, 8)
	FADD4S(8, 7, 7)
	// overlap = vc*vr0 - vs*vr1
	FMUL4S(3, 1, 8)
	FMUL4S(4, 2, 9)
	FSUB4S(9, 8, 8)
	VST1 [V8.S4], (R9)
	// grbuf = vovl*vw0 - vsum*vw1
	FMUL4S(5, 0, 8)
	FMUL4S(6, 7, 9)
	FSUB4S(9, 8, 8)
	VST1 [V8.S4], (R8)
	// vsum = vovl*vw1 + vsum*vw0; store reversed at grbuf+14
	FMUL4S(6, 0, 8)
	FMUL4S(5, 7, 9)
	FADD4S(9, 8, 8)
	VREV64 V8.S4, V9.S4
	VEXT $8, V9.B16, V9.B16, V8.B16
	ADD $56, R8, R14
	VST1 [V8.S4], (R14)
	// i = 4
	ADD $16, R9, R14
	VLD1 (R14), [V0.S4]
	ADD $16, R11, R14
	VLD1 (R14), [V1.S4]
	ADD $16, R12, R14
	VLD1 (R14), [V2.S4]
	ADD $16, R13, R14
	VLD1 (R14), [V3.S4]
	ADD $52, R13, R14
	VLD1 (R14), [V4.S4]
	ADD $16, R10, R14
	VLD1 (R14), [V5.S4]
	ADD $52, R10, R14
	VLD1 (R14), [V6.S4]
	FMUL4S(4, 1, 7)
	FMUL4S(3, 2, 8)
	FADD4S(8, 7, 7)
	FMUL4S(3, 1, 8)
	FMUL4S(4, 2, 9)
	FSUB4S(9, 8, 8)
	ADD $16, R9, R14
	VST1 [V8.S4], (R14)
	FMUL4S(5, 0, 8)
	FMUL4S(6, 7, 9)
	FSUB4S(9, 8, 8)
	ADD $16, R8, R14
	VST1 [V8.S4], (R14)
	FMUL4S(6, 0, 8)
	FMUL4S(5, 7, 9)
	FADD4S(9, 8, 8)
	VREV64 V8.S4, V9.S4
	VEXT $8, V9.B16, V9.B16, V8.B16
	ADD $40, R8, R14
	VST1 [V8.S4], (R14)
	RET

// func drmp3__simd_synth_row(lins []float32, zlinOfs int, i int, w []float32, ab *[8]float32)
// C drmp3d_synth SIMD body, one row: DRMP3_V0(0) V2(1) V1(2) V2(3) V1(4)
// V2(5) V1(6) V2(7) across the 4 j-lanes. w holds the row's 16 window
// floats; ab[0:4] receives a, ab[4:8] receives b.
//	VLOAD(k): w0=VSET(w[2k]); w1=VSET(w[2k+1]); vz=VLD(&zlin[4i-64k]); vy=VLD(&zlin[4i-64(15-k)])
//	V0: b  = vz*w1 + vy*w0 ; a  = vz*w0 - vy*w1
//	V1: b += vz*w1 + vy*w0 ; a += vz*w0 - vy*w1
//	V2: b += vz*w1 + vy*w0 ; a += vy*w1 - vz*w0
TEXT ·drmp3__simd_synth_row(SB), NOSPLIT, $0-72
	MOVD lins+0(FP), R8
	MOVD zlinOfs+24(FP), R9
	MOVD i+32(FP), R10
	MOVD w+40(FP), R11
	MOVD ab+64(FP), R12
	// base = 4*zlinOfs + 16*i (byte offset of zlin[4*i] in lins) → R13
	ADD R9<<2, ZR, R13
	ADD R10<<4, R13, R13
	ADD R13, R8, R14 // R14 = &lins[base]
	// k = 0 (V0)
	VLD1R (R11), [V0.S4]
	ADD $4, R11, R15
	VLD1R (R15), [V1.S4]
	VLD1 (R14), [V2.S4]
	SUB $3840, R14, R15
	VLD1 (R15), [V3.S4]
	FMUL4S(1, 2, 5)
	FMUL4S(0, 3, 7)
	FADD4S(7, 5, 4)
	FMUL4S(0, 2, 7)
	FMUL4S(1, 3, 8)
	FSUB4S(8, 7, 6)
	// k = 1 (V2)
	ADD $8, R11, R15
	VLD1R (R15), [V0.S4]
	ADD $12, R11, R15
	VLD1R (R15), [V1.S4]
	SUB $256, R14, R15
	VLD1 (R15), [V2.S4]
	ADD $-3584, R14, R15
	VLD1 (R15), [V3.S4]
	FMUL4S(1, 2, 5)
	FMUL4S(0, 3, 7)
	FADD4S(7, 5, 5)
	FADD4S(5, 4, 4)
	FMUL4S(1, 3, 8)
	FMUL4S(0, 2, 5)
	FSUB4S(5, 8, 8)
	FADD4S(8, 6, 6)
	// k = 2 (V1)
	ADD $16, R11, R15
	VLD1R (R15), [V0.S4]
	ADD $20, R11, R15
	VLD1R (R15), [V1.S4]
	SUB $512, R14, R15
	VLD1 (R15), [V2.S4]
	ADD $-3328, R14, R15
	VLD1 (R15), [V3.S4]
	FMUL4S(1, 2, 5)
	FMUL4S(0, 3, 7)
	FADD4S(7, 5, 5)
	FADD4S(5, 4, 4)
	FMUL4S(0, 2, 8)
	FMUL4S(1, 3, 5)
	FSUB4S(5, 8, 8)
	FADD4S(8, 6, 6)
	// k = 3 (V2)
	ADD $24, R11, R15
	VLD1R (R15), [V0.S4]
	ADD $28, R11, R15
	VLD1R (R15), [V1.S4]
	SUB $768, R14, R15
	VLD1 (R15), [V2.S4]
	ADD $-3072, R14, R15
	VLD1 (R15), [V3.S4]
	FMUL4S(1, 2, 5)
	FMUL4S(0, 3, 7)
	FADD4S(7, 5, 5)
	FADD4S(5, 4, 4)
	FMUL4S(1, 3, 8)
	FMUL4S(0, 2, 5)
	FSUB4S(5, 8, 8)
	FADD4S(8, 6, 6)
	// k = 4 (V1)
	ADD $32, R11, R15
	VLD1R (R15), [V0.S4]
	ADD $36, R11, R15
	VLD1R (R15), [V1.S4]
	SUB $1024, R14, R15
	VLD1 (R15), [V2.S4]
	ADD $-2816, R14, R15
	VLD1 (R15), [V3.S4]
	FMUL4S(1, 2, 5)
	FMUL4S(0, 3, 7)
	FADD4S(7, 5, 5)
	FADD4S(5, 4, 4)
	FMUL4S(0, 2, 8)
	FMUL4S(1, 3, 5)
	FSUB4S(5, 8, 8)
	FADD4S(8, 6, 6)
	// k = 5 (V2)
	ADD $40, R11, R15
	VLD1R (R15), [V0.S4]
	ADD $44, R11, R15
	VLD1R (R15), [V1.S4]
	SUB $1280, R14, R15
	VLD1 (R15), [V2.S4]
	ADD $-2560, R14, R15
	VLD1 (R15), [V3.S4]
	FMUL4S(1, 2, 5)
	FMUL4S(0, 3, 7)
	FADD4S(7, 5, 5)
	FADD4S(5, 4, 4)
	FMUL4S(1, 3, 8)
	FMUL4S(0, 2, 5)
	FSUB4S(5, 8, 8)
	FADD4S(8, 6, 6)
	// k = 6 (V1)
	ADD $48, R11, R15
	VLD1R (R15), [V0.S4]
	ADD $52, R11, R15
	VLD1R (R15), [V1.S4]
	SUB $1536, R14, R15
	VLD1 (R15), [V2.S4]
	ADD $-2304, R14, R15
	VLD1 (R15), [V3.S4]
	FMUL4S(1, 2, 5)
	FMUL4S(0, 3, 7)
	FADD4S(7, 5, 5)
	FADD4S(5, 4, 4)
	FMUL4S(0, 2, 8)
	FMUL4S(1, 3, 5)
	FSUB4S(5, 8, 8)
	FADD4S(8, 6, 6)
	// k = 7 (V2)
	ADD $56, R11, R15
	VLD1R (R15), [V0.S4]
	ADD $60, R11, R15
	VLD1R (R15), [V1.S4]
	SUB $1792, R14, R15
	VLD1 (R15), [V2.S4]
	ADD $-2048, R14, R15
	VLD1 (R15), [V3.S4]
	FMUL4S(1, 2, 5)
	FMUL4S(0, 3, 7)
	FADD4S(7, 5, 5)
	FADD4S(5, 4, 4)
	FMUL4S(1, 3, 8)
	FMUL4S(0, 2, 5)
	FSUB4S(5, 8, 8)
	FADD4S(8, 6, 6)
	// store a then b
	VST1 [V6.S4], (R12)
	ADD $16, R12, R15
	VST1 [V4.S4], (R15)
	RET

// BLDCONST loads a broadcast float32 from the constant pool.
// BLDCONST(off, vreg)
#define BLDCONST(off, vreg) \
	MOVD $drmp3__simd_consts+off(SB), R20; \
	VLD1R (R20), [vreg.S4]

// func drmp3__simd_dct_ii(grbuf []float32, n int, sec []float32)
// C drmp3d_DCT_II SIMD path: k += 4 with drmp3_f4 t[4][8] (lanes = 4
// consecutive k). t lives in a 512-byte stack frame; R19 points to t[0][0].
// The output stage uses VSAVE4 (16-byte stores) or, for the final partial
// group (k > n-3), VSAVE2 (low 64-bit stores).
TEXT ·drmp3__simd_dct_ii(SB), $512-56
	MOVD $scratch-512(SP), R19
	MOVD grbuf+0(FP), R8
	MOVD n+24(FP), R9
	MOVD sec+32(FP), R10
	MOVD $0, R11
dct_kloop:
	CMP R9, R11
	BGE dct_done
	// y = grbuf + 4*k bytes → R12
	ADD R11<<2, R8, R12
	// stage 1: i = 0..7
	MOVD $0, R13
dct_s1loop:
	// it72 = i*72 → R14
	ADD R13<<3, R13, R14
	LSL $3, R14, R14
	// x0 = y[i*18]
	ADD R14, R12, R15
	VLD1 (R15), [V0.S4]
	// x1 = y[(15-i)*18] = y + 1080 - i*72
	MOVD $1080, R15
	ADD R15, R12, R15
	SUB R14, R15, R15
	VLD1 (R15), [V1.S4]
	// x2 = y[(16+i)*18] = y + 1152 + i*72
	MOVD $1152, R15
	ADD R15, R12, R15
	ADD R14, R15, R15
	VLD1 (R15), [V2.S4]
	// x3 = y[(31-i)*18] = y + 2232 - i*72
	MOVD $2232, R15
	ADD R15, R12, R15
	SUB R14, R15, R15
	VLD1 (R15), [V3.S4]
	// sec + 12*i → R16
	ADD R13<<3, ZR, R15
	ADD R13<<2, R15, R15
	ADD R15, R10, R16
	// t0 = x0+x3 → V4; t1 = x1+x2 → V5
	FADD4S(3, 0, 4)
	FADD4S(2, 1, 5)
	// t2 = (x1-x2)*g_sec[3i+0] → V6 — the C's DRMP3_VMUL_S broadcasts ONE
	// scalar to all four k-lanes (the g_sec index depends on i only), so
	// these are VLD1R broadcasts, not 4-float loads.
	FSUB4S(2, 1, 6)
	VLD1R (R16), [V7.S4]
	FMUL4S(7, 6, 6)
	// t3 = (x0-x3)*g_sec[3i+1] → V8
	FSUB4S(3, 0, 8)
	ADD $4, R16, R15
	VLD1R (R15), [V7.S4]
	FMUL4S(7, 8, 8)
	// t[0][i] = t0+t1 → SP+16i
	ADD R13<<4, ZR, R14
	FADD4S(5, 4, 9)
	ADD R14, R19, R15
	VST1 [V9.S4], (R15)
	// t[1][i] = (t0-t1)*g_sec[3i+2] → SP+128+16i
	FSUB4S(5, 4, 9)
	ADD $8, R16, R15
	VLD1R (R15), [V10.S4]
	FMUL4S(10, 9, 9)
	ADD $128, R14, R14
	ADD R14, R19, R15
	VST1 [V9.S4], (R15)
	// t[2][i] = t3+t2 → SP+256+16i
	FADD4S(6, 8, 9)
	ADD $128, R14, R14
	ADD R14, R19, R15
	VST1 [V9.S4], (R15)
	// t[3][i] = (t3-t2)*g_sec[3i+2] → SP+384+16i
	FSUB4S(6, 8, 9)
	FMUL4S(10, 9, 9)
	ADD $128, R14, R14
	ADD R14, R19, R15
	VST1 [V9.S4], (R15)
	ADD $1, R13, R13
	CMP $8, R13
	BLT dct_s1loop
	// stage 2: j = 0..3 over t rows
	MOVD $0, R13
dct_s2loop:
	// R14 = SP + 128*j
	ADD R13<<7, ZR, R14
	ADD R14, R19, R14
	VLD1 (R14), [V0.S4]
	ADD $16, R14, R15
	VLD1 (R15), [V1.S4]
	ADD $32, R14, R15
	VLD1 (R15), [V2.S4]
	ADD $48, R14, R15
	VLD1 (R15), [V3.S4]
	ADD $64, R14, R15
	VLD1 (R15), [V4.S4]
	ADD $80, R14, R15
	VLD1 (R15), [V5.S4]
	ADD $96, R14, R15
	VLD1 (R15), [V6.S4]
	ADD $112, R14, R15
	VLD1 (R15), [V7.S4]
	// xt = x0-x7 → V8; x0 += x7
	FSUB4S(7, 0, 8)
	FADD4S(7, 0, 0)
	// x7' = x1-x6 → V9; x1 += x6
	FSUB4S(6, 1, 9)
	FADD4S(6, 1, 1)
	// x6' = x2-x5 → V10; x2 += x5
	FSUB4S(5, 2, 10)
	FADD4S(5, 2, 2)
	// x5' = x3-x4 → V11; x3 += x4
	FSUB4S(4, 3, 11)
	FADD4S(4, 3, 3)
	// x4' = x0-x3 → V12; x0 += x3
	FSUB4S(3, 0, 12)
	FADD4S(3, 0, 0)
	// x3' = x1-x2 → V13; x1 += x2
	FSUB4S(2, 1, 13)
	FADD4S(2, 1, 1)
	// x[0] = x0+x1
	FADD4S(1, 0, 15)
	VST1 [V15.S4], (R14)
	// x[4] = (x0-x1)*0.70710677
	FSUB4S(1, 0, 15)
	BLDCONST(0, V14)
	FMUL4S(14, 15, 15)
	ADD $64, R14, R15
	VST1 [V15.S4], (R15)
	// x5 = x5' + x6'
	FADD4S(10, 11, 11)
	// x6' = (x6'+x7')*0.70710677
	FADD4S(9, 10, 15)
	BLDCONST(0, V14)
	FMUL4S(14, 15, 10)
	// x7' = x7' + xt
	FADD4S(8, 9, 9)
	// x3' = (x3'+x4')*0.70710677
	FADD4S(12, 13, 15)
	BLDCONST(0, V14)
	FMUL4S(14, 15, 13)
	// x5' = x5' - x7'*0.198912367
	BLDCONST(4, V14)
	FMUL4S(14, 9, 15)
	FSUB4S(15, 11, 11)
	// x7' = x7' + x5'*0.382683432
	BLDCONST(8, V14)
	FMUL4S(14, 11, 15)
	FADD4S(15, 9, 9)
	// x5' = x5' - x7'*0.198912367
	BLDCONST(4, V14)
	FMUL4S(14, 9, 15)
	FSUB4S(15, 11, 11)
	// x0 = xt - x6'; xt = xt + x6'
	FSUB4S(10, 8, 0)
	FADD4S(10, 8, 8)
	// x[1] = (xt+x7')*0.50979561
	FADD4S(9, 8, 15)
	BLDCONST(12, V14)
	FMUL4S(14, 15, 15)
	ADD $16, R14, R15
	VST1 [V15.S4], (R15)
	// x[2] = (x4'+x3')*0.54119611
	FADD4S(13, 12, 15)
	BLDCONST(16, V14)
	FMUL4S(14, 15, 15)
	ADD $32, R14, R15
	VST1 [V15.S4], (R15)
	// x[3] = (x0-x5')*0.60134488
	FSUB4S(11, 0, 15)
	BLDCONST(20, V14)
	FMUL4S(14, 15, 15)
	ADD $48, R14, R15
	VST1 [V15.S4], (R15)
	// x[5] = (x0+x5')*0.89997619
	FADD4S(11, 0, 15)
	BLDCONST(24, V14)
	FMUL4S(14, 15, 15)
	ADD $80, R14, R15
	VST1 [V15.S4], (R15)
	// x[6] = (x4'-x3')*1.30656302
	FSUB4S(13, 12, 15)
	BLDCONST(28, V14)
	FMUL4S(14, 15, 15)
	ADD $96, R14, R15
	VST1 [V15.S4], (R15)
	// x[7] = (xt-x7')*2.56291556
	FSUB4S(9, 8, 15)
	BLDCONST(32, V14)
	FMUL4S(14, 15, 15)
	ADD $112, R14, R15
	VST1 [V15.S4], (R15)
	ADD $1, R13, R13
	CMP $4, R13
	BLT dct_s2loop
	// output stage: if k > n-3 → VSAVE2 else VSAVE4
	SUB $3, R9, R15
	CMP R15, R11
	BGT dct_save2
	// VSAVE4: 7 iterations, y advances 288 bytes each
	MOVD $0, R13
dct_sv4loop:
	ADD R13<<8, ZR, R15
	ADD R13<<5, R15, R15
	ADD R15, R12, R14
	ADD R13<<4, ZR, R16
	// s = t[3][i] + t[3][i+1]
	ADD $384, R16, R17
	ADD R17, R19, R17
	VLD1 (R17), [V0.S4]
	ADD $16, R17, R17
	VLD1 (R17), [V1.S4]
	FADD4S(1, 0, 0)
	// y[0] = t[0][i]
	ADD R16, R19, R17
	VLD1 (R17), [V2.S4]
	VST1 [V2.S4], (R14)
	// y[18] = t[2][i] + s
	ADD $256, R16, R17
	ADD R17, R19, R17
	VLD1 (R17), [V2.S4]
	FADD4S(0, 2, 2)
	ADD $72, R14, R17
	VST1 [V2.S4], (R17)
	// y[36] = t[1][i] + t[1][i+1]
	ADD $128, R16, R17
	ADD R17, R19, R17
	VLD1 (R17), [V2.S4]
	ADD $16, R17, R17
	VLD1 (R17), [V3.S4]
	FADD4S(3, 2, 2)
	ADD $144, R14, R17
	VST1 [V2.S4], (R17)
	// y[54] = t[2][i+1] + s
	ADD $272, R16, R17
	ADD R17, R19, R17
	VLD1 (R17), [V2.S4]
	FADD4S(0, 2, 2)
	ADD $216, R14, R17
	VST1 [V2.S4], (R17)
	ADD $1, R13, R13
	CMP $7, R13
	BLT dct_sv4loop
	// tail at y + 288*7
	ADD $2016, R12, R14
	ADD $112, R19, R17
	VLD1 (R17), [V2.S4]
	VST1 [V2.S4], (R14)
	ADD $368, R19, R17
	VLD1 (R17), [V2.S4]
	ADD $496, R19, R15
	VLD1 (R15), [V3.S4]
	FADD4S(3, 2, 2)
	ADD $72, R14, R17
	VST1 [V2.S4], (R17)
	ADD $240, R19, R17
	VLD1 (R17), [V2.S4]
	ADD $144, R14, R17
	VST1 [V2.S4], (R17)
	ADD $496, R19, R17
	VLD1 (R17), [V2.S4]
	ADD $216, R14, R17
	VST1 [V2.S4], (R17)
	B dct_knext
dct_save2:
	// VSAVE2: same addresses, low 64 bits only
	MOVD $0, R13
dct_sv2loop:
	ADD R13<<8, ZR, R15
	ADD R13<<5, R15, R15
	ADD R15, R12, R14
	ADD R13<<4, ZR, R16
	ADD $384, R16, R17
	ADD R17, R19, R17
	VLD1 (R17), [V0.S4]
	ADD $16, R17, R17
	VLD1 (R17), [V1.S4]
	FADD4S(1, 0, 0)
	ADD R16, R19, R17
	VLD1 (R17), [V2.S4]
	VST1 V2.D[0], (R14)
	ADD $256, R16, R17
	ADD R17, R19, R17
	VLD1 (R17), [V2.S4]
	FADD4S(0, 2, 2)
	ADD $72, R14, R17
	VST1 V2.D[0], (R17)
	ADD $128, R16, R17
	ADD R17, R19, R17
	VLD1 (R17), [V2.S4]
	ADD $16, R17, R17
	VLD1 (R17), [V3.S4]
	FADD4S(3, 2, 2)
	ADD $144, R14, R17
	VST1 V2.D[0], (R17)
	ADD $272, R16, R17
	ADD R17, R19, R17
	VLD1 (R17), [V2.S4]
	FADD4S(0, 2, 2)
	ADD $216, R14, R17
	VST1 V2.D[0], (R17)
	ADD $1, R13, R13
	CMP $7, R13
	BLT dct_sv2loop
	ADD $2016, R12, R14
	ADD $112, R19, R17
	VLD1 (R17), [V2.S4]
	VST1 V2.D[0], (R14)
	ADD $368, R19, R17
	VLD1 (R17), [V2.S4]
	ADD $496, R19, R15
	VLD1 (R15), [V3.S4]
	FADD4S(3, 2, 2)
	ADD $72, R14, R17
	VST1 V2.D[0], (R17)
	ADD $240, R19, R17
	VLD1 (R17), [V2.S4]
	ADD $144, R14, R17
	VST1 V2.D[0], (R17)
	ADD $496, R19, R17
	VLD1 (R17), [V2.S4]
	ADD $216, R14, R17
	VST1 V2.D[0], (R17)
dct_knext:
	ADD $4, R11, R11
	B dct_kloop
dct_done:
	RET

// func drmp3__simd_f32_to_s16(in []float32, out []int16, numSamples int) int
// Convert eight samples per iteration, rounding ties to even. FMINNM maps
// NaN to the upper bound as in the SSE2 kernel. SQXTN saturates to int16.
TEXT ·drmp3__simd_f32_to_s16(SB), NOSPLIT, $0-64
	MOVD in+0(FP), R8
	MOVD out+24(FP), R9
	MOVD numSamples+48(FP), R10
	AND $-8, R10, R10
	MOVD R10, ret+56(FP)
	MOVD $0, R11
	CMP R10, R11
	BGE s16_done
	MOVD $drmp3__simd_consts(SB), R12
	ADD $36, R12, R13
	VLD1R (R13), [V20.S4] // 32768.0
	ADD $40, R12, R13
	VLD1R (R13), [V21.S4] // 32767.0
s16_loop:
	ADD R11<<2, R8, R13
	VLD1 (R13), [V0.S4]
	ADD $16, R13, R13
	VLD1 (R13), [V1.S4]
	FMUL4S(20, 0, 0)
	FMUL4S(20, 1, 1)
	FMINNM4S(21, 0, 0)
	FMINNM4S(21, 1, 1)
	FCVTNS4S(0, 2)
	FCVTNS4S(1, 3)
	SQXTN4S4H(2, 24)
	SQXTN4S4H(3, 25)
	ADD R11<<1, R9, R13
	VST1 [V24.H4], (R13)
	ADD $8, R13, R13
	VST1 [V25.H4], (R13)
	ADD $8, R11, R11
	CMP R10, R11
	BLT s16_loop
s16_done:
	RET
