// Shared surface lighting for Vulkan, DXR and compute traversal.
layout(binding=0) uniform sampler2D scene[4];
#if !defined(KAIJU_SOFTWARE_GI) && !defined(KAIJU_SURFACE_DISPLAY)
layout(binding=1) uniform accelerationStructureEXT geometry;
#endif
#ifdef KAIJU_DXR
layout(rgba16f, binding=2) writeonly uniform image2D resolved;
#else
layout(std430, binding=2) writeonly buffer Resolved { uvec2 color[]; };
#endif
layout(std430, binding=3) buffer Signal { uint raw[]; };
layout(std430, binding=4) readonly buffer History { uvec2 history[]; };
layout(std430, binding=5) buffer Next { uvec2 nextHistory[]; };
struct Lamp {
    vec4 position;  // xyz, range (negative = toward directional light)
    vec4 radiation; // linear intensity, constant attenuation
    vec4 falloff;   // linear, quadratic, inner and outer cutoff
    vec4 cone;      // spot direction or zero, casts shadows
};
layout(std140,binding=6) uniform Lighting {
    mat4 previousVP;
    vec4 cameraDepth;
    Lamp lamps[20];
    uvec4 raster; // active extent, temporal mode, motion available
    vec4 jitter;
};
layout(push_constant) uniform Settings {
    vec4 ambient;    // incident diffuse and shadow reach
    vec4 reflection; // distance, strength (software reuse bank), max roughness (GI pitch), samples
    vec4 camera;     // position and receiver cutoff
    vec4 gi;         // distance, strength, sample phase, surface quality
    vec4 tuning;     // lights, history weight, pass (0 raw, 1 trace, 2 output, 3 grid, 4 queue, 5 clear), view
};

const float pi = 3.14159265;

#ifndef KAIJU_SURFACE_DISPLAY
bool blocked(vec3 origin, vec3 direction, float limit) {
#ifdef KAIJU_SOFTWARE_GI
    return softwareBlocked(origin, direction, limit);
#else
    rayQueryEXT q;
    rayQueryInitializeEXT(q, geometry, gl_RayFlagsTerminateOnFirstHitEXT,
                          0xff, origin, 0.001, direction, limit);
    while (rayQueryProceedEXT(q)) {
        if (rayQueryGetIntersectionTypeEXT(q, false) == gl_RayQueryCandidateIntersectionTriangleEXT &&
            rayMaskedHit(rayQueryGetIntersectionInstanceCustomIndexEXT(q,false),
                         rayQueryGetIntersectionPrimitiveIndexEXT(q,false),
                         rayQueryGetIntersectionBarycentricsEXT(q,false)))
            rayQueryConfirmIntersectionEXT(q);
    }
    return rayQueryGetIntersectionTypeEXT(q,true) != gl_RayQueryCommittedIntersectionNoneEXT;
#endif
}

float bias(vec3 pos) { return max(0.002, length(pos) * 0.000002); }

vec3 shadeHit(RayMaterial m, vec3 pos, vec3 V, bool diffuseOnly, bool terminal) {
    vec3 N = m.normal;
    vec3 diffuse = m.albedo * (1.0 - m.metallic);
    // A continuation accounts for the environment itself. Subtracting
    // ambient after the radiance clamp would also erase direct light.
    vec3 outgoing = m.emission;
    if (terminal) outgoing += diffuse * m.ao * ambient.rgb;
    // GGX with a minimum width for a single sample of the secondary lobe.
    float a2 = pow(max(m.roughness, 0.2), 4.0);
    float NV = max(dot(N,V), 0.001);
    vec3 F0 = mix(vec3(0.04),m.albedo,m.metallic);
    for (int i=0; i<int(tuning.x); ++i) {
        Lamp lamp = lamps[i];
        vec3 L = lamp.position.xyz;
        float reach = ambient.w;
        float weight = 1.0;
        if (lamp.position.w >= 0.0) {
            L -= pos;
            float d = length(L);
            if (d < 0.004 || (lamp.position.w > 0.0 && d >= lamp.position.w)) continue;
            L /= d;
            reach = diffuseOnly ? min(reach,d - 0.002) : d - 0.002;
            if (lamp.position.w > 0.0)
                weight *= 1.0 - smoothstep(0.9 * lamp.position.w, lamp.position.w, d);
            if (dot(lamp.cone.xyz,lamp.cone.xyz)>0.0)
                weight *= clamp((dot(-L,lamp.cone.xyz)-lamp.falloff.w) / max(0.0001,lamp.falloff.z-lamp.falloff.w),0.0,1.0);
            weight /= max(lamp.radiation.w + d*(lamp.falloff.x+d*lamp.falloff.y),0.0001);
        }
        float NL = dot(N,L);
        if (NL <= 0.0 || weight <= 0.0) continue;
        if (lamp.cone.w > 0.0 && blocked(pos + N * bias(pos),L,reach)) continue;
        if (diffuseOnly) {
            outgoing += diffuse * lamp.radiation.rgb * (0.96 * NL * weight / pi);
            continue;
        }
        vec3 H = normalize(L+V);
        float NH = max(0.0,dot(N,H));
        vec3 F = mix(F0,vec3(1.0),pow(1.0-clamp(dot(V,H),0.0,1.0),5.0));
        float denom = NH*NH*(a2-1.0)+1.0;
        float D = a2 / max(pi*denom*denom,1e-6);
        float visibility = 0.5 / (NL*sqrt(a2+(1.0-a2)*NV*NV) + NV*sqrt(a2+(1.0-a2)*NL*NL));
        outgoing += (diffuse*(1.0-F)/pi + F*D*visibility) * lamp.radiation.rgb * (NL*weight);
    }
    // Limit fireflies from singular near-field sources in the low sample budget.
    return clamp(outgoing,vec3(0.0),vec3(64.0));
}

