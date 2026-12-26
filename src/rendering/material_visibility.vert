#version 450
// Matches Material Studio's rigid mesh position path. No material samplers.
layout(push_constant) uniform Camera { mat4 view; mat4 projection; };
layout(location=0) in vec3 position;
layout(location=1) in mat4 model;
void main() {
    vec4 point = model * vec4(position, 1.0);
    gl_Position = projection * view * point;
}
