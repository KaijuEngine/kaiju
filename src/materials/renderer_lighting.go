// Copyright (c) 2015-present Brent Farris. MIT License.

package materials

// The language's single light is the first active global light. Ignore
// zeroed holes in GlobalShaderData. Incident direction remains defined in
// unlit scenes even though the incident radiance is zero.
const meshLight = `struct KaijuLight { vec3 direction; vec3 intensity; };
KaijuLight incidentLight(vec3 p) {
    for (int i = 0; i < MAX_LIGHTS; ++i) {
        LightInfo l = lightInfos[i];
        if (l.intensity <= 0.0) continue;
        vec3 delta = l.type == 0 ? -l.direction : l.position - p;
        float d = length(delta);
        if (d < 1e-6) continue;
        vec3 L = delta / d;
        float attenuation = l.intensity;
        if (l.type != 0) {
            attenuation /= max(l.constant + l.linear*d + l.quadratic*d*d, 1e-4);
            if (l.type == 2) {
                float theta = dot(normalize(l.direction), -L);
                attenuation *= clamp((theta - l.outerCutoff) / max(l.cutoff - l.outerCutoff, 1e-4), 0.0, 1.0);
            }
        }
        return KaijuLight(L, max(l.diffuse, vec3(0.0)) * attenuation);
    }
    return KaijuLight(vec3(0.0, 1.0, 0.0), vec3(0.0));
}`

// The global shadow mapping belongs to the first shadow-casting directional
// light. Unused slots also have shadowIndex == 0, but a zero direction.
const meshShadowPosition = `    gl_Position = vec4(2.0, 2.0, 2.0, 1.0);
    for (int i = 0; i < MAX_LIGHTS; ++i) {
        if (lightInfos[i].type == 0 && lightInfos[i].shadowIndex >= 0 &&
                dot(lightInfos[i].direction, lightInfos[i].direction) > 0.0) {
            gl_Position = vertLights[i].matrix[CascadeIndex] * point;
            break;
        }
    }`

// Clustered lighting reads its own tile mask. For legacy scenes the native
// PBR code consumes a list of up to four live light slots.
const meshLightSlots = `    fragLightIds = ivec4(-1);
    if (clusterParams.x <= 0.0) {
        int slot = 0;
        for (int i = 0; i < MAX_LIGHTS && slot < 4; ++i) {
            if (lightInfos[i].intensity > 0.0 || any(greaterThan(lightInfos[i].ambient, vec3(0.0)))) {
                fragLightIds[slot++] = i;
            }
        }
    }`

const meshNormal = `vec3 materialNormal(vec3 normalSample, vec3 n, vec3 dpdx, vec3 dpdy, vec2 duvdx, vec2 duvdy, inout float variance) {
    #include "pbr_tangent_frame.glsl"
}`

const meshLighting = `    if (reflectionSettings.y > 0.0) {
        float a = roughness * roughness;
        roughness = sqrt(sqrt(min(1.0, a*a + min(0.18, variance * reflectionSettings.y))));
    }
#ifdef MASKED
    if (!gl_FrontFacing) N = -N;
#endif
    vec3 albedo = clamp(materialValue.rgb, 0.0, 1.0);
    vec3 V = pbrSafeNormalize(cameraPosition.xyz - fragPos, N);
    processGBuffer(N);
    #include "pbr_shade.glsl"
    materialValue.rgb = color;`
