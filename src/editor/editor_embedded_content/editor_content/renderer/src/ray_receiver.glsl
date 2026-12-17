// Shared by opaque stock shaders. See receiverFactors in ray_indirect.glsl.
void packRayReceiver(float roughness, float metallic) {
	// The three packed cascade origins occupy bits 0..29. Only the
	// indirect pass requests receiver metadata. Store five roughness and
	// four metallic bits in the three least significant bits of each
	// FP16 normal component, leaving the ambient payload untouched.
	if ((shadowOrigins & 0x80000000u) != 0u) {
		uint factors = uint(round(roughness * 31.0)) | (uint(round(metallic * 15.0)) << 5u);
		uint xy = packHalf2x16(outNormal.xy) & 0xfff8fff8u;
		uint z = packHalf2x16(outNormal.zz) & 0xfff8u;
		outNormal.xy = unpackHalf2x16(xy | (factors & 7u) | ((factors & 56u) << 13u));
		outNormal.z = unpackHalf2x16(z | (factors >> 6u)).x;
		outPosition.w = uintBitsToFloat(floatBitsToUint(outPosition.w) | 0x80000000u);
	}
}
