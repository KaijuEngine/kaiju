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
			total += w;
		}
	}
	current /= total;
	vec4 world = texelFetch(scene[1], donor, 0);
	bool hit = (floatBitsToUint(world.w) & 0x40000000u) != 0u;
	world.w = 1.0;
	float depth = hit ? dot(cameraDepth, world) : 0.0;
	bool rigid = false;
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
				reuse = mix(reuse,0.45,smoothstep(1.0,16.0,length(velocity)));
				if (vfx) reuse = min(reuse, 0.6);
				current = mix(current, clamp(prior, lo, hi), reuse);
			}
		}
	}
	int i = p.y * size.x + p.x;
	outputWords[2*i] = packHalf2x16(current.rg);
	outputWords[2*i+1] = packHalf2x16(current.ba);
	outputWords[2*size.x*size.y+i] = taggedDepth(depth, rigid, reactive);
}
