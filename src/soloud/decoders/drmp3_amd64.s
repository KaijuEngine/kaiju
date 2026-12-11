// drmp3_amd64.s — SSE2 kernels for the dr_mp3 port (dr_mp3.h v0.5.5).
//
// Each TEXT mirrors one #if DRMP3_HAVE_SIMD site of the C header 1:1 (the
// DRMP3_V* intrinsics map directly onto SSE2 instructions). Operation order
// per vector lane is exactly the C's, so the kernels are bit-identical to the
// C's SIMD configuration compiled by the oracle (testdata/
// gen_drmp3_simd_fixture.cpp). No FMA, no reassociation.

//go:build amd64

#include "textflag.h"

// Broadcast pool (float32 little-endian):
//   0: 0.70710677   4: 0.198912367   8: 0.382683432  12: 0.50979561
//  16: 0.54119611  20: 0.60134488   24: 0.89997619  28: 1.30656302
//  32: 2.56291556  36: 32768.0      40: 32767.0     44: -32768.0
GLOBL drmp3__simd_consts(SB), RODATA, $48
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

#define BCAST(off, reg) \
	MOVSS drmp3__simd_consts+off(SB), reg; \
	SHUFPS $0x00, reg, reg

// func drmp3__simd_midside(left []float32, right []float32, n int) int
// C drmp3_L3_midside_stereo: for (; i < n - 3; i += 4) { vl=VLD(left+i);
// vr=VLD(right+i); VSTORE(left+i, VADD(vl,vr)); VSTORE(right+i, VSUB(vl,vr)); }
// Returns the number of elements covered (n & ^3).
TEXT ·drmp3__simd_midside(SB), NOSPLIT, $0-64
	MOVQ left+0(FP), R8
	MOVQ right+24(FP), R9
	MOVQ n+48(FP), R10
	ANDQ $-4, R10
	MOVQ R10, ret+56(FP)
	XORQ R11, R11
	CMPQ R11, R10
	JGE midside_done
midside_loop:
	MOVUPS (R8)(R11*4), X0
	MOVUPS (R9)(R11*4), X1
	MOVAPS X0, X2
	ADDPS X1, X2
	SUBPS X1, X0
	MOVUPS X2, (R8)(R11*4)
	MOVUPS X0, (R9)(R11*4)
	ADDQ $4, R11
	CMPQ R11, R10
	JL midside_loop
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
	MOVQ grbuf+0(FP), R8
	MOVQ aa+24(FP), R9
	// i = 0
	MOVUPS 72(R8), X0
	MOVUPS 56(R8), X1
	MOVUPS (R9), X2
	MOVUPS 32(R9), X3
	SHUFPS $0x1B, X1, X1
	MOVAPS X0, X4
	MULPS X2, X4
	MOVAPS X1, X5
	MULPS X3, X5
	SUBPS X5, X4
	MOVUPS X4, 72(R8)
	MOVAPS X0, X4
	MULPS X3, X4
	MOVAPS X1, X5
	MULPS X2, X5
	ADDPS X5, X4
	SHUFPS $0x1B, X4, X4
	MOVUPS X4, 56(R8)
	// i = 4
	MOVUPS 88(R8), X0
	MOVUPS 40(R8), X1
	MOVUPS 16(R9), X2
	MOVUPS 48(R9), X3
	SHUFPS $0x1B, X1, X1
	MOVAPS X0, X4
	MULPS X2, X4
	MOVAPS X1, X5
	MULPS X3, X5
	SUBPS X5, X4
	MOVUPS X4, 88(R8)
	MOVAPS X0, X4
	MULPS X3, X4
	MOVAPS X1, X5
	MULPS X2, X5
	ADDPS X5, X4
	SHUFPS $0x1B, X4, X4
	MOVUPS X4, 40(R8)
	RET

