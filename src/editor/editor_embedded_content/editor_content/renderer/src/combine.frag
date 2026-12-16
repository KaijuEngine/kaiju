#version 460

#define FRAGMENT_SHADER
#include "kaiju.glsl"
#include "scene_indirect.glsl"

layout(location = 0) in vec4 fragColor;
layout(location = 1) in vec2 fragTexCoords;

// Color, position, normal, optional signed pixel offsets
#ifdef VFX_DISTORTION
layout(binding = 1) uniform sampler2D textures[4];
#else
layout(binding = 1) uniform sampler2D textures[3];
#endif

const uint outlineFlag = 0x00000001u;
// Matches shader_data_registry.ShaderDataStandardOutlineGroupMask
const uint outlineGroupMask = 0x007FFF00u;
const uint occupiedFlag = 0x40000000u;
const uint selectedFlags = outlineFlag | occupiedFlag;
const vec3 outlineColor = vec3(251.0/255.0, 84.0/255.0, 43.0/255.0);
// Pixels of solid outline drawn outside of the selected silhouette, the pixel
// after that is faded to anti-alias the outer edge of the line
const float outlineWidth = 2.0;
const int outlineReach = 2;
// Fraction of camera depth that two surfaces can differ by and still be
// considered to be at the same depth (contact points, coplanar surfaces)
const float depthTolerance = 0.001;

uint gBufferFlags(vec4 pos) {
	return floatBitsToUint(pos.w);
}

bool isOccupied(uint flags) {
	return (flags & occupiedFlag) != 0u;
}

bool isSelected(uint flags) {
	return (flags & selectedFlags) == selectedFlags;
}

// Selection identity, unselected surfaces return 0 which no selection uses
uint selectionKey(uint flags) {
	return isSelected(flags) ? (flags & outlineGroupMask) | outlineFlag : 0u;
}

layout(std430,binding=9) readonly buffer PostBuffer { uint postData[]; };
#include "camera_scene.glsl"

bool isCoplanar(vec4 aPos, ivec2 aTexel, vec4 bPos, ivec2 bTexel) {
	vec3 aNml = texelFetch(textures[2], aTexel, 0).xyz;
	vec3 bNml = texelFetch(textures[2], bTexel, 0).xyz;
	float tolerance = max(cameraDepth(aPos), cameraDepth(bPos)) * depthTolerance;
	vec3 delta = bPos.xyz - aPos.xyz;
	return abs(dot(aNml, delta)) <= tolerance && abs(dot(bNml, delta)) <= tolerance;
}

// True when the surface in front is not hidden behind the surface in back, so
// the silhouette of front should be drawn over back
bool isVisibleOver(vec4 frontPos, ivec2 frontTexel, vec4 backPos, ivec2 backTexel) {
	if (!isOccupied(gBufferFlags(backPos))) {
		return true;
	}
	if (cameraDepth(frontPos) <= cameraDepth(backPos) * (1.0 + depthTolerance)) {
		return true;
	}
	return isCoplanar(frontPos, frontTexel, backPos, backTexel);
}

#ifdef KAIJU_VIEWPORT_DISPLAY
#include "viewport_grid.glsl"
#endif


vec3 cascadeTint(vec4 p) {
	float depth = cameraDepth(p);
	if (cascadeCount > 0 && depth <= cascadePlaneDistances.x) return vec3(0.13,0.77,0.51);
	if (cascadeCount > 1 && depth <= cascadePlaneDistances.y) return vec3(0.22,0.53,1.0);
	if (cascadeCount > 2 && depth <= cascadePlaneDistances.z) return vec3(0.95,0.60,0.15);
	return vec3(0.85,0.14,0.31);
}

