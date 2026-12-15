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
	#include "pbr_tangent_frame.glsl"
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
	#include "pbr_shade.glsl"
#ifdef KAIJU_RAY_SHADOWS
	// Two six-bit luminance shares in spare G-buffer flag bits. Preserve
	// selection/group (0, 8..22), transmission (1) and occupancy (30).
	// Bit 31 distinguishes this encoding from custom or old materials.
	if (any(greaterThan(rayDirect, vec2(0.0)))) {
		float total = dot(rayLuma, ambient + Lo + emission);
		uvec2 share = uvec2(round(63.0 * clamp(rayDirect / max(total, 1e-7), 0.0, 1.0)));
		outPosition.w = uintBitsToFloat(0xc0000000u | (fragFlags & 0x007fff03u)
			| (share.x << 2u) | (share.y << 23u));
	}
	// The three packed cascade origins occupy bits 0..29. Only the
	// indirect pass requests receiver metadata. Store five roughness and
	// four metallic bits in the three least significant bits of each
	// FP16 normal component, leaving the ambient payload untouched.
	if ((shadowOrigins & 0x80000000u) != 0u) {
		uint factors = uint(round(roughness * 31.0)) | (uint(round(metallic * 15.0)) << 5u);
		uint xy = packHalf2x16(outNormal.xy) & 0xfff8fff8u;
		uint z = packHalf2x16(outNormal.zz) & 0xfff8u;
		outNormal.xy = unpackHalf2x16(xy | (factors & 7u) | ((factors & 56u) << 13u));
		outNormal.z = unpackHalf2x16(z | (factors >> 6u)).x;
		outPosition.w = uintBitsToFloat(floatBitsToUint(outPosition.w) | 0x80000000u);
	}
#endif
#ifdef KAIJU_OPAQUE
	outColor = vec4(color, 1.0);
#else
	processFinalColor(vec4(color, alpha));
#endif
}
