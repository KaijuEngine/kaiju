#version 450
layout(binding=0) uniform View {
    mat4 view, projection, uiView, uiProjection;
    vec4 camera;
};
layout(location=0) in vec3 position;
layout(location=1) in vec3 normal;
layout(location=3) in vec2 uv;
layout(location=4) in vec4 color;
layout(location=8) in mat4 model;
layout(location=12) in vec4 settings;
layout(location=0) out vec3 world;
layout(location=1) out vec2 bary;
layout(location=2) flat out ivec2 address;
layout(location=3) flat out vec3 n;
layout(location=4) flat out vec3 eye;
void main() {
    world = (model * vec4(position, 1)).xyz;
    bary = uv;
    address = ivec2(color.x, settings.x);
    n = normal;
    eye = camera.xyz;
    gl_Position = projection * view * vec4(world, 1);
}
