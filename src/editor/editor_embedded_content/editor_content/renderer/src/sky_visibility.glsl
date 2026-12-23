// RGBA8 bent direction and unoccluded solid angle, two camera-centred cascades.
#if !defined(OIT) && !defined(KAIJU_ADDITIVE) && !defined(MASKED) && !defined(KAIJU_NO_SURFACE_GI)
#include "surface_gi.glsl"
#endif
layout(std430, set=0, binding=8) readonly buffer SkyProbes {
	uint probes[];
} skyProbes;

vec4 skyRow(int a, float t) {
	return mix(unpackUnorm4x8(skyProbes.probes[a]), unpackUnorm4x8(skyProbes.probes[a+1]), t);
}

vec4 skySampleGrid(vec3 cell, int level, int n) {
	vec3 q = clamp(cell - 0.5, vec3(0), vec3(float(n) - 1.001));
	ivec3 k = ivec3(q);
	vec3 f = fract(q);
	int a = 16 + level*n*n*n + k.x + n*(k.y + n*k.z);
	vec4 z0 = mix(skyRow(a, f.x), skyRow(a+n, f.x), f.y);
	a += n*n;
	vec4 z1 = mix(skyRow(a, f.x), skyRow(a+n, f.x), f.y);
	return mix(z0, z1, f.z);
}

float skyCoverage(vec3 p, float n) {
	vec3 edge = min(p, vec3(n) - p);
	return smoothstep(1.0, n*0.21, min(edge.x, min(edge.y, edge.z)));
}

vec4 skyVisibility(vec3 pos, vec3 normal) {
	int n = int(skyParams.x);
	// Rays start one cell above the probe. Never interpolate a probe below
	// the receiver cell, even at a grid boundary or on a normal-mapped floor.
	vec3 offset = vec3(normal.x*0.3, 0.5, normal.z*0.3);
	vec3 coarse = (pos - skyGrids[1].xyz) * skyGrids[1].w + offset;
	float farWeight = skyCoverage(coarse, float(n));
	vec4 clearSky = vec4(.5, 1, .5, 1);
	if (farWeight <= 0.0) return clearSky;
	vec4 sky = mix(clearSky, skySampleGrid(coarse, 1, n), farWeight);
	vec3 fine = (pos - skyGrids[0].xyz) * skyGrids[0].w + offset;
	float nearWeight = skyCoverage(fine, float(n));
	if (nearWeight > 0.0) {
		vec4 detail = skySampleGrid(fine, 0, n);
		// Preserve distant roof coverage without multiplying the two estimates.
		detail.w = min(detail.w, mix(sky.w, 1.0, .3));
		sky = mix(sky, detail, nearWeight);
	}
	return sky;
}
