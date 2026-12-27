// Copyright (c) 2015-present Brent Farris. MIT License.
layout(std430, set=0, binding=2) readonly buffer RVTWriterPrograms {
    uint words[];
} rvtGraph;

vec4 rvtRead4(uint addr) {
    return uintBitsToFloat(uvec4(rvtGraph.words[addr], rvtGraph.words[addr+1], rvtGraph.words[addr+2], rvtGraph.words[addr+3]));
}

vec4 rvtTexel(uint addr, uvec2 size, ivec2 xy, uint flags) {
    uvec2 p = uvec2(xy + ivec2(size)) % size;
    uint i = p.y * size.x + p.x;
    if ((flags & 2u) != 0u) return rvtRead4(addr + i * 4u);
    return unpackUnorm4x8(rvtGraph.words[addr + i]);
}

vec4 rvtMip(uint addr, vec2 uv, uint mip, uint flags) {
    uvec2 size = max(uvec2(1u), uvec2(rvtGraph.words[addr], rvtGraph.words[addr+1]) >> mip);
    uint start = addr + rvtGraph.words[addr+6u+mip];
    vec2 pos = fract(uv) * vec2(size);
    if ((flags & 1u) != 0u) return rvtTexel(start, size, ivec2(pos), flags);
    pos -= 0.5;
    ivec2 q = ivec2(floor(pos));
    vec2 f = fract(pos);
    vec4 a = mix(rvtTexel(start, size, q, flags), rvtTexel(start, size, q+ivec2(1,0), flags), f.x);
    vec4 b = mix(rvtTexel(start, size, q+ivec2(0,1), flags), rvtTexel(start, size, q+ivec2(1,1), flags), f.x);
    return mix(a, b, f.y);
}

vec4 rvtTexture(uint addr, vec2 uv, float lod) {
    if (any(isnan(uv)) || any(isinf(uv)) || isnan(lod)) return vec4(0.0);
    vec2 grid = vec2(rvtGraph.words[addr+4], rvtGraph.words[addr+5]);
    uv = (uv + vec2(0.0, grid.y-1.0)) / grid;
    uint flags = rvtGraph.words[addr+3];
    lod = clamp(lod, 0.0, float(rvtGraph.words[addr+2]-1u));
    if ((flags & 1u) != 0u) return rvtMip(addr, uv, uint(lod+0.5), flags);
    vec4 value = rvtMip(addr, uv, uint(lod), flags);
    if (fract(lod) > 0.0) value = mix(value, rvtMip(addr, uv, uint(lod)+1u, flags), fract(lod));
    return value;
}

vec4 rvtLinear(vec4 raw) {
    vec3 v = max(raw.rgb, vec3(0.0));
    return vec4(mix(pow((v+0.055)/1.055, vec3(2.4)), v/12.92, lessThanEqual(v, vec3(0.04045))), raw.a);
}

float rvtLattice(ivec2 p) {
    uint h = uint(p.x)*1597334677u + uint(p.y)*3812015801u;
    h = (h ^ (h >> 16u)) * 2246822519u;
    return float((h ^ (h >> 13u)) >> 8u) / 16777216.0;
}

float rvtNoise(vec2 p) {
    ivec2 i = ivec2(floor(p));
    vec2 f = smoothstep(vec2(0.0), vec2(1.0), fract(p));
    return mix(mix(rvtLattice(i), rvtLattice(i+ivec2(1,0)), f.x),
               mix(rvtLattice(i+ivec2(0,1)), rvtLattice(i+ivec2(1,1)), f.x), f.y);
}

float rvtAngle(float y, float x) {
    if (x == 0.0) return sign(y) * 1.5707963267948966;
    return atan(y,x);
}

float rvtDot(vec4 a, vec4 b, uint width) {
    return width == 2u ? dot(a.xy, b.xy) : (width == 3u ? dot(a.xyz, b.xyz) : dot(a, b));
}

float rvtUnit(float x, float fallback) {
    return isnan(x) || isinf(x) ? fallback : clamp(x,0.0,1.0);
}

