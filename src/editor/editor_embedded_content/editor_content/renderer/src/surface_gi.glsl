// A visible surface cache. Each entry belongs to one raster footprint,
// identified by the position and normal attachments. The first pass solves
// it independently; only the final display pass reconstructs missing pixels.
// The trace never reads a neighbor's illumination or a retained light path.
int surfacePitch() {
    if (gi.x <= 0.0 || reflection.x > 0.0 || tuning.z == 0.0) return 1;
    return max(int(reflection.z),1);
}

bool surfaceCoverage() { return tuning.w == 2.0; }

vec3 diffuseColor(uint flags, vec3 base) {
    if ((flags & 0x20000000u) != 0u) {
        uint c = ((flags >> 2u) & 63u) | (((flags >> 23u) & 31u) << 6u);
        vec3 s = vec3(c & 15u,(c >> 4u) & 15u,c >> 8u) / vec3(15,15,7);
        return s*s;
    }
    // The direct shadow pass can occupy the same bits. Recover chroma
    // from the shaded image in that case, with a neutral dark-room limit.
    return (base + 0.02) / max(1.0, max(base.x,max(base.y,base.z)) + 0.02);
}

// Filter a completed neutral matte image for diffuse-only views. Apply the
// actual receiver color once at display resolution. Combined reflections
// and raw views already include material response in their final color.
bool matteImage() {
    return reflection.x <= 0.0 && gi.x > 0.0 && tuning.z != 0.0;
}

#ifndef KAIJU_SURFACE_DISPLAY
// Project an equal-area disk sample onto the unit hemisphere. The resulting
// density is cos(theta)/pi, canceling the Lambert factor in the integral.
vec3 surfaceDirection(vec3 n, vec2 samplePair) {
    vec3 axis = abs(n.x) < 0.8 ? vec3(1,0,0) : vec3(0,1,0);
    vec3 t = normalize(cross(axis,n));
    float angle = 2.0*pi*samplePair.y;
    return sqrt(1.0-samplePair.x)*n + sqrt(samplePair.x)*
        (cos(angle)*t + sin(angle)*cross(n,t));
}

// The two directions have separate disk areas and azimuths. Stagger
// their four coordinates using only the raster address and frame phase.
vec4 surfaceRotation(ivec2 address) {
    uvec2 p = uvec2(address)+1u;
    uvec2 r = p*uvec2(13579,41843) + p.yx*uvec2(37663,17981);
    r = (r ^ (r >> 9u)) * uvec2(76367,51949);
    r = (r ^ (r >> 16u)) * uvec2(92821,49787);
    return vec4(uvec4(r & 65535u,r >> 16u)) / 65536.0;
}

// For P paths, phase + 8*i runs through all 8*P residues over one
// jitter cycle. Each stride is coprime to 8*P and spreads nearby phases
// apart on both disks. Odd cycle increments subdivide each interval
// 1024 ways. Reduce them before adding the finer raster offset.
vec4 surfaceSequence(int paths, out vec4 pathStep) {
    vec4 stride = paths == 1 ? vec4(3,1,1,3) :
                  paths == 2 ? vec4(3,7,5,1) :
                  paths == 3 ? vec4(7,11,5,1) : vec4(7,15,11,13);
    float cycle = floor(gi.z/8.0);
    vec4 advance = mod(cycle*vec4(7601,4313,1939,2949),8192.0*float(paths));
    pathStep = fract(stride/float(paths));
    return fract((stride*mod(gi.z,8.0) + advance/1024.0)/(8.0*float(paths)));
}