// func drmp3__simd_imdct36_tail(grbuf, overlap, window, co, si, twid []float32)
// C drmp3_L3_imdct36 tail, one band, two 4-wide iterations (i = 0 and 4):
//	vsum = VADD(VMUL(vc,vr1), VMUL(vs,vr0))
//	VSTORE(overlap+i, VSUB(VMUL(vc,vr0), VMUL(vs,vr1)))
//	VSTORE(grbuf+i, VSUB(VMUL(vovl,vw0), VMUL(vsum,vw1)))
//	vsum = VADD(VMUL(vovl,vw1), VMUL(vsum,vw0))
//	VSTORE(grbuf+14-i, VREV(vsum))
TEXT ·drmp3__simd_imdct36_tail(SB), NOSPLIT, $0-144
	MOVQ grbuf+0(FP), R8
	MOVQ overlap+24(FP), R9
	MOVQ window+48(FP), R10
	MOVQ co+72(FP), R11
	MOVQ si+96(FP), R12
	MOVQ twid+120(FP), R13
	// i = 0
	MOVUPS (R9), X0
	MOVUPS (R11), X1
	MOVUPS (R12), X2
	MOVUPS (R13), X3
	MOVUPS 36(R13), X4
	MOVUPS (R10), X5
	MOVUPS 36(R10), X6
	MOVAPS X1, X7
	MULPS X4, X7
	MOVAPS X2, X8
	MULPS X3, X8
	ADDPS X8, X7
	MOVAPS X1, X8
	MULPS X3, X8
	MOVAPS X2, X9
	MULPS X4, X9
	SUBPS X9, X8
	MOVUPS X8, (R9)
	MOVAPS X0, X8
	MULPS X5, X8
	MOVAPS X7, X9
	MULPS X6, X9
	SUBPS X9, X8
	MOVUPS X8, (R8)
	MOVAPS X0, X8
	MULPS X6, X8
	MOVAPS X7, X9
	MULPS X5, X9
	ADDPS X9, X8
	SHUFPS $0x1B, X8, X8
	MOVUPS X8, 56(R8)
	// i = 4
	MOVUPS 16(R9), X0
	MOVUPS 16(R11), X1
	MOVUPS 16(R12), X2
	MOVUPS 16(R13), X3
	MOVUPS 52(R13), X4
	MOVUPS 16(R10), X5
	MOVUPS 52(R10), X6
	MOVAPS X1, X7
	MULPS X4, X7
	MOVAPS X2, X8
	MULPS X3, X8
	ADDPS X8, X7
	MOVAPS X1, X8
	MULPS X3, X8
	MOVAPS X2, X9
	MULPS X4, X9
	SUBPS X9, X8
	MOVUPS X8, 16(R9)
	MOVAPS X0, X8
	MULPS X5, X8
	MOVAPS X7, X9
	MULPS X6, X9
	SUBPS X9, X8
	MOVUPS X8, 16(R8)
	MOVAPS X0, X8
	MULPS X6, X8
	MOVAPS X7, X9
	MULPS X5, X9
	ADDPS X9, X8
	SHUFPS $0x1B, X8, X8
	MOVUPS X8, 40(R8)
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
	MOVQ lins+0(FP), R8
	MOVQ zlinOfs+24(FP), R9
	MOVQ i+32(FP), R10
	MOVQ w+40(FP), R11
	MOVQ ab+64(FP), R12
	// base = 4*zlinOfs + 16*i (byte offset of zlin[4*i] in lins)
	MOVQ R9, R13
	SHLQ $2, R13
	MOVQ R10, R14
	SHLQ $4, R14
	ADDQ R14, R13
	// k = 0 (V0)
	MOVSS (R11), X0
	SHUFPS $0x00, X0, X0
	MOVSS 4(R11), X1
	SHUFPS $0x00, X1, X1
	LEAQ (R8)(R13*1), R14
	LEAQ -3840(R8)(R13*1), R15
	MOVUPS (R14), X2
	MOVUPS (R15), X3
	MOVAPS X2, X4
	MULPS X1, X4
	MOVAPS X3, X5
	MULPS X0, X5
	ADDPS X5, X4
	MOVAPS X2, X6
	MULPS X0, X6
	MOVAPS X3, X7
	MULPS X1, X7
	SUBPS X7, X6
	// k = 1 (V2)
	MOVSS 8(R11), X0
	SHUFPS $0x00, X0, X0
	MOVSS 12(R11), X1
	SHUFPS $0x00, X1, X1
	LEAQ -256(R8)(R13*1), R14
	LEAQ -3584(R8)(R13*1), R15
	MOVUPS (R14), X2
	MOVUPS (R15), X3
	MOVAPS X2, X8
	MULPS X1, X8
	MOVAPS X3, X9
	MULPS X0, X9
	ADDPS X9, X8
	ADDPS X8, X4
	MOVAPS X3, X8
	MULPS X1, X8
	MOVAPS X2, X9
	MULPS X0, X9
	SUBPS X9, X8
	ADDPS X8, X6
	// k = 2 (V1)
	MOVSS 16(R11), X0
	SHUFPS $0x00, X0, X0
	MOVSS 20(R11), X1
	SHUFPS $0x00, X1, X1
	LEAQ -512(R8)(R13*1), R14
	LEAQ -3328(R8)(R13*1), R15
	MOVUPS (R14), X2
	MOVUPS (R15), X3
	MOVAPS X2, X8
	MULPS X1, X8
	MOVAPS X3, X9
	MULPS X0, X9
	ADDPS X9, X8
	ADDPS X8, X4
	MOVAPS X2, X8
	MULPS X0, X8
	MOVAPS X3, X9
	MULPS X1, X9
	SUBPS X9, X8
	ADDPS X8, X6
	// k = 3 (V2)
	MOVSS 24(R11), X0
	SHUFPS $0x00, X0, X0
	MOVSS 28(R11), X1
	SHUFPS $0x00, X1, X1
	LEAQ -768(R8)(R13*1), R14
	LEAQ -3072(R8)(R13*1), R15
	MOVUPS (R14), X2
	MOVUPS (R15), X3
	MOVAPS X2, X8
	MULPS X1, X8
	MOVAPS X3, X9
	MULPS X0, X9
	ADDPS X9, X8
	ADDPS X8, X4
	MOVAPS X3, X8
	MULPS X1, X8
	MOVAPS X2, X9
	MULPS X0, X9
	SUBPS X9, X8
	ADDPS X8, X6
	// k = 4 (V1)
	MOVSS 32(R11), X0
	SHUFPS $0x00, X0, X0
	MOVSS 36(R11), X1
	SHUFPS $0x00, X1, X1
	LEAQ -1024(R8)(R13*1), R14
	LEAQ -2816(R8)(R13*1), R15
	MOVUPS (R14), X2
	MOVUPS (R15), X3
	MOVAPS X2, X8
	MULPS X1, X8
	MOVAPS X3, X9
	MULPS X0, X9
	ADDPS X9, X8
	ADDPS X8, X4
	MOVAPS X2, X8
	MULPS X0, X8
	MOVAPS X3, X9
	MULPS X1, X9
	SUBPS X9, X8
	ADDPS X8, X6
	// k = 5 (V2)
	MOVSS 40(R11), X0
	SHUFPS $0x00, X0, X0
	MOVSS 44(R11), X1
	SHUFPS $0x00, X1, X1
	LEAQ -1280(R8)(R13*1), R14
	LEAQ -2560(R8)(R13*1), R15
	MOVUPS (R14), X2
	MOVUPS (R15), X3
	MOVAPS X2, X8
	MULPS X1, X8
	MOVAPS X3, X9
	MULPS X0, X9
	ADDPS X9, X8
	ADDPS X8, X4
	MOVAPS X3, X8
	MULPS X1, X8
	MOVAPS X2, X9
	MULPS X0, X9
	SUBPS X9, X8
	ADDPS X8, X6
	// k = 6 (V1)
	MOVSS 48(R11), X0
	SHUFPS $0x00, X0, X0
	MOVSS 52(R11), X1
	SHUFPS $0x00, X1, X1
	LEAQ -1536(R8)(R13*1), R14
	LEAQ -2304(R8)(R13*1), R15
	MOVUPS (R14), X2
	MOVUPS (R15), X3
	MOVAPS X2, X8
	MULPS X1, X8
	MOVAPS X3, X9
	MULPS X0, X9
	ADDPS X9, X8
	ADDPS X8, X4
	MOVAPS X2, X8
	MULPS X0, X8
	MOVAPS X3, X9
	MULPS X1, X9
	SUBPS X9, X8
	ADDPS X8, X6
	// k = 7 (V2)
	MOVSS 56(R11), X0
	SHUFPS $0x00, X0, X0
	MOVSS 60(R11), X1
	SHUFPS $0x00, X1, X1
	LEAQ -1792(R8)(R13*1), R14
	LEAQ -2048(R8)(R13*1), R15
	MOVUPS (R14), X2
	MOVUPS (R15), X3
	MOVAPS X2, X8
	MULPS X1, X8
	MOVAPS X3, X9
	MULPS X0, X9
	ADDPS X9, X8
	ADDPS X8, X4
	MOVAPS X3, X8
	MULPS X1, X8
	MOVAPS X2, X9
	MULPS X0, X9
	SUBPS X9, X8
	ADDPS X8, X6
	// store a then b
	MOVUPS X6, (R12)
	MOVUPS X4, 16(R12)
	RET

