// Filtering raw HDR spreads a bright edge into neighboring pixels that
// then saturate on display. Add a linear term to the native TAA shoulder
// so bloom keeps the peaks. It dominates above ~13 units of exposed luma.
const float highlightShoulder = 40.0;

vec3 compressHighlight(vec3 c) {
	return c * (1.0 + highlightShoulder * toneWeight(c));
}

// Invert y = x + k*x/(1+x) in scaled luma. This form avoids dividing by
// luma at black or subtracting two large, nearly equal values at the peak.
vec3 expandHighlight(vec3 c) {
	float y = toneScale * exposure * sceneLuma(c);
	float d = 1.0 + highlightShoulder - y;
	float denominator = 1.0 + highlightShoulder + y + sqrt(d*d + 4.0*y);
	return c * (1.0 - 2.0*highlightShoulder / denominator);
}

// Correct blur along the axis with the larger estimated interpolation
// error. A raster sample spans multiple output pixels, so use half the
// native correction. The fourth component fades in once the history
// contains a bright sample. Keep the bilinear fallback at depth breaks.
vec4 highlightHistory(ivec2 size, ivec2 base, vec2 f, float depth, bool rigid, vec2 curvature) {
	vec2 blur = abs(curvature) * f * (1.0-f);
	bool vertical = blur.y > blur.x;
	vec4 kernel = reprojectionKernel(vertical ? f.y : f.x, 0.5);
	float other = vertical ? f.x : f.y;
	vec3 sum = vec3(0);
	float peak = 0.0;
	// Fade to the bilinear fallback as rejected taps gain influence.
	// Track absolute weight for confidence and signed weight for color
	// because the two outer taps have negative lobes.
	const float limit = 0.0625;
	float rejected = 0.0, missing = 0.0;
	for (int y = 0; y < 2; ++y) {
		float row = y == 0 ? 1.0-other : other;
		for (int x = -1; x <= 2; ++x) {
			float weight = row * kernel[x+1];
			if (weight == 0.0) continue;
			ivec2 tap = clamp(base + (vertical ? ivec2(y,x) : ivec2(x,y)), ivec2(0), size-1);
			int i = tap.y * size.x + tap.x;
			uint bits = history[2*size.x*size.y+i];
			float z = uintBitsToFloat(bits & ~3u);
			vec4 c = historyColor(i);
			if (z <= 0.0 || rejectsHistory(bits, z, depth, rigid) || c.a < 1.0) {
				rejected += abs(weight);
				if (rejected >= limit) return vec4(0);
				missing += weight;
				continue;
			}
			sum += weight * compressHighlight(c.rgb);
			// Even the small outer lobes locate nearby highlights. Fade
			// the peak only as a tap enters or leaves the footprint.
			float influence = smoothstep(0.0, 1.0/256.0, abs(weight));
			peak = max(peak, influence * min(1.5, exposure * sceneLuma(c.rgb)));
		}
	}
	float confidence = 1.0 - smoothstep(0.0, limit, rejected);
	return vec4(sum / (1.0 - missing), confidence * smoothstep(0.0, 1.5, peak));
}

