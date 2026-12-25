// The including compute shader declares the read-only uint words[] SSBO.
// See firsthit.PackMaterials. All authored map offsets are section-relative.
vec3 donorRGB(uint at) {
    return uintBitsToFloat(uvec3(words[at], words[at+1u], words[at+2u]));
}

vec2 donorUV(uint at) {
    return uintBitsToFloat(uvec2(words[at], words[at+1u]));
}

// Bilinear repeat in encoded space. This intentionally has no derivatives
// or mip bias from the camera's visible surfaces.
vec3 donorTexel(uint tile, vec2 uv) {
    uvec2 size = uvec2(words[tile], words[tile+1u]);
    vec2 p = fract(uv) * vec2(size) - 0.5;
    uvec2 a = uvec2(ivec2(floor(p)) + ivec2(size)) % size;
    uvec2 b = (a + 1u) % size;
    uint row0 = tile + 2u + a.y * size.x;
    uint row1 = tile + 2u + b.y * size.x;
    return mix(
        mix(unpackUnorm4x8(words[row0+a.x]).rgb, unpackUnorm4x8(words[row0+b.x]).rgb, fract(p.x)),
        mix(unpackUnorm4x8(words[row1+a.x]).rgb, unpackUnorm4x8(words[row1+b.x]).rgb, fract(p.x)),
        fract(p.y));
}

vec3 donorLinear(vec3 v) {
    return mix(pow((v + 0.055) / 1.055, vec3(2.4)), v / 12.92, lessThanEqual(v, vec3(0.04045)));
}

void donorMaterial(uint base, uint face, vec2 bary, out vec3 rho, out vec3 emission) {
    uint f = base + 16u * face;
    uint m = base + words[f];
    vec2 uv = donorUV(f+1u) * (1.0-bary.x-bary.y)
            + donorUV(f+6u) * bary.x + donorUV(f+11u) * bary.y;
    vec3 a = donorRGB(f+3u) - 1.0;
    vec3 b = donorRGB(f+8u) - 1.0;
    vec3 c = donorRGB(f+13u) - 1.0;
    vec3 paint = 1.0 + a + (b-a)*bary.x + (c-a)*bary.y;
    vec3 diffuse = donorLinear(donorTexel(base + words[m+5u], uv));
    float metal = clamp(uintBitsToFloat(words[m+3u]) * donorTexel(base + words[m+6u], uv).b, 0.0, 1.0);
    rho = clamp(diffuse * donorRGB(m) * paint, 0.0, 1.0) * 0.96 * (1.0-metal);
    float strength = uintBitsToFloat(words[m+4u]);
    emission = vec3(0.0);
    if (strength > 0.0)
        emission = donorLinear(donorTexel(base + words[m+7u], uv)) * strength;
}
