vec2 octWrap(vec2 v) {
    return (1.0 - abs(v.yx)) * mix(vec2(-1.0), vec2(1.0), greaterThanEqual(v, vec2(0.0)));
}
// The half-depth sign bit marks moving or newly placed receivers. When the
// foreground leaves, even a nearly coplanar background must lose its history.
uint surfaceKey(vec3 n, float depth, bool moving) {
    if (!(depth > 0.0 && depth <= 65504.0)) return 0u;
    vec2 p = n.xy / (abs(n.x) + abs(n.y) + abs(n.z));
    if (n.z < 0.0) p = octWrap(p);
    return (packSnorm4x8(vec4(p,0,0)) << 16u) | packHalf2x16(vec2(depth,0)) | (moving ? 0x8000u : 0u);
}
bool sameSurface(uint key, vec3 n, float depth, bool moving) {
    if (key == 0u || (!moving && (key & 0x8000u) != 0u)) return false;
    float oldDepth = unpackHalf2x16(key & 0x7fffu).x;
    // Tighten the first departure test when only the scene moved. The old
    // foreground may not have had a motion tag yet. Allow for FP16 rounding.
    float tolerance = (!moving && raster.z == 3u) ? 0.001 : 0.01;
    if (abs(oldDepth - depth) > tolerance * max(1.0, depth)) return false;
    vec2 p = unpackSnorm4x8(key >> 16u).xy;
    vec3 old = vec3(p, 1.0 - abs(p.x) - abs(p.y));
    if (old.z < 0.0) old.xy = octWrap(p);
    return dot(n, normalize(old)) > 0.9;
}

vec4 filterRayImage(ivec2 pixel, ivec2 size, ivec2 rasterSize, int pitch, vec3 pos, vec3 n, vec4 motion,
                      vec4 current, vec4 lo, vec4 hi, float blend) {
    if (blend <= 0.0) return current;
    vec2 q;
    float depth;
    bool moving = motion.w != 0.0;
    if (moving) {
        // Negative validity is a new placement. Never fall through to the
        // camera projection for a receiver without a previous transform.
        if (motion.w < 0.0 || any(isnan(motion)) || any(isinf(motion))) return current;
        q = vec2(pixel) + (motion.xy * vec2(rasterSize) + jitter.xy - jitter.zw)/float(pitch);
        depth = motion.z;
    } else if (raster.z >= 2u) {
        // A stationary camera integrates the jitter sequence in place.
        q = vec2(pixel);
        depth = dot(cameraDepth, vec4(pos, 1));
    } else {
        vec4 clip = previousVP * vec4(pos, 1);
        if (clip.w <= 0.0) return current;
        q = ((clip.xy / clip.w * 0.5 + 0.5) * vec2(rasterSize) - 0.5 - float(pitch/2))/float(pitch);
        depth = clip.w;
    }
    if (!(depth > 0.0 && depth <= 65504.0) ||
        !all(lessThanEqual(abs(q + 0.5 - 0.5 * vec2(size)), 0.5 * vec2(size)))) return current;
    // Test each tap before bilinear interpolation. Missing taps lower
    // confidence instead of lending the weight of an unrelated surface.
    ivec2 base = ivec2(floor(q));
    vec2 f = fract(q);
    vec4 sum = vec4(0);
    float weight = 0.0;
    for (int y = 0; y < 2; ++y) {
        for (int x = 0; x < 2; ++x) {
            float w = (x == 0 ? 1.0-f.x : f.x) * (y == 0 ? 1.0-f.y : f.y);
            if (w <= 0.0) continue;
            ivec2 p = clamp(base + ivec2(x,y), ivec2(0), size - 1);
            uvec2 old = history[p.y * size.x + p.x];
            if (!sameSurface(old.y, n, depth, moving)) continue;
            sum += w * unpackRaySignal(old.x);
            weight += w;
        }
    }
    if (weight < 0.05) return current;
    return mix(current, clamp(sum / weight, lo, hi), blend * weight);
}

vec4 filterRayHistory(ivec2 pixel, ivec2 size, vec3 pos, vec3 n, vec4 motion,
                      vec4 current, vec4 lo, vec4 hi, float blend) {
    return filterRayImage(pixel,size,size,1,pos,n,motion,current,lo,hi,blend);
}
