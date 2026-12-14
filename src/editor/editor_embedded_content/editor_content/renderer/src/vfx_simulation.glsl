// See rendering/vfx_packing.go for the
// std430 layout. Each invocation owns one accepted birth, even when invisible.
layout(local_size_x=128) in;

struct Style {
    vec4 color;
    vec4 size;
};
struct Motion {
    uint kind;
    float gain, frequency, speed;
    vec3 axis;
    float inward;
    uvec4 seed;
};
struct Tick {
    vec3 origin;
    uint first;
    vec3 acceleration;
    uint count;
};
layout(set=0,binding=0,std430) readonly buffer Layer {
    uint candidates, capacity, historyLength, motionCount;
    uvec2 firstSerial;
    uint firstSlot, now;
    uint analytical, spawn, seed, planeCount;
    uvec2 generation;
    float lifetime, shape;
    vec3 velocity;
    float radius;
    vec3 spread;
    uint sampling;
    vec4 planes[6];
    Style curve[256];
    Motion motion[16];
    Tick history[];
} layer;

struct Sprite {
    vec4 positionPhase;
    vec4 color;
    vec4 sizeAgeShape;
    vec4 velocitySpin;
};
layout(set=0,binding=1,std430) buffer Output {
    // VkDrawIndexedIndirectCommand, padded to a 16-byte boundary.
    uint indexCount, instanceCount, firstIndex, vertexOffset, firstInstance;
    Sprite sprites[];
} draw;

struct Particle {
    uvec4 tag;
    vec3 position;
    uint born;
    vec3 velocity;
    uint updated;
};
layout(set=0,binding=2,std430) buffer Simulation {
    Particle particles[];
};
const float dt = 1.0/60.0;

uint hash(uint h) {
    h ^= h >> 16;
    h *= 0x7feb352du;
    h ^= h >> 15;
    h *= 0x846ca68bu;
    return h ^ (h >> 16);
}

// Stream-independent, repeatable after culling, a skipped frame or a seek.
float random01(uint key, uint lane) {
    return float(hash(key + lane * 0x9e3779b9u) >> 8) * (1./16777216.);
}

vec3 spawnOffset(uint key) {
    float r = layer.radius;
    if (r == 0.) return vec3(0.);
    float angle = random01(key, 2u) * 6.283185307179586;
    float y = 0.;
    if (layer.spawn == 0u) r *= sqrt(random01(key, 3u)); // disk
    if (layer.spawn >= 2u) {
        if (layer.spawn == 3u) r *= pow(random01(key, 3u), 1./3.); // ball
        float h = 2.*random01(key, 4u) - 1.;
        y = r*h;
        r *= sqrt(max(0., 1.-h*h));
    }
    return vec3(cos(angle)*r, y, sin(angle)*r);
}

// The ring is uploaded oldest first. Compare offsets relative to the oldest
// serial so the 32-bit tick directory works across serial rollover. Empty
// ticks stay in the directory to replay the exact wind and emitter path.
uint birthIndex(uint id) {
    uint lo = 0u, hi = layer.historyLength;
    while (lo+1u < hi) {
        uint mid = (lo+hi)/2u;
        if (layer.history[mid].first - layer.firstSerial.x <= id) lo = mid;
        else hi = mid;
    }
    return lo;
}

// Same divergence-free noise field and operation order as vfx/motion.go.
float noisePlane(uvec2 cell, vec2 f, uint seed) {
    const uint dx = 0x8da6b343u, dy = 0xd8163841u;
    uint h = seed + cell.x*dx + cell.y*dy;
    vec4 v = vec4(ivec4(hash(h), hash(h+dx), hash(h+dy), hash(h+dy+dx))) * (1./2147483648.);
    vec2 xy = v.xz + (v.yw-v.xz)*f.x;
    return xy.x + (xy.y-xy.x)*f.y;
}

