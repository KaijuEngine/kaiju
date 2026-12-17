// Raster only the upper-left region of the weighted attachments. Depth is
// sampled at each reduced pixel center in the original opaque view, including
// for odd-sized framebuffers. Keep this mapping in sync with the resolve.
layout(binding=2) uniform sampler2D opaqueDepth;

float vfxReadDepth() {
    ivec2 full = textureSize(opaqueDepth, 0);
    if (max(abs(postRuntime.x), abs(postRuntime.y)) > 1.) full = ivec2(abs(postRuntime.xy));
    vec2 low = ceil(vec2(full) / pc.controls.w);
    ivec2 coord = ivec2(gl_FragCoord.xy * vec2(full) / low);
    return texelFetch(opaqueDepth, min(coord, full-1), 0).r;
}
