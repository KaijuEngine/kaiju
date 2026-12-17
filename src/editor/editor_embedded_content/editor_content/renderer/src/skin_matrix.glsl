// Shared by the opaque and velocity passes. Equal-depth testing requires
// exactly the same weighted transform, including unbound joint fallback.
mat4 skinJoint(uvec2 palette, int id) {
	// Never address a neighboring palette, even for a zero-weight channel.
	if (uint(id) >= palette.y) return mat4(1.0);
	uint at = palette.x + 4u * uint(id);
	return mat4(uintBitsToFloat(skinData[at]), uintBitsToFloat(skinData[at + 1u]),
		uintBitsToFloat(skinData[at + 2u]), uintBitsToFloat(skinData[at + 3u]));
}

mat4 skinMatrix(uvec2 palette) {
	return JointWeights.x * skinJoint(palette, JointIds.x)
		+ JointWeights.y * skinJoint(palette, JointIds.y)
		+ JointWeights.z * skinJoint(palette, JointIds.z)
		+ JointWeights.w * skinJoint(palette, JointIds.w);
}
