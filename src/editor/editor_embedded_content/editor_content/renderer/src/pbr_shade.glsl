// Final radiance and G-buffer channels for both native and compiled surfaces.
// Call inside main after resolving all surface inputs and the view vector.
#if defined(KAIJU_SURFACE_CHART) && !defined(KAIJU_NO_SURFACE_GI)
// The vertex stage supplies zero bounds for all non-chart modes.
// Issue the cache lookup before the independent direct light loop.
vec3 cacheIncident = vec3(0.);
#ifdef KAIJU_SURFACE_TILE_ONLY
if (surfaceGI.words.length() > 4) {
    if (surfaceGI.words[2] == 0x54494c31u) {
        if (surfaceGI.words[0] == 1u && !gl_HelperInvocation)
            cacheIncident = subpassLoad(giIncidentTile).rgb;
    } else if (surfaceGI.words[2] == giChartTag) {
        cacheIncident = giChartIncident(giVertexIncident.xy, giChartBounds);
    }
}
#elif defined(KAIJU_SURFACE_RELAY_ONLY)
if (surfaceGI.words.length() > 4) {
    uint tag = surfaceGI.words[2];
    if (tag == 0x524c5931u) {
        uint shape = surfaceGI.words[0];
        uvec2 dims = uvec2(shape&65535u,shape>>16);
        uvec2 pixel = uvec2(gl_FragCoord.xy);
        uint count = uint(surfaceGI.words.length());
        if (all(lessThan(pixel,dims)) && count >= dims.x*dims.y) {
            uint b = surfaceGI.words[count-dims.x*dims.y+pixel.y*dims.x+pixel.x];
            cacheIncident = vec3(b&511u,(b>>9)&511u,(b>>18)&511u) * uintBitsToFloat(((b>>27)+103u)<<23);
        }
    } else if (tag == giChartTag) {
        cacheIncident = giChartIncident(giVertexIncident.xy, giChartBounds);
    }
}
#elif defined(KAIJU_SURFACE_CHART_ONLY)
// Isolated affine receiver builds have no other interpretation of the
// descriptor. A short binding still means no contribution.
if (surfaceGI.words.length() > 4)
    cacheIncident = giChartIncident(giVertexIncident.xy, giChartBounds);
#else
if (surfaceGI.words.length() > 4 && surfaceGI.words[2] == giCacheTag)
    cacheIncident = giCacheLight(fragPos);
#endif
#endif
vec3 Lo = vec3(0.0);
vec3 ambient = pbrEnvironment(albedo, N, V, metallic, roughness, occlusion, transmission);

pbrAccumulateLights(fragLightIds, albedo, N, V,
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
#if !defined(OIT) && !defined(KAIJU_ADDITIVE)
// The screen occlusion pass scales the whole pixel by a quantized
// ambient share. Keep that share fixed when adding independent light.
vec3 responseAmbient = ambient;
#endif
#if !defined(OIT) && !defined(KAIJU_ADDITIVE) && !defined(KAIJU_NO_SURFACE_GI)
#ifdef KAIJU_DRAW_LATTICE_MASK
bool drawLattice = (flatMaps.mask & 16u) != 0u;
#else
const bool drawLattice = false;
#endif
#ifdef MASKED
// The mapped patch path also tests base-map coverage during ray traversal.
if (surfaceGI.words.length() > 4 && (surfaceGI.words[2]==0x53475032u || surfaceGI.words[2]==0x53475031u)) {
#else
if (surfaceGI.words.length() > 4) {
#endif
	vec3 f0 = mix(vec3(0.04), albedo, metallic);
	vec3 spec = pbrEnvironmentFresnel(f0, clamp(dot(N,V), 0.0, 1.0), roughness);
#if defined(KAIJU_SURFACE_CHART_ONLY) || defined(KAIJU_SURFACE_RELAY_ONLY) || defined(KAIJU_SURFACE_TILE_ONLY)
	vec3 incident = cacheIncident;
#else
	vec3 incident;
#ifdef KAIJU_SURFACE_LATTICE
	if (drawLattice || surfaceGI.words[2] == 0u) {
		incident = giVertexIncident;
	} else
#endif
#ifdef KAIJU_SURFACE_CHART
	if (surfaceGI.words[2] == giVisibleTag) {
        uvec2 size = uvec2(surfaceGI.words[1], surfaceGI.words[3]);
        uvec2 xy = uvec2(gl_FragCoord.xy);
        incident = vec3(0.);
        if (all(lessThan(xy, size)) && all(lessThanEqual(size,uvec2(8192))) &&
            size.x*size.y <= (uint(surfaceGI.words.length())-4u)/2u) {
            uint at = 4u + size.x*xy.y + xy.x;
            incident = vec3(unpackHalf2x16(surfaceGI.words[at]),
                unpackHalf2x16(surfaceGI.words[at+size.x*size.y]).x);
        }
    } else if (surfaceGI.words[2] == giCacheTag) {
        incident = cacheIncident;
    } else if (surfaceGI.words[2] == giPieceTag) {
        incident = giPieceLight(fragPos);
    } else if (surfaceGI.words[2] == giChartTag) {
		incident = giChartIncident(giVertexIncident.xy, giChartBounds);
	} else
#endif
	{
		incident = giIncident(fragPos, N);
	}
#endif
	vec3 bounced = incident * (1.0-spec) * (1.0-metallic) * albedo;
#ifdef KAIJU_DRAW_LATTICE_MASK
	bool indirectOnly = drawLattice ? (flatMaps.mask & 32u) != 0u : surfaceGI.words[0] == 3u;
#else
#if defined(KAIJU_SURFACE_RELAY_ONLY) || defined(KAIJU_SURFACE_TILE_ONLY)
	const bool indirectOnly = false;
#else
	bool indirectOnly = surfaceGI.words[0] == 3u;
#endif
#endif
	if (indirectOnly) {
#if defined(KAIJU_SURFACE_PROBE) && defined(KAIJU_SURFACE_CHART)
		// Invert writePieceTables' relative rectangle offset offline.
		// The first 32 columns calibrate each code after presentation.
		if (surfaceGI.words[2] == giPieceTag) {
			uint a = giChartBounds.x;
			uint id = a == 0u ? 0u : surfaceGI.words[a+11u]/12u;
			uint flags = giProbeBranch;
			if (any(greaterThan(incident,vec3(0)))) flags |= 8u;
			if (any(greaterThan(bounced,vec3(0)))) flags |= 16u;
			vec3 code = vec3(id&31u,(id>>5u)&31u,flags);
			if (gl_FragCoord.x < 32.) code = vec3(floor(gl_FragCoord.x));
			vec3 level = (code+1.)/34.;
			bounced = level*level*0.7;
		}
#endif
		ambient = bounced;
		responseAmbient = bounced;
		Lo = vec3(0);
		emission = vec3(0);
	} else {
		ambient += bounced;
	}
}
#endif
vec3 color = skyTint.w > 0.0 ? diagnostic : pbrFinalColor(ambient, Lo, emission);
#if !defined(OIT) && !defined(KAIJU_ADDITIVE)
vec3 responseColor = skyTint.w > 0.0 ? diagnostic : pbrFinalColor(responseAmbient, Lo, emission);
outNormal.w = indirectMaterial(responseAmbient, responseColor, albedo * ((1.0 - metallic) * occlusion), localResponse);
#endif
