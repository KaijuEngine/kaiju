#version 460

layout(location=0) in vec3 position;
layout(location=5) in ivec4 JointIds;
layout(location=6) in vec4 JointWeights;
layout(location=8) in mat4 previousVP;
layout(set=0,binding=4) readonly buffer SkinnedSSBO {
	uvec4 skinData[];
};
layout(push_constant) uniform Camera {
	mat4 view;
	mat4 projection;
};
layout(location=0) out vec4 currentClip;
layout(location=1) out vec4 previousClip;

#include "skin_matrix.glsl"

void main() {
	// Both palettes already transform mesh vertices into world space.
	uvec4 palettes = skinData[gl_InstanceIndex];
	vec4 local = vec4(position, 1.0);
	vec4 world = skinMatrix(palettes.xy) * local;
	gl_Position = projection * view * world;
	currentClip = gl_Position;
	// Newly visible instances carry a zero previousVP, just like rigid draws.
	previousClip = previousVP * (skinMatrix(palettes.zw) * local);
}
