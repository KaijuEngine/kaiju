#include "surface_gi_buffer.glsl"

vec3 giCacheVector(uint i) {
	return uintBitsToFloat(uvec3(surfaceGI.words[i],surfaceGI.words[i+1u],surfaceGI.words[i+2u]));
}

vec3 giVertexLookup() {
	giChartBounds = uvec2(0);
	giCacheU = vec4(0);
	giCacheV = vec4(0);
	uint count = uint(surfaceGI.words.length());
	if (count <= 4u) return vec3(0);
	uint vertex = uint(gl_VertexIndex);
	uint kind = surfaceGI.words[2];
#ifdef KAIJU_SURFACE_CHART_ONLY
	if (kind != giChartTag) return vec3(0);
#else
#ifdef KAIJU_SURFACE_TILE_ONLY
	if (kind == 0x54494c31u) {
#elif defined(KAIJU_SURFACE_RELAY_ONLY)
	if (kind == 0x524c5931u) {
#else
	if (kind == giPieceTag) {
#endif
		uint i = uint(gl_InstanceIndex);
		if (i < surfaceGI.words[1] && vertex < surfaceGI.words[3]) {
			uint base = surfaceGI.words[4u+i];
			uint local = surfaceGI.words[base+1u+vertex];
			uint a = base + surfaceGI.words[base] + 12u*local;
			vec3 origin = giCacheVector(a);
			giChartBounds = uvec2(a, floatBitsToUint(origin.z));
			giCacheU = vec4(giCacheVector(a+4u),origin.x);
			giCacheV = vec4(giCacheVector(a+8u),origin.y);
		}
		return vec3(0);
	}
#if defined(KAIJU_SURFACE_RELAY_ONLY) || defined(KAIJU_SURFACE_TILE_ONLY)
	return vec3(0);
#endif
	if (kind == giCacheTag) {
		uint i = uint(gl_InstanceIndex);
		if (i < surfaceGI.words[1]) {
			uint base = surfaceGI.words[3];
			uint local = surfaceGI.words[surfaceGI.words[4]+vertex];
			uint a = base + 8u + 12u*(surfaceGI.words[5u+i]+local);
			vec3 o = giCacheVector(a);
			vec3 u = giCacheVector(a+4u);
			vec3 v = giCacheVector(a+8u);
			giCacheU = vec4(u,-dot(o,u));
			giCacheV = vec4(v,-dot(o,v));
			uint dims = surfaceGI.words[a+7u] | (surfaceGI.words[a+11u]<<16u);
			if (surfaceGI.words[base]!=0u)
				giChartBounds = uvec2(base+surfaceGI.words[base+1u]+4u*surfaceGI.words[a+3u],dims);
		}
		return vec3(0);
	}
#endif
	if (kind == giChartTag) {
		// Each visible instance points at a whole remapped mesh. Offsets
		// are words from the descriptor origin. Check before multiplying.
		uint instances = surfaceGI.words[1];
		uint vertices = surfaceGI.words[3];
		uint instance = uint(gl_InstanceIndex);
		if (instances > count - 4u || instance >= instances || vertex >= vertices) return vec3(0);
		uint base = surfaceGI.words[4u + instance];
		if (base < 4u + instances || base > count || vertices > (count - base) / 4u) return vec3(0);
		uint a = base + 4u * vertex;
		giChartBounds = uvec2(surfaceGI.words[a+2], surfaceGI.words[a+3]);
		// Reuse the perspective-correct lattice varying for chart texels.
		return vec3(uintBitsToFloat(uvec2(surfaceGI.words[a], surfaceGI.words[a+1])), 1.0);
	}
	if (kind != 0u || vertex >= (count - 4u) / 3u) return vec3(0);
	uint a = 4u + vertex * 3u;
	return uintBitsToFloat(uvec3(surfaceGI.words[a], surfaceGI.words[a+1], surfaceGI.words[a+2]));
}