// func drmp3__simd_dct_ii(grbuf []float32, n int, sec []float32)
// C drmp3d_DCT_II SIMD path: k += 4 with drmp3_f4 t[4][8] (lanes = 4
// consecutive k). t lives in a 512-byte stack frame; t[j][i] at SP+j*128+i*16.
// The output stage uses VSAVE4 (16-byte stores) or, for the final partial
// group (k > n-3), VSAVE2 (low 64-bit stores).
TEXT ·drmp3__simd_dct_ii(SB), $512-56
	MOVQ grbuf+0(FP), R8
	MOVQ n+24(FP), R9
	MOVQ sec+32(FP), R10
	XORQ R11, R11
dct_kloop:
	CMPQ R11, R9
	JGE dct_done
	// y = grbuf + 4*k bytes
	MOVQ R11, R12
	SHLQ $2, R12
	LEAQ (R8)(R12*1), R12
	// stage 1: i = 0..7
	XORQ R13, R13
dct_s1loop:
	// CX = i*72
	MOVQ R13, AX
	SHLQ $6, AX
	LEAQ (AX)(R13*8), CX
	// x0 = y[i*18]
	MOVUPS (R12)(CX*1), X0
	// x1 = y[(15-i)*18] = y + 1080 - i*72
	LEAQ 1080(R12), R14
	SUBQ CX, R14
	MOVUPS (R14), X1
	// x2 = y[(16+i)*18] = y + 1152 + i*72
	LEAQ 1152(R12), R14
	ADDQ CX, R14
	MOVUPS (R14), X2
	// x3 = y[(31-i)*18] = y + 2232 - i*72
	LEAQ 2232(R12), R14
	SUBQ CX, R14
	MOVUPS (R14), X3
	// t0 = x0+x3 (X4), t1 = x1+x2 (X5)
	MOVAPS X0, X4
	ADDPS X3, X4
	MOVAPS X1, X5
	ADDPS X2, X5
	// sec offset 12*i bytes
	MOVQ R13, R15
	SHLQ $2, R15
	LEAQ (R15)(R13*8), R15
	// t2 = (x1-x2)*g_sec[3i+0] — the C's DRMP3_VMUL_S broadcasts ONE
	// scalar to all four k-lanes (the g_sec index depends on i only), so
	// these are MOVSS+SHUFPS broadcasts, not 4-float loads.
	MOVAPS X1, X6
	SUBPS X2, X6
	MOVSS (R10)(R15*1), X10
	SHUFPS $0x00, X10, X10
	MULPS X10, X6
	// t3 = (x0-x3)*g_sec[3i+1]
	MOVAPS X0, X7
	SUBPS X3, X7
	MOVSS 4(R10)(R15*1), X10
	SHUFPS $0x00, X10, X10
	MULPS X10, X7
	// t[0][i] = t0+t1
	MOVAPS X4, X8
	ADDPS X5, X8
	MOVQ R13, AX
	SHLQ $4, AX
	MOVUPS X8, (SP)(AX*1)
	// t[1][i] = (t0-t1)*g_sec[3i+2]
	MOVAPS X4, X8
	SUBPS X5, X8
	MOVSS 8(R10)(R15*1), X10
	SHUFPS $0x00, X10, X10
	MULPS X10, X8
	LEAQ 128(SP)(AX*1), R14
	MOVUPS X8, (R14)
	// t[2][i] = t3+t2
	MOVAPS X7, X8
	ADDPS X6, X8
	LEAQ 256(SP)(AX*1), R14
	MOVUPS X8, (R14)
	// t[3][i] = (t3-t2)*g_sec[3i+2]
	MOVAPS X7, X8
	SUBPS X6, X8
	MOVSS 8(R10)(R15*1), X10
	SHUFPS $0x00, X10, X10
	MULPS X10, X8
	LEAQ 384(SP)(AX*1), R14
	MOVUPS X8, (R14)
	INCQ R13
	CMPQ R13, $8
	JL dct_s1loop
	// stage 2: j = 0..3 over t rows
	// Register map: X0..X7 = x0..x7, X8 = xt, X9 = x7', X10 = x6',
	// X11 = x5', X12 = x4', X13 = x3', X14/X15 = scratch.
	XORQ R13, R13
