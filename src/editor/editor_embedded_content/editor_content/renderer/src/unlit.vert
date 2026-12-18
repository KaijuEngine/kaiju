#version 460
#define VERTEX_SHADER

#define LAYOUT_VERT_COLOR 0
#define LAYOUT_VERT_UVS 1
#define LAYOUT_VERT_FLAGS 2

#define LAYOUT_FRAG_COLOR 0
#define LAYOUT_FRAG_TEX_COORDS 1
#define LAYOUT_FRAG_FLAGS 2
#define LAYOUT_FRAG_POS 3
#define LAYOUT_FRAG_NORMAL 4

#include "kaiju.glsl"

#ifdef ORDERED_ALPHA
layout(location = 5) flat out vec4 spriteUVs;
#endif

void main() {
	fragColor = Color * color;
	fragFlags = flags;
	fragNormal = mat3(model) * Normal;
#ifdef ORDERED_ALPHA
	// UV0 already contains the flipped slice. Pass its bounds separately.
	fragTexCoords = UV0;
	spriteUVs = uvs;
#else
	writeTexCoords();
#endif
	writeStandardPosition();
}
