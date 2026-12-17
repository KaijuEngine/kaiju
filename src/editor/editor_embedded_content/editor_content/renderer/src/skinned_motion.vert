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

mat4 worldMatrix(uint offset, uint count) {
	// Deformation without skinning carries just the instance model.
	if (count == 0xffffffffu) return skinJoint(uvec2(offset, 1u), 0);
	return skinMatrix(uvec2(offset, count));
}

void main() {
	// Current palette, shared joint count, previous palette, previous positions.
	uvec4 palettes = skinData[gl_InstanceIndex];
	vec4 local = vec4(position, 1.0);
	vec4 world = worldMatrix(palettes.x, palettes.y) * local;
	gl_Position = projection * view * world;
	currentClip = gl_Position;
	if (palettes.z == 0u) {
		previousClip = vec4(0.0);
		return;
	}
	if (palettes.w != 0u) {
		local = uintBitsToFloat(skinData[palettes.w + uint(gl_VertexIndex)]);
	}
	previousClip = previousVP * (worldMatrix(palettes.z, palettes.y) * local);
}
