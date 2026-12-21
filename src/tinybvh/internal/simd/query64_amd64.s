//go:build !purego && F64

#define DOUBLE
#define FOUR_Y(kernel) \
    CMPB ·queryAVX2(SB), $0 \
    JE fallback \
    kernel(WIDE_Y,ONE_Y,DX) \
    VZEROUPPER \
    MOVL DX, ret+24(FP) \
    RET
#define EIGHT_Y(kernel,geometry,ray) \
    kernel(geometry,ray,DX) \
    MORE(kernel,geometry,ray,32,4)
#define FOUR_X(kernel,geometry,ray) \
    kernel(geometry,ray,DX) \
    MORE(kernel,geometry,ray,16,2)
#define EIGHT_X(kernel,geometry,ray) \
    FOUR_X(kernel,geometry,ray) \
    MORE(kernel,geometry,ray,16,4) \
    MORE(kernel,geometry,ray,16,6)

#include "query_amd64.h"
