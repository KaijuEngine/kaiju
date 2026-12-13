#ifndef KAIJU_DEPTH_OCCLUSION
#define KAIJU_DEPTH_OCCLUSION

layout(std430, set = 0, binding = 2) readonly buffer DepthPyramid { vec2 limits[]; } hiz;

// The projected cube encloses the sphere. Only reject fully in-frustum
// bounds, and expand the rectangle by one pixel to cover raster rounding.
bool depthOccluded(vec3 center, float radius, mat4 clipFromWorld, uvec2 size) {
    if (!(radius >= 0.0) || any(equal(size, uvec2(0)))) return false;
    vec2 lo = vec2(1.0), hi = vec2(-1.0);
    float nearest = 1.0;
    for (int i = 0; i < 8; ++i) {
        vec3 corner = vec3((i & 1) == 0 ? -radius : radius,
                           (i & 2) == 0 ? -radius : radius,
                           (i & 4) == 0 ? -radius : radius);
        vec4 p = clipFromWorld * vec4(center + corner, 1.0);
        if (!(p.w > 1e-6 && p.z > 0.0 && p.z < p.w) || isinf(p.w)) return false;
        vec3 q = p.xyz / p.w;
        if (!all(lessThanEqual(abs(q.xy), vec2(1.0)))) return false;
        lo = min(lo, q.xy);
        hi = max(hi, q.xy);
        nearest = min(nearest, q.z);
    }
    uvec2 first = uvec2(max(floor((lo * 0.5 + 0.5) * vec2(size)) - 1.0, vec2(0.0)));
    uvec2 last = min(uvec2((hi * 0.5 + 0.5) * vec2(size)) + 1u, size - 1u);
    uint base = 0;
    // Choose a level where at most 2 x 2 cells cover the entire rectangle.
    for (;;) {
        size = (size + 1u) / 2u;
        first /= 2u;
        last /= 2u;
        if (all(lessThanEqual(last - first, uvec2(1)))) break;
        base += size.x * size.y;
    }
    for (uint y = first.y; y <= last.y; ++y) {
        for (uint x = first.x; x <= last.x; ++x) {
            vec2 d = hiz.limits[base + y * size.x + x];
            // Forward Z, clear=1. Reject only behind the farthest covered
            // depth. The bias exceeds two 16-bit depth quantization steps.
            if (!(0.0 <= d.x && d.x <= d.y && nearest > d.y + 0.00005)) return false;
        }
    }
    return true;
}
#endif
