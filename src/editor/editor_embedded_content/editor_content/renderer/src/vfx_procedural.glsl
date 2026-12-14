// Match vfx/motion.go and vfx/procedural.go. The host compiles signed
// per-tick gains and packs the point offset, count and grid side in seed.yzw.
vec2 noiseGradient(uvec2 cell, vec2 f, uint seed) {
    const uint dx = 0x8da6b343u, dy = 0xd8163841u;
    uint h = seed + cell.x*dx + cell.y*dy;
    vec4 v = vec4(ivec4(hash(h), hash(h+dx), hash(h+dy), hash(h+dy+dx))) * (1./2147483648.);
    vec2 w = f*f*(3.-2.*f);
    vec2 slope = mix(v.yz-v.xx, v.ww-v.zy, w.yx);
    return 6.*f*(1.-f)*slope;
}

// Curl of the three scalar potentials on the YZ, ZX and XY planes.
vec3 curlNoise(vec3 position, Motion op, uint tick) {
    float t = float(tick & 0x7fffffu)*dt*op.speed;
    vec3 p = position*op.frequency + vec3(.48,-.80,.36)*t;
    uvec3 cell = uvec3(ivec3(floor(p)));
    vec3 f = fract(p);
    uint seed = layer.seed ^ op.seed.x;
    vec2 yz = noiseGradient(cell.yz, f.yz, seed);
    vec2 zx = noiseGradient(cell.zx, f.zx, seed+0x9e3779b9u);
    vec2 xy = noiseGradient(cell.xy, f.xy, seed+0x3c6ef372u);
    return vec3(xy.y-zx.x, yz.y-xy.x, zx.y-yz.x);
}

// Catmull-Rom with one-sided endpoint tangents. The final live tick
// evaluates the last segment at u=1, including fractional lifetimes.
vec3 splinePoint(Motion op, float t) {
    uint last = op.seed.z-1u;
    float x = t*float(last);
    uint i = min(uint(x), last-1u);
    float u = x-float(i);
    uint j = op.seed.y+i;
    vec3 a = motionPoint(j);
    vec3 b = motionPoint(j+1u);
    vec3 d = b-a;
    vec3 m0 = d, m1 = d;
    if (i > 0u) m0 = (b-motionPoint(j-1u))*.5;
    if (i+1u < last) m1 = (motionPoint(j+2u)-a)*.5;
    return a + d*(u*u*(3.-2.*u)) + m0*(u*(1.-u)*(1.-u)) - m1*(u*u*(1.-u));
}

vec3 fieldSlice(uint j, uint side, vec2 f) {
    vec3 a = motionPoint(j);
    a += (motionPoint(j+1u)-a)*f.x;
    j += side;
    vec3 b = motionPoint(j);
    b += (motionPoint(j+1u)-b)*f.x;
    return a + (b-a)*f.y;
}

vec3 sampleField(Motion op, vec3 pos) {
    float radius = op.inward;
    if (!all(lessThanEqual(abs(pos), vec3(radius)))) return vec3(0.);
    uint side = op.seed.w;
    vec3 u = (pos/radius+1.)*(.5*float(side-1u));
    // At the positive boundary use the final cell with a blend of one.
    uvec3 cell = min(uvec3(u), uvec3(side-2u));
    vec3 f = u-vec3(cell);
    uint j = op.seed.y + cell.x + side*(cell.y + side*cell.z);
    vec3 a = fieldSlice(j, side, f.xy);
    vec3 b = fieldSlice(j+side*side, side, f.xy);
    return a + (b-a)*f.z;
}

void proceduralMotion(inout Particle p, Motion op, Tick stepData, uint tick, float phase, float lifetime) {
    float age = float(tick-p.born);
    if (op.kind == 3u || op.kind == 4u) { // attract, repel
        vec3 d = stepData.origin + op.axis - p.position;
        float r = length(d);
        float radius = op.inward;
        if (r > 0. && (radius == 0. || r < radius)) {
            float gain = op.gain;
            if (radius > 0.) gain *= 1.-r/radius;
            p.velocity += (d/r)*gain;
        }
    } else if (op.kind == 5u) { // oscillate without changing base velocity
        float angle = (age-.5)*op.frequency + phase*6.283185307179586;
        p.position += op.axis*(op.gain*cos(angle));
    } else if (op.kind == 6u) {
        p.velocity += op.gain*curlNoise(p.position, op, tick);
    } else if (op.kind == 7u) { // spline
        float t = age/(ceil(lifetime)-1.);
        vec3 target = stepData.origin + splinePoint(op, t);
        p.velocity += ((target-p.position)*60.-p.velocity)*op.gain;
    } else if (op.kind == 8u) { // morph
        uint i = uint(phase*float(op.seed.z));
        vec3 d = stepData.origin + motionPoint(op.seed.y+i) - p.position;
        p.velocity += (d*(60./(ceil(lifetime)-age))-p.velocity)*op.gain;
    } else if (op.kind == 9u) {
        p.velocity += op.gain*sampleField(op, p.position-stepData.origin-op.axis);
    }
}
