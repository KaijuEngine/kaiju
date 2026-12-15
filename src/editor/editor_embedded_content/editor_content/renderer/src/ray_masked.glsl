// Instance custom index points to a five-word record. Zero is opaque.
// Coverage is the stock masked material's 0.5 cutout, one bit per texel.
layout(std430, set=0, binding=7) readonly buffer RayMasks { uint words[]; } masks;

vec2 rayUV(uint i) {
    return uintBitsToFloat(uvec2(masks.words[i], masks.words[i+1]));
}

bool rayMaskedHit(uint index, uint primitive, vec2 barycentrics) {
    if (index == 0u) return true;
    if (primitive >= masks.words[index+1]) return false;
    uint i = masks.words[index] + primitive * 6u;
    vec2 uv = rayUV(i) * (1.0 - barycentrics.x - barycentrics.y)
            + rayUV(i+2) * barycentrics.x + rayUV(i+4) * barycentrics.y;
    uvec2 extent = uvec2(masks.words[index+3], masks.words[index+4]);
    uvec2 texel = min(uvec2(fract(uv) * vec2(extent)), extent - 1u);
    uint bit = texel.y * extent.x + texel.x;
    return (masks.words[masks.words[index+2] + (bit >> 5u)] & (1u << (bit & 31u))) != 0u;
}
