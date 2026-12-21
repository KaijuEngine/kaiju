#include "textflag.h"
#include "go_asm.h"

#ifdef DOUBLE
#define E D2
#define L D
#define ST_PAIR VST1 [V2.D2], (R2)
#define WIDTH 2
#define SIGN 63
#define INF 0x7ff0000000000000
#define ONEBITS 0x3ff0000000000000
#define SIZE 8
DATA lanes<>+0(SB)/8, $1
DATA lanes<>+8(SB)/8, $2
#else
#define E S4
#define L S
#define ST_PAIR VST1 [V2.S2], (R2)
#define WIDTH 4
#define SIGN 31
#define INF 0x7f800000
#define ONEBITS 0x3f800000
#define SIZE 4
DATA lanes<>+0(SB)/8, $0x0000000200000001
DATA lanes<>+8(SB)/8, $0x0000000800000004
#endif
GLOBL lanes<>(SB), RODATA|NOPTR, $16

// R0: vectors, R1: broadcast values, R2: result. Each pass consumes
// four floats or two doubles and advances only R0 and R2.
#define WIDE(k,dst) \
    ADD $(8*SIZE*(k)), R0, R3 \
    VLD1 (R3), [dst.E]
#define ONE(k,dst) \
    ADD $(SIZE*(k)), R1, R3 \
    VLD1R (R3), [dst.E]
#define STORE(src,off) \
    ADD $off, R2, R3 \
    VST1 [src.E], (R3)
#define FIRST \
    MOVD $lanes<>(SB), R3 \
    VLD1 (R3), [V31.E] \
    VEOR V0.B16, V0.B16, V0.B16
#define NEXT \
    ADD $16, R0 \
    ADD $16, R2 \
    VSHL $WIDTH, V31.E, V31.E
#define AGAIN(body) \
    NEXT \
    body \
    VORR V28.B16, V30.B16, V30.B16
#ifdef DOUBLE
#define HALF(body) AGAIN(body)
#define EXTRA(body) AGAIN(body); AGAIN(body)
#else
#define HALF(body)
#define EXTRA(body)
#endif
#define MASK(src,dst) VAND V31.B16, src.B16, dst.B16
// Upper words in double precision masks are always zero.
#define PACK(src) \
    VADDV src.S4, V29 \
    VMOV V29.S[0], R3

// Preserve exact slab endpoints with division. In parallel lanes the
// interval is [0,+Inf] inside the slab and [0,-Inf] outside, including
// when the direction is negative zero.
#define SLAB(box,ray,k) \
    box(k,V4) \
    box(k+3,V5) \
    ray(k,V6) \
    ray(k+3,V7) \
    VFSUB V6.E, V4.E, V4.E \
    VFSUB V6.E, V5.E, V5.E \
    VFDIV V7.E, V4.E, V8.E \
    VFDIV V7.E, V5.E, V9.E \
    VFCMEQ V0.E, V7.E, V7.E \
    VFCMGT V0.E, V4.E, V4.E \
    VFCMGT V5.E, V0.E, V5.E \
    VORR V4.B16, V5.B16, V5.B16 \
    VSHL $SIGN, V5.E, V5.E \
    VORR V1.B16, V5.B16, V5.B16 \
    VFMIN V8.E, V9.E, V10.E \
    VFMAX V8.E, V9.E, V11.E \
    VBIT V7.B16, V0.B16, V10.B16 \
    VBIT V7.B16, V5.B16, V11.B16 \
    VFMAX V10.E, V2.E, V2.E \
    VFMIN V11.E, V3.E, V3.E

#define BOX(box,ray,dst) \
    VEOR V2.B16, V2.B16, V2.B16 \
    ray(6,V3) \
    SLAB(box,ray,0) \
    SLAB(box,ray,1) \
    SLAB(box,ray,2) \
    VST1 [V2.E], (R2) \
    VFCMGE V2.E, V3.E, V2.E \
    MASK(V2,dst)

#define INITBOX \
    FIRST \
    MOVD $INF, R3 \
    VDUP R3, V1.E

// Gather left and right bounds in the low two lanes. The second group
// of three elements is offset by one extra word for the node index.
#define PAIR(k,dst) \
    ADD $(SIZE*((k)+(k)/3)), R0, R3 \
    VLD1R (R3), [dst.E] \
    ADD $(SIZE*8), R3 \
    VLD1 (R3), dst.L[1]

TEXT ·Pair(SB), NOSPLIT, $0-28
    MOVD nodes+0(FP), R0
    MOVD r+8(FP), R1
    MOVD near+16(FP), R2
    INITBOX
    VEOR V2.B16, V2.B16, V2.B16
    ONE(6,V3)
    SLAB(PAIR,ONE,0)
    SLAB(PAIR,ONE,1)
    SLAB(PAIR,ONE,2)
    ST_PAIR
    VFCMGE V2.E, V3.E, V2.E
    MASK(V2,V30)
    PACK(V30)
    AND $3, R3
    MOVW R3, ret+24(FP)
    RET

TEXT ·Box4(SB), NOSPLIT, $0-28
    MOVD b+0(FP), R0
    MOVD r+8(FP), R1
    MOVD near+16(FP), R2
    INITBOX
    BOX(WIDE,ONE,V30)
    HALF(BOX(WIDE,ONE,V28))
    PACK(V30)
    MOVW R3, ret+24(FP)
    RET