#ifndef KAIJU_TRACE_RAYS
#include "ray_indirect_payload.glsl"
#endif
// The DXR library replaces this function with TraceRay. Its closest
// hit and any hit entry points call the same material and mask helpers.
IndirectHit queryIndirect(vec3 origin, vec3 direction, float limit) {
#ifdef KAIJU_TRACE_RAYS
    traceRayEXT(geometry,gl_RayFlagsNoneEXT,0xff,0,0,0,origin,0.001,direction,limit,0);
    return payload;
#elif defined(KAIJU_SOFTWARE_GI)
    float d;
    uint instanceID, primitive;
    vec2 uv;
    mat4x3 inverseModel;
    if (softwareHit(origin,direction,limit,d,instanceID,primitive,uv,inverseModel))
        return IndirectHit(rayMaterial(instanceID,primitive,uv,inverseModel,direction),d);
    IndirectHit miss;
    miss.distanceToHit = -1.0;
    return miss;
#else
    rayQueryEXT q;
    rayQueryInitializeEXT(q,geometry,gl_RayFlagsNoneEXT,0xff,origin,0.001,direction,limit);
    while (rayQueryProceedEXT(q)) {
        if (rayQueryGetIntersectionTypeEXT(q,false) == gl_RayQueryCandidateIntersectionTriangleEXT &&
            rayMaskedHit(rayQueryGetIntersectionInstanceCustomIndexEXT(q,false),
                         rayQueryGetIntersectionPrimitiveIndexEXT(q,false),
                         rayQueryGetIntersectionBarycentricsEXT(q,false)))
            rayQueryConfirmIntersectionEXT(q);
    }
    if (rayQueryGetIntersectionTypeEXT(q,true) == gl_RayQueryCommittedIntersectionNoneEXT) {
        IndirectHit miss;
        miss.distanceToHit = -1.0;
        return miss;
    }
    float d = rayQueryGetIntersectionTEXT(q,true);
    RayMaterial m = rayMaterial(rayQueryGetIntersectionInstanceIdEXT(q,true),
        rayQueryGetIntersectionPrimitiveIndexEXT(q,true),rayQueryGetIntersectionBarycentricsEXT(q,true),
        rayQueryGetIntersectionWorldToObjectEXT(q,true),direction);
    return IndirectHit(m,d);
#endif
}

vec3 incident(vec3 origin, vec3 direction, float limit) {
    IndirectHit hit = queryIndirect(origin,direction,limit);
    float d = hit.distanceToHit;
    if (d <= 0.0) return vec3(0);
    RayMaterial m = hit.surface;
    return shadeHit(m,origin+direction*d,-direction,false,true) * (1.0-smoothstep(0.8*limit,limit,d));
}

#endif
vec2 receiverFactors(vec3 packed) {
    uint xy = packHalf2x16(packed.xy), z = packHalf2x16(packed.zz);
    uint bits = (xy & 7u) | ((xy >> 13u) & 56u) | ((z & 7u) << 6u);
    return vec2(bits & 31u, bits >> 5u) / vec2(31.0,15.0);
}

