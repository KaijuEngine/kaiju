const float PBR_MIN_ROUGHNESS = 0.045;
const float PBR_DEFAULT_AMBIENT_STRENGTH = 0.03;

#include "reflection.glsl"

vec3 pbrSafeNormalize(vec3 value, vec3 fallback) {
	float len2 = dot(value, value);
	if (len2 <= 0.00000001) {
		return fallback;
	}
	return value * inversesqrt(len2);
}

// Cosine-weighted mean radiance of the two linear sky gradients. The odd
// component integrates to y/3. Fit the even component at the poles and
// horizon so the weights stay positive and sum to one for every normal.
vec3 pbrSkyIrradianceOverPi(float y) {
	float evenWeight = mix(2.0 / (3.0 * PI), 1.0 / 3.0, y * y);
	return sceneSky.rgb * (evenWeight + y / 3.0)
		+ sceneGround.rgb * (evenWeight - y / 3.0)
		+ sceneHorizon.rgb * (1.0 - 2.0 * evenWeight);
}

// Lazarov's split-sum approximation to the directional albedo of GGX.
vec3 pbrEnvironmentFresnel(vec3 f0, float nDotV, float roughness) {
	vec4 r = roughness * vec4(-1.0, -0.0275, -0.572, 0.022)
		+ vec4(1.0, 0.0425, 1.04, -0.04);
	float a = min(r.x * r.x, exp2(-9.28 * nDotV)) * r.x + r.y;
	vec2 ab = vec2(-1.04, 1.04) * a + r.zw;
	return clamp(f0 * ab.x + ab.y, 0.0, 1.0);
}

vec3 pbrEnvironment(vec3 albedo, vec3 normal, vec3 viewDirection,
	float metallic, float roughness, float occlusion, float transmission) {
	if (sceneSky.w <= 0.0) return vec3(PBR_DEFAULT_AMBIENT_STRENGTH) * albedo * occlusion;
	float nDotV = clamp(dot(normal, viewDirection), 0.0, 1.0);
	vec3 f0 = mix(vec3(0.04), albedo, metallic);
	vec3 frontIrradiance = pbrSkyIrradianceOverPi(normal.y);
	vec3 irradiance = frontIrradiance;
#ifdef MASKED
	irradiance = mix(irradiance, pbrSkyIrradianceOverPi(-normal.y), transmission);
#endif
	// Broaden reflections toward the cosine-weighted lobe as roughness
	// increases. The solar disk is already integrated by direct lighting.
	vec3 ray = reflect(-viewDirection, normal);
	float y = ray.y;
	vec3 reflected = mix(sceneHorizon.rgb, y > 0.0 ? sceneSky.rgb : sceneGround.rgb, abs(y));
	reflected = mix(reflected, frontIrradiance, roughness * roughness);
	vec3 specular;
	if (reflectionSettings.x > 0.0) {
		specular = reflectionFresnel(f0, nDotV, roughness);
		reflectionLighting(fragPos, normal, ray, roughness, transmission, irradiance, reflected);
	} else {
		specular = pbrEnvironmentFresnel(f0, nDotV, roughness);
	}
	vec3 diffuse = (1.0 - specular) * (1.0 - metallic) * albedo;
	return (diffuse * irradiance + specular * reflected) * occlusion;
}

// Trowbridge-Reitz distribution times height-correlated Smith visibility.
// Both use alpha = perceptual roughness squared. Reordering the NDF denominator
// preserves precision on smooth surfaces near the specular peak.
float pbrGGX(float nDotV, float nDotL, float nDotH, float roughness) {
	float alpha = roughness * roughness;
	float a2 = alpha * alpha;
	float h2 = nDotH * nDotH;
	float d = (1.0 - h2) + h2 * a2;
	float lambdaV = nDotL * sqrt(nDotV * nDotV * (1.0 - a2) + a2);
	float lambdaL = nDotV * sqrt(nDotL * nDotL * (1.0 - a2) + a2);
	return (0.5 * a2) / (PI * d * d * max(lambdaV + lambdaL, 1e-6));
}

float pbrDistanceAttenuation(LightInfo light, float distanceToLight) {
	float denominator = light.constant + light.linear * distanceToLight +
		light.quadratic * distanceToLight * distanceToLight;
	return max(light.intensity, 0.0) / max(denominator, 0.0001);
}

