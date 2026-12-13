#ifndef KAIJU_DEPTH_OCCLUSION
#define KAIJU_DEPTH_OCCLUSION

layout(std430, set = 0, binding = 2) readonly buffer DepthPyramid { vec2 limits[]; } hiz;

// With positive w, projected edges reach their extrema at the endpoints.
// Never occlude across the near or far plane.
bool depthBoxOccluded(vec3 low, vec3 high, mat4 clipFromWorld, uvec2 size) {
    if (!all(lessThanEqual(low, high)) || any(equal(size, uvec2(0)))) return false;
    vec2 lo = vec2(1.0), hi = vec2(-1.0);
    float nearest = 1.0;
    for (int i = 0; i < 8; ++i) {
        vec3 corner = mix(low, high, notEqual(ivec3(i) & ivec3(1,2,4), ivec3(0)));
        vec4 p = clipFromWorld * vec4(corner, 1.0);
        if (!(p.w > 1e-6 && p.z > 0.0 && p.z < p.w) || isinf(p.w)) return false;
        vec3 q = p.xyz / p.w;
#ifdef KAIJU_STATIC_HIZ
        if (any(isnan(q.xy)) || any(isinf(q.xy))) return false;
#else
        if (!all(lessThanEqual(abs(q.xy), vec2(1.0)))) return false;
#endif
        lo = min(lo, q.xy);
        hi = max(hi, q.xy);
        nearest = min(nearest, q.z);
    }
#ifdef KAIJU_STATIC_HIZ
    // Only the on-screen part of a static box can contribute fragments.
    // Check depth over the entire visible rectangle, including edge pixels.
    lo = max(lo, vec2(-1.0));
    hi = min(hi, vec2(1.0));
    if (any(greaterThan(lo, hi))) return false;
    // A finer level reduces leakage from holes outside thin foliage bounds.
    const uint span = 4u;
#else
    // Virtual clusters retain the same footprint as their CPU verifier.
    const uint span = 2u;
#endif
    // Expand by one pixel to cover raster rounding.
    uvec2 first = uvec2(max(floor((lo * 0.5 + 0.5) * vec2(size)) - 1.0, vec2(0.0)));
    uvec2 last = min(uvec2((hi * 0.5 + 0.5) * vec2(size)) + 1u, size - 1u);
    uint base = 0;
    // Choose the finest level within the per-axis sample budget.
    for (;;) {
        size = (size + 1u) / 2u;
        first /= 2u;
        last /= 2u;
        if (all(lessThanEqual(last - first, uvec2(span - 1u)))) break;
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

bool depthOccluded(vec3 center, float radius, mat4 clipFromWorld, uvec2 size) {
    return radius >= 0.0 && depthBoxOccluded(center-radius, center+radius, clipFromWorld, size);
}
#endif
