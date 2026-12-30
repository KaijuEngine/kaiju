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

bool localAtlasBound(uint face) {
    // Non-receivers bind a fallback texture. Its size varies by backend.
    // Validate the atlas dimensions before reading even a deferred face.
    return float(textureSize(localShadowAtlas,0).x) * uintBitsToFloat(localLights.words[face+27u]) == 1.0;
}

float localVisibility(uint face, LightInfo light, vec3 position, vec3 plane) {
    // A spot cone of 180 degrees or more needs the same six faces as a point.
    if (light.type == 1 || (light.type == 2 && light.outerCutoff <= 0.001))
        face += 28u * localPointFace(position - light.position);
    vec4 info = localVec4(face+24u);
    if (info.y == 0.0) return 0.0;
    mat4 projection = localProjection(face);
    vec4 clip = projection * vec4(position,1.0);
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
    vec2 center = ndc.xy * size;
    vec2 clamped = clamp(center, 1.0-size, size-1.0);
    vec2 texel = clamped + tile.zw/info.w - 0.5;
    ivec2 pixel = ivec2(floor(texel));
    vec2 f = fract(texel);
    // Perspective depth is A + B/w. On the receiver, 1/w is affine in
    // NDC with slope dot(plane, axis)/(|axis|^2 * planeDistance).
    // Recover B from (z-A)*w to avoid subtracting world translations.
    mat3 axes = transpose(mat3(projection));
    vec3 forward = vec3(projection[0].w, projection[1].w, projection[2].w);
    float b = (ndc.z-dot(axes[2],forward))*clip.w;
    float h = dot(plane, position-light.position);
    float denom = max(abs(h), max(1e-20, clip.w*length(plane)/64.0));
    vec2 dz = vec2(dot(plane,axes[0]),dot(plane,axes[1])) *
        (b*sign(h)/denom) / (size * vec2(dot(axes[0],axes[0]),dot(axes[1],axes[1])));
    // Compare each PCF tap at its own texel center. Leave one D16 step
    // for rounding rather than moving the entire shadow off its caster.
    float z = ndc.z + dot(clamped-center-f,dz) - 1.0/65535.0;
    vec4 reference = z + vec4(0.0,dz.x,dz.y,dz.x+dz.y);
    vec4 depth = vec4(texelFetch(localShadowAtlas,pixel,0).r,
        texelFetch(localShadowAtlas,pixel+ivec2(1,0),0).r,
        texelFetch(localShadowAtlas,pixel+ivec2(0,1),0).r,
        texelFetch(localShadowAtlas,pixel+ivec2(1,1),0).r);
    // A tap extrapolated beyond the far plane must still pass clear depth.
    vec4 lit = step(min(reference,vec4(1.0)),depth);
    return mix(mix(lit.x,lit.y,f.x),mix(lit.z,lit.w,f.x),f.y);
}
#endif
