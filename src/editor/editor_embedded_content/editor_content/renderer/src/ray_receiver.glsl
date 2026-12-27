// Shared by opaque stock shaders. See receiverFactors in ray_indirect.glsl.
void packRayReceiver(float roughness, float metallic, vec3 reflectance) {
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
		uint flags = floatBitsToUint(outPosition.w);
		// When no direct shadow shares are present, use their vacant
		// channels for square-root RGB 4:4:3. Bit 29 identifies this
		// layout and bit 28 stays clear to avoid a NaN payload.
		if ((flags & 0x80000000u) == 0u) {
			uvec3 rgb = uvec3(round(sqrt(clamp(reflectance, 0.0, 1.0)) * vec3(15,15,7)));
			uint color = rgb.x | (rgb.y << 4u) | (rgb.z << 8u);
			flags = (flags & 0x407fff03u) | 0x20000000u |
				((color & 63u) << 2u) | ((color >> 6u) << 23u);
		}
		outPosition.w = uintBitsToFloat(flags | 0x80000000u);
	}
}
