//go:build amd64 && F64 && !purego

// Copyright (c) 2015-present Brent Farris. MIT License.

#include "textflag.h"

// SSE2. Each row occupies two registers. Load the right matrix once
// into X0:X1 through X6:X7. The scalar coefficients are broadcast from
// the low and high halves of the left row without requiring SSE3.
#define WEIGHTED_ROW(lo, hi) \
	MOVUPD lo, X8; \
	MOVUPD hi, X10; \
	MOVAPD X8, X11; \
	UNPCKLPD X8, X8; \
	UNPCKHPD X11, X11; \
	MOVAPD X8, X9; \
	MULPD X0, X8; \
	MULPD X1, X9; \
	MOVAPD X11, X12; \
	MULPD X2, X11; \
	MULPD X3, X12; \
	ADDPD X11, X8; \
	ADDPD X12, X9; \
	MOVAPD X10, X11; \
	UNPCKLPD X10, X10; \
	UNPCKHPD X11, X11; \
	MOVAPD X10, X12; \
	MULPD X4, X10; \
	MULPD X5, X12; \
	ADDPD X10, X8; \
	ADDPD X12, X9; \
	MOVAPD X11, X12; \
	MULPD X6, X11; \
	MULPD X7, X12; \
	ADDPD X11, X8; \
	ADDPD X12, X9

// func Mat4Multiply(a, b Mat4) Mat4
TEXT ·Mat4Multiply(SB), NOSPLIT, $0-384
	MOVUPD b_0+128(FP), X0
	MOVUPD b_2+144(FP), X1
	MOVUPD b_4+160(FP), X2
	MOVUPD b_6+176(FP), X3
	MOVUPD b_8+192(FP), X4
	MOVUPD b_10+208(FP), X5
	MOVUPD b_12+224(FP), X6
	MOVUPD b_14+240(FP), X7
	WEIGHTED_ROW(a_0+0(FP), a_2+16(FP))
	MOVUPD X8, ret_0+256(FP)
	MOVUPD X9, ret_2+272(FP)
	WEIGHTED_ROW(a_4+32(FP), a_6+48(FP))
	MOVUPD X8, ret_4+288(FP)
	MOVUPD X9, ret_6+304(FP)
	WEIGHTED_ROW(a_8+64(FP), a_10+80(FP))
	MOVUPD X8, ret_8+320(FP)
	MOVUPD X9, ret_10+336(FP)
	WEIGHTED_ROW(a_12+96(FP), a_14+112(FP))
	MOVUPD X8, ret_12+352(FP)
	MOVUPD X9, ret_14+368(FP)
	RET

// func Mat4MultiplyVec4(a Mat4, b Vec4) Vec4
// The output components are dot products with the columns of a.
TEXT ·Mat4MultiplyVec4(SB), NOSPLIT, $0-192
	MOVUPD a_0+0(FP), X0
	MOVUPD a_2+16(FP), X1
	MOVUPD a_4+32(FP), X2
	MOVUPD a_6+48(FP), X3
	MOVUPD a_8+64(FP), X4
	MOVUPD a_10+80(FP), X5
	MOVUPD a_12+96(FP), X6
	MOVUPD a_14+112(FP), X7
	WEIGHTED_ROW(b_0+128(FP), b_2+144(FP))
	MOVUPD X8, ret_0+160(FP)
	MOVUPD X9, ret_2+176(FP)
	RET

// Combine two row dot products into X2. The first sum pairs x with z
// and y with w, as in the FP32 SSE implementation.
#define DOT_PAIR(lo0, hi0, lo1, hi1) \
	MOVUPD lo0, X2; \
	MOVUPD hi0, X3; \
	MOVUPD lo1, X4; \
	MOVUPD hi1, X5; \
	MULPD X0, X2; \
	MULPD X1, X3; \
	MULPD X0, X4; \
	MULPD X1, X5; \
	ADDPD X3, X2; \
	ADDPD X5, X4; \
	MOVAPD X2, X3; \
	UNPCKLPD X4, X2; \
	UNPCKHPD X4, X3; \
	ADDPD X3, X2

// func Vec4MultiplyMat4(v Vec4, m Mat4) Vec4
TEXT ·Vec4MultiplyMat4(SB), NOSPLIT, $0-192
	MOVUPD v_0+0(FP), X0
	MOVUPD v_2+16(FP), X1
	DOT_PAIR(m_0+32(FP), m_2+48(FP), m_4+64(FP), m_6+80(FP))
	MOVUPD X2, ret_0+160(FP)
	DOT_PAIR(m_8+96(FP), m_10+112(FP), m_12+128(FP), m_14+144(FP))
	MOVUPD X2, ret_2+176(FP)
	RET
