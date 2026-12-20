#version 460
#define FRAGMENT_SHADER

#define SAMPLER_COUNT 1

#define LAYOUT_FRAG_COLOR 0
#define LAYOUT_FRAG_TEX_COORDS 1
#define LAYOUT_FRAG_FLAGS 2
#define LAYOUT_FRAG_POS 3
#define LAYOUT_FRAG_NORMAL 4

#include "kaiju.glsl"

void main() {
    vec4 texColor = texture(textures[0], fragTexCoords);
    if (sceneSky.w > 0.0) {
        texColor.rgb = pbrSrgbToLinear(texColor.rgb);
    }
    vec4 unWeightedColor = texColor * fragColor;
#ifndef OIT
    // Sprite render modes (see visual2d/sprite). With neither bit set the
    // standard opaque cutoff also serves as unlit_transparent's prepass.
    const uint spriteOpaque = 1u << 2;
    const uint spriteCutout = 1u << 3;
    if ((fragFlags & spriteOpaque) != 0u) {
        unWeightedColor.a = 1.0;
    } else if ((fragFlags & spriteCutout) != 0u) {
        unWeightedColor.a = step(0.5, unWeightedColor.a);
    }
#endif
    processFinalColor(unWeightedColor);
}
