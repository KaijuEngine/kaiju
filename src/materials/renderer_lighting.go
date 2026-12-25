// Copyright (c) 2015-present Brent Farris. MIT License.

package materials

// The language's single light is the first active global light. Ignore
// zeroed holes in GlobalShaderData. Incident direction remains defined in
// unlit scenes even though the incident radiance is zero.
const meshLight = `struct KaijuLight { vec3 direction; vec3 intensity; };
#ifdef KAIJU_MOTION_LIGHT
KaijuLight incidentLight(vec3 p, uint recordBase) {
#else
KaijuLight incidentLight(vec3 p) {
#endif
    for (int i = 0; i < MAX_LIGHTS; ++i) {
#ifdef KAIJU_MOTION_LIGHT
        LightInfo l = motionLight(recordBase, uint(i));
#else
        LightInfo l = lightInfos[i];
#endif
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
const meshShadowPosition = `    int CascadeIndex = int(ProjectionIndex);
    gl_Position = vec4(2.0, 2.0, 2.0, 1.0);
    if (CascadeIndex >= 8) {
        int index = (CascadeIndex >> 3) - 1;
        int face = CascadeIndex & 7;
        if (index < MAX_LIGHTS && face < 6)
            gl_Position = vertLights[index].matrix[face] * point;
    } else for (int i = 0; i < MAX_LIGHTS; ++i) {
        if (lightInfos[i].type == 0 && lightInfos[i].shadowIndex >= 0 &&
                dot(lightInfos[i].direction, lightInfos[i].direction) > 0.0) {
            gl_Position = vertLights[i].matrix[CascadeIndex] * point;
            break;
        }
    }`

const meshNormal = `vec3 materialNormal(vec3 normalSample, vec3 n, vec3 dpdx, vec3 dpdy, vec2 duvdx, vec2 duvdy, inout float variance) {
    #include "pbr_tangent_frame.glsl"
}`

const meshLighting = `    if (reflectionSettings.y > 0.0) {
        float a = roughness * roughness;
        roughness = sqrt(sqrt(min(1.0, a*a + min(0.18, variance * reflectionSettings.y))));
    }
#if defined(MASKED) || defined(KAIJU_TWO_SIDED)
    if (!gl_FrontFacing) N = -N;
#endif
    vec3 albedo = clamp(materialValue.rgb, 0.0, 1.0);
    vec3 V = pbrSafeNormalize(cameraPosition.xyz - fragPos, N);
#ifndef KAIJU_ADDITIVE
    processGBuffer(N);
#endif
    #include "pbr_shade.glsl"
    materialValue.rgb = color;`
