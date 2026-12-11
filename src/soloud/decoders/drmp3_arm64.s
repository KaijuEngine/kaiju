// drmp3_arm64.s — NEON kernels for the dr_mp3 port (dr_mp3.h v0.5.5).
//
// Each TEXT mirrors one #if DRMP3_HAVE_SIMD site of the C header 1:1 (the
// DRMP3_V* intrinsics map directly onto NEON instructions). Operation order
// per vector lane is exactly the C's, so the kernels are bit-identical to the
// C's SIMD configuration. No FMA, no reassociation.
//
// Go asm arm64 notes used throughout (verified against the assembler):
//   VFADD a, b, c => c = a + b;  VFSUB a, b, c => c = b - a;  VFMUL a, b, c => c = a * b
//   VSQXTN src.S4, dst.H4 (src, dst); VST1 [Vd.arr], (Rn); VLD1R (Rn), [Vd.S4]

//go:build arm64

#include "textflag.h"

// Broadcast pool (float32 little-endian):
//   0: 0.70710677   4: 0.198912367   8: 0.382683432  12: 0.50979561
//  16: 0.54119611  20: 0.60134488   24: 0.89997619  28: 1.30656302
//  32: 2.56291556  36: 32768.0      40: 32767.0     44: -32768.0
//  48: 0.5         52: 0.0
GLOBL drmp3__simd_consts(SB), RODATA, $56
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
DATA drmp3__simd_consts+44(SB)/4, $-32768.0
DATA drmp3__simd_consts+48(SB)/4, $0.5
DATA drmp3__simd_consts+52(SB)/4, $0.0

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
	VFADD V0.S4, V1.S4, V2.S4
	VFSUB V1.S4, V0.S4, V3.S4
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
	VFMUL V2.S4, V0.S4, V5.S4
	VFMUL V3.S4, V1.S4, V6.S4
	VFSUB V6.S4, V5.S4, V7.S4
	VST1 [V7.S4], (R12)
	VFMUL V3.S4, V0.S4, V5.S4
	VFMUL V2.S4, V1.S4, V6.S4
	VFADD V6.S4, V5.S4, V5.S4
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
	VFMUL V2.S4, V0.S4, V5.S4
	VFMUL V3.S4, V1.S4, V6.S4
	VFSUB V6.S4, V5.S4, V7.S4
	VST1 [V7.S4], (R12)
	VFMUL V3.S4, V0.S4, V5.S4
	VFMUL V2.S4, V1.S4, V6.S4
	VFADD V6.S4, V5.S4, V5.S4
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
	VFMUL V4.S4, V1.S4, V7.S4
	VFMUL V3.S4, V2.S4, V8.S4
	VFADD V8.S4, V7.S4, V7.S4
	// overlap = vc*vr0 - vs*vr1
	VFMUL V3.S4, V1.S4, V8.S4
	VFMUL V4.S4, V2.S4, V9.S4
	VFSUB V9.S4, V8.S4, V8.S4
	VST1 [V8.S4], (R9)
	// grbuf = vovl*vw0 - vsum*vw1
	VFMUL V5.S4, V0.S4, V8.S4
	VFMUL V6.S4, V7.S4, V9.S4
	VFSUB V9.S4, V8.S4, V8.S4
	VST1 [V8.S4], (R8)
	// vsum = vovl*vw1 + vsum*vw0; store reversed at grbuf+14
	VFMUL V6.S4, V0.S4, V8.S4
	VFMUL V5.S4, V7.S4, V9.S4
	VFADD V9.S4, V8.S4, V8.S4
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
	VFMUL V4.S4, V1.S4, V7.S4
	VFMUL V3.S4, V2.S4, V8.S4
	VFADD V8.S4, V7.S4, V7.S4
	VFMUL V3.S4, V1.S4, V8.S4
	VFMUL V4.S4, V2.S4, V9.S4
	VFSUB V9.S4, V8.S4, V8.S4
	ADD $16, R9, R14
	VST1 [V8.S4], (R14)
	VFMUL V5.S4, V0.S4, V8.S4
	VFMUL V6.S4, V7.S4, V9.S4
	VFSUB V9.S4, V8.S4, V8.S4
	ADD $16, R8, R14
	VST1 [V8.S4], (R14)
	VFMUL V6.S4, V0.S4, V8.S4
	VFMUL V5.S4, V7.S4, V9.S4
	VFADD V9.S4, V8.S4, V8.S4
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
	VFMUL V1.S4, V2.S4, V5.S4
	VFMUL V0.S4, V3.S4, V7.S4
	VFADD V7.S4, V5.S4, V4.S4
	VFMUL V0.S4, V2.S4, V7.S4
	VFMUL V1.S4, V3.S4, V8.S4
	VFSUB V8.S4, V7.S4, V6.S4
	// k = 1 (V2)
	ADD $8, R11, R15
	VLD1R (R15), [V0.S4]
	ADD $12, R11, R15
	VLD1R (R15), [V1.S4]
	SUB $256, R14, R15
	VLD1 (R15), [V2.S4]
	ADD $-3584, R14, R15
	VLD1 (R15), [V3.S4]
	VFMUL V1.S4, V2.S4, V5.S4
	VFMUL V0.S4, V3.S4, V7.S4
	VFADD V7.S4, V5.S4, V5.S4
	VFADD V5.S4, V4.S4, V4.S4
	VFMUL V1.S4, V3.S4, V8.S4
	VFMUL V0.S4, V2.S4, V5.S4
	VFSUB V5.S4, V8.S4, V8.S4
	VFADD V8.S4, V6.S4, V6.S4
	// k = 2 (V1)
	ADD $16, R11, R15
	VLD1R (R15), [V0.S4]
	ADD $20, R11, R15
	VLD1R (R15), [V1.S4]
	SUB $512, R14, R15
	VLD1 (R15), [V2.S4]
	ADD $-3328, R14, R15
	VLD1 (R15), [V3.S4]
	VFMUL V1.S4, V2.S4, V5.S4
	VFMUL V0.S4, V3.S4, V7.S4
	VFADD V7.S4, V5.S4, V5.S4
	VFADD V5.S4, V4.S4, V4.S4
	VFMUL V0.S4, V2.S4, V8.S4
	VFMUL V1.S4, V3.S4, V5.S4
	VFSUB V5.S4, V8.S4, V8.S4
	VFADD V8.S4, V6.S4, V6.S4
	// k = 3 (V2)
	ADD $24, R11, R15
	VLD1R (R15), [V0.S4]
	ADD $28, R11, R15
	VLD1R (R15), [V1.S4]
	SUB $768, R14, R15
	VLD1 (R15), [V2.S4]
	ADD $-3072, R14, R15
	VLD1 (R15), [V3.S4]
	VFMUL V1.S4, V2.S4, V5.S4
	VFMUL V0.S4, V3.S4, V7.S4
	VFADD V7.S4, V5.S4, V5.S4
	VFADD V5.S4, V4.S4, V4.S4
	VFMUL V1.S4, V3.S4, V8.S4
	VFMUL V0.S4, V2.S4, V5.S4
	VFSUB V5.S4, V8.S4, V8.S4
	VFADD V8.S4, V6.S4, V6.S4
	// k = 4 (V1)
	ADD $32, R11, R15
	VLD1R (R15), [V0.S4]
	ADD $36, R11, R15
	VLD1R (R15), [V1.S4]
	SUB $1024, R14, R15
	VLD1 (R15), [V2.S4]
	ADD $-2816, R14, R15
	VLD1 (R15), [V3.S4]
	VFMUL V1.S4, V2.S4, V5.S4
	VFMUL V0.S4, V3.S4, V7.S4
	VFADD V7.S4, V5.S4, V5.S4
	VFADD V5.S4, V4.S4, V4.S4
	VFMUL V0.S4, V2.S4, V8.S4
	VFMUL V1.S4, V3.S4, V5.S4
	VFSUB V5.S4, V8.S4, V8.S4
	VFADD V8.S4, V6.S4, V6.S4
	// k = 5 (V2)
	ADD $40, R11, R15
	VLD1R (R15), [V0.S4]
	ADD $44, R11, R15
	VLD1R (R15), [V1.S4]
	SUB $1280, R14, R15
	VLD1 (R15), [V2.S4]
	ADD $-2560, R14, R15
	VLD1 (R15), [V3.S4]
	VFMUL V1.S4, V2.S4, V5.S4
	VFMUL V0.S4, V3.S4, V7.S4
	VFADD V7.S4, V5.S4, V5.S4
	VFADD V5.S4, V4.S4, V4.S4
	VFMUL V1.S4, V3.S4, V8.S4
	VFMUL V0.S4, V2.S4, V5.S4
	VFSUB V5.S4, V8.S4, V8.S4
	VFADD V8.S4, V6.S4, V6.S4
	// k = 6 (V1)
	ADD $48, R11, R15
	VLD1R (R15), [V0.S4]
	ADD $52, R11, R15
	VLD1R (R15), [V1.S4]
	SUB $1536, R14, R15
	VLD1 (R15), [V2.S4]
	ADD $-2304, R14, R15
	VLD1 (R15), [V3.S4]
	VFMUL V1.S4, V2.S4, V5.S4
	VFMUL V0.S4, V3.S4, V7.S4
	VFADD V7.S4, V5.S4, V5.S4
	VFADD V5.S4, V4.S4, V4.S4
	VFMUL V0.S4, V2.S4, V8.S4
	VFMUL V1.S4, V3.S4, V5.S4
	VFSUB V5.S4, V8.S4, V8.S4
	VFADD V8.S4, V6.S4, V6.S4
	// k = 7 (V2)
	ADD $56, R11, R15
	VLD1R (R15), [V0.S4]
	ADD $60, R11, R15
	VLD1R (R15), [V1.S4]
	SUB $1792, R14, R15
	VLD1 (R15), [V2.S4]
	ADD $-2048, R14, R15
	VLD1 (R15), [V3.S4]
	VFMUL V1.S4, V2.S4, V5.S4
	VFMUL V0.S4, V3.S4, V7.S4
	VFADD V7.S4, V5.S4, V5.S4
	VFADD V5.S4, V4.S4, V4.S4
	VFMUL V1.S4, V3.S4, V8.S4
	VFMUL V0.S4, V2.S4, V5.S4
	VFSUB V5.S4, V8.S4, V8.S4
	VFADD V8.S4, V6.S4, V6.S4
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
// consecutive k). t lives in a 512-byte stack frame; t[j][i] at SP+j*128+i*16.
// The output stage uses VSAVE4 (16-byte stores) or, for the final partial
// group (k > n-3), VSAVE2 (low 64-bit stores).
TEXT ·drmp3__simd_dct_ii(SB), $512-56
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
	ADD R14<<3, R14, R14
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
	VFADD V3.S4, V0.S4, V4.S4
	VFADD V2.S4, V1.S4, V5.S4
	// t2 = (x1-x2)*g_sec[3i+0] → V6 — the C's DRMP3_VMUL_S broadcasts ONE
	// scalar to all four k-lanes (the g_sec index depends on i only), so
	// these are VLD1R broadcasts, not 4-float loads.
	VFSUB V2.S4, V1.S4, V6.S4
	VLD1R (R16), [V7.S4]
	VFMUL V7.S4, V6.S4, V6.S4
	// t3 = (x0-x3)*g_sec[3i+1] → V8
	VFSUB V3.S4, V0.S4, V8.S4
	ADD $4, R16, R15
	VLD1R (R15), [V7.S4]
	VFMUL V7.S4, V8.S4, V8.S4
	// t[0][i] = t0+t1 → SP+16i
	ADD R13<<4, ZR, R14
	VFADD V5.S4, V4.S4, V9.S4
	ADD R14, RSP, R15
	VST1 [V9.S4], (R15)
	// t[1][i] = (t0-t1)*g_sec[3i+2] → SP+128+16i
	VFSUB V5.S4, V4.S4, V9.S4
	ADD $8, R16, R15
	VLD1R (R15), [V10.S4]
	VFMUL V10.S4, V9.S4, V9.S4
	ADD $128, R14, R14
	ADD R14, RSP, R15
	VST1 [V9.S4], (R15)
	// t[2][i] = t3+t2 → SP+256+16i
	VFADD V6.S4, V8.S4, V9.S4
	ADD $128, R14, R14
	ADD R14, RSP, R15
	VST1 [V9.S4], (R15)
	// t[3][i] = (t3-t2)*g_sec[3i+2] → SP+384+16i
	VFSUB V6.S4, V8.S4, V9.S4
	VFMUL V10.S4, V9.S4, V9.S4
	ADD $128, R14, R14
	ADD R14, RSP, R15
	VST1 [V9.S4], (R15)
	ADD $1, R13, R13
	CMP $8, R13
	BLT dct_s1loop
	// stage 2: j = 0..3 over t rows
	MOVD $0, R13
