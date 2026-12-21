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
#ifdef VFX_POOL
    uvec4 records[];
#else
    Tick history[];
#endif
} layer;

#ifdef VFX_POOL
// The Y coordinate selects one visible lease. State slots stay fixed even
// when a different subset of the pool is visible on the next frame.
struct Lease {
    uvec2 firstSerial;
    uint firstSlot, now;
    uvec2 generation;
    uint seed, historyLength;
    uint candidates, sampling, start, stateBase;
};
Lease lease;
Tick tickAt(uint i) {
    uint at = lease.start + 2u*i;
    uvec4 a = layer.records[at], b = layer.records[at+1u];
    return Tick(uintBitsToFloat(a.xyz),a.w,uintBitsToFloat(b.xyz),b.w);
}
#else
#define lease layer
#define tickAt(i) layer.history[i]
#endif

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

vec3 spawnOffset(uint key, float r, uint shape) {
    if (r == 0.) return vec3(0.);
    float angle = random01(key, 2u) * 6.283185307179586;
    float y = 0.;
    if (shape == 0u) r *= sqrt(random01(key, 3u)); // disk
    if (shape >= 2u) {
        if (shape == 3u) r *= pow(random01(key, 3u), 1./3.); // ball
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
    uint lo = 0u, hi = lease.historyLength;
    while (lo+1u < hi) {
        uint mid = (lo+hi)/2u;
        if (tickAt(mid).first - lease.firstSerial.x <= id) lo = mid;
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
    uint seed = lease.seed ^ op.seed.x;
    return vec3(noisePlane(cell.yz, f.yz, seed),
                noisePlane(cell.zx, f.zx, seed+0x9e3779b9u),
                noisePlane(cell.xy, f.xy, seed+0x3c6ef372u));
}

#if defined(VFX_PROCEDURAL) || defined(VFX_EVENT)
// The fixed-capacity tick region is followed by immutable vec4 points.
// Read the two XYZ lanes of each 32-byte record, ignoring the padding.
vec3 motionPoint(uint i) {
    uint at = uint(ceil(layer.lifetime)) + i/2u;
#ifdef VFX_EVENT
    at += uint(layer.curve[0].size.z); // Extra graph records reserved after ticks.
#endif
    return (i & 1u) == 0u ? tickAt(at).origin : tickAt(at).acceleration;
}
#include "vfx_procedural.glsl"
#endif
#ifdef VFX_PROCEDURAL
#include "vfx_flock.glsl"
#endif

#ifdef VFX_COLLISION
#include "vfx_collision.glsl"
#endif

void integrate(inout Particle p, Tick stepData, uint tick, float phase, float lifetime) {
#ifdef VFX_COLLISION
    vec3 from = p.position;
#endif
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
#endif
#if defined(VFX_PROCEDURAL) || defined(VFX_EVENT)
        } else {
            proceduralMotion(p, op, stepData, tick, phase, lifetime);
#endif
        }
    }
    vec3 dv = stepData.acceleration*dt;
    p.position += (p.velocity + .5*dv)*dt;
    p.velocity += dv;
#ifdef VFX_COLLISION
    collide(p, from);
#endif
}

#ifdef VFX_EVENT
#include "vfx_event.glsl"
#endif

Particle spawnParticle(uvec4 tag, uint key, uint tick, Tick stepData) {
    Particle p;
    p.tag = tag;
    p.born = p.updated = tick;
#ifdef VFX_EVENT
    p.position = spawnOffset(key, layer.radius, layer.spawn);
#else
    p.position = stepData.origin + spawnOffset(key, layer.radius, layer.spawn);
#endif
    vec3 v = vec3(random01(key,5u),random01(key,6u),random01(key,7u));
    p.velocity = layer.velocity + layer.spread.xyz*(2.*v - 1.);
#ifdef VFX_EVENT
    inheritEvent(p, stepData);
#endif
    return p;
}

#ifdef VFX_PROCEDURAL
// Replay one whole flock tick before the next snapshot. Each survivor
// owns its slot. Births replace expired slots after sampling the flock.
void advanceFlock(uint id, out Particle p, out uint key) {
    Tick stepData = tickAt(lease.historyLength-1u-behind());
    uint n = survivors();
    if (id >= n + stepData.count) return;
    uint slot = flockSlot(stepData, id);
    uint tick = lease.now-behind();
    if (id < n) {
        p = particles[slot];
        key = hash(p.tag.x ^ lease.seed) + p.tag.y;
        integrate(p, stepData, tick, random01(key,0u), layer.lifetime);
        p.updated = tick;
    } else {
        // All replayed births belong to the current active interval.
        uint low = stepData.first + (id-n);
        uvec2 serial = uvec2(low, lease.firstSerial.y + uint(low < lease.firstSerial.x));
        key = hash(low ^ lease.seed) + serial.y;
        p = spawnParticle(uvec4(serial,lease.generation), key, tick, stepData);
    }
    particles[slot] = p;
}
#endif

