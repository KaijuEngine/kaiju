#version 460

layout(location = 0) in vec3 position;
layout(location = 2) in dvec3 unused;
layout(location = 8) in mat4 model[2];
layout(location = 16) in vec4 tint;
layout(location = 0) out vec4 color;

layout(set = 1, binding = 1, std140, row_major) uniform Scene {
    mat2x3 transform[2];
    vec3 origin;
    float zoom;
} scene;

layout(push_constant) uniform Push {
    layout(offset = 16) vec3 delta;
} pc;

void main() {
    vec3 offset = scene.transform[1] * position.xy + scene.origin;
    gl_Position = model[1] * vec4(position * scene.zoom + offset + pc.delta, 1);
    color = tint;
}