dct_s2loop:
	// R14 = &t[j][0]
	MOVQ R13, R14
	SHLQ $7, R14
	LEAQ (SP)(R14*1), R14
	MOVUPS (R14), X0
	MOVUPS 16(R14), X1
	MOVUPS 32(R14), X2
	MOVUPS 48(R14), X3
	MOVUPS 64(R14), X4
	MOVUPS 80(R14), X5
	MOVUPS 96(R14), X6
	MOVUPS 112(R14), X7
	// xt = x0-x7; x0 += x7
	MOVAPS X0, X8
	SUBPS X7, X8
	ADDPS X7, X0
	// x7' = x1-x6; x1 += x6
	MOVAPS X1, X9
	SUBPS X6, X9
	ADDPS X6, X1
	// x6' = x2-x5; x2 += x5
	MOVAPS X2, X10
	SUBPS X5, X10
	ADDPS X5, X2
	// x5' = x3-x4; x3 += x4
	MOVAPS X3, X11
	SUBPS X4, X11
	ADDPS X4, X3
	// x4' = x0-x3; x0 += x3
	MOVAPS X0, X12
	SUBPS X3, X12
	ADDPS X3, X0
	// x3' = x1-x2; x1 += x2
	MOVAPS X1, X13
	SUBPS X2, X13
	ADDPS X2, X1
	// x[0] = x0+x1
	MOVAPS X0, X15
	ADDPS X1, X15
	MOVUPS X15, (R14)
	// x[4] = (x0-x1)*0.70710677
	MOVAPS X0, X15
	SUBPS X1, X15
	BCAST(0, X14)
	MULPS X14, X15
	MOVUPS X15, 64(R14)
	// x5 = x5' + x6'
	ADDPS X10, X11
	// x6' = (x6'+x7')*0.70710677
	MOVAPS X10, X15
	ADDPS X9, X15
	BCAST(0, X14)
	MULPS X14, X15
	MOVAPS X15, X10
	// x7' = x7' + xt
	ADDPS X8, X9
	// x3' = (x3'+x4')*0.70710677
	MOVAPS X13, X15
	ADDPS X12, X15
	BCAST(0, X14)
	MULPS X14, X15
	MOVAPS X15, X13
	// x5' = x5' - x7'*0.198912367
	BCAST(4, X14)
	MOVAPS X9, X15
	MULPS X14, X15
	SUBPS X15, X11
	// x7' = x7' + x5'*0.382683432
	BCAST(8, X14)
	MOVAPS X11, X15
	MULPS X14, X15
	ADDPS X15, X9
	// x5' = x5' - x7'*0.198912367
	BCAST(4, X14)
	MOVAPS X9, X15
	MULPS X14, X15
	SUBPS X15, X11
	// x0 = xt - x6'; xt = xt + x6'
	MOVAPS X8, X0
	SUBPS X10, X0
	ADDPS X10, X8
	// x[1] = (xt+x7')*0.50979561
	MOVAPS X8, X15
	ADDPS X9, X15
	BCAST(12, X14)
	MULPS X14, X15
	MOVUPS X15, 16(R14)
	// x[2] = (x4'+x3')*0.54119611
	MOVAPS X12, X15
	ADDPS X13, X15
	BCAST(16, X14)
	MULPS X14, X15
	MOVUPS X15, 32(R14)
	// x[3] = (x0-x5')*0.60134488
	MOVAPS X0, X15
	SUBPS X11, X15
	BCAST(20, X14)
	MULPS X14, X15
	MOVUPS X15, 48(R14)
	// x[5] = (x0+x5')*0.89997619
	MOVAPS X0, X15
	ADDPS X11, X15
	BCAST(24, X14)
	MULPS X14, X15
	MOVUPS X15, 80(R14)
	// x[6] = (x4'-x3')*1.30656302
	MOVAPS X12, X15
	SUBPS X13, X15
	BCAST(28, X14)
	MULPS X14, X15
	MOVUPS X15, 96(R14)
	// x[7] = (xt-x7')*2.56291556
	MOVAPS X8, X15
	SUBPS X9, X15
	BCAST(32, X14)
	MULPS X14, X15
	MOVUPS X15, 112(R14)
	INCQ R13
	CMPQ R13, $4
	JL dct_s2loop
	// output stage: if k > n-3 → VSAVE2 else VSAVE4
	LEAQ -3(R9), AX
	CMPQ R11, AX
	JG dct_save2
	// VSAVE4: 7 iterations, y advances 288 bytes each
	XORQ R13, R13
