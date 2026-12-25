// Copyright (c) 2015-present Brent Farris. MIT License.
// Include after load3 and words[]. See charts.PackGuards. Offsets are
// section-relative, apart from the existing first-hit geometry at words[2].
#ifndef KAIJU_FIRSTHIT_GUARDS
#define KAIJU_FIRSTHIT_GUARDS

vec2 guardProject(vec3 p, uint axis) {
    return axis == 0u ? p.yz : axis == 1u ? p.zx : p.xy;
}

// Two segments can share a pixel only if separated on an axis. Test the
// two edge normals without normalizing. A collapsed edge cannot certify
// separation. Expand for the signed-area products and their cancellation.
bool guardSeparated(vec2 a, vec2 b, vec2 c, vec2 d, float pad) {
    vec2 v = b-a, u = c-a, w = d-a;
    vec2 n = vec2(-v.y,v.x);
    float margin = dot(abs(n),vec2(pad) + 1.e-6*max(abs(u),abs(w)));
    float x = dot(n,u), y = dot(n,w);
    return min(x,y) > margin || max(x,y) < -margin;
}

bool guardOutside(vec2 lo, vec2 hi, vec2 p, vec2 q) {
    return any(lessThan(q,lo)) || any(greaterThan(p,hi));
}

bool guardCutList(uint base, inout uint at, uint count, vec3 a, vec3 b) {
    uint chart = base + words[at++];
    uint key = words[chart];
    vec2 origin = uintBitsToFloat(uvec2(words[chart+1u],words[chart+2u]));
    vec2 scale = uintBitsToFloat(uvec2(words[chart+3u],words[chart+4u]));
    vec2 offset = vec2(key&1023u,(key>>10u)&1023u) + .5;
    precise vec2 p = offset + (guardProject(a,key>>20u)-origin)*scale;
    precise vec2 q = offset + (guardProject(b,key>>20u)-origin)*scale;
    // The CPU guard is 2^-14 texels. The 9.15 encoding adds <= 2^-16
    // per axis. Include one extra FP32 rounding allowance in chart space.
    float pad = .0001220703125 + 2.5e-7*max(max(p.x,p.y),max(q.x,q.y));
    vec2 lo = min(p,q)-pad, hi = max(p,q)+pad;
    for (uint i=0u; i<count; i+=8u) {
        uint size = min(8u,count-i);
        if (count>8u) {
            uvec2 box = uvec2(words[at],words[at+1u]);
            at += 2u;
            vec2 lower = vec2(box.x&65535u,box.x>>16u)*(1./128.);
            vec2 upper = vec2(box.y&65535u,box.y>>16u)*(1./128.);
            if (guardOutside(lo,hi,lower,upper)) {
                at += 3u*size;
                continue;
            }
        }
        for (uint j=0u; j<size; j++) {
            uvec3 bits = uvec3(words[at],words[at+1u],words[at+2u]);
            at += 3u;
            vec2 c = vec2(bits.x&0xffffffu,(bits.x>>24u)|((bits.y&65535u)<<8u))*(1./32768.);
            vec2 d = vec2((bits.y>>16u)|((bits.z&255u)<<16u),bits.z>>8u)*(1./32768.);
            if (guardOutside(lo,hi,min(c,d),max(c,d))) continue;
            if (!guardSeparated(p,q,c,d,pad) && !guardSeparated(c,d,p,q,pad)) return false;
        }
    }
    return true;
}

// Clip to an expanded half-space. Return true only for a certified miss.
bool guardMiss(float x, float y, inout vec2 span) {
    if (x>0. && y>0.) return true;
    if (x>0.) span.x = max(span.x,x/(x-y));
    if (y>0.) span.y = min(span.y,x/(x-y));
    return span.x > span.y + 1.e-6;
}

float guardMax(vec3 a) { return max(a.x,max(a.y,a.z)); }

bool guardPrismClear(uint id, vec3 a, vec3 b) {
    uint at = words[2]+12u*id;
    vec3 p = load3(at), q = load3(at+4u), r = load3(at+8u);
    vec3 lo = min(p,min(q,r)), hi = max(p,max(q,r));
    float scale = guardMax(max(max(abs(lo),abs(hi)),max(abs(a),abs(b))));
    float pad = .00001 + 2.e-6*scale;
    if (any(lessThan(max(a,b),lo-pad)) || any(greaterThan(min(a,b),hi+pad))) return true;
    // Keep the reference's 10 um shell. Bound normal error from a
    // shallow cross product, rejecting ill-conditioned overlap.
    vec3 u = q-p, v = r-p, n = cross(u,v);
    float area = length(n);
    float product = length(u)*length(v);
    if (!(area > 4.e-6*product)) return false;
    pad += 4.e-6*length(hi-lo)*max(1.,product/area);
    n /= area;
    vec2 span = vec2(0.,1.);
    float x = dot(a-p,n), y = dot(b-p,n);
    if (guardMiss(x-pad,y-pad,span)) return true;
    if (guardMiss(-x-pad,-y-pad,span)) return true;
    for (uint j=0u; j<3u; ++j) {
        vec3 normal = normalize(cross(q-p,n));
        if (guardMiss(dot(a-p,normal)-pad,dot(b-p,normal)-pad,span)) return true;
        vec3 old = p;
        p = q;
        q = r;
        r = old;
    }
    return false;
}

// Caller establishes identical original face ID and placement. Always
// self-assign a pixel directly, including pixels inside uncertain regions.
bool canShare(uint base, uint face, vec3 a, vec3 b) {
    if (face >= words[base] || !(dot(a-b,a-b) <= .06249997)) return false;
    uint row = words[base+1u+face];
    if (row==0u) return true;
    uint at = base+row;
    uint header = words[at++];
    uint cuts = header&65535u, prisms = header>>16u;
    if (cuts+prisms>2048u) return false;
    if (cuts!=0u && !guardCutList(base,at,cuts,a,b)) return false;
    for (uint j=0u; j<prisms; j++) {
        uint id = (words[at+j/2u]>>(16u*(j&1u)))&65535u;
        if (!guardPrismClear(id,a,b)) return false;
    }
    return true;
}
#endif
