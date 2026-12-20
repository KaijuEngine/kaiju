//go:build arm64 && F64 && !purego

// Copyright (c) 2015-present Brent Farris. MIT License.

#include "textflag.h"

// NEON. V0:V1 through V6:V7 hold the right matrix, two registers
// per row. Scale both halves of each row by one coefficient.
#define WEIGHTED_ROW(lo, hi) \
	FMOVQ lo, F8; \
	FMOVQ hi, F9; \
	VDUP V8.D[0], V10.D2; \
	VDUP V8.D[1], V11.D2; \
	VDUP V9.D[0], V12.D2; \
	VDUP V9.D[1], V13.D2; \
	VFMUL V0.D2, V10.D2, V8.D2; \
	VFMUL V1.D2, V10.D2, V9.D2; \
	VFMUL V2.D2, V11.D2, V14.D2; \
	VFMUL V3.D2, V11.D2, V15.D2; \
	VFADD V14.D2, V8.D2, V8.D2; \
	VFADD V15.D2, V9.D2, V9.D2; \
	VFMUL V4.D2, V12.D2, V14.D2; \
	VFMUL V5.D2, V12.D2, V15.D2; \
	VFADD V14.D2, V8.D2, V8.D2; \
	VFADD V15.D2, V9.D2, V9.D2; \
	VFMUL V6.D2, V13.D2, V14.D2; \
	VFMUL V7.D2, V13.D2, V15.D2; \
	VFADD V14.D2, V8.D2, V8.D2; \
	VFADD V15.D2, V9.D2, V9.D2

// func Mat4Multiply(a, b Mat4) Mat4
TEXT ·Mat4Multiply(SB), NOSPLIT, $0-384
	FMOVQ b_0+128(FP), F0
	FMOVQ b_2+144(FP), F1
	FMOVQ b_4+160(FP), F2
	FMOVQ b_6+176(FP), F3
	FMOVQ b_8+192(FP), F4
	FMOVQ b_10+208(FP), F5
	FMOVQ b_12+224(FP), F6
	FMOVQ b_14+240(FP), F7
	WEIGHTED_ROW(a_0+0(FP), a_2+16(FP))
	FMOVQ F8, ret_0+256(FP)
	FMOVQ F9, ret_2+272(FP)
	WEIGHTED_ROW(a_4+32(FP), a_6+48(FP))
	FMOVQ F8, ret_4+288(FP)
	FMOVQ F9, ret_6+304(FP)
	WEIGHTED_ROW(a_8+64(FP), a_10+80(FP))
	FMOVQ F8, ret_8+320(FP)
	FMOVQ F9, ret_10+336(FP)
	WEIGHTED_ROW(a_12+96(FP), a_14+112(FP))
	FMOVQ F8, ret_12+352(FP)
	FMOVQ F9, ret_14+368(FP)
	RET

// func Mat4MultiplyVec4(a Mat4, b Vec4) Vec4
// The output components are dot products with the columns of a.
TEXT ·Mat4MultiplyVec4(SB), NOSPLIT, $0-192
	FMOVQ a_0+0(FP), F0
	FMOVQ a_2+16(FP), F1
	FMOVQ a_4+32(FP), F2
	FMOVQ a_6+48(FP), F3
	FMOVQ a_8+64(FP), F4
	FMOVQ a_10+80(FP), F5
	FMOVQ a_12+96(FP), F6
	FMOVQ a_14+112(FP), F7
	WEIGHTED_ROW(b_0+128(FP), b_2+144(FP))
	FMOVQ F8, ret_0+160(FP)
	FMOVQ F9, ret_2+176(FP)
	RET

// Sum x with z and y with w, then reduce the two rows in parallel.
#define DOT_PAIR(lo0, hi0, lo1, hi1) \
	FMOVQ lo0, F2; \
	FMOVQ hi0, F3; \
	FMOVQ lo1, F4; \
	FMOVQ hi1, F5; \
	VFMUL V0.D2, V2.D2, V2.D2; \
	VFMUL V1.D2, V3.D2, V3.D2; \
	VFMUL V0.D2, V4.D2, V4.D2; \
	VFMUL V1.D2, V5.D2, V5.D2; \
	VFADD V3.D2, V2.D2, V2.D2; \
	VFADD V5.D2, V4.D2, V4.D2; \
	VFADDP V4.D2, V2.D2, V2.D2

// func Vec4MultiplyMat4(v Vec4, m Mat4) Vec4
TEXT ·Vec4MultiplyMat4(SB), NOSPLIT, $0-192
	FMOVQ v_0+0(FP), F0
	FMOVQ v_2+16(FP), F1
	DOT_PAIR(m_0+32(FP), m_2+48(FP), m_4+64(FP), m_6+80(FP))
	FMOVQ F2, ret_0+160(FP)
	DOT_PAIR(m_8+96(FP), m_10+112(FP), m_12+128(FP), m_14+144(FP))
	FMOVQ F2, ret_2+176(FP)
	RET
