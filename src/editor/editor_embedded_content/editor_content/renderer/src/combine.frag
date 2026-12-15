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

float cameraDepth(vec4 pos) {
	return abs((view * vec4(pos.xyz, 1.0)).z);
}

// Resolve the current frame in linear HDR after temporal filtering, before fog or
// display transforms. Only opaque surfaces with a lit material participate.
vec3 indirectLighting(vec3 radiance, vec4 position, ivec2 texel, ivec2 gBufferMax) {
	if (!indirectEnabled() || !isOccupied(gBufferFlags(position))) return radiance;
	vec4 normal = texelFetch(textures[2], texel, 0);
	vec3 response = indirectResponse(normal.w);
	float bounceGain = response.y * max(sceneIndirect.z, 0.0);
	if (response.x * sceneIndirect.y <= 0.0 && bounceGain <= 0.0) return radiance;

	float radius = sceneIndirect.x;
	float depth = mix(max(cameraDepth(position), 1e-4), 1.0, cameraPosition.w);
	float pixels = radius * abs(projection[1][1]) * float(gBufferMax.y + 1) * 0.5 / depth;
	if (pixels <= 1.0) return radiance;
	float invRadius2 = 1.0 / (radius * radius);
	// Six fixed azimuths keep static views stable. Concentrate taps near the
	// contact and cap the footprint for surfaces very close to the camera.
	float reach = min(pixels, 48.0);
	vec3 steps = max(vec3(1.0, 2.0, 3.0), reach * vec3(0.06, 0.30, 0.78));
	vec2 axis = vec2(0.965926, 0.258819);
	const mat2 turn = mat2(0.5, 0.866025, -0.866025, 0.5);
	float blocked = 0.0;
	vec3 bounce = vec3(0.0);
	for (int i = 0; i < 6; ++i, axis = turn * axis) {
		float horizon = 0.0;
		for (int j = 0; j < 3; ++j) {
			ivec2 coord = texel + ivec2(round(axis * steps[j]));
			if (any(greaterThan(uvec2(coord), uvec2(gBufferMax)))) continue;
			vec4 neighbor = texelFetch(textures[1], coord, 0);
			if (!isOccupied(gBufferFlags(neighbor))) continue;
			vec3 delta = neighbor.xyz - position.xyz;
			float d2 = dot(delta, delta);
			// Reject unrelated silhouettes in world space. The bias suppresses
			// grazing self-occlusion on flat and lightly bumped surfaces.
			float falloff = 1.0 - d2 * invRadius2;
			if (falloff <= 0.0 || d2 <= 1e-10) continue;
			vec3 direction = delta * inversesqrt(d2);
			float elevation = (dot(normal.xyz, direction) - 0.06) * falloff * falloff;
			if (elevation <= horizon) continue;
			// Only the newly covered portion of the hemisphere contributes.
			// Bound donor luminance so specular highlights cannot dominate.
			if (bounceGain > 0.0) {
				vec3 donorNormal = texelFetch(textures[2], coord, 0).xyz;
				float facing = max(0.0, -dot(donorNormal, direction));
				vec3 donor = texelFetch(textures[0], coord, 0).rgb;
				donor *= 4.0 / max(4.0, dot(donor, indirectLuma));
				bounce += donor * (facing * (elevation - horizon));
			}
			horizon = elevation;
		}
		blocked += horizon;
	}
	// Misses see open sky, including samples off screen. Renormalizing by
	// the hit count would create dark fringes along silhouettes.
	float weight = smoothstep(1.0, 3.0, pixels) / 6.0;
	// Apply only occlusion beyond the amount already in the PBR output.
	float local = clamp(sceneIndirect.y * weight * blocked, 0.0, 1.0);
	float extra = max(0.0, local - (1.0 - response.z));
	float attenuation = response.x * extra / max(response.z, 1.0 / 15.0);
	return radiance * (1.0 - attenuation) + bounce * (bounceGain * weight);
}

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

layout(std430,binding=9) readonly buffer PostBuffer { uint postData[]; };
#include "post.glsl"
#include "atmosphere.glsl"
#ifdef KAIJU_VIEWPORT_DISPLAY
#include "viewport_grid.glsl"
#endif