dct_sv4loop:
	MOVQ R13, AX
	SHLQ $8, AX
	MOVQ R13, CX
	SHLQ $5, CX
	ADDQ CX, AX
	LEAQ (R12)(AX*1), R14
	MOVQ R13, CX
	SHLQ $4, CX
	// s = t[3][i] + t[3][i+1]
	LEAQ 384(SP)(CX*1), R15
	MOVUPS (R15), X0
	MOVUPS 16(R15), X1
	ADDPS X1, X0
	// y[0] = t[0][i]
	MOVUPS (SP)(CX*1), X2
	MOVUPS X2, (R14)
	// y[18] = t[2][i] + s
	LEAQ 256(SP)(CX*1), R15
	MOVUPS (R15), X2
	ADDPS X0, X2
	MOVUPS X2, 72(R14)
	// y[36] = t[1][i] + t[1][i+1]
	LEAQ 128(SP)(CX*1), R15
	MOVUPS (R15), X2
	MOVUPS 16(R15), X3
	ADDPS X3, X2
	MOVUPS X2, 144(R14)
	// y[54] = t[2][i+1] + s
	LEAQ 272(SP)(CX*1), R15
	MOVUPS (R15), X2
	ADDPS X0, X2
	MOVUPS X2, 216(R14)
	INCQ R13
	CMPQ R13, $7
	JL dct_sv4loop
	// tail at y + 288*7
	LEAQ 2016(R12), R14
	MOVUPS 112(SP), X0
	MOVUPS X0, (R14)
	MOVUPS 368(SP), X1
	MOVUPS 496(SP), X2
	ADDPS X2, X1
	MOVUPS X1, 72(R14)
	MOVUPS 240(SP), X1
	MOVUPS X1, 144(R14)
	MOVUPS 496(SP), X1
	MOVUPS X1, 216(R14)
	JMP dct_knext
