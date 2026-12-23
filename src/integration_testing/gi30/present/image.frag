#version 450
layout(binding=1) uniform sampler2D frames[1];
layout(location=0) in vec2 coords;
layout(location=0) out vec4 outColor;
layout(location=1) out vec4 outPosition;
layout(location=2) out vec4 outNormal;
void main() {
    vec2 halfPixel = 0.5 / vec2(textureSize(frames[0], 0));
    vec2 uv = clamp(coords, halfPixel, 1 - halfPixel);
    outColor = vec4(texture(frames[0], uv).bgr, 1);
    outPosition = vec4(0,0,0,uintBitsToFloat(0x40000000u));
    outNormal = vec4(0,0,1,0);
}
