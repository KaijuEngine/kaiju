// Shift in the current display sample before artistic filters. Native TAA
// needs all eight prior samples to compare matching phases during motion.
// Upscaling only needs seven prior samples plus the current one.
vec3 integratePixel(uint start, uint pixels, uint i, vec3 color, float count,
                    bool upscaled, out bool changed) {
	uvec3 rgb = uvec3(round(color*255.));
	uvec3 newest = uvec3(0), oldest = uvec3(0);
	uint base = start + i*6u;
	changed = false;
	if (upscaled) {
		// Separate planes keep adjacent lanes' reads contiguous. The high
		// byte of oldest.r would shift out before use, so it can mark a
		// single RGB8 value representing seven identical prior samples.
		base = start + i;
		uint uniformRGB = 0xff000000u | (rgb.r << 16u) | (rgb.g << 8u) | rgb.b;
		if (count > 1.) {
			uint tag = words[base];
			if ((tag >> 24u) != 0u) {
				if (tag == uniformRGB) return color;
				newest = oldest = (uvec3(tag >> 16u, tag >> 8u, tag) & 255u)*0x01010101u;
			} else {
				oldest = uvec3(tag, words[base+pixels], words[base+2u*pixels]);
				newest = uvec3(words[base+3u*pixels], words[base+4u*pixels], words[base+5u*pixels]);
			}
		}
		oldest = (oldest << 8u) | (newest >> 24u);
		newest = (newest << 8u) | rgb;
		if (count >= 7. && all(equal(newest, rgb*0x01010101u)) &&
		    all(equal(oldest & 0x00ffffffu, rgb*0x00010101u))) {
			words[base] = uniformRGB;
		} else {
			words[base] = oldest.r & 0x00ffffffu;
			words[base+pixels] = oldest.g;
			words[base+2u*pixels] = oldest.b;
			words[base+3u*pixels] = newest.r;
			words[base+4u*pixels] = newest.g;
			words[base+5u*pixels] = newest.b;
		}
	} else {
		if (count > 1.) {
			newest = uvec3(words[base], words[base+1u], words[base+2u]);
			oldest = uvec3(words[base+3u], words[base+4u], words[base+5u]);
		}
		// Compare identical jitter phases, never adjacent frames.
		changed = any(greaterThan(abs(ivec3(rgb) - ivec3(oldest >> 24u)), ivec3(1)));
		oldest = (oldest << 8u) | (newest >> 24u);
		newest = (newest << 8u) | rgb;
		for (uint k = 0u; k < 3u; k++) {
			words[base+k] = newest[k];
			words[base+3u+k] = oldest[k];
		}
	}
	// Preserve the original precision in flat interiors.
	if (all(equal(newest,oldest)) && all(equal(newest,rgb*0x01010101u))) return color;
	const uint mask = 0x00ff00ffu;
	uvec3 pairs = (newest & mask) + ((newest >> 8u) & mask)
	            + (oldest & mask) + ((oldest >> 8u) & mask);
	return vec3((pairs & 65535u) + (pairs >> 16u)) / (255.*count);
}
