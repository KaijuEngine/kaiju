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
    processFinalColor(unWeightedColor);
}
