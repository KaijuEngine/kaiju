// AX always points at the eight-lane input, BX at the scalar input.
// The per-coordinate offsets are in floats. Divide directly to retain
// closed slab endpoints, even for directions whose reciprocal overflows.
// Parallel lanes replace [near,far] with [0,+Inf] if the origin is inside
// the slab (including its boundary), [0,-Inf] otherwise.
#define SLAB_Y(box,ray,k) \
    box(k,Y4) \
    box(k+3,Y5) \
    ray(k,Y6) \
    ray(k+3,Y7) \
    CLIP_Y

#define CLIP_Y \
    Y_SUB Y6, Y4, Y4 \
    Y_SUB Y6, Y5, Y5 \
    Y_DIV Y7, Y4, Y8 \
    Y_DIV Y7, Y5, Y9 \
    Y_CMP $0, Y0, Y7, Y7 \
    Y_CMP $30, Y0, Y4, Y4 \
    Y_CMP $17, Y0, Y5, Y5 \
    Y_OR Y4, Y5, Y5 \
    Y_SHIFT $SIGN, Y5, Y5 \
    Y_OR Y1, Y5, Y5 \
    Y_MIN Y8, Y9, Y10 \
    Y_MAX Y8, Y9, Y11 \
    Y_ANDN Y10, Y7, Y10 \
    Y_BLENDV Y7, Y5, Y11, Y11 \
    Y_MAX Y10, Y2, Y2 \
    Y_MIN Y11, Y3, Y3

#define BOX_Y(box,ray,mask) \
    Y_XOR Y0, Y0, Y0 \
    Y_BROADCAST queryInf<>(SB), Y1 \
    Y_XOR Y2, Y2, Y2 \
    ray(6,Y3) \
    SLAB_Y(box,ray,0) \
    SLAB_Y(box,ray,1) \
    SLAB_Y(box,ray,2) \
    Y_MOVU Y2, (CX) \
    Y_CMP $18, Y3, Y2, Y2 \
    Y_MOVMSK Y2, mask

#define SLAB_X(box,ray,k) \
    box(k,X4) \
    box(k+3,X5) \
    ray(k,X6) \
    ray(k+3,X7) \
    X_SUB X6, X4 \
    X_SUB X6, X5 \
    X_MOVA X4, X8 \
    X_MOVA X5, X9 \
    X_DIV X7, X8 \
    X_DIV X7, X9 \
    X_CMP X0, X7, $0 \
    X_XOR X6, X6 \
    X_CMP X4, X6, $1 \
    X_CMP X0, X5, $1 \
    X_OR X6, X5 \
    X_SHIFT $SIGN, X5 \
    X_OR X1, X5 \
    X_MOVA X8, X10 \
    X_MIN X9, X10 \
    X_MAX X9, X8 \
    X_MOVA X7, X11 \
    X_ANDN X10, X11 \
    X_AND X7, X5 \
    X_ANDN X8, X7 \
    X_OR X5, X7 \
    X_MAX X11, X2 \
    X_MIN X7, X3

#define BOX_X(box,ray,mask) \
    X_XOR X2, X2 \
    ray(6,X3) \
    SLAB_X(box,ray,0) \
    SLAB_X(box,ray,1) \
    SLAB_X(box,ray,2) \
    X_MOVU X2, (CX) \
    X_CMP X3, X2, $2 \
    X_MOVMSK X2, mask

TEXT ·Box4(SB), NOSPLIT, $0-28
    MOVQ b+0(FP), AX
    MOVQ r+8(FP), BX
    MOVQ near+16(FP), CX
    FOUR_Y(BOX_Y)
fallback:
    X_XOR X0, X0
    X_SCALAR queryInf<>(SB), X1
    X_SHUF $0, X1, X1
    FOUR_X(BOX_X,WIDE_X,ONE_X)
    MOVL DX, ret+24(FP)
    RET

TEXT ·Box(SB), NOSPLIT, $0-28
    MOVQ b+0(FP), AX
    MOVQ r+8(FP), BX
    MOVQ near+16(FP), CX
    CMPB ·queryAVX2(SB), $0
    JE fallback
    EIGHT_Y(BOX_Y,WIDE_Y,ONE_Y)
    VZEROUPPER
    MOVL DX, ret+24(FP)
    RET
fallback:
    JMP ·boxSSE2(SB)

TEXT ·PacketBox(SB), NOSPLIT, $0-28
    MOVQ r+0(FP), AX
    MOVQ b+8(FP), BX
    MOVQ near+16(FP), CX
    CMPB ·queryAVX2(SB), $0
    JE fallback
    EIGHT_Y(BOX_Y,ONE_Y,WIDE_Y)
    VZEROUPPER
    MOVL DX, ret+24(FP)
    RET
