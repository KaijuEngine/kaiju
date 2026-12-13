// Depth order matches textureGather. Sparse maps resolve the four logical
// addresses independently, so the same comparison works at page boundaries.
float shadowBilinearPCF(vec4 depths, float reference, vec2 weight) {
	vec4 hits = vec4(lessThan(depths, vec4(reference)));
	return mix(mix(hits.w, hits.z, weight.x), mix(hits.x, hits.y, weight.x), weight.y);
}
