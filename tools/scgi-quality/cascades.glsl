// Test one sampling site per cascade, including the neighboring split
// required by a blend. Keep the matrix and sampler indices literal.
float directShadowCalculation(vec3 normal, vec3 lightDir, int lightIdx, int shadowIndex) {
	float depth = -(view * vec4(fragPos, 1.0)).z;
	if (shadowIndex != 0 || depth < 0.0 || cascadeCount < 1) return 0.0;
	vec3 ends = cascadePlaneDistances.xyz;
	float previous = 0.0;
	float blend = 0.0;
	bool nearSplit = depth <= ends.x;
	if (nearSplit) {
		previous = sampleCascade(normal, lightDir, vertLights[lightIdx].matrix[0], shadowMap[0], 0);
		blend = cascadeBlend(depth, 0.0, ends.x);
		if (blend == 0.0) return previous;
	}
	if (cascadeCount < 2) return mix(previous, 0.0, blend);
	bool middleSplit = depth <= ends.y;
	if (nearSplit || middleSplit) {
		float middle = sampleCascade(normal, lightDir, vertLights[lightIdx].matrix[1], shadowMap[1], 1);
		if (nearSplit) return mix(previous, middle, blend);
		previous = middle;
		blend = cascadeBlend(depth, ends.x, ends.y);
		if (blend == 0.0) return previous;
	}
	if (cascadeCount < 3) return mix(previous, 0.0, blend);
	if (!middleSplit && depth > ends.z) return 0.0;
	float last = sampleCascade(normal, lightDir, vertLights[lightIdx].matrix[2], shadowMap[2], 2);
	if (middleSplit) return mix(previous, last, blend);
	return last * (1.0 - cascadeBlend(depth, ends.y, ends.z));
}
