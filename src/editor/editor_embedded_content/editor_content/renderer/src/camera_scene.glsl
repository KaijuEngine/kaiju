#include "scene_raster.glsl"

ivec2 sceneTexel(ivec2 pixel) {
	return rasterTexel(pixel, textureSize(textures[1], 0));
}

float cameraDepth(vec4 pos) {
	return abs((view * vec4(pos.xyz, 1.0)).z);
}

#ifdef KAIJU_CAMERA_COMPUTE
// When traced GI supplies the bounce term, the three taps along a spoke
// only contribute their maximum elevation. Fetch them independently on
// a 1:1 raster. Border taps must still count as open sky.
float cameraHorizon(ivec2 center, ivec2 last, vec2 axis, vec3 steps,
		vec3 pos, vec3 normal, float invRadius2) {
	vec3 horizon = vec3(0);
	[[unroll]] for (int j = 0; j < 3; ++j) {
		ivec2 q = center + ivec2(round(axis * steps[j]));
		vec4 neighbor = texelFetch(textures[1], clamp(q, ivec2(0), last), 0);
		vec3 delta = neighbor.xyz - pos;
		float d2 = dot(delta, delta);
		float falloff = 1.0 - d2 * invRadius2;
		vec3 direction = delta * inversesqrt(max(d2, 1e-10));
		float elevation = (dot(normal, direction) - 0.06) * falloff * falloff;
		bool valid = all(lessThanEqual(uvec2(q), uvec2(last))) &&
			isOccupied(gBufferFlags(neighbor)) && d2 > 1e-10 && falloff > 0.0;
		horizon[j] = valid ? elevation : 0.0;
	}
	return max(0.0, max(horizon.x, max(horizon.y, horizon.z)));
}
#endif