// Fresh paths at every solve. The receiver already gets direct sky from
// raster lighting. A first miss therefore adds nothing. The last surface
// uses the environment term, never adding it twice at intermediate hits.
vec3 solveSurface(ivec2 address, vec4 pos, vec3 normal, float metal, vec3 base) {
    vec3 directionToEye = camera.xyz-pos.xyz;
    vec3 n = dot(normal,directionToEye) < 0.0 ? -normal : normal;
    vec3 rho = vec3(0.96);
    if (!matteImage()) rho *= diffuseColor(floatBitsToUint(pos.w),base) * (1.0-metal);
    int paths = gi.w == 3.0 ? 4 : gi.w == 4.0 ? int(reflection.w) : gi.w == 2.0 ? 2 : 1;
    int segments = gi.w == 1.0 ? 1 : 2;
    // Keep indirect detail at the outer edge with one full-length path.
    if (gi.w == 2.0 && length(directionToEye) > camera.w*0.7) paths = 1;
    vec4 pathStep;
    vec4 shift = surfaceRotation(address) + surfaceSequence(paths,pathStep);
    vec3 result = vec3(0);
    for (int i=0; i<paths; ++i) {
        vec4 xi = fract(shift + pathStep*float(i));
        vec3 p = pos.xyz;
        vec3 axis = n;
        vec3 throughput = rho;
        for (int bounce=0; bounce<segments; ++bounce) {
            vec3 omega = surfaceDirection(axis,bounce == 0 ? xi.xy : xi.zw);
            vec3 start = p + axis*bias(p);
            IndirectHit h = queryIndirect(start,omega,gi.x);
            if (h.distanceToHit <= 0.0) {
                if (bounce > 0) result += throughput * ambient.rgb;
                break;
            }
            p = start + omega*h.distanceToHit;
            RayMaterial m = h.surface;
            vec3 light = shadeHit(m,p,-omega,true,bounce+1 == segments);
            vec3 reflectance = m.albedo * ((1.0-m.metallic)*m.ao);
            result += throughput * light;
            throughput *= reflectance*0.96;
            axis = m.normal;
        }
    }
    return clamp(result*(gi.y/float(paths)),vec3(0),vec3(512));
}
#endif

ivec2 surfaceCenter(ivec2 tile, ivec2 size, int pitch) {
    return min(size-1,tile*pitch+ivec2(pitch/2));
}

#ifdef KAIJU_SURFACE_DISPLAY
// Stage a patch of finished image estimates for one 8x8 display group.
// At most four centers per axis plus two display taps on either side.
// Both filters work on completed image colors. Nothing in this patch is
// available to the tracing kernels or retained as a secondary light source.
shared vec3 tilePosition[64];
shared vec4 tileNormal[64];
shared vec3 tileSignal[64];
shared vec3 displayColor[64];

float planeTolerance(vec3 p, int pitch, int height) {
    return max(0.008, length(camera.xyz-p)*max(0.003,0.45*float(pitch)/float(height)));
}

// Medium reconstructs the matte image at the shading grid before expanding
// to the raster. One invocation per grid cell updates only its own displayed
// color and visibility key. No history or neighboring signal enters tracing.
bool gridFilter(int pitch) {
    return gi.w == 0.0 && pitch > 1;
}

