//go:build !purego && !F64

#define FOUR_Y(kernel)
#define EIGHT_Y(kernel,geometry,ray) kernel(geometry,ray,DX)
#define FOUR_X(kernel,geometry,ray) kernel(geometry,ray,DX)
#define EIGHT_X(kernel,geometry,ray) \
    FOUR_X(kernel,geometry,ray) \
    MORE(kernel,geometry,ray,16,4)

#include "query_amd64.h"
