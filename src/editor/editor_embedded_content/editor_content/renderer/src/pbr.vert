#version 460
#define VERTEX_SHADER

#define LAYOUT_VERT_COLOR 0
#define LAYOUT_VERT_METALLIC_ROUGHNESS_EMISSIVE_ALBEDO 1
#define LAYOUT_VERT_FLAGS 2
#define LAYOUT_VERT_LIGHT_IDS 3

#define LAYOUT_FRAG_COLOR 0
#define LAYOUT_FRAG_FLAGS 1
#define LAYOUT_FRAG_POS 2
#define LAYOUT_FRAG_TEX_COORDS 3
#define LAYOUT_FRAG_NORMAL 4
#define LAYOUT_FRAG_METALLIC 5
#define LAYOUT_FRAG_ROUGHNESS 6
#define LAYOUT_FRAG_EMISSIVE 7

#include "kaiju.glsl"
#define LAYOUT_BAKED_PROBE 9
#include "baked_probes.glsl"

layout(location = 8) out flat ivec4 fragLightIds;

void main() {
	fragMetallic = meRoEmAo.r;
	fragRoughness = meRoEmAo.g;
	fragEmissive = meRoEmAo.b;
	fragFlags = flags;
	fragTexCoords = UV0;
	fragColor = color * Color;
#ifdef SKINNING
	mat4 world = skinMatrix();
#else
	mat4 world = model;
#endif
	vec4 position = world * vec4(Position, 1.0);
	fragPos = position.xyz;
	gl_Position = projection * view * position;
	fragNormal = normalize(transpose(inverse(mat3(world))) * Normal);
	sampleVertexProbe(fragPos, fragNormal);
	// PBR reconstructs its tangent frame from screen derivatives. Keep
	// lighting in world space and pass only the four instance light IDs.
	fragLightIds = ivec4(lightIds[0], lightIds[1], lightIds[2], lightIds[3]);
}
