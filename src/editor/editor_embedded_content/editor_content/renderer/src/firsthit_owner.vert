// Copyright (c) 2015-present Brent Farris. MIT License.
#version 450

layout(location = 0) in vec3 Position;
layout(location = 1) in mat4 model;
layout(push_constant) uniform Camera {
    mat4 view;
    mat4 projection;
};
layout(location = 0) flat out uint owner;

void main() {
    // Preserve the rigid PBR transform sequence and original triangle order.
    // gl_VertexIndex includes firstVertex for each non-indexed placement.
    vec4 position = model * vec4(Position, 1.0);
    gl_Position = projection * view * position;
    owner = uint(gl_VertexIndex) / 3u + 1u;
}
