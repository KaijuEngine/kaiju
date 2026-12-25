#include "surface_gi_buffer.glsl"

#ifdef KAIJU_SURFACE_CHART
#define CACHE_WORD(i) surfaceGI.words[i]
#include "surface_cache.glsl"
layout(set=0, binding=13) uniform sampler2D giChartAtlas;

vec3 giCacheLight(vec3 position) {
    if (giChartBounds.x == 0u) return vec3(0.);
    vec2 uv = vec2(dot(giCacheU,vec4(position,1)), dot(giCacheV,vec4(position,1)));
    uvec2 dims = uvec2(giChartBounds.y & 65535u, giChartBounds.y >> 16u);
    uvec2 cell = uvec2(clamp(uv,vec2(0),vec2(dims-1u)));
    uint at = giChartBounds.x + 4u*(cell.y*dims.x+cell.x);
    uvec2 tap = uvec2(surfaceGI.words[at],surfaceGI.words[at+1u]);
    uint h = surfaceGI.words[at+3u];
    if (h >= cachePair) {
        uint leaf = cacheResolve(at+tap.x,h,uv);
        uint light = at + tap.y + 2u*leaf;
        tap = uvec2(surfaceGI.words[light],surfaceGI.words[light+1u]);
    }
    return vec3(unpackHalf2x16(tap.x),unpackHalf2x16(tap.y).x);
}

vec3 giChartIncident(vec2 texel, uvec2 bounds) {
    uvec2 first = uvec2(bounds.x & 65535u, bounds.x >> 16u);
    uvec2 last = uvec2(bounds.y & 65535u, bounds.y >> 16u);
    uvec2 size = uvec2(textureSize(giChartAtlas, 0));
    // A compact chart spans at least two centers per axis. The vertex
    // fallback supplies zero bounds, which must never address a neighbor.
    if (any(lessThanEqual(last, first)) || any(greaterThanEqual(last, size))) return vec3(0);
    vec2 q = clamp(texel, vec2(first) + 0.5, vec2(last) + 0.5);
    return textureLod(giChartAtlas, q / vec2(size), 0.0).rgb;
}
#endif

vec3 giVector(int a) {
    return uintBitsToFloat(uvec3(surfaceGI.words[a], surfaceGI.words[a+1], surfaceGI.words[a+2]));
}

// Each triangle owns its taps, including all three boundaries. Coordinates
// are measured in lattice intervals. Flip the upper half of each rhombus.
vec3 giInterpolate(int base, vec2 p, int n) {
    vec2 q = max(p, vec2(0));
    q *= float(n) / max(1.0, q.x + q.y);
    ivec2 ij = ivec2(q);
    if (ij.x + ij.y >= n) {
        if (ij.x > 0) ij.x--;
        else ij.y--;
    }
    vec2 f = q - vec2(ij);
    int a = base + 3 * (ij.x * (2*n+3-ij.x) / 2 + ij.y);
    int b = a + 3 * (n + 1 - ij.x);
    vec3 u = giVector(b);
    vec3 v = giVector(a + 3);
    if (ij.x + ij.y < n - 1 && f.x + f.y > 1.0)
        return giVector(b+3) * (f.x+f.y-1.0) + u*(1.0-f.y) + v*(1.0-f.x);
    return giVector(a) * max(0.0,1.0-f.x-f.y) + u*f.x + v*f.y;
}

vec3 giIncident(vec3 world, vec3 normal) {
    int dim = int(surfaceGI.words[2]);
    vec3 p = (world - giVector(4)) * giVector(8);
    if (any(lessThan(p,vec3(0))) || any(greaterThanEqual(p,vec3(dim)))) return vec3(0);
    ivec3 c = ivec3(p);
    int cell = 12 + c.x + dim * (c.y + dim * c.z);
    int end = int(surfaceGI.words[cell+1]);
    for (int k = int(surfaceGI.words[cell]); k < end; ++k) {
        int a = int(surfaceGI.words[k]);
        vec3 delta = world - giVector(a);
        vec3 face = giVector(a+4);
        if (dot(face,normal) <= 0.0 || abs(dot(face,delta)) > 0.0002) continue;
        vec2 uv = vec2(dot(delta,giVector(a+8)),dot(delta,giVector(a+12)));
        if (min(uv.x,uv.y) >= -0.00001 && uv.x+uv.y <= 1.00001)
            return giInterpolate(int(surfaceGI.words[a+3]), uv, int(surfaceGI.words[1]));
    }
    return vec3(0);
}
