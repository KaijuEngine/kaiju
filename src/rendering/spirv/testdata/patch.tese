#version 460
layout(triangles, equal_spacing, ccw) in;
layout(location = 0) in vec4 vertex[];
layout(location = 1) patch in float weights[2];
void main() {
    gl_Position = vertex[0] * weights[0] + vertex[1] * weights[1];
}
