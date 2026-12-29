// Software High only. The display filter consumes raw[0..cells). Keep two
// disjoint banks of seven words per cell in the remainder of that allocation.
// Reuse the receiver's own incident diffuse sample, never a filtered neighbor
// or a secondary light source. Retain its original position to prevent drift.
const int sampleWords = 7;
const uint refreshPeriod = 3u;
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
