#version 460

layout(location=0) in vec3 position;
layout(location=8) in mat4 model;
layout(location=12) in mat4 previousMVP;
layout(push_constant) uniform Camera {
	mat4 view;
	mat4 projection;
};
layout(location=0) out vec4 currentClip;
layout(location=1) out vec4 previousClip;

void main() {
	// Keep the stock opaque transform order for equal-depth testing.
	vec4 local = vec4(position, 1.0);
	vec4 world = model * local;
	gl_Position = projection * view * world;
	currentClip = gl_Position;
	previousClip = previousMVP * local;
}
