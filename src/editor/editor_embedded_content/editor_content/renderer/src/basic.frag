#version 460
#define FRAGMENT_SHADER
#define HAS_GBUFFER

#define SAMPLER_COUNT   1

#define SHADOW_SAMPLERS

#define LAYOUT_FRAG_COLOR 0
#define LAYOUT_FRAG_FLAGS 1
#define LAYOUT_FRAG_POS 2
#define LAYOUT_FRAG_TEX_COORDS 3
#define LAYOUT_FRAG_NORMAL 4
#define LAYOUT_FRAG_VIEW_DIR 5

#include "kaiju.glsl"
#ifndef OIT
#define KAIJU_RAY_SHADOWS
#include "scene_indirect.glsl"
#include "ray_receiver.glsl"
#endif

// Hardcoded sun light (directional light)
const vec3 sunLightDir = vec3(-0.5, -0.7, -0.5);
const vec3 sunLightColor = vec3(1.0, 0.95, 0.85);

// Hardcoded material properties
const vec3 materialSpecular = vec3(0.5, 0.5, 0.5);
const float materialShininess = 32.0;
const float ambientStrength = 0.5;

void main() {
	vec4 texColor = texture(textures[0], fragTexCoords) * fragColor;
	vec3 normal = normalize(fragNormal);
    processGBuffer(normal);
	// Ambient
    vec3 ambient = ambientStrength * sunLightColor * texColor.rgb;
    // Diffuse
    float diff = max(dot(normal, -sunLightDir), 0.0);
#ifndef OIT
	// A negative far plane marks the sun handed to the ray pass. Align
	// the diffuse lobe with its shadow and retain Basic's fill outside range.
	float weight = 0.0;
	int sun = int(sceneSunRadiance.w) - 1;
	if (sun >= 0 && sun < MAX_LIGHTS && lightInfos[sun].farPlane < 0.0) {
		float reach = -lightInfos[sun].farPlane;
		weight = 1.0 - smoothstep(0.9 * reach, reach, distance(cameraPosition.xyz, fragPos));
		diff = mix(diff, max(dot(normal, -normalize(lightInfos[sun].direction)), 0.0), weight);
		uint share = uint(round(63.0 * weight * diff / (ambientStrength + diff)));
		outPosition.w = uintBitsToFloat(0xc0000000u | (fragFlags & 0x007fff03u) | (share << 2u));
	}
	if (weight > 0.0 || (shadowOrigins & 0x80000000u) != 0u) {
		outNormal.w = indirectMaterial(ambient, (ambientStrength + diff) * sunLightColor * texColor.rgb, texColor.rgb, 1.0);
	}
	packRayReceiver(0.5, 0.0, texColor.rgb);
#endif
    vec3 diffuse = diff * sunLightColor * texColor.rgb;
    // Specular (Blinn-Phong)
	/*
    vec3 halfwayDir = normalize(sunLightDir + fragViewDir);
    float spec = pow(max(dot(normal, halfwayDir), 0.0), materialShininess);
    vec3 specular = spec * sunLightColor * materialSpecular;
	*/
    // Combine
    vec3 result = ambient + diffuse/* + specular*/;
    processFinalColor(vec4(result, texColor.a));
}