// Reconstruct directly into the output grid. History is always at display
// resolution. A close sample in the current jitter phase carries more detail
// than one interpolated between four distant samples.
void upscale(ivec2 p, ivec2 size, ivec2 low) {
	vec2 scale = vec2(low) / vec2(size);
	vec2 src = (vec2(p) + 0.5) * scale - 0.5 + jitter.xy;
	ivec2 center = ivec2(floor(src + 0.5));
	ivec2 donor = clamp(center, ivec2(0), low-1);
	float nearest = 5.0, total = 0.0;
	vec4 current = vec4(0), lo = vec4(65504), hi = -lo;
	vec3 light = vec3(0), lightLo = vec3(65504.0 * (1.0 + highlightShoulder)), lightHi = -lightLo;
	vec2 curvature = vec2(0);
	bool reactive = false;
	for (int y = -1; y <= 1; ++y) {
		for (int x = -1; x <= 1; ++x) {
			ivec2 samplePos = center + ivec2(x,y);
			ivec2 tap = clamp(samplePos, ivec2(0), low-1);
			vec2 d = vec2(samplePos) - src;
			float d2 = dot(d,d);
			float w = exp2(-5.0 * d2);
			vec4 c = texelFetch(scene[0], tap, 0);
			// HDR clears to black. Additive particles can carry light even
			// when neither they nor the background contributed any alpha.
			if (c.a > 0.0 && d2 < nearest) {
				nearest = d2;
				donor = tap;
			}
			if (w > 0.01 && reactiveCoverage(tap)) reactive = true;
			lo = min(lo, c);
			hi = max(hi, c);
			current += w * c;
			vec3 v = compressHighlight(c.rgb);
			lightLo = min(lightLo, v);
			lightHi = max(lightHi, v);
			light += w * v;
			// Reuse the axial taps to estimate interpolation blur.
			float luma = exposure * sceneLuma(c.rgb);
			if (y == 0) curvature.x += (x == 0 ? -2.0 : 1.0) * luma;
			if (x == 0) curvature.y += (y == 0 ? -2.0 : 1.0) * luma;
			total += w;
		}
	}
	current /= total;
	light /= total;
	vec4 world = texelFetch(scene[1], donor, 0);
	bool hit = (floatBitsToUint(world.w) & 0x40000000u) != 0u;
	world.w = 1.0;
	float depth = hit ? dot(cameraDepth, world) : 0.0;
	bool rigid = false;

	// An isolated peak has twice the curvature of a step. Preserve its full
	// contribution on the few jitter phases that hit it. Silhouettes and
	// blended layers still need the original premultiplied filter.
	float span = exposure * sceneLuma(hi.rgb - lo.rgb);
	float ridge = max(-curvature.x, -curvature.y) / max(span, 1e-6);
	float strength = smoothstep(0.5, 2.0, span) * (1.0 - smoothstep(1.0, 2.0, ridge));
	if (!hit || reactive || lo.a < 1.0) strength = 0.0;
	if ((valid & 3u) != 0u) {
		vec4 particle = vec4(0);
		if ((valid & 4u) != 0u) particle = texelFetch(scene[2], donor, 0);
		bool vfx = particle.a >= 0.01;
		vec3 prev = vec3(0);
		if (hit && !reactive && !vfx) prev = previousRaster(donor, low, world, rigid);
		if (vfx || prev.z > 0.0) {
			// Motion is in jittered raster pixels. Cancel both offsets
			// before looking up the previous unjittered output.
			vec2 velocity = vfx ? vec2(size)*particle.xy/particle.a :
				(prev.xy - vec2(donor) + jitter.xy - jitter.zw) / scale;
			vec2 q = vec2(p) + velocity;
			if (all(greaterThanEqual(q, vec2(0))) && all(lessThanEqual(q, vec2(size-1)))) {
				ivec2 base = ivec2(floor(q));
				vec2 f = q - vec2(base);
				vec4 prior = vec4(0);
				for (int y = 0; y < 2; ++y) {
					for (int x = 0; x < 2; ++x) {
						ivec2 tap = min(base + ivec2(x,y), size-1);
						int j = tap.y * size.x + tap.x;
						uint bits = history[2*size.x*size.y+j];
						float z = uintBitsToFloat(bits & ~3u);
						float w = (x == 0 ? 1.0-f.x : f.x) * (y == 0 ? 1.0-f.y : f.y);
						bool reject = !vfx && (z <= 0.0 || rejectsHistory(bits,z,prev.z,rigid));
						prior += w * (reject ? current : historyColor(j));
					}
				}
				vec2 delta = src - vec2(center);
				float reuse = mix(0.68,0.94,smoothstep(0.0,0.3,dot(delta,delta)));
				float speed = smoothstep(1.0,16.0,length(velocity));
				reuse = mix(reuse,0.45,speed);
				if (vfx) reuse = min(reuse, 0.6);
				current = mix(current, clamp(prior, lo, hi), reuse);

				// A steady weight keeps bright edges from
				// pulsing as the jitter phase changes.
				if (strength > 0.0 && !vfx) {
					vec4 h = highlightHistory(size, base, f, prev.z, rigid, curvature);
					light = mix(light, clamp(h.rgb, lightLo, lightHi), mix(0.95, 0.45, speed));
					vec3 filtered = clamp(expandHighlight(light), lo.rgb, hi.rgb);
					current.rgb = mix(current.rgb, filtered, strength * h.a);
				}
			}
		}
	} else if (strength > 0.0 && (valid & 4u) == 0u && any(notEqual(jitter.xy, vec2(0)))) {
		// Seed a reset with the same filter only if jitter is active.
		current.rgb = mix(current.rgb, clamp(expandHighlight(light), lo.rgb, hi.rgb), strength);
	}
	int i = p.y * size.x + p.x;
	outputWords[2*i] = packHalf2x16(current.rg);
	outputWords[2*i+1] = packHalf2x16(current.ba);
	outputWords[2*size.x*size.y+i] = taggedDepth(depth, rigid, reactive);
}
