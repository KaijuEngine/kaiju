// Final radiance and G-buffer channels for both native and compiled surfaces.
// Call inside main after resolving all surface inputs and the view vector.
vec3 Lo = vec3(0.0);
vec3 ambient = pbrEnvironment(albedo, N, V, metallic, roughness, occlusion, transmission);

pbrAccumulateLights(albedo, N, V,
	metallic, roughness, occlusion, transmission, Lo, ambient);

float localResponse = 1.0;
vec3 diagnostic = vec3(0);
if (skyParams.x > 0.0) {
	vec4 field = skyVisibility(fragPos, N);
	vec3 bent = normalize(field.xyz * 2.0 - 1.0);
	float directional = clamp(field.w + dot(N.xz, bent.xz) * min(field.w, 1.0 - field.w), 0.0, 1.0);
	float visibility = mix(1.0, directional, skyParams.y);
	float light = mix(skyParams.z, skyParams.w, visibility);
	// Material AO already attenuated ambient. For overlapping blockers
	// use the stronger attenuation and leave direct lights and emission alone.
	float gain = light >= skyParams.w ? light : min(skyParams.w, light / max(occlusion, 1e-5));
	ambient *= skyTint.rgb * gain;
	localResponse = min(visibility, occlusion);
	diagnostic = skyTint.w == 1.0 ? vec3(field.w) :
		skyTint.w == 2.0 ? bent * 0.5 + 0.5 : vec3(1.0 - localResponse);
}
float probeMode = -sceneIndirect.z;
bool useVertexProbe = probeMode >= vertexProbeMode;
if (useVertexProbe) probeMode -= vertexProbeMode;
if (probeMode > 0. && skyTint.w <= 0.) {
	vec4 probe = vec4(0.);
	if (useVertexProbe)
		probe = vertexProbe;
	else if ((fragFlags & 4u) == 0u)
		probe = bakedIrradiance(fragPos,N);
	vec3 bounce = probe.rgb * mod(probeMode,32.);
	if (probeMode > 64.)
		diagnostic = vec3(1.-probe.a,probe.a,0.);
	else if (probeMode > 32.)
		diagnostic = bounce;
	else
		ambient += bounce * albedo * ((1.-metallic)*(1.-transmission)*occlusion);
}
vec3 color = skyTint.w > 0.0 || probeMode > 32. ? diagnostic : pbrFinalColor(ambient, Lo, emission);
#if !defined(OIT) && !defined(KAIJU_ADDITIVE)
outNormal.w = indirectMaterial(ambient, color, albedo * ((1.0 - metallic) * occlusion), localResponse);
#endif
#ifdef KAIJU_RAY_SHADOWS
// Two six-bit luminance shares in spare G-buffer flag bits. Preserve
// selection/group (0, 8..22), transmission (1) and occupancy (30).
// Bit 31 distinguishes this encoding from custom or old materials.
if (any(greaterThan(rayDirect, vec2(0.0)))) {
	float total = dot(rayLuma, ambient + Lo + emission);
	uvec2 share = uvec2(round(63.0 * clamp(rayDirect / max(total, 1e-7), 0.0, 1.0)));
	outPosition.w = uintBitsToFloat(0xc0000000u | (fragFlags & 0x007fff03u)
		| (share.x << 2u) | (share.y << 23u));
}
packRayReceiver(roughness, metallic, albedo * occlusion);
#endif