dct_save2:
	// VSAVE2: same addresses, low 64 bits only
	XORQ R13, R13
dct_sv2loop:
	MOVQ R13, AX
	SHLQ $8, AX
	MOVQ R13, CX
	SHLQ $5, CX
	ADDQ CX, AX
	LEAQ (R12)(AX*1), R14
	MOVQ R13, CX
	SHLQ $4, CX
	LEAQ 384(SP)(CX*1), R15
	MOVUPS (R15), X0
	MOVUPS 16(R15), X1
	ADDPS X1, X0
	MOVUPS (SP)(CX*1), X2
	MOVSD X2, (R14)
	LEAQ 256(SP)(CX*1), R15
	MOVUPS (R15), X2
	ADDPS X0, X2
	MOVSD X2, 72(R14)
	LEAQ 128(SP)(CX*1), R15
	MOVUPS (R15), X2
	MOVUPS 16(R15), X3
	ADDPS X3, X2
	MOVSD X2, 144(R14)
	LEAQ 272(SP)(CX*1), R15
	MOVUPS (R15), X2
	ADDPS X0, X2
	MOVSD X2, 216(R14)
	INCQ R13
	CMPQ R13, $7
	JL dct_sv2loop
	LEAQ 2016(R12), R14
	MOVUPS 112(SP), X0
	MOVSD X0, (R14)
	MOVUPS 368(SP), X1
	MOVUPS 496(SP), X2
	ADDPS X2, X1
	MOVSD X1, 72(R14)
	MOVUPS 240(SP), X1
	MOVSD X1, 144(R14)
	MOVUPS 496(SP), X1
	MOVSD X1, 216(R14)