float pbrLightVisibility(int lightType, int lightIndex, vec3 normal, vec3 lightDirection,
	LightInfo light) {
#ifdef SHADOW_SAMPLERS
	if (light.shadowIndex < 0) {
		return 1.0;
	}
	if (lightType == 0) {
		return 1.0 - directShadowCalculation(normal, lightDirection, lightIndex, light.shadowIndex);
	}
	if (lightType == 1) {
		return 1.0 - pointShadowCalculation(fragPos, light.position, light.nearPlane, light.farPlane,
			light.shadowIndex, normal);
	}
	if (lightType == 2) {
		vec4 lightSpace = vertLights[lightIndex].matrix[0] * vec4(fragPos, 1.0);
		return 1.0 - spotShadowCalculation(lightSpace, normal, lightDirection,
			light.nearPlane, light.farPlane, light.shadowIndex);
	}
#endif
	return 1.0;
}

#ifdef KAIJU_RAY_SHADOWS
// Track just the direct energy handed to the ray pass. Preserve the original
// ambient, emission, non-shadowing lights and the distant cascades.
vec2 rayDirect = vec2(0.0);
const vec3 rayLuma = vec3(0.2126, 0.7152, 0.0722);
#endif

void pbrAccumulateLight(
#ifdef KAIJU_PRIMARY_DIRECTIONAL
	bool directional,
#endif
	int lightIndex, vec3 albedo, vec3 normal,
	vec3 viewDirection, float metallic, float roughness, float occlusion, float transmission,
	inout vec3 directLighting, inout vec3 ambientLighting) {
	if (lightIndex < 0 || lightIndex >= MAX_LIGHTS) {
		return;
	}
	LightInfo light = lightInfos[lightIndex];
#ifdef KAIJU_PRIMARY_DIRECTIONAL
	if (directional) light.type = 0;
#endif
	vec3 lightDirection = vec3(0.0);
	float attenuation = 0.0;
	float influence = 1.0;
	if (light.type == 0) {
		lightDirection = pbrSafeNormalize(-light.direction, normal);
		attenuation = max(light.intensity, 0.0);
	} else if (light.type == 1 || light.type == 2) {
		vec3 toLight = light.position - fragPos;
		float distanceToLight = length(toLight);
		if (clusterParams.x > 0.0 && light.clusterRange > 0.0) {
			if (distanceToLight >= light.clusterRange) return;
			influence = 1.0 - smoothstep(0.9 * light.clusterRange, light.clusterRange, distanceToLight);
		}
		lightDirection = pbrSafeNormalize(toLight, normal);
		attenuation = pbrDistanceAttenuation(light, distanceToLight) * influence;
		if (light.type == 2) {
			float theta = dot(pbrSafeNormalize(light.direction, -lightDirection), -lightDirection);
			float epsilon = max(light.cutoff - light.outerCutoff, 0.0001);
			attenuation *= clamp((theta - light.outerCutoff) / epsilon, 0.0, 1.0);
		}
	} else {
		return;
	}
	// Apply the same finite support to legacy fill to avoid tile seams.
	if (sceneSky.w <= 0.0) {
		ambientLighting += max(light.ambient, vec3(0.0)) * albedo * (occlusion * influence);
	}

	float nDotL = dot(normal, lightDirection);
	vec3 shadowNormal = normal;
#ifdef MASKED
	// Share one shadow query across front and back lighting. Bias the
	// transmitted side toward the light as well.
	bool backlit = nDotL < 0.0 && transmission > 0.0;
	if (attenuation <= 0.0 || (nDotL <= 0.0 && !backlit)) return;
	if (backlit) shadowNormal = -normal;
#else
	if (attenuation <= 0.0 || nDotL <= 0.0) {
		return;
	}
#endif
#ifdef KAIJU_RAY_SHADOWS
	// Only the primary view marks selected lights, after a successful
	// recording. Their far plane is unused by directional CSM and by
	// local lights without raster maps.
	float rayWeight = light.farPlane < 0.0 ? 1.0 - smoothstep(-0.9 * light.farPlane,
		-light.farPlane, distance(cameraPosition.xyz, fragPos)) : 0.0;
	float visibility = rayWeight == 1.0 ? 1.0 : mix(pbrLightVisibility(
		light.type, lightIndex, shadowNormal, lightDirection, light), 1.0, rayWeight);
#else
	float visibility = pbrLightVisibility(light.type, lightIndex, shadowNormal,
		lightDirection, light);
#endif
	// Ambient light has already been accumulated. A fully occluded light
	// contributes neither transmitted diffuse nor the direct GGX lobe.
	if (visibility == 0.0) return;
#ifdef MASKED
	if (backlit) {
		float transmitted = transmission * (1.0 - metallic) * 0.96 * (-nDotL) / PI;
		// Prefer forward scatter through a thin leaf. Subtract the
		// cosine-weighted mean of dot(-L,V) so that changing the lobe
		// leaves total transmitted flux unchanged.
		float phase = dot(-lightDirection, viewDirection)
			+ (2.0/3.0) * nDotL * max(0.0, dot(normal, viewDirection));
		transmitted *= max(0.0, 1.0 + reflectionSettings.z * phase);
#ifdef KAIJU_RAY_SHADOWS
		vec3 energy = max(light.diffuse, vec3(0.0)) * albedo * (attenuation * transmitted);
		rayDirect[light.type == 0 ? 0 : 1] += rayWeight * dot(rayLuma, energy);
		directLighting += energy * visibility;
#else
		directLighting += max(light.diffuse, vec3(0.0)) * albedo * (attenuation * visibility * transmitted);
#endif
		return;
	}
#endif
	float nDotV = clamp(dot(normal, viewDirection), 1e-4, 1.0);
	vec3 halfway = pbrSafeNormalize(viewDirection + lightDirection, normal);
	vec3 f0 = mix(vec3(0.04), albedo, metallic);
	float nDotH = clamp(dot(normal, halfway), 0.0, 1.0);
	vec3 fresnel = fresnelSchlick(max(dot(halfway, viewDirection), 0.0), f0);
	vec3 diffuseFactor = (vec3(1.0) - fresnel) * (1.0 - metallic) * (1.0 - transmission);
	vec3 specular = pbrGGX(nDotV, nDotL, nDotH, roughness) * fresnel;
	vec3 radiance = max(light.diffuse, vec3(0.0)) * attenuation;
#ifdef KAIJU_RAY_SHADOWS
	vec3 energy = (diffuseFactor * albedo / PI + specular) * radiance * nDotL;
	rayDirect[light.type == 0 ? 0 : 1] += rayWeight * dot(rayLuma, energy);
	directLighting += energy * visibility;
#else
	directLighting += (diffuseFactor * albedo / PI + specular) * radiance * nDotL * visibility;
#endif
}