#ifdef VFX_VARIABLE
#include "vfx_variable.glsl"
#endif

#ifdef VFX_SAMPLE_CULL
// A single-sampled billboard contributes only inside the UV disk. Project
// its enclosing circle and test the nearest pixel centre before reserving a
// sprite. The projected ellipse fits inside these screen-space radii for
// any in-plane rotation. Fall back for oblique or near-eye projections.
layout(push_constant) uniform SampleView {
    mat4 view;
    mat4 projection;
    vec2 extent;
} camera;
bool coversSample(vec3 position, vec3 velocity, vec2 size) {
    mat4 proj = camera.projection;
    if (proj[0].w != 0. || proj[1].w != 0. || proj[0].y != 0. || proj[1].x != 0.) return true;
    vec4 clip = proj * (camera.view * vec4(position,1.));
    if (clip.w <= .001) return true;
    vec2 scale = abs(vec2(proj[0].x,proj[1].y)) * camera.extent / (2.*clip.w);
    vec2 radius = .5*max(size.x,size.y)*scale;
    if (.5*min(size.x,size.y)*min(scale.x,scale.y) >= .71) return true;
    vec2 center = (.5*clip.xy/clip.w + .5)*camera.extent;
    // Allow for raster subpixel snapping and floating-point error when
    // transforming distant world coordinates. Expand on both axes.
    vec2 guard = vec2(.012) + 2.e-6*(camera.extent + scale*length(position));
    vec2 delta = max(abs(fract(center)-.5)-guard,vec2(0.));
    vec2 uv = delta/max(radius,vec2(.0001));
    if (dot(uv,uv) > 1.) return false;
    // Sparks and flames align with velocity. The axis-aligned bounds of
    // the rotated ellipse reject more empty pixels on long thin streaks.
    // At the vertex shader's orientation threshold keep the circle bound.
    if (layer.shape == 3. || layer.shape == 1.) {
        vec2 v = (mat3(camera.view) * velocity).xy;
        float speed2 = dot(v,v);
        if (abs(speed2-.0001) < .000001) return true;
        vec2 axis = speed2 > .0001 ? normalize(v) : vec2(0.,1.);
        vec2 square = size*size;
        vec2 halfBox = .5*scale*sqrt(square.x*axis.yx*axis.yx + square.y*axis*axis);
        return all(lessThanEqual(delta,halfBox));
    }
    return true;
}
#endif

bool makeSprite(Particle p, uint key, float age, out Sprite result) {
    Style style = layer.curve[uint(age*255.)];
    vec2 size = style.size.xy;
    if (style.color.a <= 0. || min(size.x,size.y) <= 0.) return false;
    float r = .5*length(size);
    for (uint i=0u; i<layer.planeCount; ++i) {
        if (dot(layer.planes[i],vec4(p.position,1.)) < -r) return false;
    }
#ifdef VFX_SAMPLE_CULL
    if (!coversSample(p.position,p.velocity,size)) return false;
#endif
    result.positionPhase = vec4(p.position,random01(key,0u));
    result.color = style.color;
    result.sizeAgeShape = vec4(size,age,layer.shape);
    result.velocitySpin = vec4(p.velocity,2.*random01(key,1u)-1.);
    return true;
}

bool simulate(uint id, out Sprite result) {
#ifdef VFX_VARIABLE
    uvec2 serial;
    float lifetime;
    uint i = variableBirth(id, serial, lifetime);
    // Only the most recent capacity serials own ring slots. Older lives
    // in an overcommitted layer replay without accessing an aliased slot.
    uint lag = lease.firstSerial.x - serial.x;
    bool cacheable = lag <= layer.capacity;
    uint slot = lease.firstSlot + layer.capacity - lag;
#else
    float lifetime = layer.lifetime;
    bool cacheable = true;
    // At most capacity consecutive serials are live. The host has already
    // reduced the oldest 64-bit serial modulo capacity, even for odd sizes.
    uint slot = lease.firstSlot + id;
    uint low = lease.firstSerial.x + id;
    uvec2 serial = uvec2(low, lease.firstSerial.y + uint(low < id));
#endif
    if (slot >= layer.capacity) slot -= layer.capacity;
#ifdef VFX_POOL
    slot += lease.stateBase;
#endif
    uint key = hash(serial.x ^ lease.seed) + serial.y;
    uvec4 tag = uvec4(serial, lease.generation);
    Particle p;
    bool resume = false;
    if (layer.analytical == 0u && cacheable) {
        p = particles[slot];
        resume = all(equal(p.tag, tag));
    }
    if (!resume) {
#ifndef VFX_VARIABLE
        uint i = birthIndex(id);
#endif
        p = spawnParticle(tag, key, lease.now - (lease.historyLength-1u-i), tickAt(i));
    }
    float ticks = float(lease.now - p.born);
    if (layer.analytical != 0u) {
        // Constant acceleration. No persistent particle state or tick loop.
        float t = ticks*dt;
#ifdef VFX_EVENT
        vec3 dv = tickAt(lease.historyLength+1u).acceleration*t;
#else
        vec3 dv = tickAt(lease.historyLength-1u).acceleration*t;
#endif
        p.position += (p.velocity + .5*dv)*t;
        p.velocity += dv;
    } else {
        // Replay missing ticks, including those skipped while a layer was
        // muted. New particles need no integration on their birth tick.
        for (uint n = lease.now-p.updated; n > 0u; --n) {
            integrate(p, tickAt(lease.historyLength-n), lease.now-n+1u, random01(key,0u), lifetime);
        }
        if (cacheable && (!resume || p.updated != lease.now)) {
            p.updated = lease.now;
            particles[slot] = p;
        }
    }

    return makeSprite(p, key, ticks/lifetime, result);
}

