#version 460
#define FRAGMENT_SHADER
#ifdef ORDERED_ALPHA
#define HAS_GBUFFER
#endif

#define SAMPLER_COUNT 1

#define LAYOUT_FRAG_COLOR 0
#define LAYOUT_FRAG_TEX_COORDS 1
#define LAYOUT_FRAG_FLAGS 2
#define LAYOUT_FRAG_POS 3
#define LAYOUT_FRAG_NORMAL 4

#include "kaiju.glsl"

#ifdef ORDERED_ALPHA
layout(location = 5) flat in vec4 spriteUVs;
#endif

void main() {
#ifdef ORDERED_ALPHA
    // Clamp filtering to this region, including reversed and one-pixel spans.
    vec2 center = spriteUVs.xy + 0.5 * spriteUVs.zw;
    center.y = 1.0 - center.y;
    vec2 extent = max(vec2(0.0), 0.5 * (abs(spriteUVs.zw) - 1.0 / vec2(textureSize(textures[0], 0))));
    vec2 uv = center + (fract((fragTexCoords - center) / abs(spriteUVs.zw) + 0.5) - 0.5) * abs(spriteUVs.zw);
    uv = clamp(uv, center - extent, center + extent);
    vec4 unWeightedColor = textureLod(textures[0], uv, 0.0) * fragColor;
    if (unWeightedColor.a < 0.001) discard;
    processGBuffer(normalize(fragNormal));
    outColor = unWeightedColor;
#else
    processFinalColor(texture(textures[0], fragTexCoords) * fragColor);
#endif
}
