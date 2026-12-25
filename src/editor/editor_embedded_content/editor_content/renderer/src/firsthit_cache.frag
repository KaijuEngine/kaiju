// Copyright (c) 2015-present Brent Farris. MIT License.
#version 450
layout(early_fragment_tests) in;
layout(location=0) flat in uint owner;
layout(set=0,binding=0,std430) buffer Field {uint words[];};
#define CACHE_WORD(i) words[i]
#include "surface_cache.glsl"

void main() {
    uint cfg=words[12];
    uvec2 xy=uvec2(gl_FragCoord.xy);
    uvec2 size=uvec2(words[cfg+1u],words[cfg+2u]);
    if (owner==0u || owner>words[words[cfg]] || any(greaterThanEqual(xy,size))) {
        atomicOr(words[14],2u);
        return;
    }
    uint face=owner-1u;
    uint t=words[2]+12u*face;
    vec3 a=cacheVector(t);
    vec3 n=cross(cacheVector(t+4u)-a,cacheVector(t+8u)-a);
    vec3 eye=cacheVector(cfg+4u);
    vec3 ray=cacheVector(cfg+8u)+float(xy.x)*cacheVector(cfg+12u)+float(xy.y)*cacheVector(cfg+16u);
    float depth=dot(n,a-eye)/dot(n,ray);
    if (!(depth>0.) || isinf(depth)) {
        atomicOr(words[14],4u);
        return;
    }
    uint base=words[cfg+3u];
    uint row=base+8u+12u*face;
    vec3 d=eye+depth*ray-cacheVector(row);
    vec2 uv=vec2(dot(d,cacheVector(row+4u)), dot(d,cacheVector(row+8u)));
    uvec2 dims=uvec2(words[row+7u],words[row+11u]);
    uvec2 cell=uvec2(clamp(uv,vec2(0),vec2(dims-1u)));
    uint root=words[row+3u]+cell.y*dims.x+cell.x;
    uint first=words[base+1u]+4u*root;
    uint at=base+first;
    uint key=cacheResolve(at+words[at],words[at+3u],uv)-1u;
    if (key>=words[base+3u]) {
        atomicAdd(words[13],1u);
        return;
    }
    uint epoch=words[cfg+7u];
    uint last=atomicExchange(words[base+words[base+4u]+key],epoch);
    if (last==epoch) return;
    uint slot=atomicAdd(words[6],1u);
    if (slot<words[15]) words[words[5]+slot]=key;
    else atomicOr(words[14],1u);
}
