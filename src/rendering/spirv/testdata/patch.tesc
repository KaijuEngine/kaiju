#version 460
layout(vertices = 3) out;
layout(location = 0) in vec4 position[];
layout(location = 0) out vec4 vertex[];
layout(location = 1) patch out float weights[2];
void main() {
    vertex[gl_InvocationID] = position[gl_InvocationID];
    if (gl_InvocationID == 0) {
        weights[0] = 1.0;
        weights[1] = 0.5;
    }
}
