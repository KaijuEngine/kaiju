#ifndef KAIJU_REFLECTION_SAMPLING
#define KAIJU_REFLECTION_SAMPLING
// The endpoints of each octahedral grid include the folds, so bilinear
// filtering never crosses into the next packed level. The four corners
// all represent -Y. Rotation is baked into sine/cosine on the CPU.
vec2 reflectionUV(vec3 axis, vec4 settings) {
	vec2 v = mat2(settings.z, -settings.y, settings.y, settings.z) * axis.xz;
	v /= abs(v.x) + abs(v.y) + abs(axis.y);
	if (axis.y < 0.0) v = (1.0 - abs(v.yx)) * mix(vec2(-1.0), vec2(1.0), greaterThanEqual(v, vec2(0.0)));
	return clamp(0.5 + 0.5 * v, 0.0, 1.0);
}

vec3 unpackReflection(uint p) {
	vec3 rgb = vec3((uvec3(p) >> uvec3(0,9,18)) & 511u);
	return rgb * uintBitsToFloat(((p >> 27) + 103u) << 23);
}

vec3 reflectionRGB(int index) {
	return unpackReflection(reflectionTexels[index >> 2][index & 3]);
}

vec3 reflectionLevel(int start, int side, vec2 uv) {
	vec2 coord = uv * float(side - 1);
	ivec2 cell = min(ivec2(coord), ivec2(side - 2));
	vec2 f = coord - vec2(cell);
	int i = start + cell.y * side + cell.x;
	return mix(mix(reflectionRGB(i), reflectionRGB(i+1), f.x),
		mix(reflectionRGB(i+side), reflectionRGB(i+side+1), f.x), f.y);
}

#endif
