// Same register allocation for both instruction sets:
//   0..2 D, 3..5 E2 then delta = O-A, 6..8 P = D x E2, 9..11 E1,
//   12 inverse determinant, 13..15 Q = delta x E1.
// The final dot products overwrite delta, D and the reloaded E2.
// Ordered barycentric comparisons reject NaNs from zero determinants.
// AX points at the eight-lane input, BX at the broadcast input.
#define CROSS_Y(a,b,c,d,out) \
    Y_MUL b, a, out \
    Y_MUL d, c, Y12 \
    Y_SUB Y12, out, out

#define DOT_Y(x,y,z,a,b,c) \
    Y_MUL a, x, x \
    Y_MUL b, y, y \
    Y_MUL c, z, z \
    Y_ADD y, x, x \
    Y_ADD z, x, x \
    Y_MUL Y12, x, x

#define DELTA_Y(tri,ray,k,dst) \
    ray(k,dst) \
    tri(k,Y13) \
    Y_SUB Y13, dst, dst

#define TRI_Y(tri,ray,mask) \
    ray(3,Y0) \
    ray(4,Y1) \
    ray(5,Y2) \
    tri(6,Y3) \
    tri(7,Y4) \
    tri(8,Y5) \
    CROSS_Y(Y1,Y5,Y2,Y4,Y6) \
    CROSS_Y(Y2,Y3,Y0,Y5,Y7) \
    CROSS_Y(Y0,Y4,Y1,Y3,Y8) \
    tri(3,Y9) \
    tri(4,Y10) \
    tri(5,Y11) \
    Y_MUL Y9, Y6, Y12 \
    Y_MUL Y10, Y7, Y13 \
    Y_MUL Y11, Y8, Y14 \
    Y_BROADCAST unit<>(SB), Y15 \
    Y_ADD Y13, Y12, Y12 \
    Y_ADD Y14, Y12, Y12 \
    Y_MOVU Y12, Hits_Det(CX) \
    Y_DIV Y12, Y15, Y12 \
    DELTA_Y(tri,ray,0,Y3) \
    DELTA_Y(tri,ray,1,Y4) \
    DELTA_Y(tri,ray,2,Y5) \
    Y_MUL Y11, Y4, Y13 \
    Y_MUL Y10, Y5, Y14 \
    Y_SUB Y14, Y13, Y13 \
    Y_MUL Y9, Y5, Y14 \
    Y_MUL Y11, Y3, Y15 \
    Y_SUB Y15, Y14, Y14 \
    Y_MUL Y10, Y3, Y15 \
    Y_MUL Y9, Y4, Y9 \
    Y_SUB Y9, Y15, Y15 \
    DOT_Y(Y3,Y4,Y5,Y6,Y7,Y8) \
    DOT_Y(Y0,Y1,Y2,Y13,Y14,Y15) \
    tri(6,Y9) \
    tri(7,Y10) \
    tri(8,Y11) \
    DOT_Y(Y9,Y10,Y11,Y13,Y14,Y15) \
    Y_MOVU Y3, Hits_U(CX) \
    Y_MOVU Y0, Hits_V(CX) \
    Y_MOVU Y9, Hits_T(CX) \
    Y_XOR Y1, Y1, Y1 \
    Y_BROADCAST unit<>(SB), Y4 \
    ray(6,Y5) \
    Y_ADD Y3, Y0, Y2 \
    Y_CMP $29, Y1, Y3, Y3 \
    Y_CMP $29, Y1, Y0, Y0 \
    Y_CMP $18, Y4, Y2, Y2 \
    Y_CMP $29, Y1, Y9, Y6 \
    Y_CMP $17, Y5, Y9, Y9 \
    Y_AND Y3, Y0, Y0 \
    Y_AND Y6, Y9, Y9 \
    Y_AND Y2, Y0, Y0 \
    Y_AND Y9, Y0, Y0 \
    Y_MOVMSK Y0, mask

#define UNIT(dst) X_SCALAR unit<>(SB), dst; X_SHUF $0, dst, dst
#define CROSS_X(a,b,c,d,out,tmp) \
    X_MOVA a, out \
    X_MUL b, out \
    X_MOVA c, tmp \
    X_MUL d, tmp \
    X_SUB tmp, out
#define DOT_X(x,y,z,a,b,c) \
    X_MUL a, x \
    X_MUL b, y \
    X_MUL c, z \
    X_ADD y, x \
    X_ADD z, x \
    X_MUL X12, x