dct_s2loop:
	// R14 = SP + 128*j
	ADD R13<<7, ZR, R14
	ADD R14, RSP, R14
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
	VFSUB V7.S4, V0.S4, V8.S4
	VFADD V7.S4, V0.S4, V0.S4
	// x7' = x1-x6 → V9; x1 += x6
	VFSUB V6.S4, V1.S4, V9.S4
	VFADD V6.S4, V1.S4, V1.S4
	// x6' = x2-x5 → V10; x2 += x5
	VFSUB V5.S4, V2.S4, V10.S4
	VFADD V5.S4, V2.S4, V2.S4
	// x5' = x3-x4 → V11; x3 += x4
	VFSUB V4.S4, V3.S4, V11.S4
	VFADD V4.S4, V3.S4, V3.S4
	// x4' = x0-x3 → V12; x0 += x3
	VFSUB V3.S4, V0.S4, V12.S4
	VFADD V3.S4, V0.S4, V0.S4
	// x3' = x1-x2 → V13; x1 += x2
	VFSUB V2.S4, V1.S4, V13.S4
	VFADD V2.S4, V1.S4, V1.S4
	// x[0] = x0+x1
	VFADD V1.S4, V0.S4, V15.S4
	VST1 [V15.S4], (R14)
	// x[4] = (x0-x1)*0.70710677
	VFSUB V1.S4, V0.S4, V15.S4
	BLDCONST(0, V14)
	VFMUL V14.S4, V15.S4, V15.S4
	ADD $64, R14, R15
	VST1 [V15.S4], (R15)
	// x5 = x5' + x6'
	VFADD V10.S4, V11.S4, V11.S4
	// x6' = (x6'+x7')*0.70710677
	VFADD V9.S4, V10.S4, V15.S4
	BLDCONST(0, V14)
	VFMUL V14.S4, V15.S4, V10.S4
	// x7' = x7' + xt
	VFADD V8.S4, V9.S4, V9.S4
	// x3' = (x3'+x4')*0.70710677
	VFADD V12.S4, V13.S4, V15.S4
	BLDCONST(0, V14)
	VFMUL V14.S4, V15.S4, V13.S4
	// x5' = x5' - x7'*0.198912367
	BLDCONST(4, V14)
	VFMUL V14.S4, V9.S4, V15.S4
	VFSUB V15.S4, V11.S4, V11.S4
	// x7' = x7' + x5'*0.382683432
	BLDCONST(8, V14)
	VFMUL V14.S4, V11.S4, V15.S4
	VFADD V15.S4, V9.S4, V9.S4
	// x5' = x5' - x7'*0.198912367
	BLDCONST(4, V14)
	VFMUL V14.S4, V9.S4, V15.S4
	VFSUB V15.S4, V11.S4, V11.S4
	// x0 = xt - x6'; xt = xt + x6'
	VFSUB V10.S4, V8.S4, V0.S4
	VFADD V10.S4, V8.S4, V8.S4
	// x[1] = (xt+x7')*0.50979561
	VFADD V9.S4, V8.S4, V15.S4
	BLDCONST(12, V14)
	VFMUL V14.S4, V15.S4, V15.S4
	ADD $16, R14, R15
	VST1 [V15.S4], (R15)
	// x[2] = (x4'+x3')*0.54119611
	VFADD V13.S4, V12.S4, V15.S4
	BLDCONST(16, V14)
	VFMUL V14.S4, V15.S4, V15.S4
	ADD $32, R14, R15
	VST1 [V15.S4], (R15)
	// x[3] = (x0-x5')*0.60134488
	VFSUB V11.S4, V0.S4, V15.S4
	BLDCONST(20, V14)
	VFMUL V14.S4, V15.S4, V15.S4
	ADD $48, R14, R15
	VST1 [V15.S4], (R15)
	// x[5] = (x0+x5')*0.89997619
	VFADD V11.S4, V0.S4, V15.S4
	BLDCONST(24, V14)
	VFMUL V14.S4, V15.S4, V15.S4
	ADD $80, R14, R15
	VST1 [V15.S4], (R15)
	// x[6] = (x4'-x3')*1.30656302
	VFSUB V13.S4, V12.S4, V15.S4
	BLDCONST(28, V14)
	VFMUL V14.S4, V15.S4, V15.S4
	ADD $96, R14, R15
	VST1 [V15.S4], (R15)
	// x[7] = (xt-x7')*2.56291556
	VFSUB V9.S4, V8.S4, V15.S4
	BLDCONST(32, V14)
	VFMUL V14.S4, V15.S4, V15.S4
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
	ADD R17, RSP, R17
	VLD1 (R17), [V0.S4]
	ADD $16, R17, R17
	VLD1 (R17), [V1.S4]
	VFADD V1.S4, V0.S4, V0.S4
	// y[0] = t[0][i]
	ADD R16, RSP, R17
	VLD1 (R17), [V2.S4]
	VST1 [V2.S4], (R14)
	// y[18] = t[2][i] + s
	ADD $256, R16, R17
	ADD R17, RSP, R17
	VLD1 (R17), [V2.S4]
	VFADD V0.S4, V2.S4, V2.S4
	ADD $72, R14, R17
	VST1 [V2.S4], (R17)
	// y[36] = t[1][i] + t[1][i+1]
	ADD $128, R16, R17
	ADD R17, RSP, R17
	VLD1 (R17), [V2.S4]
	ADD $16, R17, R17
	VLD1 (R17), [V3.S4]
	VFADD V3.S4, V2.S4, V2.S4
	ADD $144, R14, R17
	VST1 [V2.S4], (R17)
	// y[54] = t[2][i+1] + s
	ADD $272, R16, R17
	ADD R17, RSP, R17
	VLD1 (R17), [V2.S4]
	VFADD V0.S4, V2.S4, V2.S4
	ADD $216, R14, R17
	VST1 [V2.S4], (R17)
	ADD $1, R13, R13
	CMP $7, R13
	BLT dct_sv4loop
	// tail at y + 288*7
	ADD $2016, R12, R14
	ADD $112, RSP, R17
	VLD1 (R17), [V2.S4]
	VST1 [V2.S4], (R14)
	ADD $368, RSP, R17
	VLD1 (R17), [V2.S4]
	ADD $496, RSP, R15
	VLD1 (R15), [V3.S4]
	VFADD V3.S4, V2.S4, V2.S4
	ADD $72, R14, R17
	VST1 [V2.S4], (R17)
	ADD $240, RSP, R17
	VLD1 (R17), [V2.S4]
	ADD $144, R14, R17
	VST1 [V2.S4], (R17)
	ADD $496, RSP, R17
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
	ADD R17, RSP, R17
	VLD1 (R17), [V0.S4]
	ADD $16, R17, R17
	VLD1 (R17), [V1.S4]
	VFADD V1.S4, V0.S4, V0.S4
	ADD R16, RSP, R17
	VLD1 (R17), [V2.S4]
	VST1 V2.D[0], (R14)
	ADD $256, R16, R17
	ADD R17, RSP, R17
	VLD1 (R17), [V2.S4]
	VFADD V0.S4, V2.S4, V2.S4
	ADD $72, R14, R17
	VST1 V2.D[0], (R17)
	ADD $128, R16, R17
	ADD R17, RSP, R17
	VLD1 (R17), [V2.S4]
	ADD $16, R17, R17
	VLD1 (R17), [V3.S4]
	VFADD V3.S4, V2.S4, V2.S4
	ADD $144, R14, R17
	VST1 V2.D[0], (R17)
	ADD $272, R16, R17
	ADD R17, RSP, R17
	VLD1 (R17), [V2.S4]
	VFADD V0.S4, V2.S4, V2.S4
	ADD $216, R14, R17
	VST1 V2.D[0], (R17)
	ADD $1, R13, R13
	CMP $7, R13
	BLT dct_sv2loop
	ADD $2016, R12, R14
	ADD $112, RSP, R17
	VLD1 (R17), [V2.S4]
	VST1 V2.D[0], (R14)
	ADD $368, RSP, R17
	VLD1 (R17), [V2.S4]
	ADD $496, RSP, R15
	VLD1 (R15), [V3.S4]
	VFADD V3.S4, V2.S4, V2.S4
	ADD $72, R14, R17
	VST1 V2.D[0], (R17)
	ADD $240, RSP, R17
	VLD1 (R17), [V2.S4]
	ADD $144, R14, R17
	VST1 V2.D[0], (R17)
	ADD $496, RSP, R17
	VLD1 (R17), [V2.S4]
	ADD $216, R14, R17
	VST1 V2.D[0], (R17)
