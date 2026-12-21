#include "reflection_sampling.glsl"

vec2 reflectionAB(int index) {
	return unpackUnorm2x16(reflectionBRDF[index >> 2][index & 3]);
}

vec3 reflectionFresnel(vec3 f0, float nv, float roughness) {
	vec2 coord = vec2(sqrt(nv) * 15.0, roughness * 7.0);
	ivec2 cell = min(ivec2(coord), ivec2(14,6));
	vec2 f = coord - vec2(cell);
	int i = cell.y * 16 + cell.x;
	vec2 ab = mix(mix(reflectionAB(i),reflectionAB(i+1),f.x),
		mix(reflectionAB(i+16),reflectionAB(i+17),f.x),f.y);
	vec3 single = f0 * ab.x + ab.y;
	// Recycle energy lost to multiple scattering between microfacets.
	// Average Schlick reflectance over the hemisphere is F0 + (1-F0)/21.
	float missing = max(0.0, 1.0 - ab.x - ab.y);
	vec3 average = f0 + (1.0 - f0) / 21.0;
	return min(vec3(1.0), single / max(vec3(1e-5), 1.0 - average * missing));
}

void reflectionSample(int base, vec4 settings, vec3 normal, vec3 ray,
	float roughness, float transmission, out vec3 diffuse, out vec3 specular) {
	vec2 uv = reflectionUV(ray, settings);
	vec3 middle = reflectionLevel(base + 100, 8, uv);
	if (roughness < 0.6) {
		specular = mix(reflectionLevel(base, 10, uv), middle, max(0.0, (roughness-0.24)/0.36));
	} else {
		specular = mix(middle, reflectionLevel(base + 164, 5, uv), (roughness-0.6)/0.4);
	}
	diffuse = reflectionLevel(base + 164, 5, reflectionUV(normal, settings));
#ifdef MASKED
	if (transmission > 0.0) {
		vec3 back = reflectionLevel(base + 164, 5, reflectionUV(-normal, settings));
		diffuse = mix(diffuse, back, transmission);
	}
#endif
}

void reflectionLighting(vec3 pos, vec3 normal, vec3 ray, float roughness,
	float transmission, inout vec3 irradiance, inout vec3 reflected) {
	if (reflectionMap.w > 0.0) {
		reflectionSample(0, reflectionMap, normal, ray, roughness, transmission, irradiance, reflected);
	}
	// Blend all overlapping probes as a partition of unity. Their order
	// must not change the result when an inactive probe is removed.
	if (reflectionSettings.w > 0.0) {
		float weight = 0.0;
		vec3 totalD = vec3(0.0), totalS = vec3(0.0);
		for (int i = 0; i < int(reflectionSettings.w); i++) {
			vec4 bound = reflectionProbes[i];
			vec3 delta = pos - bound.xyz;
			float d2 = dot(delta, delta);
			if (d2 >= bound.w * bound.w) continue;
			float w = 1.0 - smoothstep(0.5, 1.0, sqrt(d2) / bound.w);
			vec3 d, s;
			reflectionSample(192 * (i+1), reflectionProbeSettings[i], normal, ray, roughness, transmission, d, s);
			weight += w;
			float gain = w * reflectionProbeSettings[i].x;
			totalD += gain * d;
			totalS += gain * s;
		}
		irradiance = max(0.0, 1.0-weight) * irradiance + totalD / max(1.0, weight);
		reflected = max(0.0, 1.0-weight) * reflected + totalS / max(1.0, weight);
	}
	irradiance *= reflectionMap.x;
	reflected *= reflectionMap.x;
}