void main() {
	ivec2 gBufferMax = textureSize(textures[1], 0) - 1;
	ivec2 texel = clamp(ivec2(gl_FragCoord.xy), ivec2(0), gBufferMax);
#ifdef VFX_DISTORTION
	// Sample the scene after temporal resolve. Keep the G-buffer, indirect
	// lighting and sky ray aligned. Never displace UI or editor overlays.
	vec2 uv = fragTexCoords;
	if (fragColor.a > 1.5) {
		vec2 offset = texelFetch(textures[3], texel, 0).rg;
		vec2 pixel = clamp(gl_FragCoord.xy + clamp(offset, -64., 64.),
		                   vec2(.5), vec2(gBufferMax) + .5);
		texel = ivec2(pixel);
		uv = pixel / vec2(gBufferMax + 1);
	}
#endif
	vec4 centerPos = texelFetch(textures[1], texel, 0);
	uint centerKey = selectionKey(gBufferFlags(centerPos));
	// Squared distance to the closest selected pixel whose silhouette this
	// pixel sits outside of
	float nearest = 1e9;
	// How much of the immediate neighborhood is outside of this pixel's
	// selection, used to soften the inside edge of the line
	float innerCoverage = 0.0;
	for (int y = -outlineReach; y <= outlineReach; y++) {
		for (int x = -outlineReach; x <= outlineReach; x++) {
			float dist2 = float(x*x + y*y);
			if (dist2 == 0.0 || dist2 >= (outlineWidth + 1.0) * (outlineWidth + 1.0)) {
				continue;
			}
			ivec2 neighborTexel = clamp(texel + ivec2(x, y), ivec2(0), gBufferMax);
			vec4 neighborPos = texelFetch(textures[1], neighborTexel, 0);
			uint neighborKey = selectionKey(gBufferFlags(neighborPos));
			if (neighborKey == centerKey) {
				continue;
			}
			if (neighborKey != 0u && dist2 < nearest
				&& isVisibleOver(neighborPos, neighborTexel, centerPos, texel)) {
				nearest = dist2;
			}
			if (centerKey != 0u && abs(x) <= 1 && abs(y) <= 1
				&& isVisibleOver(centerPos, texel, neighborPos, neighborTexel)) {
				innerCoverage += 1.0 / 8.0;
			}
		}
	}
	float outlineAlpha = max(
		clamp(outlineWidth + 1.0 - sqrt(nearest), 0.0, 1.0), innerCoverage);
#ifdef KAIJU_VIEWPORT_DISPLAY
	if (viewportScale.w > 0.0) outlineAlpha = 0.0;
#endif
#ifdef VFX_DISTORTION
	vec4 sceneColor = texture(textures[0], uv);
#else
	vec4 sceneColor = texture(textures[0], fragTexCoords);
#endif
	if (fragColor.a < 0.0) {
		outColor = sceneColor.a > 0.0 ? vec4(sceneColor.rgb/sceneColor.a,sceneColor.a) : vec4(0.0);
		return;
	}
	if (fragColor.a > 1.5) {
		if (postLens.w > 0.0) {
			// The camera chain selects the completed display image by slot.
			ivec2 dst = ivec2(gl_FragCoord.xy);
			int i = 2 * ((dst.y + (int(postLens.w)-1)*(gBufferMax.y+1)) * (gBufferMax.x+1) + dst.x);
			sceneColor = vec4(unpackHalf2x16(postData[i]), unpackHalf2x16(postData[i+1]).x, 1.0);
		} else {
			if (skyTint.w > 0.0) { outColor=vec4(sceneColor.rgb,1); return; }
			float control = sceneIndirect.w;
			if (control < 0.0 && sceneSunRadiance.w > 0.0 && isOccupied(gBufferFlags(centerPos))) {
				if (control == -1.0) {
					outColor = vec4(mix(cascadeTint(centerPos),clamp(sceneColor.rgb,0.0,1.0),0.32),1.0);
					return;
				}
				vec4 n = texelFetch(textures[2], texel, 0);
				float shade = contactShadow(centerPos.xyz,n.xyz,-control-2.0,gBufferMax+1);
				outColor = vec4(vec3(1.0-shade),1.0);
				return;
			}
#ifndef VFX_DISTORTION
			vec2 uv = gl_FragCoord.xy / vec2(gBufferMax + 1);
#endif
			sceneColor.rgb = resolveCamera(sceneColor, centerPos, texel, gBufferMax, uv);
			if (sceneSky.w > 0.0) sceneColor.a = 1.0;
		}
#ifdef KAIJU_VIEWPORT_DISPLAY
		if (sceneSky.w <= 0.0 && !isOccupied(gBufferFlags(centerPos))) {
			float brightness = viewportBackground.w < 0.0 ? 1.0 : viewportBackground.w;
			sceneColor.rgb += viewportBackground.rgb * (brightness * (1.0-sceneColor.a));
			sceneColor.a = 1.0;
		}
		sceneColor.rgb = viewportGridOverlay(sceneColor.rgb,centerPos,vec2(gBufferMax + 1));
#endif
	} else {
		sceneColor *= fragColor;
	}
	// Composite the outline over the scene color, output is blended with
	// straight alpha so un-premultiply the result
	float alpha = outlineAlpha + sceneColor.a * (1.0 - outlineAlpha);
	vec3 color = outlineColor * outlineAlpha
		+ sceneColor.rgb * sceneColor.a * (1.0 - outlineAlpha);
	outColor = alpha > 0.0 ? vec4(color / alpha, alpha) : vec4(0.0);
}