#ifndef KAIJU_SURFACE_DISPLAY
vec3 integrateReflection(ivec2 pixel, vec3 pos, vec3 N, vec2 factors, vec3 base) {
    vec3 V = normalize(camera.xyz-pos);
    if (dot(N,V) < 0.0) N = -N;
    vec3 origin = pos + N*bias(pos);
    vec3 T = normalize(cross(abs(N.y)<0.99 ? vec3(0,1,0) : vec3(1,0,0),N));
    vec3 B = cross(N,T);
    float rough = factors.x, metal = factors.y;
    // Approximate receiver tint from the resolved HDR buffer. The hit
    // itself uses texture samples and material factors at its barycentrics.
    vec3 tint = clamp((base + 0.04) / (max(max(base.r,base.g),base.b) + 0.04),0.0,1.0);
    vec3 F = mix(mix(vec3(0.04),tint,metal),vec3(1.0),pow(1.0-clamp(dot(N,V),0.0,1.0),5.0));
    float noise = fract(52.982 * fract(dot(vec2(pixel),vec2(0.06711056,0.00583715))));
    float phase = mod(gi.z,8.0);
    vec3 result = vec3(0);
    for (int i=0; i<int(reflection.w); ++i) {
        float u = fract(noise + 0.375*phase + float(i)*0.618034);
        float v = fract(noise*17.71 + 0.625*phase + float(i)*0.414214);
        vec3 axis = T*cos(u*2.0*pi)+B*sin(u*2.0*pi);
        if (reflection.x > 0.0 && rough <= reflection.z) {
            // GGX half-vector sample for a perceptually rough mirror.
            vec3 H = normalize(N + axis*(rough*rough*sqrt(v/max(1.0-v,1e-6))));
            vec3 L = reflect(-V,H);
            if (dot(L,N) > 0.0)
                result += incident(origin,L,reflection.x)*F*(reflection.y*(1.0-0.6*rough));
        }
    }
    return result / reflection.w;
}
#endif


// Positive HDR signal with five exponent bits and six or five mantissa
// bits per channel. This fits the same raw/history slots as visibility.
uint packF2x11_1x10(vec3 value) {
    uint rg=packHalf2x16(value.xy);
    uint b=packHalf2x16(vec2(value.z,0));
    // Round each positive half to nearest, breaking ties toward even.
    // Truncating on each history write biases the image toward black.
    rg += 0x00070007u + ((rg>>4u)&0x00010001u);
    b += 15u + ((b>>5u)&1u);
    return ((rg>>4u)&2047u) | ((rg>>9u)&0x3ff800u) | ((b&0x7fe0u)<<17u);
}

vec3 unpackF2x11_1x10(uint bits) {
    uint rg=((bits&2047u)<<4u) | ((bits&0x3ff800u)<<9u);
    return vec3(unpackHalf2x16(rg),unpackHalf2x16((bits>>17u)&0x7fe0u).x);
}

vec4 unpackRaySignal(uint bits) { return vec4(unpackF2x11_1x10(bits), 0); }
#include "ray_surface.glsl"
#include "surface_gi.glsl"
#ifdef KAIJU_SOFTWARE_GI
#include "surface_reuse.glsl"
#endif

vec3 denoise(ivec2 pixel, ivec2 size, vec3 pos, vec3 n, vec2 factors, vec4 motion) {
    vec3 sum = unpackF2x11_1x10(raw[pixel.y*size.x+pixel.x]);
    vec3 lo=sum, hi=sum;
    float w=1.0;
    float threshold = max(0.01,distance(camera.xyz,pos)*0.004);
    for (int y=-1; y<=1; ++y) {
        for (int x=-1; x<=1; ++x) {
            ivec2 p=pixel+ivec2(x,y);
            if ((x==0 && y==0)||any(lessThan(p,ivec2(0)))||any(greaterThanEqual(p,size))) continue;
            vec4 neighbor = texelFetch(scene[1],p,0);
            if ((floatBitsToUint(neighbor.w)&0xc0000000u)!=0xc0000000u) continue;
            float plane = abs(dot(n,pos-neighbor.xyz));
            if (plane >= threshold) continue;
            vec3 other = texelFetch(scene[2],p,0).xyz;
            if (distance(receiverFactors(other),factors)>0.15) continue;
            float cosine = dot(n,other);
            if (cosine<=0.9) continue;
            float weight = smoothstep(0.9,1.0,cosine)*(1.0-plane/threshold);
            weight *= x*y==0 ? 0.5 : 0.25;
            vec3 value = unpackF2x11_1x10(raw[p.y*size.x+p.x]);
            sum += value*weight;
            w += weight;
            lo=min(lo,value);
            hi=max(hi,value);
        }
    }
    return filterRayHistory(pixel, size, pos, n, motion, vec4(sum/w,0), vec4(lo,0), vec4(hi,0), tuning.y).rgb;
}