#ifdef VFX_RIBBON
#include "vfx_ribbon.glsl"
#endif

shared uint count, base;
void main() {
#ifdef VFX_POOL
    uint offset = 3u*gl_WorkGroupID.y;
    uvec4 a = layer.records[offset], b = layer.records[offset+1u], c = layer.records[offset+2u];
    lease = Lease(a.xy,a.z,a.w,b.xy,b.z,b.w,c.x,c.y,c.z,c.w);
    if (gl_WorkGroupID.x*gl_WorkGroupSize.x >= lease.candidates) return;
#endif
#ifdef VFX_PROCEDURAL
    // All lanes take the same branch before any workgroup barriers.
    if ((dispatch.control & 256u) != 0u) {
        snapshotFlock(gl_LocalInvocationIndex);
        return;
    }
    // Use the same integration instructions for every flock tick. A separate
    // final-tick simulation can round differently from the replay path.
    Particle flockParticle;
    uint flockKey;
    if (dispatch.control != 0u) {
        advanceFlock(gl_GlobalInvocationID.x, flockParticle, flockKey);
        if (behind() != 0u || lease.sampling != 0u) return;
    }
#endif
    if (gl_LocalInvocationIndex == 0u) count = 0u;
    barrier();
    uint id = gl_GlobalInvocationID.x;
#ifdef VFX_RIBBON
    uint stride = uint(layer.curve[0].size.w);
    uint segment = id % stride;
    id /= stride;
#endif
    bool activeLane = id < lease.candidates;
    uint live = lease.candidates;
    float gain = 1.;
    if (lease.sampling != 0u) {
        // The newest tick ends at the next birth serial, even on empty
        // ticks. The subtraction stays exact across low-word rollover.
        Tick newest = tickAt(lease.historyLength-1u);
#ifdef VFX_VARIABLE
        live = newest.count;
#else
        live = newest.first + newest.count - lease.firstSerial.x;
#endif
        // Phase is anchored to birth serials, not the moving active interval.
        // Preserve the original id for state slots, replay and random numbers.
        uint keep = lease.sampling & 255u;
        uint shift = (lease.sampling >> 8u) & 255u;
        if (shift == 0u) {
            gain = float(live)/float(keep);
            id = (id*live + live/2u)/keep;
        } else {
            uint period = 1u << shift;
            uint offset = bitfieldReverse(id%keep) >> (32u-shift);
#ifdef VFX_VARIABLE
            // Sparse births use compact ranks. Anchor the newest rank to
            // its serial, so new births and earlier deaths keep the suffix
            // stable while the sampling period and quota stay unchanged.
            id = (id/keep)*period + ((offset+live-lease.firstSerial.x) & (period-1u));
#else
            id = (id/keep)*period + ((offset-lease.firstSerial.x) & (period-1u));
#endif
            gain = float(period)/float(keep);
        }
    }
    Sprite sprite;
#ifdef VFX_RIBBON
    bool visible = activeLane && id < live && ribbonSegment(id,segment,stride,sprite);
#elif defined(VFX_PROCEDURAL)
    // Full-density draws already have the new state in registers. Sampled
    // draws read the completed state in a later dispatch with control zero.
    bool visible = false;
    if (activeLane && id < live) {
        if (dispatch.control != 0u) {
            float age = float(lease.now-flockParticle.born)/layer.lifetime;
            visible = makeSprite(flockParticle, flockKey, age, sprite);
        } else {
            visible = simulate(id, sprite);
        }
    }
#else
    bool visible = activeLane && id < live && simulate(id,sprite);
#endif
    uint local = 0u;
    if (visible) {
        // Bound compensation to avoid a handful of very bright outliers.
        if (gain > 1.) {
            gain = min(gain,4.);
            if ((lease.sampling & 65536u) != 0u) sprite.color.rgb *= gain;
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
