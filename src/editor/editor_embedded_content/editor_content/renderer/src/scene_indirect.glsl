// Reuse the normal target's FP16 alpha. Pack 14 bits into positive normal
// half floats, leaving zero for unlit surfaces and avoiding subnormals.
const vec3 indirectLuma = vec3(0.2126, 0.7152, 0.0722);

bool indirectEnabled() {
	return (sceneSky.w > 0.0 || skyParams.x > 0.0) && sceneIndirect.x > 0.0
		&& (sceneIndirect.y > 0.0 || sceneIndirect.z > 0.0
#ifdef KAIJU_RAY_SHADOWS
			// GI can replace the last screen-space term after ray AO has
			// requested the ambient share. Keep it for the ray pass.
			|| (shadowOrigins & 0x40000000u) != 0u
#endif
		);
}

float indirectMaterial(vec3 ambient, vec3 radiance, vec3 diffuse, float visibility) {
	if (!indirectEnabled()) return 0.0;
	float share = dot(ambient, indirectLuma) / max(dot(radiance, indirectLuma), 1e-6);
	float reflectance = dot(diffuse, indirectLuma);
	uint albedo = uint(round(sqrt(clamp(reflectance, 0.0, 1.0)) * 31.0));
	if (skyParams.x == 0.0)
		return round(clamp(share, 0.0, 1.0) * 63.0) * 32.0 + float(albedo);
	uint fraction = uint(round(clamp(share, 0.0, 1.0) * 31.0));
	uint visible = uint(round(clamp(visibility, 0.0, 1.0) * 15.0));
	return unpackHalf2x16(1024u + (visible << 10) + (fraction << 5) + albedo).x;
}

vec3 indirectResponse(float material) {
	if (skyParams.x == 0.0) {
		float albedo = mod(material, 32.0) / 31.0;
		return vec3(floor(material / 32.0) / 63.0, albedo * albedo, 1.0);
	}
	if (material <= 0.0) return vec3(0.0, 0.0, 1.0);
	uint data = packHalf2x16(vec2(material, 0.0)) - 1024u;
	float albedo = float(data & 31u) / 31.0;
	return vec3(float((data >> 5) & 31u) / 31.0, albedo * albedo, float(data >> 10) / 15.0);
}
