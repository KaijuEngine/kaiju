#version 450

// Sample the preceding level through a one-mip view. The sampler selects
// point or linear filtering, and sRGB conversion is handled by the views.
layout(binding=0) uniform sampler2D sourceLevel;
layout(push_constant) uniform Extent { vec2 inverseSize; };
layout(location=0) out vec4 color;

void main() {
    color = textureLod(sourceLevel, gl_FragCoord.xy * inverseSize, 0.0);
}