// Resolve the current frame in linear HDR after temporal filtering, before fog or
// display transforms. Only opaque surfaces with a lit material participate.
vec3 indirectLighting(vec3 radiance, vec4 position, ivec2 texel, ivec2 gBufferMax) {
	if (!indirectEnabled() || !isOccupied(gBufferFlags(position))) return radiance;
	vec4 normal = texelFetch(textures[2], sceneTexel(texel), 0);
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
#ifdef KAIJU_CAMERA_COMPUTE
	if (bounceGain <= 0.0 && max(abs(postRuntime.x), abs(postRuntime.y)) <= 1.0) {
		for (int i = 0; i < 6; ++i, axis = turn * axis) {
			blocked += cameraHorizon(texel, gBufferMax, axis, steps, position.xyz, normal.xyz, invRadius2);
		}
	} else
#endif
	for (int i = 0; i < 6; ++i, axis = turn * axis) {
		float horizon = 0.0;
		for (int j = 0; j < 3; ++j) {
			ivec2 coord = texel + ivec2(round(axis * steps[j]));
			if (any(greaterThan(uvec2(coord), uvec2(gBufferMax)))) continue;
			vec4 neighbor = texelFetch(textures[1], sceneTexel(coord), 0);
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
				vec3 donorNormal = texelFetch(textures[2], sceneTexel(coord), 0).xyz;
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

#include "post.glsl"
#include "atmosphere.glsl"

vec3 sceneRadiance(vec4 scene, vec4 position, vec3 ray, vec2 uv) {
	if (atmoFog.w > 0.0) return atmosphereScene(scene,position,ray,uv);
	vec3 sky = mix(sceneHorizon.rgb, ray.y > 0.0 ? sceneSky.rgb : sceneGround.rgb, abs(ray.y));
	// Forward-scattered sunlight, with a separate half-degree solar disc.
	float mu = clamp(dot(ray, sceneSun.xyz), -1.0, 1.0);
	float phase = 1.0 / (1.0 + 64.0 * (1.0 - mu));
	sky += sceneSunRadiance.rgb * (0.18 * phase * phase);
	if (isOccupied(gBufferFlags(position))) {
		float distanceToSurface = length(position.xyz - cameraPosition.xyz);
		float transmittance = exp(-sceneSun.w * distanceToSurface);
		// Temporal coverage can leave some sky visible at a cutout edge.
		return mix(sky, scene.rgb + sky * (1.0 - scene.a), transmittance);
	}
	float disc = smoothstep(0.999983, 0.999994, mu);
	sky += sceneSunRadiance.rgb * (disc * 16.0);
#ifdef KAIJU_VIEWPORT_DISPLAY
	sky *= viewportBackground.w;
#endif
	// The OIT resolve can cover sky without writing opaque depth.
	return scene.rgb + sky * (1.0 - scene.a);
}

// A moving silhouette can cover two very different fog distances. Resolve
// each in linear light before applying the display curve once.
vec3 displayScene(vec4 scene, vec4 position, vec2 uv, float coverage) {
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
	vec3 linear = sceneRadiance(scene,position,ray,uv);
	if (coverage < 1.0) {
#ifdef KAIJU_VIEWPORT_DISPLAY
		if (viewportBackground.w < 0.0) return mix(viewportBackground.rgb, cameraDisplay(linear,uv), coverage);
#endif
		linear = mix(sceneRadiance(vec4(0),vec4(0),ray,uv), linear, coverage);
	}
	return cameraDisplay(linear,uv);
}

// Use the nearer occupied neighbor on each axis to avoid spanning a
// silhouette. Clamping at the raster edge can return the receiver itself.
vec3 contactTangent(vec3 p, ivec2 center, ivec2 axis, ivec2 last) {
	vec4 a = texelFetch(textures[1], max(center - axis, ivec2(0)), 0);
	vec4 b = texelFetch(textures[1], min(center + axis, last), 0);
	vec3 da = isOccupied(gBufferFlags(a)) ? p - a.xyz : vec3(0);
	vec3 db = isOccupied(gBufferFlags(b)) ? b.xyz - p : vec3(0);
	float la = dot(da, da), lb = dot(db, db);
	return la > 0.0 && (lb == 0.0 || la < lb) ? da : db;
}

// March from the visible surface toward the shadow-casting sun. Require
// agreement in world space to avoid dark halos from unrelated silhouettes.
float contactShadow(vec3 p, vec3 n, float reach, ivec2 pixel, ivec2 size) {
	vec3 sun = -lightInfos[int(sceneSunRadiance.w)-1].direction;
	if (reach <= 0.0 || dot(n, sun) <= 0.0) return 0.0;
	vec3 ray = sun * reach;
	vec4 start = projection * (view * vec4(p, 1.0));
	if (start.w <= 0.0) return 0.0;
	vec4 stepClip = projection * (view * vec4(ray, 0.0));
	// Trace on the active G-buffer grid even when the output is upscaled.
	vec2 raster = vec2(sceneTexel(size-1) + 1);
	float footprint = 2.0 * start.w / (abs(projection[1][1]) * raster.y);
	if (footprint >= reach * 0.25) return 0.0;

	// Aim for one tap per pixel on the longer axis. Keep the stride
	// continuous as the projected length crosses whole pixels.
	const int maxSteps = 32;
	float steps = float(maxSteps);
	vec4 endClip = start + stepClip;
	if (endClip.w > 0.0) {
		vec2 span = abs(endClip.xy / endClip.w - start.xy / start.w) * 0.5 * raster;
		steps = clamp(max(span.x, span.y), 8.0, float(maxSteps));
	}
	float thickness = max(footprint, reach * 0.08);
	float bias = max(0.002, footprint * 0.45);
	vec3 receiver = n;
	bool checkedPlane = false;
	float shade = 0.0;
	for (int i = 1; i < maxSteps; i++) {
		float t = float(i) / steps;
		float weight = 1.0 - t*t;
		if (weight <= shade) break; // Later hits can only contribute less.
		vec4 clip = start + t * stepClip;
		if (clip.w <= 0.0) break;
		vec2 uv = clip.xy / clip.w * 0.5 + 0.5;
		if (any(lessThan(uv,vec2(0))) || any(greaterThanEqual(uv,vec2(1)))) break;
		vec4 hit = texelFetch(textures[1], ivec2(uv * raster), 0);
		if (!isOccupied(gBufferFlags(hit))) continue;
		vec3 delta = hit.xyz - p;
		if (dot(delta, n) <= bias) continue;
		vec3 error = delta - t * ray;
		// Fade marginal hits without hiding a closer match farther along the ray.
		float confidence = 1.0 - smoothstep(0.0, thickness*thickness, dot(error,error));
		float candidate = weight * confidence;
		if (candidate <= shade) continue;
		// A tilted shading normal can put nearby coplanar taps above the
		// bias. Reconstruct the receiver plane once, only for possible hits.
		if (!checkedPlane) {
			ivec2 center = sceneTexel(pixel), last = ivec2(raster) - 1;
			vec3 dx = contactTangent(p, center, ivec2(1, 0), last);
			vec3 dy = contactTangent(p, center, ivec2(0, 1), last);
			vec3 face = cross(dx, dy);
			if (dot(face, face) > 1e-30) receiver = normalize(face);
			checkedPlane = true;
		}
		if (abs(dot(delta, receiver)) > bias) shade = candidate;
	}
	return shade * (1.0 - smoothstep(0.1,0.25,footprint/reach));
}

// Both the direct composite and the optional full-resolution camera chain
// resolve the same light, fog, exposure and display transform exactly once.
vec3 resolveCamera(vec4 scene, vec4 pos, ivec2 pixel, ivec2 last, vec2 uv) {
	float coverage = 1.0;
	// sceneSky.w == 2 marks a moving temporal view. Match the opaque
	// cutoff in temporal.comp so interpolation noise stays fully covered.
	if (sceneSky.w == 2.0 && scene.a > 0.0 && scene.a < 0.999) {
		// Only an occupied, partially covered neighbor can lend its
		// lighting to the exterior half of an edge. The temporal pass
		// excludes neighborhoods containing partial transparency.
		if (!isOccupied(gBufferFlags(pos))) {
			float nearest = 3.0;
			ivec2 center = pixel;
			for (int y = -1; y <= 1; ++y) {
				for (int x = -1; x <= 1; ++x) {
					float d = float(x*x+y*y);
					if (d == 0.0 || d >= nearest) continue;
					ivec2 tap = clamp(center + ivec2(x,y),ivec2(0),last);
					vec4 neighbor = texelFetch(textures[1], sceneTexel(tap), 0);
#ifdef KAIJU_CAMERA_COMPUTE
					// In a mixed view the color texture holds raw samples.
					// The temporal buffer owns the moving edge coverage.
					if (params.y > 0.) {
						if (!isOccupied(gBufferFlags(neighbor)) || temporalPixel(tap).a >= 0.999) continue;
					} else
#endif
					if (!isOccupied(gBufferFlags(neighbor)) || texelFetch(textures[0],tap,0).a >= 0.999) continue;
					nearest = d;
					pos = neighbor;
					pixel = tap;
				}
			}
		}
		if (isOccupied(gBufferFlags(pos))) {
			coverage = scene.a;
			scene /= coverage;
		}
	}
	if (sceneIndirect.w > 0.0 && sceneSunRadiance.w > 0.0 && isOccupied(gBufferFlags(pos))) {
		vec4 n = texelFetch(textures[2], sceneTexel(pixel), 0);
		float shade = contactShadow(pos.xyz, n.xyz, sceneIndirect.w, pixel, last+1);
		float directShare = indirectEnabled() ? 1.0-indirectResponse(n.w).x : 1.0;
		scene.rgb *= 1.0 - 0.65 * shade * directShare;
	}
	scene.rgb = indirectLighting(scene.rgb, pos, pixel, last);
	return sceneSky.w > 0.0 ? displayScene(scene, pos, uv, coverage) : scene.rgb;
}
