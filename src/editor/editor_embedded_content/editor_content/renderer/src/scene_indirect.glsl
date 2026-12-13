// The single-sample normal target has one free FP16 component. Integers
// through 2047 are exact, so store a 6-bit ambient share of outgoing light
// and a 5-bit diffuse reflectance. Zero leaves unlit surfaces untouched.
const vec3 indirectLuma = vec3(0.2126, 0.7152, 0.0722);

bool indirectEnabled() {
	return sceneSky.w > 0.0 && sceneIndirect.x > 0.0
		&& (sceneIndirect.y > 0.0 || sceneIndirect.z > 0.0);
}

float indirectMaterial(vec3 ambient, vec3 radiance, vec3 diffuse) {
	if (!indirectEnabled()) return 0.0;
	float share = dot(ambient, indirectLuma) / max(dot(radiance, indirectLuma), 1e-6);
	float reflectance = dot(diffuse, indirectLuma);
	return round(clamp(share, 0.0, 1.0) * 63.0) * 32.0
		+ round(sqrt(clamp(reflectance, 0.0, 1.0)) * 31.0);
}

vec2 indirectResponse(float material) {
	float reflectance = mod(material, 32.0) / 31.0;
	return vec2(floor(material / 32.0) / 63.0, reflectance * reflectance);
}
