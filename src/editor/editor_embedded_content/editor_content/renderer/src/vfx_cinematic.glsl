// Shared by the optional cinematic pipelines. These are per-layer, never
// per-sprite. Keep this order in sync with the graphics push constants.
layout(push_constant) uniform VFXMaterial {
    vec4 optics;   // lighting model + 4*tier, pattern, density or frequency, anisotropy
    vec4 surface;  // self-shadow, erosion, edge emission, Fresnel emission
    vec4 controls; // UV cycles per life, normal map or -atlas side, debug or reduction
#ifdef VFX_MOTION
    mat4 previousVP;
    vec4 motionInfo; // seconds since the previous rendered frame
#endif
} pc;

bool isVolume() { return pc.optics.y == 1.; }
int lightingTier() { return int(pc.optics.x) >> 2; }
bool sixWay() { return (int(pc.optics.x) & 3) == 2; }

flat layout(location = 4) FRAG_INOUT vec4 vfxCenter; // world origin, width
flat layout(location = 5) FRAG_INOUT vec4 vfxAxes;   // right in view, height, age
layout(location = 6) FRAG_INOUT vec3 fragPos;
layout(location = 7) FRAG_INOUT vec3 vfxNormal;
#ifdef VFX_MOTION
// Motion reuses the color draw's descriptor set. Both stages must declare
// its light grid even though neither evaluates lighting here.
#include "local_light_data.glsl"
flat layout(location = 8) FRAG_INOUT vec2 vfxMotion;
#else
// RGB is the low-frequency fill. W is the detailed light budget (zero
// selects the spatial list at each fragment or volume sample instead).
flat layout(location = 8) FRAG_INOUT vec4 vfxLighting;
flat layout(location = 9) FRAG_INOUT uvec4 vfxLightRecords;
#endif

#ifdef FRAGMENT_SHADER
// Normal and six-way sheets use the base artwork's grid, but may have
// different resolutions. Use unwrapped derivatives through the flow seam.
vec4 materialSample(sampler2D map, vec2 coords) {
    vec4 atlas = sheet.x > 0. ? sheet : vec4(1.,1.,0.,0.);
    vec2 inset = .5 / vec2(textureSize(map, 0));
    vec2 scale = max(atlas.xy - 2.*inset, vec2(0.));
    vec2 uv = coords + pc.controls.xy * vfxAxes.w;
    uv = mix(coords, fract(uv), notEqual(pc.controls.xy, vec2(0.)));
    return textureGrad(map, atlas.zw + inset + scale*uv, dFdx(coords)*scale, dFdy(coords)*scale);
}

// All animation uses normalized age and the stable birth phase. The two
// endpoints are exact: no holes at birth or remnants at full erosion.
float erodeMask(float field, out float edge) {
    edge = 0.;
    float threshold = vfxAxes.w * pc.surface.y;
    if (threshold <= 0.) return 1.;
    float d = mix(.04, .96, clamp(field,0.,1.)) - threshold;
    float mask = smoothstep(-.04, .04, d);
    edge = (1. - smoothstep(0., .09, abs(d))) * smoothstep(0., .12, threshold) * pc.surface.z;
    return mask;
}

// Hash integer lattice coordinates. Neighboring cells must get bit-identical
// corner values even when the driver contracts vector multiply-adds.
vec4 latticeHash(uvec4 p) {
    p = p * 747796405u + 2891336453u;
    uvec4 bits = ((p >> ((p >> 28u) + 4u)) ^ p) * 277803737u;
    return vec4((bits >> 22u) ^ bits) * (1. / 4294967296.);
}

uvec4 latticePlane(ivec2 cell) {
    uint index = uint(cell.x) + uint(cell.y)*65537u;
    return index + uvec4(0u,1u,65537u,65538u);
}

float erosionNoise(vec2 p) {
    vec2 f = fract(p);
    f = f*f*(3.-2.*f);
    vec4 v = latticeHash(latticePlane(ivec2(floor(p))));
    return mix(mix(v.x,v.y,f.x), mix(v.z,v.w,f.x), f.y);
}

float erodeSurface(vec2 uv, out float edge) {
    vec2 q = (uv+pc.controls.xy*vfxAxes.w)*6. + effect.z*73.;
    return erodeMask(.65*erosionNoise(q) + .35*erosionNoise(mat2(2.,1.5,-1.5,2.)*q), edge);
}
#endif
