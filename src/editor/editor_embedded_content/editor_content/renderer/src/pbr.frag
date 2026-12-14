#version 460
#define FRAGMENT_SHADER
#define HAS_GBUFFER

// Only the unblended, always-opaque material may update depth before
// shading. Cutouts must evaluate the alpha test before writing depth.
#ifdef KAIJU_OPAQUE
layout(early_fragment_tests) in;
#endif

#define SAMPLER_COUNT   4 // color, normal, metallicRoughness, emissive
#define SHADOW_SAMPLERS

#define LAYOUT_FRAG_COLOR 0
#define LAYOUT_FRAG_FLAGS 1
#define LAYOUT_FRAG_POS 2
#define LAYOUT_FRAG_TEX_COORDS 3
#define LAYOUT_FRAG_NORMAL 4
#define LAYOUT_FRAG_METALLIC 5
#define LAYOUT_FRAG_ROUGHNESS 6
#define LAYOUT_FRAG_EMISSIVE 7

#include "kaiju.glsl"
#include "pbr_lighting.glsl"
#include "scene_indirect.glsl"
#include "sky_visibility.glsl"

layout(location = 8) in flat ivec4 fragLightIds;

vec3 pbrNormal(vec3 n, vec3 dpdx, vec3 dpdy, vec2 duvdx, vec2 duvdy, inout float variance) {
	vec3 normalSample = textureGrad(textures[1], fragTexCoords, duvdx, duvdy).rgb;
	vec3 tangentNormal = normalSample * 2.0 - 1.0;
	if (all(greaterThanEqual(normalSample, vec3(0.999))) || dot(tangentNormal, tangentNormal) <= 0.0001) {
		return n;
	}
	// A filtered average of unit normals shortens proportionally to
	// subpixel disagreement. Account for this variance before normalization.
	variance += max(0.0, 1.0 - dot(tangentNormal, tangentNormal));
	// Solve dp = T du + B dv. Only the determinant sign survives normalization.
	// Recover handedness from B to support mirrored islands and back faces.
	float orientation = sign(duvdx.x * duvdy.y - duvdx.y * duvdy.x);
	vec3 t = (dpdx * duvdy.y - dpdy * duvdx.y) * orientation;
	vec3 b = (dpdy * duvdx.x - dpdx * duvdy.x) * orientation;
	t -= n * dot(n, t);
	float t2 = dot(t, t);
	if (t2 < 1e-30) return n;
	t *= inversesqrt(t2);
	vec3 perpendicular = cross(n, t);
	b = perpendicular * sign(dot(perpendicular, b));
	return pbrSafeNormalize(mat3(t, b, n) * tangentNormal, n);
}

void main() {
	vec4 baseSample = texture(textures[0], fragTexCoords);
	// Derivatives are undefined after divergent alpha rejection. Keep the
	// remaining texture fetches after the discard, with explicit gradients.
	vec3 dpdx = dFdx(fragPos);
	vec3 dpdy = dFdy(fragPos);
#ifdef KAIJU_OPAQUE
	// Use the actual triangle, independent of the normal map or smoothing.
	vec3 face = cross(dpdx, dpdy);
	receiverPlane = face * inversesqrt(max(dot(face, face), 1e-30));
#endif
	vec2 duvdx = dFdx(fragTexCoords);
	vec2 duvdy = dFdy(fragTexCoords);
	float variance = 0.0;
	if (reflectionSettings.y > 0.0) {
		vec3 dx = dFdx(fragNormal), dy = dFdy(fragNormal);
		variance = (dot(dx, dx) + dot(dy, dy)) / 12.0;
	}
	float alpha = clamp(baseSample.a * fragColor.a, 0.0, 1.0);
#ifdef MASKED
	if (alpha < 0.5) discard;
	alpha = 1.0;
#endif

	vec3 albedo = clamp(pbrSrgbToLinear(baseSample.rgb) * fragColor.rgb, 0.0, 1.0);
	vec4 mrSample = textureGrad(textures[2], fragTexCoords, duvdx, duvdy);
	float metallic = clamp(mrSample.b * max(fragMetallic, 0.0), 0.0, 1.0);
	float roughness = clamp(mrSample.g * max(fragRoughness, PBR_MIN_ROUGHNESS), PBR_MIN_ROUGHNESS, 1.0);
	float occlusion = clamp(mrSample.r, 0.0, 1.0);
	// The emissive scale is constant across an instance. Non-emissive
	// materials need neither the texture lookup nor the sRGB conversion.
	vec3 emission = vec3(0.0);
	if (fragEmissive > 0.0) {
		emission = pbrSrgbToLinear(textureGrad(textures[3], fragTexCoords, duvdx, duvdy).rgb)
			* fragEmissive;
	}

	vec3 geometricNormal = pbrSafeNormalize(fragNormal, vec3(0.0, 1.0, 0.0));
	vec3 N = pbrNormal(geometricNormal, dpdx, dpdy, duvdx, duvdy, variance);
	if (reflectionSettings.y > 0.0) {
		// Add variance in squared GGX width, with an upper bound on blur.
		float a = roughness * roughness;
		roughness = sqrt(sqrt(min(1.0, a*a + min(0.18, variance * reflectionSettings.y))));
	}
	float transmission = 0.0;
#ifdef MASKED
	if (!gl_FrontFacing) N = -N;
	// ShaderDataPBRFlagTransmission opts into using the ORM alpha channel.
	// Existing masked materials commonly have an unused alpha of one.
	const uint transmissionFlag = 1u << 1;
	if (sceneSky.w > 0.0 && (fragFlags & transmissionFlag) != 0u) {
		transmission = clamp(sceneGround.w * mrSample.a, 0.0, 1.0);
	}
#endif
	vec3 V = pbrSafeNormalize(cameraPosition.xyz - fragPos, N);

	processGBuffer(N);

	vec3 Lo = vec3(0.0);
	vec3 ambient = pbrEnvironment(albedo, N, V, metallic, roughness, occlusion, transmission);

	pbrAccumulateLights(fragLightIds, albedo, N, V,
		metallic, roughness, occlusion, transmission, Lo, ambient);

	float localResponse = 1.0;
	vec3 diagnostic = vec3(0);
	if (skyParams.x > 0.0) {
		vec4 field = skyVisibility(fragPos, N);
		vec3 bent = normalize(field.xyz * 2.0 - 1.0);
		float directional = clamp(field.w + dot(N.xz, bent.xz) * min(field.w, 1.0 - field.w), 0.0, 1.0);
		float visibility = mix(1.0, directional, skyParams.y);
		float light = mix(skyParams.z, skyParams.w, visibility);
		// Material AO already attenuated ambient. For overlapping blockers
		// use the stronger attenuation and leave direct lights and emission alone.
		float gain = light >= skyParams.w ? light : min(skyParams.w, light / max(occlusion, 1e-5));
		ambient *= skyTint.rgb * gain;
		localResponse = min(visibility, occlusion);
		diagnostic = skyTint.w == 1.0 ? vec3(field.w) :
			skyTint.w == 2.0 ? bent * 0.5 + 0.5 : vec3(1.0 - localResponse);
	}
	vec3 color = skyTint.w > 0.0 ? diagnostic : pbrFinalColor(ambient, Lo, emission);
#ifndef OIT
	outNormal.w = indirectMaterial(ambient, color, albedo * ((1.0 - metallic) * occlusion), localResponse);
#endif
#ifdef KAIJU_OPAQUE
	outColor = vec4(color, 1.0);
#else
	processFinalColor(vec4(color, alpha));
#endif
}
