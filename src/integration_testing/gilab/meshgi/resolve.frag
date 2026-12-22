#version 450

layout(binding=1) uniform sampler2D dataMaps[2];
layout(location=0) in vec3 world;
layout(location=1) in vec3 albedo;
layout(location=2) flat in uint instance;
layout(location=3) flat in vec4 lightSpacing;
layout(location=4) flat in vec4 intensityMode;
layout(location=5) flat in vec3 eye;
layout(location=6) flat in float coarseSpacing;
layout(location=0) out vec4 outColor;
layout(location=1) out vec4 outPosition;
layout(location=2) out vec4 outNormal;

int major(vec3 n) {
    vec3 a = abs(n);
    return a.x >= max(a.y, a.z) ? 0 : (a.y >= a.z ? 1 : 2);
}

// Static point light fixture. The six depth faces are packed side by side.
// Use the same visibility, direct term and exposure for both measured paths.
float shadow(vec3 delta, float bias) {
    int axis = major(delta);
    int face = axis*2 + (delta[axis] < 0.0 ? 1 : 0);
    float z = abs(delta[axis]);
    int side = textureSize(dataMaps[1], 0).y;
    vec2 uv = vec2(delta[(axis+1)%3], delta[(axis+2)%3])/max(z, 1e-6);
    vec2 p = (uv*0.5+0.5)*float(side)-0.5;
    float sum = 0.0;
    for (int i=0; i<4; ++i) {
        ivec2 corner = ivec2(i & 1, i >> 1);
        ivec2 tap = clamp(ivec2(floor(p))+corner, ivec2(0), ivec2(side-1));
        tap.x += face*side;
        vec2 bytes = texelFetch(dataMaps[1], tap, 0).rg;
        float depth = dot(bytes, vec2(255.0, 65280.0)) / 1024.0;
        vec2 weight = mix(1.0-fract(p), fract(p), vec2(corner));
        sum += weight.x*weight.y*step(z-bias, depth);
    }
    return sum;
}

// The CPU packs all occupied samples into an open-addressed RGBA8 table.
// Always compare the complete cell, instance and oriented side after hashing.
vec4 lookup(ivec3 cell, uint tag, vec3 p, vec3 n, float weight) {
    if (tag > 65535u || any(lessThan(cell, ivec3(-32768))) ||
        any(greaterThan(cell, ivec3(32767)))) return vec4(0.0);
    uvec3 c = uvec3(cell) & 65535u;
    uint h = (c.x*73856093u) ^ (c.y*19349663u) ^ (c.z*83492791u) ^ (tag*2654435761u);
    uint mask = uint(textureSize(dataMaps[0], 0).y)*128u-1u;
    for (uint i=0u; i<32u; ++i) {
        uint slot = (h+i)&mask;
        ivec2 at = ivec2((slot&127u)*4u, slot>>7u);
        uvec4 hi = uvec4(round(texelFetch(dataMaps[0], at+ivec2(1,0), 0)*255.0));
        uint key = hi.z + 256u*hi.w;
        if (key == 0u) break;
        if (key != tag || c.z != hi.x+256u*hi.y) continue;
        uvec4 lo = uvec4(round(texelFetch(dataMaps[0], at, 0)*255.0));
        if (c.x != lo.x+256u*lo.y || c.y != lo.z+256u*lo.w) continue;
        vec4 offset = texelFetch(dataMaps[0], at+ivec2(2,0), 0);
        vec4 radiance = texelFetch(dataMaps[0], at+ivec2(3,0), 0);
        vec2 e = vec2(offset.a, radiance.a)*2.0-1.0;
        vec3 normal = vec3(e, 1.0-abs(e.x)-abs(e.y));
        normal.xy -= sign(normal.xy)*max(0.0, -normal.z);
        normal = normalize(normal);
        vec3 d = vec3(cell)+offset.xyz-p;
        if (dot(n,normal)<=0.85 || abs(dot(d,normal))>=0.25) break;
        return vec4(radiance.rgb*radiance.rgb*(4.0*weight), weight);
    }
    return vec4(0.0);
}

// As in meshgi.Lookup, round the normal axis and interpolate on the other
// two. Position uses the same half-cell shift as the packed samples.
vec4 layer(int axis, uint tag, vec3 n, float spacing) {
    vec3 p = world/spacing;
    p[axis] += 0.5;
    int u = (axis+1)%3, v = (axis+2)%3;
    ivec3 base = ivec3(floor(p-0.5));
    base[axis] = int(floor(p[axis]));
    vec2 f = fract(vec2(p[u],p[v])-0.5);
    vec4 sum = vec4(0.0);
    for (int i=0; i<4; ++i) {
        ivec3 cell = base;
        cell[u] += i&1;
        cell[v] += i>>1;
        vec2 w = mix(1.0-f, f, vec2(i&1, i>>1));
        sum += lookup(cell, tag, p, n, w.x*w.y);
    }
    return sum;
}

void main() {
    vec3 n = normalize(cross(dFdx(world), dFdy(world)));
    if (dot(n, eye-world) < 0.0) n = -n;
    vec3 L = lightSpacing.xyz-world;
    float d2 = max(dot(L,L), 0.01);
    float cosine = max(0.0, dot(n,L)*inversesqrt(d2));
    float lit = cosine > 0.0 ? shadow(-L, 0.002+0.004*sqrt(d2)/max(0.12, cosine)) : 0.0;
    vec3 rgb = intensityMode.w >= 2.0 ? vec3(0) :
        albedo*intensityMode.xyz*(cosine*lit/(3.14159265*d2));
    if (intensityMode.w > 0.0 && (coarseSpacing <= 0.0 || instance < 4096u)) {
        int axis = major(n);
        uint tag = instance*8u+uint(axis)*2u+(n[axis]<0.0 ? 2u : 1u);
        vec4 sum = layer(axis, tag, n, lightSpacing.w);
        // A valid but unlit fine cell must remain dark.
        if (sum.w == 0.0 && coarseSpacing > 0.0) {
            sum = layer(axis, tag | 32768u, n, coarseSpacing);
        }
        // The solver has already applied diffuse albedo to each sample.
        rgb += sum.rgb/max(sum.w, 1e-7);
    }
    // A fixed display transform, independent of lighting mode.
    rgb *= 2.0;
    outColor = vec4(pow(rgb/(1.0+rgb), vec3(1.0/2.2)), 1.0);
    outPosition = vec4(world, uintBitsToFloat(0x40000000u));
    outNormal = vec4(n, 0.0);
}