fallback:
    JMP ·packetBoxSSE2(SB)

TEXT ·boxSSE2(SB), NOSPLIT, $0-28
    MOVQ b+0(FP), AX
    MOVQ r+8(FP), BX
    MOVQ near+16(FP), CX
    X_XOR X0, X0
    X_SCALAR queryInf<>(SB), X1
    X_SHUF $0, X1, X1
    EIGHT_X(BOX_X,WIDE_X,ONE_X)
    MOVL DX, ret+24(FP)
    RET

TEXT ·packetBoxSSE2(SB), NOSPLIT, $0-28
    MOVQ r+0(FP), AX
    MOVQ b+8(FP), BX
    MOVQ near+16(FP), CX
    X_XOR X0, X0
    X_SCALAR queryInf<>(SB), X1
    X_SHUF $0, X1, X1
    EIGHT_X(BOX_X,ONE_X,WIDE_X)
    MOVL DX, ret+24(FP)
    RET

// A binary pair already stores xyz in consecutive order. AVX2 tests
// one node per 128-bit half. Collapse xyz into the low element of each
// half, ignoring the fourth (metadata) element entirely. In F64 only
// xy fits, so reduce xy before clipping against z in a second pass.
#define TWO_NODES(off) \
    VMOVUPS ((off)*SIZE)(AX), X4 \
    VMOVUPS ((off+4)*SIZE)(AX), X5 \
    VINSERTF128 $1, ((off+8)*SIZE)(AX), Y4, Y4 \
    VINSERTF128 $1, ((off+12)*SIZE)(AX), Y5, Y5 \
    VBROADCASTF128 ((off)*SIZE)(BX), Y6 \
    VBROADCASTF128 ((off+3)*SIZE)(BX), Y7 \
    CLIP_Y

#ifdef DOUBLE
#define PAIR_X(k,dst) \
    MOVSD (SIZE*((k)+(k)/3))(AX), dst \
    MOVHPD (SIZE*((k)+(k)/3+8))(AX), dst
#define REDUCE_XYZ \
    VPERMILPD $5, Y2, Y12 \
    VPERMILPD $5, Y3, Y13 \
    VMAXPD Y12, Y2, Y2 \
    VMINPD Y13, Y3, Y3 \
    TWO_NODES(2)
#define UNPACK VUNPCKLPD
#define STORE_X MOVUPD
#define STORE_Y VMOVUPD
#else
#define PAIR_X(k,dst) \
    MOVSS (SIZE*((k)+(k)/3))(AX), dst \
    MOVSS (SIZE*((k)+(k)/3+8))(AX), X12 \
    UNPCKLPS X12, dst
#define REDUCE_XYZ \
    VPERMILPS $0x55, Y2, Y12 \
    VPERMILPS $0x55, Y3, Y13 \
    VPERMILPS $0xaa, Y2, Y14 \
    VPERMILPS $0xaa, Y3, Y15 \
    VMAXPS Y12, Y2, Y2 \
    VMINPS Y13, Y3, Y3 \
    VMAXPS Y14, Y2, Y2 \
    VMINPS Y15, Y3, Y3
#define UNPACK VUNPCKLPS
#define STORE_X MOVQ
#define STORE_Y VMOVQ
#endif

TEXT ·Pair(SB), NOSPLIT, $0-28
    MOVQ nodes+0(FP), AX
    MOVQ r+8(FP), BX
    MOVQ near+16(FP), CX
    CMPB ·queryAVX2(SB), $0
    JE fallback
    Y_XOR Y0, Y0, Y0
    Y_BROADCAST queryInf<>(SB), Y1
    Y_XOR Y2, Y2, Y2
    ONE_Y(6,Y3)
    TWO_NODES(0)
    REDUCE_XYZ
    VEXTRACTF128 $1, Y2, X4
    VEXTRACTF128 $1, Y3, X5
    UNPACK X4, X2, X2
    UNPACK X5, X3, X3
    STORE_Y X2, (CX)
    Y_CMP $18, X3, X2, X2
    Y_MOVMSK X2, AX
    VZEROUPPER
    ANDL $3, AX
    MOVL AX, ret+24(FP)
    RET
fallback:
    X_XOR X0, X0
    X_SCALAR queryInf<>(SB), X1
    X_SHUF $0, X1, X1
    X_XOR X2, X2
    ONE_X(6,X3)
    SLAB_X(PAIR_X,ONE_X,0)
    SLAB_X(PAIR_X,ONE_X,1)
    SLAB_X(PAIR_X,ONE_X,2)
    STORE_X X2, (CX)
    X_CMP X3, X2, $2
    X_MOVMSK X2, AX
    ANDL $3, AX
    MOVL AX, ret+24(FP)
    RET
