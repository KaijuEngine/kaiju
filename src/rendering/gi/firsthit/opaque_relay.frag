#version 460
// Copyright (c) 2015-present Brent Farris. MIT License.
// Reuse the original vertex module, sample position and stencil winner.
layout(early_fragment_tests) in;
layout(location=3) in vec3 position;
layout(location=5) flat in uvec2 giChartBounds;
layout(location=6) flat in vec4 giCacheU;
layout(location=7) flat in vec4 giCacheV;
#define KAIJU_INCIDENT_WRITER
#define KAIJU_SURFACE_CHART
#include "surface_gi.glsl"

// Positive RGB9E5, shared exponent chosen before rounding. Round down
// so finite transport cannot gain energy through publication.
uint packIncident(vec3 c) {
    c = clamp(c, vec3(0), vec3(65408));
    float peak = max(c.x,max(c.y,c.z));
    int exponent = max(0, int(floatBitsToUint(peak)>>23) - 111);
    uvec3 q = uvec3(c * uintBitsToFloat(uint(151-exponent)<<23));
    return q.x | (q.y<<9) | (q.z<<18) | (uint(exponent)<<27);
}
void main() {
    uint count = uint(surfaceGI.words.length());
    if (count <= 4u || surfaceGI.words[2]!=0x524c5931u) return;
    uint shape = surfaceGI.words[0];
    uvec2 dims = uvec2(shape&65535u,shape>>16);
    uvec2 pixel = uvec2(gl_FragCoord.xy);
    if (any(greaterThanEqual(pixel,dims)) || count < dims.x*dims.y) return;
    surfaceGI.words[count-dims.x*dims.y+pixel.y*dims.x+pixel.x] = packIncident(giPieceLight(position));
}
