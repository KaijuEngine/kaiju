#version 460

layout(binding=0) uniform sampler2D accum;
layout(binding=1) uniform sampler2D reveal;
layout(binding=2) uniform sampler2D depth;
layout(location=0) out vec4 outColor;
layout(push_constant) uniform Resolve {
    vec4 quality;
    vec4 projectionZW;
} pc;

float eyeZ(float z) {
    vec4 m = pc.projectionZW;
    return abs(m.z - z * m.w) / max(1e-8, abs(m.x - z * m.y));
}

// Resolve each sample independently. Interpolate premultiplied radiance so
// that a transparent sample never introduces a dark fringe around the plume.
vec4 resolve(ivec2 p) {
    float a = 1. - texelFetch(reveal, p, 0).r;
    vec4 c = texelFetch(accum, p, 0);
    if (any(isinf(c.rgb))) c.rgb = vec3(c.a);
    return vec4(c.rgb * (a / max(c.a, .00001)), a);
}

void main() {
    ivec2 pixel = ivec2(gl_FragCoord.xy);
    vec4 sum;
    if (pc.quality.x == 1.) {
        sum = resolve(pixel);
    } else {
        ivec2 full = ivec2(pc.quality.yz);
        ivec2 low = ivec2(ceil(vec2(full) / pc.quality.x));
        vec2 pos = gl_FragCoord.xy * vec2(low) / vec2(full) - .5;
        vec2 f = fract(pos);
        float z = texelFetch(depth, pixel, 0).r;
        float center = eyeZ(z);
        float weights = 0.;
        sum = vec4(0.);
        for (int i=0; i<4; ++i) {
            ivec2 corner = ivec2(i & 1, i >> 1);
            ivec2 p = clamp(ivec2(floor(pos)) + corner, ivec2(0), low-1);
            ivec2 q = ivec2((vec2(p)+.5) * vec2(full) / vec2(low));
            float sampleZ = texelFetch(depth, min(q, full-1), 0).r;
            // Reject disoccluded samples rather than blurring a plume over a
            // foreground silhouette. Missing depth is a separate surface.
            float delta = abs(eyeZ(sampleZ)-center) / max(.01, center);
            float similarity = 1. - smoothstep(.01,.05,delta);
            float clearZ = pc.projectionZW.x > 0. ? 0. : 1.;
            if ((sampleZ == clearZ) != (z == clearZ)) similarity = 0.;
            vec2 w = mix(1.-f,f,vec2(corner));
            float weight = w.x*w.y*similarity;
            weights += weight;
            sum += weight * resolve(p);
        }
        if (weights < .0001) discard;
        sum /= weights;
    }
    if (sum.a < .00001) discard;
    outColor = vec4(sum.rgb / sum.a, sum.a);
}
