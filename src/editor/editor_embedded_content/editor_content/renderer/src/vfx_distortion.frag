#version 460
#define FRAGMENT_SHADER
#ifdef VFX_CINEMATIC
#define SAMPLER_COUNT 4
#else
#define SAMPLER_COUNT 1
#endif
#define LAYOUT_FRAG_COLOR 0
#define LAYOUT_FRAG_TEX_COORDS 1
#include "kaiju.glsl"

layout(early_fragment_tests) in;
layout(input_attachment_index = 0, binding = 2) uniform subpassInput opaqueDepth;
flat layout(location = 2) in vec4 effect;
flat layout(location = 3) in vec4 sheet;
#ifdef VFX_CINEMATIC
#include "vfx_cinematic.glsl"
#endif

float eyeDepth(float z) {
    return (projection[3][2] - z * projection[3][3]) /
           (projection[2][2] - z * projection[2][3]);
}

void main() {
    vec2 p = fragTexCoords * 2.0 - 1.0;
    float falloff = 1.0 - smoothstep(.08, 1.0, dot(p, p));
    if (effect.w > 0.0) {
        float z = subpassLoad(opaqueDepth).r;
        if (cameraHasDepth(z)) {
            float separation = eyeDepth(z) - eyeDepth(gl_FragCoord.z);
            falloff *= smoothstep(0.0, 1.0, separation * effect.w);
        }
    }
    if (sheet.x > 0.0) {
#ifdef VFX_CINEMATIC
        falloff *= materialSample(textures[0],fragTexCoords).r;
#else
        vec2 inset = .5 / vec2(textureSize(textures[0], 0));
        vec2 uv = sheet.zw + mix(inset, sheet.xy - inset, fragTexCoords);
        falloff *= texture(textures[0], uv).r;
#endif
    }
    // Animate by particle age and seed so pausing and seeking stay exact.
    // Two interfering waves carry the shimmer upward through the footprint.
    float t = effect.y * 13.0 + effect.z * 35.0;
#ifdef VFX_CINEMATIC
    if (pc.surface.y > 0.) {
        float unused;
        falloff *= erodeSurface(fragTexCoords, unused);
    }
    p += pc.controls.xy * effect.y * 2.;
#endif
    vec2 phase = p.yx * vec2(8., 6.) + vec2(t, -.69*t);
    vec2 flow = sin(phase + 1.7*sin(phase.yx + p*4.));
#ifdef VFX_CINEMATIC
    if (pc.controls.z > 0.) flow = materialSample(textures[1],fragTexCoords).xy*2.-1.;
#endif
    float pixels = min(64., max(fragColor.r, max(fragColor.g, fragColor.b)));
    // Add signed offsets in RG16F. Only the compositor reads scene color.
    outColor = vec4(flow * pixels * fragColor.a * falloff, 0., 0.);
}
