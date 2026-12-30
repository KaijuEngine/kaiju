#version 460

#define FRAGMENT_SHADER
#define KAIJU_PIXEL_GRID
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

layout(std430,binding=9) readonly buffer PostBuffer { uint postData[]; };
#include "selection_outline.glsl"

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

bool anyOutlineNearby(ivec2 texel, ivec2 size) {
	// A scaled raster maps each output tap separately. In that case keep
	// selectionCoverage's exact coordinate mapping.
	vec2 extent = abs(postRuntime.xy);
	if (outlineReach != 2 || (max(extent.x, extent.y) > 1.0 && any(notEqual(extent, vec2(size))))) {
		return true;
	}

	// Gather the flags at texel corners. Each axis covers [-2,-1],
	// [0,1] and [1,2]. Wrapping at a border can only add candidates.
	vec2 scale = 1.0 / vec2(size);
	vec3 dx = (vec3(texel.x) + vec3(-1, 1, 2)) * scale.x;
	vec3 dy = (vec3(texel.y) + vec3(-1, 1, 2)) * scale.y;
	uvec4 flags = floatBitsToUint(textureGather(textures[1], vec2(dx.x, dy.x), 3));
	flags |= floatBitsToUint(textureGather(textures[1], vec2(dx.y, dy.x), 3));
	flags |= floatBitsToUint(textureGather(textures[1], vec2(dx.z, dy.x), 3));
	flags |= floatBitsToUint(textureGather(textures[1], vec2(dx.x, dy.y), 3));
	flags |= floatBitsToUint(textureGather(textures[1], vec2(dx.y, dy.y), 3));
	flags |= floatBitsToUint(textureGather(textures[1], vec2(dx.z, dy.y), 3));
	flags |= floatBitsToUint(textureGather(textures[1], vec2(dx.x, dy.z), 3));
	flags |= floatBitsToUint(textureGather(textures[1], vec2(dx.y, dy.z), 3));
	flags |= floatBitsToUint(textureGather(textures[1], vec2(dx.z, dy.z), 3));
	return ((flags.x | flags.y | flags.z | flags.w) & outlineFlag) != 0u;
}

void main() {
	// Clip the world alone. Later UI layers still cover the full display.
	if (fragColor.a > 1.5 && pixelRect.z > 0.0 &&
		(any(lessThan(fragTexCoords, pixelRect.xy)) ||
		 any(greaterThanEqual(fragTexCoords, pixelRect.zw)))) {
		outColor = vec4(0.0, 0.0, 0.0, 1.0);
		return;
	}
	ivec2 gBufferMax = textureSize(textures[1], 0) - 1;
#ifdef KAIJU_VIEWPORT_DISPLAY
	// Faster Stage previews share a smaller grid for geometry and color.
	// Only the final blit expands it to the full viewport.
	bool reducedPreview = postLens.w < 0.0;
	if (reducedPreview) gBufferMax = ivec2(screenSize) - 1;
#endif
	ivec2 texel = clamp(ivec2(gl_FragCoord.xy), ivec2(0), gBufferMax);
#ifdef VFX_DISTORTION
	// Sample the scene after temporal resolve. Keep the G-buffer, indirect
	// lighting and sky ray aligned. Never displace UI or editor overlays.
	vec2 uv = fragTexCoords;
	if (fragColor.a > 1.5) {
		vec2 offset = texelFetch(textures[3], sceneTexel(texel), 0).rg;
		vec2 pixel = clamp(gl_FragCoord.xy + clamp(offset, -64., 64.),
		                   vec2(.5), vec2(gBufferMax) + .5);
		texel = ivec2(pixel);
		uv = pixel / vec2(gBufferMax + 1);
	}
#endif
	vec4 centerPos = texelFetch(textures[1], sceneTexel(texel), 0);
	// The integer part selects the display image. A nonzero fraction
	// gives the number of stationary samples in the trailing outline mask.
	int samples = int(fract(postLens.w) * 16.0);
	float outlineAlpha;
	if (fragColor.a > 1.5 && samples > 0) {
		ivec2 size = gBufferMax + 1;
		int offset = postData.length() - size.x * size.y;
		uint mask = postData[offset + texel.y * size.x + texel.x];
		uint pairs = (mask & 0x0f0f0f0fu) + ((mask >> 4u) & 0x0f0f0f0fu);
		uint sum = (pairs & 65535u) + (pairs >> 16u);
		outlineAlpha = float((sum & 255u) + (sum >> 8u)) / (15.0 * float(samples));
	} else {
		outlineAlpha = anyOutlineNearby(texel, textureSize(textures[1], 0))
			? selectionCoverage(texel, gBufferMax, centerPos) : 0.0;
	}
#ifdef KAIJU_VIEWPORT_DISPLAY
	if (viewportScale.w > 0.0) outlineAlpha = 0.0;
#endif
#ifdef VFX_DISTORTION
	vec2 colorUV = uv;
#ifdef KAIJU_VIEWPORT_DISPLAY
	if (reducedPreview) colorUV = clamp(uv * screenSize, vec2(.5), screenSize - .5) / vec2(textureSize(textures[0], 0));
#endif
	vec4 sceneColor = texture(textures[0], colorUV);
#else
#ifdef KAIJU_VIEWPORT_DISPLAY
	vec4 sceneColor = reducedPreview ? texelFetch(textures[0], texel, 0) : texture(textures[0], fragTexCoords);
#else
	vec4 sceneColor = texture(textures[0], fragTexCoords);
#endif
#endif
	if (fragColor.a < 0.0) {
		outColor = sceneColor.a > 0.0 ? vec4(sceneColor.rgb/sceneColor.a,sceneColor.a) : vec4(0.0);
		return;
	}
	if (fragColor.a > 1.5) {
#ifdef KAIJU_VIEWPORT_DISPLAY
		float oitCoverage = isOccupied(gBufferFlags(centerPos)) ? 0.0 : clamp(sceneColor.a, 0.0, 1.0);
#endif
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
				vec4 n = texelFetch(textures[2], sceneTexel(texel), 0);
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
		sceneColor.rgb = viewportGridOverlay(sceneColor.rgb,centerPos,vec2(gBufferMax + 1),oitCoverage);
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