#define DELTA_X(tri,ray,k,dst) \
    ray(k,dst) \
    tri(k,X13) \
    X_SUB X13, dst

#define TRI_X(tri,ray,mask) \
    ray(3,X0) \
    ray(4,X1) \
    ray(5,X2) \
    tri(6,X3) \
    tri(7,X4) \
    tri(8,X5) \
    CROSS_X(X1,X5,X2,X4,X6,X12) \
    CROSS_X(X2,X3,X0,X5,X7,X12) \
    CROSS_X(X0,X4,X1,X3,X8,X12) \
    tri(3,X9) \
    tri(4,X10) \
    tri(5,X11) \
    X_MOVA X9, X13 \
    X_MUL X6, X13 \
    X_MOVA X10, X14 \
    X_MUL X7, X14 \
    X_MOVA X11, X15 \
    X_MUL X8, X15 \
    UNIT(X12) \
    X_ADD X14, X13 \
    X_ADD X15, X13 \
    X_MOVU X13, Hits_Det(CX) \
    X_DIV X13, X12 \
    DELTA_X(tri,ray,0,X3) \
    DELTA_X(tri,ray,1,X4) \
    DELTA_X(tri,ray,2,X5) \
    CROSS_X(X4,X11,X5,X10,X13,X14) \
    CROSS_X(X5,X9,X3,X11,X14,X15) \
    CROSS_X(X3,X10,X9,X4,X15,X11) \
    DOT_X(X3,X4,X5,X6,X7,X8) \
    DOT_X(X0,X1,X2,X13,X14,X15) \
    tri(6,X9) \
    tri(7,X10) \
    tri(8,X11) \
    DOT_X(X9,X10,X11,X13,X14,X15) \
    X_MOVU X3, Hits_U(CX) \
    X_MOVU X0, Hits_V(CX) \
    X_MOVU X9, Hits_T(CX) \
    X_XOR X1, X1 \
    X_XOR X2, X2 \
    X_XOR X6, X6 \
    UNIT(X4) \
    ray(6,X5) \
    X_CMP X3, X1, $2 \
    X_CMP X0, X2, $2 \
    X_ADD X3, X0 \
    X_CMP X4, X0, $2 \
    X_CMP X9, X6, $2 \
    X_CMP X5, X9, $1 \
    X_AND X1, X2 \
    X_AND X6, X9 \
    X_AND X2, X0 \
    X_AND X9, X0 \
    X_MOVMSK X0, mask

TEXT ·Triangle4(SB), NOSPLIT, $0-28
    MOVQ tri+0(FP), AX
    MOVQ r+8(FP), BX
    MOVQ h+16(FP), CX
    FOUR_Y(TRI_Y)
fallback:
    FOUR_X(TRI_X,WIDE_X,ONE_X)
    MOVL DX, ret+24(FP)
    RET

TEXT ·Triangle(SB), NOSPLIT, $0-28
    MOVQ tri+0(FP), AX
    MOVQ r+8(FP), BX
    MOVQ h+16(FP), CX
    CMPB ·queryAVX2(SB), $0
    JE fallback
    EIGHT_Y(TRI_Y,WIDE_Y,ONE_Y)
    VZEROUPPER
    MOVL DX, ret+24(FP)
    RET
fallback:
    JMP ·triangleSSE2(SB)

TEXT ·PacketTriangle(SB), NOSPLIT, $0-28
    MOVQ r+0(FP), AX
    MOVQ tri+8(FP), BX
    MOVQ h+16(FP), CX
    CMPB ·queryAVX2(SB), $0
    JE fallback
    EIGHT_Y(TRI_Y,ONE_Y,WIDE_Y)
    VZEROUPPER
    MOVL DX, ret+24(FP)
    RET
fallback:
    JMP ·packetTriangleSSE2(SB)

TEXT ·triangleSSE2(SB), NOSPLIT, $0-28
    MOVQ tri+0(FP), AX
    MOVQ r+8(FP), BX
    MOVQ h+16(FP), CX
    EIGHT_X(TRI_X,WIDE_X,ONE_X)
    MOVL DX, ret+24(FP)
    RET

TEXT ·packetTriangleSSE2(SB), NOSPLIT, $0-28
    MOVQ r+0(FP), AX
    MOVQ tri+8(FP), BX
    MOVQ h+16(FP), CX
    EIGHT_X(TRI_X,ONE_X,WIDE_X)
    MOVL DX, ret+24(FP)
    RET
