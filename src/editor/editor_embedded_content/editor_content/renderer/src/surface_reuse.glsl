// Software High only. The display filter consumes raw[0..cells). Keep two
// disjoint banks of seven words per cell in the remainder of that allocation.
// Reuse the receiver's own incident diffuse sample, never a filtered neighbor
// or a secondary light source. Retain its original position to prevent drift.
const int sampleWords = 7;
// Five staggered phases remain coprime with the eight jitter positions.
// Only high-confidence matches can outlive the original three phases.
const uint refreshPeriod = 5u;
shared uint pendingCount;
shared uint pendingStart;

int previousCell(ivec2 cell, ivec2 size, ivec2 extent, vec3 pos) {
    if (raster.z >= 2u) return cell.y*extent.x + cell.x;
    vec4 clip = previousVP * vec4(pos,1);
    if (!(clip.w > 0.0)) return -1;
    vec2 q = (clip.xy/clip.w*0.5+0.5)*vec2(size);
    if (!all(greaterThanEqual(q,vec2(0))) || !all(lessThan(q,vec2(size)))) return -1;
    ivec2 old = ivec2(q)/4;
    return old.y*extent.x + old.x;
}

bool reuseSample(int old, int dst, int index, vec4 pos, vec3 n, uint flags, vec3 base, float d, uint metal) {
    uint meta = raw[old+3];
    uint age = meta >> 28u;
    // The four high bits store age plus one. Test the group, transmission,
    // encoding and metalness. Tint is applied afresh by the display shader.
    if (age == 0u || age >= refreshPeriod || ((meta>>24u)&15u) != metal ||
        ((raw[old+4] ^ flags) & 0xe07fff03u) != 0u) return false;
    vec3 delta = uintBitsToFloat(uvec3(raw[old],raw[old+1],raw[old+2])) - pos.xyz;
    // Bound the total displacement from the original hit, with a tighter
    // tolerance across the plane to catch newly exposed surfaces.
    float span = max(0.004, d * 0.009);
    vec3 prior = unpackSnorm4x8(meta).xyz;
    if (dot(delta,delta) > span*span || abs(dot(delta,n)) > span*0.22 ||
        dot(n,prior) < 0.985) return false;
    vec3 light = unpackF2x11_1x10(raw[old+5]);
    if (any(greaterThan(abs(light-base),0.035+0.25*max(light,base)))) return false;
    // Compare against the original solve, never a reprojected estimate.
    // Reject edge drift, a change in plane or a smaller lighting change
    // before borrowing a fourth or fifth frame. Motion skips this path.
    if (age >= 3u && (dot(delta,delta) > span*span*0.45 || dot(n,prior) < 0.99 ||
        abs(dot(delta,n)) > span*0.12 || any(greaterThan(abs(light-base),0.012+0.12*max(light,base))))) return false;
    raw[dst] = raw[old];
    raw[dst+1] = raw[old+1];
    raw[dst+2] = raw[old+2];
    raw[dst+3] = meta + (1u<<28u);
    raw[dst+4] = flags;
    raw[dst+5] = raw[old+5];
    raw[dst+6] = raw[old+6];
    raw[index] = raw[old+6];
    return true;
}

void queueSurfaceGrid(ivec2 cell, ivec2 size) {
    uint lane = gl_LocalInvocationIndex;
    if (lane == 0u) pendingCount = 0u;
    barrier();
    ivec2 extent = (size+3)/4;
    int cells = extent.x*extent.y;
    int bank = (int(reflection.y)-1)&1;
    int start = cells + bank*cells*sampleWords;
    int prior = cells + (1-bank)*cells*sampleWords;
    int todo = -1;
    uint offset = 0u;
    if (all(lessThan(cell,extent))) {
        int index = cell.y*extent.x + cell.x;
        int dst = start + index*sampleWords;
        ivec2 pixel = surfaceCenter(cell,size,4);
        vec4 pos = texelFetch(scene[1],pixel,0);
        vec3 normal = texelFetch(scene[2],pixel,0).xyz;
        float d = distance(camera.xyz,pos.xyz);
        uint flags = floatBitsToUint(pos.w);
        vec2 factors = receiverFactors(normal);
        if ((flags&0xc0000000u)!=0xc0000000u || d<=0.001 || d>=camera.w ||
            dot(normal,normal)<=0.25 || factors.y>=1.0) {
            raw[index] = 0u;
            raw[dst+3] = 0u;
        } else {
            bool moving = raster.w != 0u && texelFetch(scene[3],pixel,0).w != 0.0;
            vec3 n = normalize(normal);
            if (dot(n,camera.xyz-pos.xyz)<0.0) n = -n;
            vec3 base = max(texelFetch(scene[0],pixel,0).rgb,vec3(0));
            uint metal = uint(round(factors.y*15.0));
            // Stagger updates across the grid independently of the eight jitter phases.
            bool refresh = (uint(cell.x+2*cell.y)+uint(gi.z))%refreshPeriod == 0u;
            bool hit = false;
            if (reflection.y > 2.0 && !refresh && !moving) {
                int id = previousCell(cell,size,extent,pos.xyz);
                if (id >= 0) hit = reuseSample(prior+id*sampleWords,dst,index,pos,n,flags,base,d,metal);
            }
            if (!hit) {
                raw[dst] = floatBitsToUint(pos.x);
                raw[dst+1] = floatBitsToUint(pos.y);
                raw[dst+2] = floatBitsToUint(pos.z);
                raw[dst+3] = moving ? 0u : (packSnorm4x8(vec4(n,0)) | (metal<<24u) | (1u<<28u));
                raw[dst+4] = flags;
                raw[dst+5] = packF2x11_1x10(base);
                offset = atomicAdd(pendingCount,1u);
                todo = index;
            }
        }
    }
    // Reserve a contiguous run per workgroup in the display buffer.
    // The resolve overwrites it only after the second dispatch has read it.
    barrier();
    if (lane == 0u && pendingCount > 0u)
        pendingStart = atomicAdd(nextHistory[0].x,pendingCount);
    barrier();
    if (todo >= 0) nextHistory[1u+pendingStart+offset] = uvec2(cell);
}

