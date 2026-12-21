#include "textflag.h"
#include "go_asm.h"

// X = 128-bit SSE2, Y = 256-bit AVX2. Keep the exact instruction sequence
// common to float and double. The build tag selects these aliases, lane
// strides and the number of passes needed for four and eight elements.
#ifdef DOUBLE
#define SIZE 8
#define SIGN 63
DATA queryInf<>+0(SB)/8, $0x7ff0000000000000
DATA unit<>+0(SB)/8, $0x3ff0000000000000
#define X_ADD ADDPD
#define X_ANDN ANDNPD
#define X_AND ANDPD
#define X_CMP CMPPD
#define X_DIV DIVPD
#define X_MAX MAXPD
#define X_MIN MINPD
#define X_MOVA MOVAPD
#define X_MOVMSK MOVMSKPD
#define X_SCALAR MOVSD
#define X_MOVU MOVUPD
#define X_MUL MULPD
#define X_OR ORPD
#define X_SHIFT PSLLQ
#define X_SHUF SHUFPD
#define X_SUB SUBPD
#define Y_ADD VADDPD
#define Y_ANDN VANDNPD
#define Y_AND VANDPD
#define Y_BLENDV VBLENDVPD
#define Y_BROADCAST VBROADCASTSD
#define Y_CMP VCMPPD
#define Y_DIV VDIVPD
#define Y_MAX VMAXPD
#define Y_MIN VMINPD
#define Y_MOVMSK VMOVMSKPD
#define Y_MOVU VMOVUPD
#define Y_MUL VMULPD
#define Y_OR VORPD
#define Y_SHIFT VPSLLQ
#define Y_SUB VSUBPD
#define Y_XOR VXORPD
#define X_XOR XORPD
#else
#define SIZE 4
#define SIGN 31
DATA queryInf<>+0(SB)/4, $0x7f800000
DATA unit<>+0(SB)/4, $0x3f800000
#define X_ADD ADDPS
#define X_ANDN ANDNPS
#define X_AND ANDPS
#define X_CMP CMPPS
#define X_DIV DIVPS
#define X_MAX MAXPS
#define X_MIN MINPS
#define X_MOVA MOVAPS
#define X_MOVMSK MOVMSKPS
#define X_SCALAR MOVSS
#define X_MOVU MOVUPS
#define X_MUL MULPS
#define X_OR ORPS
#define X_SHIFT PSLLL
#define X_SHUF SHUFPS
#define X_SUB SUBPS
#define Y_ADD VADDPS
#define Y_ANDN VANDNPS
#define Y_AND VANDPS
#define Y_BLENDV VBLENDVPS
#define Y_BROADCAST VBROADCASTSS
#define Y_CMP VCMPPS
#define Y_DIV VDIVPS
#define Y_MAX VMAXPS
#define Y_MIN VMINPS
#define Y_MOVMSK VMOVMSKPS
#define Y_MOVU VMOVUPS
#define Y_MUL VMULPS
#define Y_OR VORPS
#define Y_SHIFT VPSLLD
#define Y_SUB VSUBPS
#define Y_XOR VXORPS
#define X_XOR XORPS
#endif
GLOBL unit<>(SB), RODATA|NOPTR, $SIZE
GLOBL queryInf<>(SB), RODATA|NOPTR, $SIZE

#define WIDE_Y(k,dst) Y_MOVU (8*SIZE*(k))(AX), dst
#define ONE_Y(k,dst) Y_BROADCAST (SIZE*(k))(BX), dst
#define WIDE_X(k,dst) X_MOVU (8*SIZE*(k))(AX), dst
#define ONE_X(k,dst) X_SCALAR (SIZE*(k))(BX), dst; X_SHUF $0, dst, dst

// Always advance the vector input (AX) and output (CX) together.
// BX holds the broadcast input. DX accumulates the lane mask.
#define MORE(kernel,geometry,ray,step,shift) \
    ADDQ $step, AX \
    ADDQ $step, CX \
    kernel(geometry,ray,SI) \
    SHLL $shift, SI \
    ORL SI, DX

#include "box_amd64.h"
#include "triangle_amd64.h"