vec3 turbulence(vec3 position, Motion op, uint tick) {
    float t = float(tick & 0x7fffffu)*dt*op.speed;
    vec3 p = position*op.frequency + vec3(.48,-.80,.36)*t;
    uvec3 cell = uvec3(ivec3(floor(p)));
    vec3 f = smoothstep(vec3(0.), vec3(1.), fract(p));
    uint seed = layer.seed ^ op.seed.x;
    return vec3(noisePlane(cell.yz, f.yz, seed),
                noisePlane(cell.zx, f.zx, seed+0x9e3779b9u),
                noisePlane(cell.xy, f.xy, seed+0x3c6ef372u));
}

#ifdef VFX_PROCEDURAL
// The fixed-capacity tick region is followed by immutable vec4 points.
// Read the two XYZ lanes of each 32-byte record, ignoring the padding.
vec3 motionPoint(uint i) {
    uint at = uint(ceil(layer.lifetime)) + i/2u;
    return (i & 1u) == 0u ? layer.history[at].origin : layer.history[at].acceleration;
}
#include "vfx_procedural.glsl"
#include "vfx_flock.glsl"
#endif

void integrate(inout Particle p, Tick stepData, uint tick, float phase) {
    for (uint j=0u; j<layer.motionCount; ++j) {
        Motion op = layer.motion[j];
        if (op.kind == 0u) {
            p.velocity *= op.gain;
        } else if (op.kind == 1u) {
            p.velocity += op.gain*turbulence(p.position, op, tick);
        } else if (op.kind == 2u) {
            vec3 d = p.position - stepData.origin;
            float axial = dot(op.axis,p.velocity) + op.inward*dot(op.axis,d);
            p.velocity = axial*op.axis + op.gain*cross(op.axis,d) - op.inward*d;
#ifdef VFX_PROCEDURAL
        } else if (op.kind == 10u) {
            steer(p, op);
        } else {
            proceduralMotion(p, op, stepData, tick, phase);
#endif
        }
    }
    vec3 dv = stepData.acceleration*dt;
    p.position += (p.velocity + .5*dv)*dt;
    p.velocity += dv;
}

Particle spawnParticle(uvec4 tag, uint key, uint tick, Tick stepData) {
    Particle p;
    p.tag = tag;
    p.born = p.updated = tick;
    p.position = stepData.origin + spawnOffset(key);
    vec3 v = vec3(random01(key,5u),random01(key,6u),random01(key,7u));
    p.velocity = layer.velocity + layer.spread.xyz*(2.*v - 1.);
    return p;
}

#ifdef VFX_PROCEDURAL
// Replay one whole flock tick before the next snapshot. Each survivor
// owns its slot. Births replace expired slots after sampling the flock.
void advanceFlock(uint id) {
    Tick stepData = layer.history[layer.historyLength-1u-behind()];
    uint n = survivors();
    if (id >= n + stepData.count) return;
    uint slot = flockSlot(stepData, id);
    uint tick = layer.now-behind();
    if (id < n) {
        Particle p = particles[slot];
        uint key = hash(p.tag.x ^ layer.seed) + p.tag.y;
        integrate(p, stepData, tick, random01(key,0u));
        p.updated = tick;
        particles[slot] = p;
    } else {
        // All replayed births belong to the current active interval.
        uint low = stepData.first + (id-n);
        uvec2 serial = uvec2(low, layer.firstSerial.y + uint(low < layer.firstSerial.x));
        uint key = hash(low ^ layer.seed) + serial.y;
        particles[slot] = spawnParticle(uvec4(serial,layer.generation), key, tick, stepData);
    }
}
#endif

