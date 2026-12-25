// Include after traceFirst and faceNormal in firsthit.comp. The CDF is
// measured in integer tickets, with an exclusive end for every emitter.
uint emissionMix(uint x) {
    x ^= x >> 16;
    x *= 0x7feb352du;
    x ^= x >> 15;
    x *= 0x846ca68bu;
    return x ^ (x >> 16);
}

// Rank by bit reversal even for non-power-of-two sample counts.
uint emissionRank(uint i, uint count) {
    uint rank = 0u;
    while (count > 1u) {
        uint even = (count+1u)/2u;
        if ((i & 1u) != 0u) {
            rank += even;
            count /= 2u;
        } else {
            count = even;
        }
        i /= 2u;
    }
    return rank;
}

// Alternate complementary jitter in adjacent equal-area strata. Each
// stratum keeps its full support across different launch seeds.
float emissionStratum(uint i, uint count, uint scramble) {
    float jitter = (float(scramble >> 9) + 0.5) / 8388608.0;
    return (float(i) + (((i & 1u) == 0u) ? jitter : 1.0-jitter)) / float(count);
}

vec3 sampleEmission(vec3 receiver, vec3 normal, uint seed, inout uint visits, inout bool valid) {
    uint base = words[11];
    if (base == 0u || !valid) return vec3(0.);
    uint samples = words[base], count = words[base+1u];
    const uint tickets = 8388608u;
    uint shift = emissionMix(seed) & (tickets-1u);
    vec3 sum = vec3(0.);
    for (uint i=0u; i<samples; ++i) {
        uint ticket = (i*tickets+shift)/samples;
        uint left = 0u, right = count;
        while (left < right) {
            uint mid = (left+right)/2u;
            if (ticket < words[base+2u+3u*mid]) right = mid;
            else left = mid+1u;
        }
        uint at = base+2u+3u*left;
        uint face = words[at+1u], addr = words[2]+12u*face;
        // Count the selected strata in this CDF interval. Use their local
        // indices to cover both barycentric dimensions of this triangle.
        uint lo = left == 0u ? 0u : words[at-3u];
        uint offset = tickets-1u-shift;
        uint first = (lo*samples+offset)/tickets;
        uint n = (words[at]*samples+offset)/tickets - first;
        uint j = i-first;
        uint scramble = emissionMix(seed ^ (face+1u)*0x9e3779b9u);
        float r = sqrt(emissionStratum(j, n, scramble));
        float v = emissionStratum(emissionRank(j,n), n, emissionMix(scramble));
        vec2 uv = vec2(r*(1.-v), r*v);
        vec3 a = load3(addr);
        vec3 point = a + uv.x*(load3(addr+4u)-a) + uv.y*(load3(addr+8u)-a);
        vec3 delta = point-receiver;
        float d2 = dot(delta,delta);
        if (d2 <= 0.) continue;
        vec3 dir = delta * inversesqrt(d2);
        float ci = min(1.,dot(normal,dir));
        float co = min(1.,-dot(faceNormal(addr),dir));
        if (ci <= 0. || co <= 0.) continue;
        // The endpoint itself must be the closest hit. Include t=1 despite
        // intersection roundoff. Geometry behind it cannot hide the source.
        vec2 ignored;
        uint hit = traceFirst(receiver, delta, 2., false, ignored, visits, valid);
        if (!valid) return vec3(0.);
        if (hit != face) continue;
        vec3 rho, emitted;
        donorMaterial(words[3], face, uv, rho, emitted);
        float areaOverProbability = uintBitsToFloat(words[at+2u]);
        sum += emitted * (areaOverProbability*ci*co / d2);
    }
    return sum * (1. / (3.14159265 * float(samples)));
}