void filterGrid(ivec2 tile, ivec2 size, int pitch) {
    ivec2 extent = (size+pitch-1)/pitch;
    if (any(greaterThanEqual(tile,extent))) return;
    int i = tile.y*extent.x+tile.x;
    ivec2 pixel = surfaceCenter(tile,size,pitch);
    vec4 pos = texelFetch(scene[1],pixel,0);
    vec3 axis = texelFetch(scene[2],pixel,0).xyz;
    float d = distance(camera.xyz,pos.xyz);
    if ((floatBitsToUint(pos.w)&0xc0000000u)!=0xc0000000u || d<=0.001 || d>=camera.w || dot(axis,axis)<=0.25) {
        nextHistory[i] = uvec2(0);
        return;
    }
    vec3 n = normalize(axis);
    float metal = receiverFactors(axis).y;
    float tolerance = planeTolerance(pos.xyz,pitch,size.y);
    vec3 sum = unpackF2x11_1x10(raw[i]);
    vec3 peak = sum;
    float total = 1.0;
    for (int y=-2; y<=2; ++y) {
        for (int x=-2; x<=2; ++x) {
            ivec2 t = tile+ivec2(x,y);
            if ((x==0 && y==0) || any(lessThan(t,ivec2(0))) || any(greaterThanEqual(t,extent))) continue;
            ivec2 q = surfaceCenter(t,size,pitch);
            vec4 world = texelFetch(scene[1],q,0);
            if ((floatBitsToUint(world.w)&0xc0000000u)!=0xc0000000u) continue;
            float plane = abs(dot(n,pos.xyz-world.xyz));
            vec3 other = texelFetch(scene[2],q,0).xyz;
            float cosine = dot(n,other);
            if (cosine < 0.9 || plane >= tolerance || abs(receiverFactors(other).y-metal)>0.2) continue;
            float weight = exp2(-0.65*float(x*x+y*y))*smoothstep(0.9,1.0,cosine)*(1.0-plane/tolerance);
            vec3 sampleColor = unpackF2x11_1x10(raw[t.y*extent.x+t.x]);
            sum += sampleColor*weight;
            peak = max(peak,sampleColor);
            total += weight;
        }
    }
    // In coverage mode this buffer carries support only to expandGrid.
    // Never blend earlier frames into the current footprint.
    if (surfaceCoverage()) {
        nextHistory[i] = uvec2(packF2x11_1x10(vec3(sum.x>0.0 ? 1.0 : 0.0)),1u);
        return;
    }
    vec4 motion = raster.w != 0u ? texelFetch(scene[3],pixel,0) : vec4(0);
    vec3 current = sum/total;
    vec3 value = filterRayImage(tile,extent,size,pitch,pos.xyz,n,motion,vec4(current,0),vec4(0),
        vec4(1.35*peak+0.025,0),tuning.y).rgb;
    value = mix(value,value*0.4,equal(peak,vec3(0)));
    nextHistory[i] = uvec2(packF2x11_1x10(value),surfaceKey(n,dot(cameraDepth,vec4(pos.xyz,1)),motion.w!=0.0));
}

vec3 expandGrid(ivec2 pixel, ivec2 size, vec3 p, vec3 n, int pitch) {
    ivec2 extent = (size+pitch-1)/pitch;
    vec2 t = (vec2(pixel)-float(pitch/2))/float(pitch);
    ivec2 first = ivec2(floor(t));
    vec2 f = fract(t);
    vec2 wx = vec2(1.0-f.x,f.x), wy = vec2(1.0-f.y,f.y);
    float tolerance = planeTolerance(p,pitch,size.y);
    vec3 sum = vec3(0);
    float total = 0.0;
    for (int y=0; y<2; ++y) {
        for (int x=0; x<2; ++x) {
            ivec2 tile = clamp(first+ivec2(x,y),ivec2(0),extent-1);
            uvec2 sampleValue = nextHistory[tile.y*extent.x+tile.x];
            ivec2 q = surfaceCenter(tile,size,pitch);
            vec3 pos = texelFetch(scene[1],q,0).xyz;
            vec3 axis = texelFetch(scene[2],q,0).xyz;
            float plane = abs(dot(n,p-pos));
            float weight = wx[x]*wy[y]*smoothstep(0.8,1.0,dot(n,axis))*max(0.0,1.0-plane/tolerance);
            if (sampleValue.y==0u) weight=0.0;
            sum += weight*unpackF2x11_1x10(sampleValue.x);
            total += weight;
        }
    }
    return sum/max(total,0.00001);
}

