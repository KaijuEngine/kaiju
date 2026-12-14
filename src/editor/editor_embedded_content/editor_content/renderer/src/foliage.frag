#version 460

#define FRAGMENT_SHADER
#define HAS_GBUFFER
#define SAMPLER_COUNT 1
#define LAYOUT_FRAG_COLOR 0
#define LAYOUT_FRAG_FLAGS 1
#define LAYOUT_FRAG_POS 2
#define LAYOUT_FRAG_TEX_COORDS 3
#define LAYOUT_FRAG_NORMAL 4
#include "kaiju.glsl"

void main() {
	vec4 leaf = texture(textures[0], fragTexCoords) * vec4(0.2313, 0.407, 0.08, 1.0);
	processGBuffer(normalize(fragNormal));
	processFinalColor(leaf * fragColor);
}