// The forward pass writes linear light into the floating-point scene target.
// Apply aerial perspective and the display transform once, after OIT resolve
// and before the selection outline or any display-referred UI layers.
vec3 displayScene(vec4 scene, vec4 position, vec2 uv) {
#ifdef KAIJU_VIEWPORT_DISPLAY
	// An editor swatch is already in display space. Keep it out of exposure,
	// the color grade and fog, retaining any OIT coverage over the background.
	if (viewportBackground.w < 0.0 && !isOccupied(gBufferFlags(position))) {
		float a = clamp(scene.a, 0.0, 1.0);
		if (a == 0.0 && all(equal(scene.rgb,vec3(0)))) return viewportBackground.rgb;
		float weight = a > 0.0 ? a : 1.0;
		return viewportBackground.rgb*(1.0-a) + cameraDisplay(scene.rgb/weight,uv)*weight;
	}
#endif
	vec2 ndc = uv * 2.0 - 1.0;
	vec2 slope = (ndc + projection[2].xy) / vec2(projection[0][0], projection[1][1]);
	vec3 ray = normalize(transpose(mat3(view)) * vec3(slope * (1.0 - cameraPosition.w), -1.0));
	if (atmoFog.w > 0.0) return cameraDisplay(atmosphereScene(scene,position,ray,uv),uv);
	vec3 sky = mix(sceneHorizon.rgb, ray.y > 0.0 ? sceneSky.rgb : sceneGround.rgb, abs(ray.y));
	// Forward-scattered sunlight, with a separate half-degree solar disc.
	float mu = clamp(dot(ray, sceneSun.xyz), -1.0, 1.0);
	float phase = 1.0 / (1.0 + 64.0 * (1.0 - mu));
	sky += sceneSunRadiance.rgb * (0.18 * phase * phase);
	vec3 linear;
	if (isOccupied(gBufferFlags(position))) {
		float distanceToSurface = length(position.xyz - cameraPosition.xyz);
		float transmittance = exp(-sceneSun.w * distanceToSurface);
		// Temporal coverage can leave some sky visible at a cutout edge.
		linear = mix(sky, scene.rgb + sky * (1.0 - scene.a), transmittance);
	} else {
		float disc = smoothstep(0.999983, 0.999994, mu);
		sky += sceneSunRadiance.rgb * (disc * 16.0);
#ifdef KAIJU_VIEWPORT_DISPLAY
		sky *= viewportBackground.w;
#endif
		// The OIT resolve can cover sky without writing opaque depth.
		linear = scene.rgb + sky * (1.0 - scene.a);
	}
	return cameraDisplay(linear,uv);
}

// March from the visible surface toward the shadow-casting sun. Require
// agreement in world space to avoid dark halos from unrelated silhouettes.
float contactShadow(vec3 p, vec3 n, float reach, ivec2 size) {
	vec3 sun = -lightInfos[int(sceneSunRadiance.w)-1].direction;
	if (reach <= 0.0 || dot(n, sun) <= 0.0) return 0.0;
	vec4 start = projection * (view * vec4(p, 1.0));
	vec4 stepClip = projection * (view * vec4(sun * reach, 0.0));
	float footprint = 2.0 * start.w / (abs(projection[1][1]) * float(size.y));
	if (footprint > reach * 0.25) return 0.0;
	for (int i = 1; i <= 8; i++) {
		float t = float(i) / 8.0;
		vec4 clip = start + t * stepClip;
		vec2 uv = clip.xy / clip.w * 0.5 + 0.5;
		if (clip.w <= 0.0 || any(lessThan(uv,vec2(0))) || any(greaterThanEqual(uv,vec2(1)))) break;
		vec4 hit = texelFetch(textures[1], ivec2(uv * vec2(size)), 0);
		if (!isOccupied(gBufferFlags(hit))) continue;
		vec3 delta = hit.xyz - p;
		vec3 error = delta - sun * (reach * t);
		float thickness = max(footprint, reach * 0.08);
		if (dot(delta,n) > max(0.002, footprint*0.45) && dot(error,error) < thickness*thickness)
			return (1.0 - t*t) * (1.0 - smoothstep(0.1,0.25,footprint/reach));
	}
	return 0.0;
}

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
		if (skyTint.w > 0.0) { outColor=vec4(sceneColor.rgb,1); return; }
		float control = sceneIndirect.w;
		if (control != 0.0 && sceneSunRadiance.w > 0.0 && isOccupied(gBufferFlags(centerPos))) {
			if (control == -1.0) {
				outColor = vec4(mix(cascadeTint(centerPos),clamp(sceneColor.rgb,0.0,1.0),0.32),1.0);
				return;
			}
			vec4 n = texelFetch(textures[2], texel, 0);
			float shade = contactShadow(centerPos.xyz,n.xyz,control < 0.0 ? -control-2.0 : control,gBufferMax+1);
			if (control < 0.0) {
				outColor = vec4(vec3(1.0-shade),1.0);
				return;
			}
			float directShare = indirectEnabled() ? 1.0-indirectResponse(n.w).x : 1.0;
			sceneColor.rgb *= 1.0 - 0.65 * shade * directShare;
		}
		sceneColor.rgb = indirectLighting(sceneColor.rgb, centerPos, texel, gBufferMax);
		if (sceneSky.w > 0.0) {
#ifdef VFX_DISTORTION
			sceneColor = vec4(displayScene(sceneColor, centerPos, uv), 1.0);
#else
			sceneColor = vec4(displayScene(sceneColor, centerPos, gl_FragCoord.xy / vec2(gBufferMax + 1)), 1.0);
#endif
		}
#ifdef KAIJU_VIEWPORT_DISPLAY
		else if (!isOccupied(gBufferFlags(centerPos))) {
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