uint pbrClusterAxis(int index) {
	return clusterMasks[index >> 2][index & 3];
}

uint pbrClusterMask() {
	uint globalMask = uint(clusterParams.w);
	if (clusterParams.x < 2.0) return globalMask;
	// Match the active projection, including jitter and offscreen views.
	vec4 eye = view * vec4(fragPos, 1.0);
	vec4 clip = projection * eye;
	vec2 uv = (clip.xy / clip.w) * 0.5 + 0.5;
	ivec2 tile = clamp(ivec2(uv * vec2(16, 8)), ivec2(0), ivec2(15, 7));
	float depth = cameraPosition.w == 0.0 ? log2(max(-eye.z, 1e-30)) : -eye.z;
	int slice = clamp(int(depth * clusterParams.y + clusterParams.z), 0, 7);
	return globalMask | (pbrClusterAxis(tile.x) & pbrClusterAxis(16 + tile.y)
		& pbrClusterAxis(24 + slice));
}

void pbrAccumulateLights(ivec4 ids, vec3 albedo, vec3 normal,
	vec3 viewDirection, float metallic, float roughness, float occlusion, float transmission,
	inout vec3 directLighting, inout vec3 ambientLighting) {
#ifdef KAIJU_MATERIAL_LIGHT_MASK
	// The graph path has no object-specific light IDs. In legacy mode
	// clusterParams.w already contains its first four active lights.
	uint mask = pbrClusterMask();
#ifdef KAIJU_PRIMARY_DIRECTIONAL
	// Bit zero is already first in the accumulation order. A constant
	// slot and type avoid indirect matrix loads and unrelated local-light
	// branches for this light. All other cases use the normal loop.
	if ((mask & 1u) != 0u && lightInfos[0].type == 0) {
		pbrAccumulateLight(true, 0, albedo, normal, viewDirection,
			metallic, roughness, occlusion, transmission, directLighting, ambientLighting);
		mask &= ~1u;
	}
#endif
#else
	bool clustered = clusterParams.x > 0.0;
	// In legacy mode each bit identifies an instance slot, preserving order.
	uint mask = clustered ? pbrClusterMask() : 15u;
#endif
	while (mask != 0u) {
		int index = findLSB(mask);
		mask &= mask - 1u;
#ifndef KAIJU_MATERIAL_LIGHT_MASK
		if (!clustered) index = ids[index];
#endif
		pbrAccumulateLight(
#ifdef KAIJU_PRIMARY_DIRECTIONAL
			false,
#endif
			index, albedo, normal, viewDirection,
			metallic, roughness, occlusion, transmission, directLighting, ambientLighting);
	}
}

vec3 pbrFinalColor(vec3 ambientLighting, vec3 directLighting, vec3 emission) {
	vec3 radiance = ambientLighting + directLighting + emission;
	if (sceneSky.w > 0.0) {
#ifdef OIT
		// Leave room for 32 full-weight contributions in the FP16 sum.
		return clamp(radiance, 0.0, 65504.0 / 32.0);
#else
		return clamp(radiance, 0.0, 65504.0);
#endif
	}
	return pbrLinearToSrgb(pbrAcesTonemap(radiance));
}
