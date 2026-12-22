#version 450
layout(binding=0) uniform View {
    mat4 view, projection, uiView, uiProjection;
    vec4 camera;
};
layout(location=0) in vec3 position;
layout(location=3) in vec2 uv;
layout(location=4) in vec4 color;
layout(location=8) in mat4 model;
layout(location=12) in vec4 lamp;
layout(location=13) in vec4 power;
layout(location=0) out vec3 world;
layout(location=1) out vec3 albedo;
layout(location=2) flat out uint instance;
layout(location=3) flat out vec4 lightSpacing;
layout(location=4) flat out vec4 intensityMode;
layout(location=5) flat out vec3 eye;
layout(location=6) flat out float coarseSpacing;
void main() {
    world = (model * vec4(position, 1)).xyz;
    albedo = color.rgb;
    instance = uint(uv.x);
    coarseSpacing = uv.y;
    lightSpacing = lamp;
    intensityMode = power;
    eye = camera.xyz;
    gl_Position = projection * view * vec4(world, 1);
}
