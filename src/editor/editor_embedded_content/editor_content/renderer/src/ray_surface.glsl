vec2 octWrap(vec2 v) {
    return (1.0 - abs(v.yx)) * mix(vec2(-1.0), vec2(1.0), greaterThanEqual(v, vec2(0.0)));
}
uint surfaceKey(vec3 n, float depth) {
    vec2 p = n.xy / (abs(n.x) + abs(n.y) + abs(n.z));
    if (n.z < 0.0) p = octWrap(p);
    return (packSnorm4x8(vec4(p,0,0)) << 16u) | packHalf2x16(vec2(depth,0));
}
bool sameSurface(uint key, vec3 n, float depth) {
    float oldDepth = unpackHalf2x16(key & 65535u).x;
    if (key == 0u || abs(oldDepth - depth) > max(0.01, 0.01 * depth)) return false;
    vec2 p = unpackSnorm4x8(key >> 16u).xy;
    vec3 old = vec3(p, 1.0 - abs(p.x) - abs(p.y));
    if (old.z < 0.0) old.xy = octWrap(p);
    return dot(n, normalize(old)) > 0.9;
}
