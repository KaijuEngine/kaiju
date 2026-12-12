#version 460
layout(push_constant) uniform Patch { vec4 color; } patchData;
layout(location = 0) out vec4 outColor;
layout(location = 1) out vec4 outPosition;
layout(location = 2) out vec4 outNormal;

void main() {
    outColor = patchData.color;
    outPosition = vec4(0);
    outNormal = vec4(0, 0, 1, 0);
}
