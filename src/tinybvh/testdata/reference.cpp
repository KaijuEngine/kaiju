// Offline fixture generator for TinyBVH 58439efd892f6738f7ffc4e7fcf3cd50ecb9a3b2.
// Build with -std=c++17 -O2 -ffp-contract=off and the upstream include path.
#define TINYBVH_IMPLEMENTATION
#define TINYBVH_NO_SIMD
#define NO_THREADED_BUILDS
#include "tiny_bvh.h"
#include <cstdio>

using namespace tinybvh;
static uint32_t seed = 0x241980u;
static float sample() {
    seed ^= seed << 13;
    seed ^= seed >> 17;
    seed ^= seed << 5;
    return float(int(seed % 2048) - 1024) / 128.0f;
}
static bvhvec3 point() {
    float x = sample(), y = sample(), z = sample();
    return {x, y, z};
}
int main(int argc, char**) {
    constexpr int count = 192;
    bvhvec4 vertices[count * 3];
    for (int i = 0; i < count; ++i) {
        bvhvec3 a = point();
        vertices[3*i] = bvhvec4(a, 0);
        vertices[3*i+1] = bvhvec4(a + point() * 0.25f, 0);
        vertices[3*i+2] = bvhvec4(a + point() * 0.25f, 0);
    }
    BVH bvh;
    const bool instances = argc > 1;
    uint32_t index[count*3];
    for (int i = 0; i < count*3; ++i) index[i] = count*3 - 1 - i;
    BVH top;
    BLASInstance placements[2];
    BVHBase* sources[] = {&bvh};
    if (instances) {
        bvh.Build(vertices, index, count);
        auto& a = placements[0].transform;
        a[0] = 0; a[1] = -1; a[4] = 1; a[5] = 0; a[11] = -2;
        auto& b = placements[1].transform;
        b[0] = -2; b[5] = 0.5f; b[3] = 1; b[11] = 3;
        placements[0].mask = 1;
        placements[1].mask = 2;
        top.Build(placements, 2, sources, 1);
    } else bvh.Build(vertices, count);
    BVH& scene = instances ? top : bvh;
    for (int i = 0; i < 1024; ++i) {
        bvhvec3 o = point(), d = point();
        if (i % 5 == 0) d = bvhvec3(0, 0, 1);
        const float limit = i % 7 ? 20.0f : 0.5f;
        Ray ray(o, d, limit, 1 + i % 3);
        bool blocked = scene.IsOccluded(ray);
        scene.Intersect(ray);
        if (blocked != (ray.hit.t < limit)) return 1;
        if (blocked && instances) std::printf("%d %u %u %.9g %.9g %.9g\n", i, ray.hit.inst, ray.hit.prim, ray.hit.t, ray.hit.u, ray.hit.v);
        else if (blocked) std::printf("%d %u %.9g %.9g %.9g\n", i, ray.hit.prim, ray.hit.t, ray.hit.u, ray.hit.v);
    }
}