void loadDisplayTiles(ivec2 size, int pitch) {
    int side = pitch == 2 ? 8 : 6;
    int lane = int(gl_LocalInvocationIndex);
    ivec2 coord = ivec2(lane%side,lane/side);
    if (lane < side*side) {
        ivec2 start = (ivec2(gl_WorkGroupID.xy)*8)/pitch-2;
        ivec2 tile = start+coord;
        ivec2 extent = (size+pitch-1)/pitch;
        vec3 p = vec3(0), value = vec3(0);
        vec4 n = vec4(0);
        if (all(greaterThanEqual(tile,ivec2(0))) && all(lessThan(tile,extent))) {
            ivec2 q = surfaceCenter(tile,size,pitch);
            vec4 world = texelFetch(scene[1],q,0);
            if ((floatBitsToUint(world.w)&0xc0000000u)==0xc0000000u) {
                p = world.xyz;
                vec3 axis = texelFetch(scene[2],q,0).xyz;
                n = vec4(axis,receiverFactors(axis).y);
                value = unpackF2x11_1x10(raw[tile.y*extent.x+tile.x]);
            }
        }
        tilePosition[lane]=p;
        tileNormal[lane]=n;
        tileSignal[lane]=value;
    }
    barrier();
    // Low-pass the coarse image before expanding it. An isolated bright
    // path should not appear as a sharply defined square on a matte wall.
    if (all(greaterThan(coord,ivec2(0))) && all(lessThan(coord,ivec2(side-1)))) {
        vec4 n = tileNormal[lane];
        vec3 p = tilePosition[lane];
        float tolerance = planeTolerance(p,pitch,size.y);
        vec3 sum = tileSignal[lane];
        float total = 1.0;
        for (int y=-1; y<=1; ++y) {
            for (int x=-1; x<=1; ++x) {
                if (x==0 && y==0) continue;
                int j = lane+y*side+x;
                vec4 other = tileNormal[j];
                float plane = abs(dot(n.xyz,p-tilePosition[j]));
                float similarity = dot(n.xyz,other.xyz);
                if (similarity < 0.9 || plane >= tolerance || abs(n.w-other.w)>0.2) continue;
                float weight = (x*y==0 ? 0.75 : 0.5)*smoothstep(0.9,1.0,similarity)*(1.0-plane/tolerance);
                sum += tileSignal[j]*weight;
                total += weight;
            }
        }
        displayColor[lane] = sum/total;
    }
    barrier();
}

// The three quadratic weights sum to one. Reject contributions across
// silhouettes before normalizing the remaining display stencil.
vec3 surfaceWeights(float f) {
    return vec3(0.5*(0.5-f)*(0.5-f),0.75-f*f,0.5*(0.5+f)*(0.5+f));
}

vec3 displaySurface(ivec2 pixel, ivec2 size, vec3 p, vec3 n, vec2 factors, vec4 motion, int pitch) {
    int side = pitch == 2 ? 8 : 6;
    ivec2 local = pixel/pitch-(ivec2(gl_WorkGroupID.xy)*8)/pitch+1;
    vec2 f = (vec2(pixel%pitch)+0.5)/float(pitch)-0.5;
    vec3 wx=surfaceWeights(f.x), wy=surfaceWeights(f.y);
    float tolerance = planeTolerance(p,pitch,size.y);
    vec3 sum = vec3(0), hi = vec3(0);
    float total = 0.0;
    for (int y=0; y<3; ++y) {
        for (int x=0; x<3; ++x) {
            int index = (local.y+y)*side + local.x+x;
            vec4 other = tileNormal[index];
            float plane = abs(dot(n,p-tilePosition[index]));
            float alignment = dot(n,other.xyz);
            if (plane >= tolerance || alignment < 0.8 || abs(other.w-factors.y)>0.2) continue;
            float weight = wx[x]*wy[y]*smoothstep(0.8,1.0,alignment)*(1.0-plane/tolerance);
            vec3 value = displayColor[index];
            sum += weight*value;
            total += weight;
            hi = max(hi,value);
        }
    }
    if (total <= 0.0) return vec3(0);
    if (surfaceCoverage()) return sum;
    // A dark footprint can be a missed emitter. Allow a small residual,
    // but bound old highlights even when the new light is dim and nonzero.
    vec3 current = sum/total;
    vec3 filtered = filterRayHistory(pixel,size,p,n,motion,vec4(current,0),
        vec4(0),vec4(1.35*hi+0.025,0),tuning.y).rgb;
    return mix(filtered, filtered*0.4, equal(hi,vec3(0)));
}
#endif
