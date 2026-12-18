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
	fragFlags = flags;
	fragNormal = mat3(model) * Normal;
#ifdef ORDERED_ALPHA
	// Ordered sprite instances use the unlit color slot for tile counts.
	fragColor = Color;
	vec2 center = uvs.xy + 0.5 * uvs.zw;
	center.y = 1.0 - center.y;
	fragTexCoords = center + (UV0 - center) * color.xy;
	// Sliced panels carry one filtering rectangle per patch. Ordinary
	// sprites use the instance rectangle for the whole mesh.
	spriteUVs = Tangent.z != 0.0 && Tangent.w != 0.0 ? Tangent : uvs;
#else
	fragColor = Color * color;
	writeTexCoords();
#endif
	writeStandardPosition();
}
