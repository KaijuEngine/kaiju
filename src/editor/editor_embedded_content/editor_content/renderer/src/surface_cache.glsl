// Copyright (c) 2015-present Brent Farris. MIT License.
// The same immutable world directory is used from the low-res request
// raster and the native material. All offsets are relative to the directory.
// A leaf belongs to one front-facing placement, primitive and convex region.
// No read follows the camera, and no neighboring cell can supply a missing hit.
vec3 cacheVector(uint i) {
    return uintBitsToFloat(uvec3(CACHE_WORD(i), CACHE_WORD(i+1u), CACHE_WORD(i+2u)));
}

// Each record contains the first test and its negative child's test.
// Both plane loads and dot products are independent. A missing second
// test has two identical outcomes. Handle zero is the unknown sentinel.
const uint cachePair = 0x80000u;
uint cacheResolve(uint table, uint h, vec2 uv) {
    vec3 p = vec3(uv, 1.);
    for (uint depth = 0u; depth < 16u && h >= cachePair; ++depth) {
        uint a = table + (h - cachePair) * 8u;
        float first = dot(cacheVector(a), p);
        float second = dot(cacheVector(a + 4u), p);
        uint w = CACHE_WORD(a + 3u);
        uint x = CACHE_WORD(a + 7u);
        uint bothNegative = (w >> 20u) | ((x >> 20u) << 10u);
        h = first >= 0. ? (w & 0xfffffu) : (second >= 0. ? (x & 0xfffffu) : bothNegative);
    }
    return h < cachePair ? h : 0u;
}
#undef CACHE_WORD
