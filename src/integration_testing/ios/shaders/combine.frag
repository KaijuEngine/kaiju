#version 460
#define FRAGMENT_SHADER
#include "kaiju.glsl"
layout(location = 0) in vec4 fragColor;
layout(location = 1) in vec2 fragTexCoords;
layout(binding = 1) uniform sampler2D sceneColor;

// This smoke test needs only the color attachment, no selection or post effects.
void main() {
    vec4 scene = texture(sceneColor, fragTexCoords);
    if (fragColor.a >= 0.0 && fragColor.a <= 1.5) scene *= fragColor;
    outColor = scene.a > 0.0 ? vec4(scene.rgb / scene.a, scene.a) : vec4(0);
}