// High uses two paths near the eye and one at the outer edge. Trace one
// segment per invocation. Only first hits queue work for the second pass,
// so misses no longer leave lanes idle through an entire second traversal.
//
// nextHistory is scratch until the display pass. Its uvec2 entries hold
// two counts, one address per pending cell, two continuation tickets per
// cell, then two six-entry path records. Keep the ticket order independent
// of the sample order. All path data stays at full float precision.
void storePair(uint slot, vec3 a, vec3 b) {
    nextHistory[slot] = floatBitsToUint(a.xy);
    nextHistory[slot+1u] = floatBitsToUint(vec2(a.z,b.x));
    nextHistory[slot+2u] = floatBitsToUint(b.yz);
}

vec3 loadFirst(uint slot) {
    return uintBitsToFloat(uvec3(nextHistory[slot],nextHistory[slot+1u].x));
}

vec3 loadSecond(uint slot) {
    return uintBitsToFloat(uvec3(nextHistory[slot+1u].y,nextHistory[slot+2u]));
}

// On completion replace the throughput with the second contribution.
// The position and normal are now dead. Use that space for the path count.
void finishPath(uint slot, vec3 light, int paths) {
    nextHistory[slot+1u].y = floatBitsToUint(light.x);
    nextHistory[slot+2u] = floatBitsToUint(light.yz);
    nextHistory[slot+3u].x = uint(paths);
}

void resolvePaths(uint slot, int index, int cells) {
    int paths = int(nextHistory[slot+3u].x);
    vec3 sum = vec3(0);
    // Match solveSurface's path and bounce order before rounding to RGB11.
    for (int i=0; i<paths; ++i) {
        sum += loadFirst(slot);
        sum += loadSecond(slot);
        slot += 6u;
    }
    uint value = packF2x11_1x10(clamp(sum*(gi.y/float(paths)),vec3(0),vec3(512)));
    int bank = (int(reflection.y)-1)&1;
    raw[index] = value;
    raw[cells+(bank*cells+index)*sampleWords+6] = value;
}

void traceSurfaceQueue(uint item, ivec2 size) {
    ivec2 extent = (size+3)/4;
    uint cells = uint(extent.x*extent.y);
    uint tickets = 1u+cells;
    uint records = tickets+2u*cells;
    if (tuning.z == 1.0) {
        if (item >= nextHistory[0].x) return;
        ivec2 cell = ivec2(nextHistory[1u+item]);
        resolvePaths(records+12u*item,cell.y*extent.x+cell.x,int(cells));
        return;
    }

    bool secondary = tuning.z == 7.0;
    if (item >= (secondary ? nextHistory[0].y : 2u*nextHistory[0].x)) return;
    uint path = secondary ? nextHistory[tickets+item].x : item;
    uint slot = records+6u*path;
    ivec2 address = ivec2(nextHistory[1u+path/2u]);
    vec3 p, axis, throughput;
    int paths;
    if (secondary) {
        paths = int(nextHistory[tickets+item].y);
        p = loadFirst(slot+3u);
        axis = loadSecond(slot+3u);
        throughput = loadSecond(slot);
    } else {
        ivec2 pixel = surfaceCenter(address,size,4);
        p = texelFetch(scene[1],pixel,0).xyz;
        vec3 toEye = camera.xyz-p;
        paths = length(toEye) > camera.w*0.7 ? 1 : 2;
        if (int(path%2u) >= paths) return;
        vec3 normal = normalize(texelFetch(scene[2],pixel,0).xyz);
        axis = dot(normal,toEye) < 0.0 ? -normal : normal;
        // Software grid lighting applies the receiver albedo at display.
        throughput = vec3(0.96);
    }
    vec4 pathStep;
    vec4 shift = surfaceRotation(address)+surfaceSequence(paths,pathStep);
    vec4 xi = fract(shift+pathStep*float(path%2u));
    vec3 omega = surfaceDirection(axis,secondary ? xi.zw : xi.xy);
    vec3 start = p+axis*bias(p);
    IndirectHit h = queryIndirect(start,omega,gi.x);
    bool hit = h.distanceToHit > 0.0;
    vec3 light = vec3(0);
    if (hit) {
        p = start+omega*h.distanceToHit;
        light = throughput*shadeHit(h.surface,p,-omega,true,secondary);
    } else if (secondary) {
        light = throughput*ambient.rgb;
    }
    if (secondary) {
        finishPath(slot,light,paths);
    } else if (hit) {
        vec3 reflectance = h.surface.albedo*((1.0-h.surface.metallic)*h.surface.ao);
        storePair(slot,light,throughput*(reflectance*0.96));
        storePair(slot+3u,p,h.surface.normal);
        uint offset = atomicAdd(nextHistory[0].y,1u);
        nextHistory[tickets+offset] = uvec2(path,paths);
    } else {
        storePair(slot,vec3(0),vec3(0));
        nextHistory[slot+3u].x = uint(paths);
    }
}
