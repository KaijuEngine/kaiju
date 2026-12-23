#version 450
layout(binding=0) uniform View {
    mat4 view, projection, uiView, uiProjection;
    vec4 camera;
};
layout(location=0) in vec3 position;
layout(location=3) in vec2 uv;
layout(location=8) in mat4 model;
layout(location=12) in vec4 imageSize;
layout(location=0) out vec2 coords;
void main() {
    // Fit the compute image to the viewport without stretching its shadows.
    float ratio = imageSize.x / imageSize.y * abs(projection[0][0] / projection[1][1]);
    vec2 scale = min(vec2(1), vec2(ratio, 1/ratio));
    gl_Position = model * vec4(position.xy * scale, 0.5, 1);
    coords = uv;
}