void main() {
#ifdef KAIJU_TRACE_RAYS
    ivec2 pixel=ivec2(gl_LaunchIDEXT.xy);
#else
    ivec2 pixel=ivec2(gl_GlobalInvocationID.xy);
#endif
    ivec2 size=ivec2(raster.xy);
#ifdef KAIJU_SOFTWARE_GI
    if (reflection.y > 0.0) {
        if (tuning.z == 5.0) {
            if (gl_LocalInvocationIndex == 0u) nextHistory[0].x = 0u;
            return;
        }
        if (tuning.z == 4.0) {
            queueSurfaceGrid(pixel,size);
            return;
        }
        uint item = (gl_WorkGroupID.y*gl_NumWorkGroups.x+gl_WorkGroupID.x)*64u+gl_LocalInvocationIndex;
        if (item >= nextHistory[0].x) return;
        pixel = ivec2(nextHistory[1u+item]);
    }
#endif
    int pitch = surfacePitch();
#ifdef KAIJU_SURFACE_DISPLAY
    // Every invocation reaches the workgroup barrier, even at partial edges.
    bool grid = gridFilter(pitch);
    if (grid && tuning.z==3.0) {
        filterGrid(pixel,size,pitch);
        return;
    }
    if (pitch > 1 && !grid) loadDisplayTiles(size,pitch);
#endif
    ivec2 address = pixel;
    ivec2 extent = tuning.z==1.0 ? (size+pitch-1)/pitch : size;
    if (any(greaterThanEqual(address,extent))) return;
    int index=address.y*extent.x+address.x;
    if (tuning.z==1.0) pixel=surfaceCenter(address,size,pitch);
    vec4 pos=texelFetch(scene[1],pixel,0);
    vec3 packed=texelFetch(scene[2],pixel,0).xyz;
    vec4 hdr=texelFetch(scene[0],pixel,0);
    vec2 factors=receiverFactors(packed);
    float d=distance(pos.xyz,camera.xyz);
    bool receiver=(floatBitsToUint(pos.w)&0xc0000000u)==0xc0000000u && d>0.001 && d<camera.w && dot(packed,packed)>0.25;
    bool diffuse=receiver && gi.x>0.0 && factors.y<1.0;
    vec3 n=receiver ? normalize(packed) : vec3(0,1,0);
    vec3 value=vec3(0);
#ifdef KAIJU_SURFACE_DISPLAY
    if (tuning.z==2.0) {
        vec4 motion = raster.w != 0u ? texelFetch(scene[3], pixel, 0) : vec4(0);
        if (receiver) {
            if (grid) value=expandGrid(pixel,size,pos.xyz,n,pitch);
            else if (pitch > 1) value=displaySurface(pixel,size,pos.xyz,n,factors,motion,pitch);
            else if (!surfaceCoverage()) value=denoise(pixel,size,pos.xyz,n,factors,motion);
        }
        if (!grid) nextHistory[index]=receiver && !surfaceCoverage() ? uvec2(packF2x11_1x10(value),surfaceKey(n,dot(cameraDepth,vec4(pos.xyz,1)), motion.w != 0.0)) : uvec2(0);
        if (!surfaceCoverage() && matteImage()) {
            value *= diffuseColor(floatBitsToUint(pos.w),max(hdr.rgb,vec3(0))) * (1.0-factors.y);
        }
    } else
#endif
    {
#ifndef KAIJU_SURFACE_DISPLAY
        // Send a unit mask through the same spatial filters as the image.
        // An eligible black surface still has coverage, even on a ray miss.
        if (surfaceCoverage()) value=vec3(diffuse ? 1.0 : 0.0);
        else if (receiver) {
            vec3 base=max(hdr.rgb,vec3(0));
#ifndef KAIJU_SOFTWARE_GI
            if (reflection.x > 0.0) value=integrateReflection(pixel,pos.xyz,n,factors,base);
#endif
            if (diffuse) value+=solveSurface(address,pos,n,factors.y,base);
        }
        if (tuning.z==1.0) {
            raw[index]=packF2x11_1x10(value);
#ifdef KAIJU_SOFTWARE_GI
            if (reflection.y > 0.0) {
                int cells = extent.x*extent.y;
                int bank = (int(reflection.y)-1)&1;
                raw[cells+(bank*cells+index)*sampleWords+6] = raw[index];
            }
#endif
            return;
        }
#endif
    }
    if (surfaceCoverage()) {
        // Center coordinates include the clamped final partial footprint.
        bool center=all(equal(pixel,surfaceCenter(pixel/pitch,size,pitch)));
        hdr.rgb=!diffuse ? vec3(0) : center ? vec3(0,1,1) :
            value.x>0.0 ? vec3(0,0,1) : vec3(1,0.25,0);
    } else {
        // Keep the receiver tint intact through integration, then remove the
        // lit base only for the isolated reflection or GI view.
        if (tuning.w != 0.0) hdr.rgb=vec3(0);
        hdr.rgb=min(hdr.rgb + value*(1.0-smoothstep(0.9*camera.w,camera.w,d)),vec3(65504.0));
    }
#ifdef KAIJU_DXR
    imageStore(resolved, pixel, hdr);
#else
    color[index]=uvec2(packHalf2x16(hdr.rg),packHalf2x16(hdr.ba));
#endif
}