dct_knext:
	ADD $4, R11, R11
	B dct_kloop
dct_done:
	RET

// func drmp3__simd_f32_to_s16(in []float32, out []int16, numSamples int) int
// C drmp3dec_f32_to_s16 NEON path: 8 samples per iteration over
// [0, numSamples & ^7); returns the aligned count. NOTE: the C's NEON
// conversion differs from its SSE path (adds 0.5 then truncates toward zero
// with a (x<0)?-1:0 correction and saturating narrow, no pre-clamp) — this
// mirrors the NEON path exactly.
//	a = VLD(in+i)*32768 + 0.5; ia = trunc(a) + (a < 0 ? -1 : 0)
//	pcma = sqxtn(ia)  (saturating int32→int16)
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
	ADD $48, R12, R13
	VLD1R (R13), [V21.S4] // 0.5
	ADD $52, R12, R13
	VLD1R (R13), [V22.S4] // 0.0
s16_loop:
	ADD R11<<2, R8, R13
	VLD1 (R13), [V0.S4]
	ADD $16, R13, R13
	VLD1 (R13), [V1.S4]
	VFMUL V20.S4, V0.S4, V0.S4
	VFMUL V20.S4, V1.S4, V1.S4
	VFADD V21.S4, V0.S4, V0.S4
	VFADD V21.S4, V1.S4, V1.S4
	VFCVTZS V0.S4, V2.S4
	VFCVTZS V1.S4, V3.S4
	// mask = (0 > a) — VFCMGT a, zero, dst => dst = (zero > a)
	VFCMGT V0.S4, V22.S4, V4.S4
	VADD V4.S4, V2.S4, V2.S4
	VADD V4.S4, V3.S4, V3.S4
	VSQXTN V2.S4, V24.H4
	VSQXTN V3.S4, V25.H4
	ADD R11<<1, R9, R13
	VST1 [V24.H4], (R13)
	ADD $8, R13, R13
	VST1 [V25.H4], (R13)
	ADD $8, R11, R11
	CMP R10, R11
	BLT s16_loop
s16_done:
	RET