TEXT ·Box(SB), NOSPLIT, $0-28
    MOVD b+0(FP), R0
    MOVD r+8(FP), R1
    MOVD near+16(FP), R2
    INITBOX
    BOX(WIDE,ONE,V30)
    AGAIN(BOX(WIDE,ONE,V28))
    EXTRA(BOX(WIDE,ONE,V28))
    PACK(V30)
    MOVW R3, ret+24(FP)
    RET

TEXT ·PacketBox(SB), NOSPLIT, $0-28
    MOVD r+0(FP), R0
    MOVD b+8(FP), R1
    MOVD near+16(FP), R2
    INITBOX
    BOX(ONE,WIDE,V30)
    AGAIN(BOX(ONE,WIDE,V28))
    EXTRA(BOX(ONE,WIDE,V28))
    PACK(V30)
    MOVW R3, ret+24(FP)
    RET

// Möller–Trumbore: P = D x E2, delta = O-A, Q = delta x E1.
// V2..4 D, V5..7 E2, V8..10 P, V11..13 E1, V14..16 delta, V17..19 Q.
// V20..23 carry inverse determinant and (u,v,t). Do not fuse products.
#define CROSS(a,b,c,d,out) \
    VFMUL b.E, a.E, out.E \
    VFMUL d.E, c.E, V24.E \
    VFSUB V24.E, out.E, out.E
#define DOT(x,y,z,a,b,c,out) \
    VFMUL a.E, x.E, out.E \
    VFMUL b.E, y.E, V24.E \
    VFMUL c.E, z.E, V25.E \
    VFADD V24.E, out.E, out.E \
    VFADD V25.E, out.E, out.E
#define DELTA(tri,ray,k,out) \
    ray(k,out) \
    tri(k,V24) \
    VFSUB V24.E, out.E, out.E
#define TRI(tri,ray,dst) \
    ray(3,V2) \
    ray(4,V3) \
    ray(5,V4) \
    tri(6,V5) \
    tri(7,V6) \
    tri(8,V7) \
    CROSS(V3,V7,V4,V6,V8) \
    CROSS(V4,V5,V2,V7,V9) \
    CROSS(V2,V6,V3,V5,V10) \
    tri(3,V11) \
    tri(4,V12) \
    tri(5,V13) \
    DOT(V11,V12,V13,V8,V9,V10,V20) \
    STORE(V20,Hits_Det) \
    VFDIV V20.E, V1.E, V20.E \
    DELTA(tri,ray,0,V14) \
    DELTA(tri,ray,1,V15) \
    DELTA(tri,ray,2,V16) \
    CROSS(V15,V13,V16,V12,V17) \
    CROSS(V16,V11,V14,V13,V18) \
    CROSS(V14,V12,V15,V11,V19) \
    DOT(V14,V15,V16,V8,V9,V10,V21) \
    DOT(V2,V3,V4,V17,V18,V19,V22) \
    DOT(V5,V6,V7,V17,V18,V19,V23) \
    VFMUL V20.E, V21.E, V21.E \
    VFMUL V20.E, V22.E, V22.E \
    VFMUL V20.E, V23.E, V23.E \
    STORE(V21,Hits_U) \
    STORE(V22,Hits_V) \
    STORE(V23,Hits_T) \
    ray(6,V25) \
    VFADD V21.E, V22.E, V24.E \
    VFCMGE V0.E, V21.E, V21.E \
    VFCMGE V0.E, V22.E, V22.E \
    VFCMGE V24.E, V1.E, V24.E \
    VFCMGE V0.E, V23.E, V26.E \
    VFCMGT V23.E, V25.E, V25.E \
    VAND V21.B16, V22.B16, V21.B16 \
    VAND V26.B16, V25.B16, V25.B16 \
    VAND V24.B16, V21.B16, V21.B16 \
    VAND V25.B16, V21.B16, V21.B16 \
    MASK(V21,dst)

#define INITTRI \
    FIRST \
    MOVD $ONEBITS, R3 \
    VDUP R3, V1.E

TEXT ·Triangle4(SB), NOSPLIT, $0-28
    MOVD tri+0(FP), R0
    MOVD r+8(FP), R1
    MOVD h+16(FP), R2
    INITTRI
    TRI(WIDE,ONE,V30)
    HALF(TRI(WIDE,ONE,V28))
    PACK(V30)
    MOVW R3, ret+24(FP)
    RET

TEXT ·Triangle(SB), NOSPLIT, $0-28
    MOVD tri+0(FP), R0
    MOVD r+8(FP), R1
    MOVD h+16(FP), R2
    INITTRI
    TRI(WIDE,ONE,V30)
    AGAIN(TRI(WIDE,ONE,V28))
    EXTRA(TRI(WIDE,ONE,V28))
    PACK(V30)
    MOVW R3, ret+24(FP)
    RET

TEXT ·PacketTriangle(SB), NOSPLIT, $0-28
    MOVD r+0(FP), R0
    MOVD tri+8(FP), R1
    MOVD h+16(FP), R2
    INITTRI
    TRI(ONE,WIDE,V30)
    AGAIN(TRI(ONE,WIDE,V28))
    EXTRA(TRI(ONE,WIDE,V28))
    PACK(V30)
    MOVW R3, ret+24(FP)
    RET
