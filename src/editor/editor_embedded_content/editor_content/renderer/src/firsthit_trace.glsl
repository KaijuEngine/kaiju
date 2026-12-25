// Copyright (c) 2015-present Brent Farris. MIT License.
// Both 64-invocation kernels declare the same Field binding before inclusion.
#include "firsthit_material.glsl"

vec3 load3(uint addr) {
    return uintBitsToFloat(uvec3(words[addr],words[addr+1],words[addr+2]));
}

bool overlaps(uint node, vec3 p, vec3 d, float limit) {
    vec3 lo = load3(node) - p, hi = load3(node+4) - p;
    float start = 0.;
    for (int i=0; i<3; i++) {
        if (d[i] == 0.) {
            if (lo[i]>0. || hi[i]<0.) return false;
        } else {
            float a = lo[i]/d[i], b = hi[i]/d[i];
            start = max(start, min(a,b));
            limit = min(limit, max(a,b));
        }
    }
    return start <= limit;
}

const uint miss = 0xffffffffu;
uint traceFirst(vec3 p, vec3 d, float limit, bool anyHit, out vec2 uv, inout uint visits, inout bool valid) {
    uint id = miss, node = 0u;
    uint end = words[1], base = words[0];
    float closest = limit;
    uv = vec2(0.);
    uint n = 0u;
    while (node < end) {
        // Never count a traversal limit as a shadow or clear sky.
        if (++n > words[9]) {
            valid = false;
            break;
        }
        uint row = base + 8u*node;
        if (!overlaps(row,p,d,closest)) {
            node = words[row+3];
            continue;
        }
        node++;
        uint leaf = words[row+7];
        if (leaf == 0u) continue;
        uint face = leaf-1u, offset = words[2] + 12u*face;
        vec3 a = load3(offset), e1 = load3(offset+4)-a, e2 = load3(offset+8)-a;
        vec3 axis = cross(d,e2);
        float det = dot(e1,axis);
        if (det == 0.) continue;
        float inv = 1./det;
        vec3 q = cross(p-a,e1);
        float u = dot(p-a,axis)*inv, v = dot(d,q)*inv;
        if (!(u>=0. && v>=0. && u+v<=1.)) continue;
        float t = dot(e2,q)*inv;
        if (t>=0. && t<limit && (t<closest || (t==closest && face<id))) {
            closest = t;
            id = face;
            uv = vec2(u,v);
            if (anyHit) break;
        }
    }
    visits += n;
    return id;
}

vec3 faceNormal(uint addr) {
    vec3 a = load3(addr);
    return normalize(cross(load3(addr+4)-a,load3(addr+8)-a));
}

#include "firsthit_emitter.glsl"
vec3 bounce(vec3 p, vec3 d, inout uint visits, inout bool valid) {
    vec2 uv;
    uint id = traceFirst(p,d,4e6,false,uv,visits,valid);
    if (id == miss || !valid) return vec3(0.);
    uint addr = words[2]+id*12u;
    vec3 n = faceNormal(addr);
    if (dot(d,n)>=0.) return vec3(0.);
    vec3 rho, emitted;
    donorMaterial(words[3], id, uv, rho, emitted);
    if (words[11]!=0u) emitted = vec3(0.);
    if (all(equal(rho,vec3(0.)))) return emitted;
    vec3 a = load3(addr);
    vec3 hit = a + uv.x*(load3(addr+4)-a) + uv.y*(load3(addr+8)-a);
    vec3 origin = hit + n*uintBitsToFloat(words[addr+3]);
    vec3 sum = vec3(0.);
    for (uint j=0u; j<words[4]; j++) {
        uint l = 16u+j*16u;
        vec3 radiance = load3(l+4);
        if (all(equal(radiance,vec3(0.)))) continue;
        uint kind = words[l+3];
        vec3 incoming = -load3(l+8), shadow = incoming;
        float limit = 4e6, weight = 1.;
        if (kind != 1u) {
            vec3 source = load3(l), delta = source-hit;
            float dist = length(delta), range = uintBitsToFloat(words[l+7]);
            if (dist == 0. || (range>0. && dist>=range)) continue;
            vec3 att = load3(l+12);
            incoming = delta/dist;
            weight = 1./max(.0001,att.x+dist*(att.y+dist*att.z));
            if (range>0.) weight *= 1.-smoothstep(.9,1.,dist/range);
            if (kind == 2u) {
                float outer = uintBitsToFloat(words[l+15]);
                float inner = uintBitsToFloat(words[l+11]);
                weight *= clamp((dot(incoming,shadow)-outer)/max(.0001,inner-outer),0.,1.);
            }
            shadow = source-origin;
            limit = 1.;
        }
        float c = min(1., dot(n,incoming));
        if (c>0. && weight>0.) {
            vec2 ignored;
            if (traceFirst(origin,shadow,limit,true,ignored,visits,valid)==miss) sum += radiance*(weight*c);
            if (!valid) break;
        }
    }
    return emitted + sum*rho*(1./3.14159265);
}

shared vec3 partial[64];
shared uint counts[64];
shared uint failed[64];