dct_knext:
	ADDQ $4, R11
	JMP dct_kloop
dct_done:
	RET

// func drmp3__simd_f32_to_s16(in []float32, out []int16, numSamples int) int
// C drmp3dec_f32_to_s16 SIMD path: 8 samples per iteration over
// [0, numSamples & ^7); returns the aligned count.
//	a = VLD(in+i)*32768; b = VLD(in+i+4)*32768
//	pcm8 = packs(cvtps(max(min(a,32767),-32768)), cvtps(max(min(b,32767),-32768)))
TEXT ·drmp3__simd_f32_to_s16(SB), NOSPLIT, $0-64
	MOVQ in+0(FP), R8
	MOVQ out+24(FP), R9
	MOVQ numSamples+48(FP), R10
	ANDQ $-8, R10
	MOVQ R10, ret+56(FP)
	XORQ R11, R11
	CMPQ R11, R10
	JGE s16_done
	BCAST(36, X4)
	BCAST(40, X5)
	BCAST(44, X6)
s16_loop:
	MOVUPS (R8)(R11*4), X0
	MOVUPS 16(R8)(R11*4), X1
	MULPS X4, X0
	MULPS X4, X1
	MINPS X5, X0
	MINPS X5, X1
	MAXPS X6, X0
	MAXPS X6, X1
	// CVTPS2DQ X0, X0 (66 0F 5B C0) — Go asm has no mnemonic for it.
	WORD $0x0F66
	BYTE $0x5B
	BYTE $0xC0
	// CVTPS2DQ X1, X1 (66 0F 5B C9)
	WORD $0x0F66
	BYTE $0x5B
	BYTE $0xC9
	// PACKSSDW X0, X1 (66 0F 6B C1) — X0 = pack(X0 low, X1 high)
	WORD $0x0F66
	BYTE $0x6B
	BYTE $0xC1
	MOVUPS X0, (R9)(R11*2)
	ADDQ $8, R11
	CMPQ R11, R10
	JL s16_loop
s16_done:
	RET
