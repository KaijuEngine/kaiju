// The first four uvec4 entries address the original RGBA8 texels
// relative to the start of this draw's range. Zero selects the normal
// sampled image. The uploader certifies when one tap is filter-equivalent.
// The choice is constant over a draw, preserving implicit derivatives.
layout(std430, set = 0, binding = 14) readonly buffer MaterialTexels {
    uint words[];
} materialTexels;

bool hasMaterialTexels(uint slot) {
    return materialTexels.words[4u * slot] != 0u;
}

vec4 readMaterialTexel(uint slot, vec2 uv) {
    uint header = 4u * slot;
    uvec2 size = uvec2(materialTexels.words[header + 1u],
                       materialTexels.words[header + 2u]);
    // Clamp the conversion because fract can round to one just below zero.
    vec2 wrapped = fract(uv);
    if (any(isnan(wrapped))) wrapped = vec2(0.0);
    uvec2 pos = min(uvec2(wrapped * vec2(size)), size - 1u);
    uint address = materialTexels.words[header] + pos.y * size.x + pos.x;
    return unpackUnorm4x8(materialTexels.words[address]);
}
