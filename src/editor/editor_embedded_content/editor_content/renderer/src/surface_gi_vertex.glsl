// A compact lattice is indexed by the global microvertex ID. The spatial
// control uses a positive grid size and the disabled binding has four words.
layout(std430, set=0, binding=12) readonly buffer SurfaceIllumination {
	uint words[];
} surfaceGI;

vec3 giVertexLookup() {
	int count = surfaceGI.words.length();
	if (count <= 4 || surfaceGI.words[2] != 0u) return vec3(0);
	if (uint(gl_VertexIndex) >= uint(count - 4) / 3u) return vec3(0);
	int a = 4 + gl_VertexIndex * 3;
	return uintBitsToFloat(uvec3(surfaceGI.words[a], surfaceGI.words[a+1], surfaceGI.words[a+2]));
}