bool simulate(uint id, out Sprite result) {
    // At most capacity consecutive serials are live. The host has already
    // reduced the oldest 64-bit serial modulo capacity, even for odd sizes.
    uint slot = layer.firstSlot + id;
    if (slot >= layer.capacity) slot -= layer.capacity;
    uint low = layer.firstSerial.x + id;
    uvec2 serial = uvec2(low, layer.firstSerial.y + uint(low < id));
    uint key = hash(serial.x ^ layer.seed) + serial.y;
    uvec4 tag = uvec4(serial, layer.generation);
    Particle p;
    bool resume = false;
    if (layer.analytical == 0u) {
        p = particles[slot];
        resume = all(equal(p.tag, tag));
    }
    if (!resume) {
        uint i = birthIndex(id);
        p = spawnParticle(tag, key, layer.now - (layer.historyLength-1u-i), layer.history[i]);
    }
    float ticks = float(layer.now - p.born);
    if (layer.analytical != 0u) {
        // Constant acceleration. No persistent particle state or tick loop.
        float t = ticks*dt;
        vec3 dv = layer.history[layer.historyLength-1u].acceleration*t;
        p.position += (p.velocity + .5*dv)*t;
        p.velocity += dv;
    } else {
        // Replay missing ticks, including those skipped while a layer was
        // muted. New particles need no integration on their birth tick.
        for (uint n = layer.now-p.updated; n > 0u; --n) {
            integrate(p, layer.history[layer.historyLength-n], layer.now-n+1u, random01(key,0u));
        }
        p.updated = layer.now;
        particles[slot] = p;
    }

    float age = ticks/layer.lifetime;
    Style style = layer.curve[uint(age*255.)];
    vec2 size = style.size.xy;
    if (style.color.a <= 0. || min(size.x,size.y) <= 0.) return false;
    float r = .5*length(size);
    for (uint i=0u; i<layer.planeCount; ++i) {
        if (dot(layer.planes[i],vec4(p.position,1.)) < -r) return false;
    }
    result.positionPhase = vec4(p.position,random01(key,0u));
    result.color = style.color;
    result.sizeAgeShape = vec4(size,age,layer.shape);
    result.velocitySpin = vec4(p.velocity,2.*random01(key,1u)-1.);
    return true;
}

shared uint count, base;
void main() {
#ifdef VFX_PROCEDURAL
    // All lanes take the same branch before any workgroup barriers.
    if ((dispatch.control & 256u) != 0u) {
        snapshotFlock(gl_LocalInvocationIndex);
        return;
    }
    if (dispatch.control != 0u && (behind() != 0u || layer.sampling != 0u)) {
        advanceFlock(gl_GlobalInvocationID.x);
        return;
    }
#endif
    if (gl_LocalInvocationIndex == 0u) count = 0u;
    barrier();
    uint id = gl_GlobalInvocationID.x;
    bool activeLane = id < layer.candidates;
    uint live = layer.candidates;
    float gain = 1.;
    if (layer.sampling != 0u) {
        // The newest tick ends at the next birth serial, even on empty
        // ticks. The subtraction stays exact across low-word rollover.
        Tick newest = layer.history[layer.historyLength-1u];
        live = newest.first + newest.count - layer.firstSerial.x;
        // Phase is anchored to birth serials, not the moving active interval.
        // Preserve the original id for state slots, replay and random numbers.
        uint keep = layer.sampling & 255u;
        uint shift = (layer.sampling >> 8u) & 255u;
        if (shift == 0u) {
            gain = float(live)/float(keep);
            id = (id*live + live/2u)/keep;
        } else {
            uint period = 1u << shift;
            uint offset = bitfieldReverse(id%keep) >> (32u-shift);
            id = (id/keep)*period + ((offset-layer.firstSerial.x) & (period-1u));
            gain = float(period)/float(keep);
        }
    }
    Sprite sprite;
    bool visible = activeLane && id < live && simulate(id,sprite);
    uint local = 0u;
    if (visible) {
        // Bound compensation to avoid a handful of very bright outliers.
        if (gain > 1.) {
            gain = min(gain,4.);
            if ((layer.sampling & 65536u) != 0u) sprite.color.rgb *= gain;
            else sprite.color.a = 1.-pow(1.-clamp(sprite.color.a,0.,1.),gain);
        }
        local = atomicAdd(count,1u);
    }
    barrier();
    // One global reservation per visible group, including the partial tail.
    if (gl_LocalInvocationIndex == 0u && count > 0u) base = atomicAdd(draw.instanceCount,count);
    barrier();
    if (visible) draw.sprites[base+local] = sprite;
}
