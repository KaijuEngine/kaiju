#include "local_light_data.glsl"

// A zero offset selects the contiguous short list. Otherwise the cell
// contains an offset into the per-view array of local record indices.
uvec2 localCell(vec3 position) {
    uint table = localLights.words[1];
    if (table == 0u) return uvec2(0u, localLights.words[0]);
    vec4 eye = view * vec4(position, 1.0);
    vec4 clip = projection * eye;
    vec2 uv = (clip.xy / clip.w) * 0.5 + 0.5;
    float z = cameraPosition.w == 0.0 ? log2(max(-eye.z, 1e-30)) : -eye.z;
    z = z * uintBitsToFloat(localLights.words[5]) + uintBitsToFloat(localLights.words[6]);
    ivec3 size = ivec3(localLights.words[2],localLights.words[3],localLights.words[4]);
    ivec3 cell = clamp(ivec3(uv * vec2(size.xy),z), ivec3(0), size-1);
    uint cursor = table + 2u * uint(cell.x + size.x * (cell.y + size.y * cell.z));
    return uvec2(localLights.words[cursor],localLights.words[cursor+1u]);
}

uint localRecord(uint first, uint i) {
    return 16u + 28u * (first == 0u ? i : localLights.words[first+i]);
}

LightInfo readLocalLight(uint p) {
    vec4 a = localVec4(p), b = localVec4(p+4u), c = localVec4(p+8u);
    vec4 d = localVec4(p+12u), e = localVec4(p+16u), f = localVec4(p+20u);
    return LightInfo(a.xyz,a.w,b.xyz,b.w,c.xyz,c.w,d.xyz,d.w,e.xyz,e.w,
        f.x,f.y,f.z,int(localLights.words[p+23u]),-1,uintBitsToFloat(localLights.words[p+25u]),vec2(0.0));
}

#ifdef SHADOW_SAMPLERS
layout(set = 0,binding = 13) uniform sampler2D localShadowAtlas;

uint localPointFace(vec3 v) {
    vec3 d = abs(v);
    uint axis = d.x >= max(d.y,d.z) ? 0u : (d.y >= d.z ? 1u : 2u);
    return axis*2u + uint(v[axis] < 0.0);
}

float localVisibility(uint face, LightInfo light, vec3 position, float cosine) {
    if (face == 0u) return 1.0;
    // Non-receivers bind a fallback texture. Its size varies by backend.
    // Validate the atlas dimensions before reading even a deferred face.
    if (float(textureSize(localShadowAtlas,0).x) * uintBitsToFloat(localLights.words[face+27u]) != 1.0) return 1.0;
    // A spot cone of 180 degrees or more needs the same six faces as a point.
    if (light.type == 1 || (light.type == 2 && light.outerCutoff <= 0.001))
        face += 28u * localPointFace(position - light.position);
    vec4 info = localVec4(face+24u);
    if (info.y == 0.0) return 0.0;
    vec4 clip = localProjection(face) * vec4(position,1.0);
    if (clip.w <= 0.0) return 1.0;
    vec3 ndc = clip.xyz/clip.w;
    if (ndc.z <= 0.0 || ndc.z > 1.0 || any(greaterThan(abs(ndc.xy),vec2(1.0)))) return 1.0;
    if (info.z != 0.0 && ndc.z >= info.x) {
        vec4 rect = localVec4(face+20u);
        if (all(greaterThanEqual(ndc.xy,rect.xy)) && all(lessThanEqual(ndc.xy,rect.zw))) return 0.0;
    }
    vec4 tile = localVec4(face+16u);
    // Clamp the four taps to this tile even at a cube face boundary.
    vec2 size = tile.xy / info.w;
    vec2 texel = clamp(ndc.xy * size, 1.0-size, size-1.0) + tile.zw/info.w - 0.5;
    ivec2 pixel = ivec2(floor(texel));
    vec2 f = fract(texel);
    float bias = max(0.000015, (1.0-ndc.z) * (0.6 + 2.0*(1.0-cosine)) / size.x);
    float z = ndc.z-bias;
    vec4 depth = vec4(texelFetch(localShadowAtlas,pixel,0).r,
        texelFetch(localShadowAtlas,pixel+ivec2(1,0),0).r,
        texelFetch(localShadowAtlas,pixel+ivec2(0,1),0).r,
        texelFetch(localShadowAtlas,pixel+ivec2(1,1),0).r);
    vec4 lit = step(vec4(z),depth);
    return mix(mix(lit.x,lit.y,f.x),mix(lit.z,lit.w,f.x),f.y);
}
#endif
