#version 460
#define FRAGMENT_SHADER
#define HAS_GBUFFER
#define LAYOUT_FRAG_COLOR 0
#define LAYOUT_FRAG_FLAGS 1
#define LAYOUT_FRAG_POS 2
#define LAYOUT_FRAG_TEX_COORDS 3
#define LAYOUT_FRAG_NORMAL 4
#define LAYOUT_FRAG_VIEW_DIR 5
#include "kaiju.glsl"

// Basic's sun and fill without the desktop shadow sampler arrays.
layout(binding = 1) uniform sampler2D albedo;
void main() {
    vec4 color = texture(albedo, fragTexCoords) * fragColor;
    vec3 normal = normalize(fragNormal);
    processGBuffer(normal);
    float diffuse = max(dot(normal, vec3(0.5, 0.7, 0.5)), 0.0);
    processFinalColor(vec4(color.rgb * vec3(1.0, 0.95, 0.85) * (0.5 + diffuse), color.a));
}
