// Copyright (c) 2015-present Brent Farris. MIT License.
#version 450

// The depth and stencil prepass gives exactly one writer per covered
// sample, including first-writer ties. No attachment stores an owner ID.
layout(early_fragment_tests) in;
layout(location=0) flat in uint owner;
layout(set=0,binding=0,std430) buffer Field {uint words[];};

vec3 load3(uint p) {
    return uintBitsToFloat(uvec3(words[p],words[p+1u],words[p+2u]));
}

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
    vec3 a=load3(t);
    vec3 n=cross(load3(t+4u)-a,load3(t+8u)-a);
    vec3 eye=load3(cfg+4u);
    vec3 ray=load3(cfg+8u)+float(xy.x)*load3(cfg+12u)+float(xy.y)*load3(cfg+16u);
    float depth=dot(n,a-eye)/dot(n,ray);
    uint row=words[cfg+7u]+12u*face;
    vec3 d=eye+depth*ray-load3(row);
    vec2 uv=vec2(dot(d,load3(row+4u)),dot(d,load3(row+8u)));
    if (!(depth>0.) || any(isnan(uv)) || any(isinf(uv))) {
        atomicOr(words[14],4u);
        return;
    }
    uvec2 dims=uvec2(words[row+7u],words[row+11u]);
    uvec2 cell=uvec2(clamp(uv,vec2(0.),vec2(dims-1u)));
    uint dst=words[row+3u]+cell.y*dims.x+cell.x;
    uint key=dst-words[cfg+15u];
    if (key>=words[cfg+19u]) {
        atomicOr(words[14],2u);
        return;
    }
    vec2 delta=uv-vec2(cell)-.5;
    uint pixel=xy.y*size.x+xy.x;
    // Leave 0xffffffff as the clear value. Stable row-major tie break.
    uint score=uint(min(4094.,dot(delta,delta)*8188.));
    atomicMin(words[dst],(score<<20u)|pixel);
    words[words[cfg+3u]+pixel]=key+1u;
}