// Opcodes and register indices come from terrainvt.packGPUWriter. Program
// and texture offsets are local to their containing writer and texture.
void kaijuRVTWriter(in uint writer, in vec2 uv, inout vec3 position, inout vec3 normal, inout vec4 color, inout vec4 surface) {
    if (writer == 0u) return;
    vec4 r[32];
    r[0] = vec4(0.0);
    uint count = rvtGraph.words[writer];
    for (uint i = 0u; i < count; ++i) {
        uint at = writer + 8u + 5u * i;
        uint ins = rvtGraph.words[at], op = ins & 255u;
        uint dst = (ins >> 8u) & 31u, width = (ins >> 16u) & 255u;
        if (op == 0u) {
            r[dst] = rvtRead4(at+1u);
            continue;
        }
        uint args = rvtGraph.words[at+1u];
        vec4 a = r[args & 31u], b = r[(args >> 8u) & 31u], c = r[(args >> 16u) & 31u], d = r[(args >> 24u) & 31u];
        vec4 v = vec4(0.0);
        switch (op) {
        case 1u: v.xy = uv; break;
        case 2u: v.xyz = position; break;
        case 3u: v.xyz = normal; break;
        case 4u: v = color; break;
        case 5u: v.y = 1.0; break;
        case 6u: case 7u: case 8u: case 9u: case 10u: v = vec4(a.x,b.x,c.x,d.x); break;
        case 11u: case 12u: v = a; break;
        case 13u: v = a.xxxx; break;
        case 14u: v = a.yyyy; break;
        case 15u: v = a.zzzz; break;
        case 16u: v = a.wwww; break;
        case 17u: v.xyz = normalize(a.xyz); break;
        case 18u: case 19u: v.xyz = normalize(a.xyz*2.0-1.0); break;
        case 20u: v = vec4(pow(1.0-clamp(dot(a.xyz,b.xyz),0.0,1.0),c.x)); break;
        case 21u: v = a - 2.0 * rvtDot(a,b,width) * b; break;
        case 22u: {
            float cosine = rvtDot(a,b,width);
            float k = 1.0-c.x*c.x*(1.0-cosine*cosine);
            if (k >= 0.0) v = c.x*a-(c.x*cosine+sqrt(k))*b;
            break;
        }
        case 23u: case 24u:
            v = rvtTexture(writer+rvtGraph.words[at+2u], c.xy, d.x);
            if ((ins >> 24u) != 0u) v = rvtLinear(v);
            break;
        case 25u: v = rvtLinear(a); break;
        case 26u: v = vec4(dot(a.xyz,vec3(0.2126,0.7152,0.0722))); break;
        case 27u: {
            float cs = cos(b.x), sn = sin(b.x);
            v.xy = mat2(cs,sn,-sn,cs)*(a.xy-0.5)+0.5;
            break;
        }
        case 28u: v.xy = vec2(rvtAngle(a.y-0.5,a.x-0.5)/6.283185307179586+0.5, length(a.xy-0.5)); break;
        case 29u: v = vec4(rvtAngle(a.x,b.x)); break;
        case 30u: v = vec4(clamp(a.x,0.0,1.0)); break;
        case 31u: v = vec4(rvtNoise(a.xy)); break;
        case 32u: v = vec4(fract(0.5*(floor(a.x)+floor(a.y)))*2.0); break;
        case 33u: v = vec4(float(a.x>b.x)); break;
        case 34u: v = vec4(float(a.x<b.x)); break;
        case 35u: v = vec4(float(a.x==b.x)); break;
        case 36u: v = vec4(float(a.x!=0.0 && b.x!=0.0)); break;
        case 37u: v = vec4(float(a.x!=0.0 || b.x!=0.0)); break;
        case 38u: v = vec4(float(a.x==0.0)); break;
        case 39u: v = a.x!=0.0 ? b : c; break;
        case 40u: v.xyz = cross(a.xyz,b.xyz); break;
        case 41u: v = vec4(rvtDot(a,b,width)); break;
        case 42u: v = vec4(sqrt(rvtDot(a,a,width))); break;
        case 43u: {
            float len = sqrt(rvtDot(a,a,width));
            if (len>0.0) v = a/len;
            break;
        }
        case 44u: v = a+b; break;
        case 45u: v = a-b; break;
        case 46u: v = a*b; break;
        case 47u: v = a/b; break;
        case 48u: v = pow(a,b); break;
        case 49u: v = min(a,b); break;
        case 50u: v = max(a,b); break;
        case 51u: v = clamp(a,b,c); break;
        case 52u: v = clamp(a,0.0,1.0); break;
        case 53u: v = 1.0-a; break;
        case 54u: v = abs(a); break;
        case 55u: v = floor(a); break;
        case 56u: v = fract(a); break;
        case 57u: v = sin(a); break;
        case 58u: v = cos(a); break;
        case 59u: v = sqrt(a); break;
        case 60u: v = exp(a); break;
        case 61u: v = log(a); break;
        case 62u: v = mix(a,b,c.x); break;
        case 63u: v = step(a,b); break;
        case 64u: v = smoothstep(a,b,c); break;
        }
        r[dst] = v;
    }
    uint base = rvtGraph.words[writer+1u];
    if (base!=0u) {
        vec3 rgb = r[base].rgb;
        color.rgb = vec3(rvtUnit(rgb.r,color.r), rvtUnit(rgb.g,color.g), rvtUnit(rgb.b,color.b));
    }
    vec3 n = r[rvtGraph.words[writer+2u]].xyz;
    float n2 = dot(n,n);
    if (n2>0.0 && !isinf(n2)) normal = normalize(n);
    uint y = rvtGraph.words[writer+5u];
    if (y!=0u && !isnan(r[y].x) && !isinf(r[y].x)) position.y = r[y].x;
    for (uint j = 0u; j<4u; ++j) {
        uint index = rvtGraph.words[writer + (j<2u ? 3u : 4u) + j];
        if (index!=0u) surface[j] = rvtUnit(r[index].x,surface[j]);
    }
}
