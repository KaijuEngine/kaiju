#include "surface_gi_buffer.glsl"

#ifdef KAIJU_SURFACE_CHART
#define CACHE_WORD(i) surfaceGI.words[i]
#include "surface_cache.glsl"
layout(set=0, binding=13) uniform sampler2D giChartAtlas;

#ifdef KAIJU_SURFACE_FANS
vec2 giFanPoint(uint at) {
    return uintBitsToFloat(uvec2(surfaceGI.words[at],surfaceGI.words[at+1u]));
}
vec3 giFanSite(uint at, vec2 uv, vec2 scale) {
    uint id = surfaceGI.words[at+2u];
    if (id == 0xffffffffu) return textureLod(giChartAtlas,(uv+giFanPoint(at))*scale,0.).rgb;
    return texelFetch(giChartAtlas,ivec2(id&65535u,id>>16),0).rgb;
}
float giFanDet(vec2 a, vec2 b) {
    return a.x*b.y-a.y*b.x;
}
#ifdef KAIJU_SURFACE_POLAR
// Each record belongs to one convex receiver. Use the actual fragment
// bearing about the foot of the edge, not the bearing of the cell centre.
// The ordinary reader stays valid through the smooth outer transition.
vec3 giPolarTexel(uint id) {
    return texelFetch(giChartAtlas,ivec2(id&65535u,id>>16),0).rgb;
}
vec4 giPolarLight(uint dir, vec2 p) {
    if (surfaceGI.words[dir-2u]!=0x504f4c31u) return vec4(0.);
    uint off=surfaceGI.words[dir-1u];
    if (off==0u) return vec4(0.);
    uint first=dir+off;
    uint count=surfaceGI.words[first];
    float best=1.;
    vec2 v=vec2(0.);
    uint base=0u;
    for (uint i=0u;i<count;i++) {
        uint at=first+1u+66u*i;
        vec2 d=p-giFanPoint(at);
        float rr=dot(d,d);
        if (rr<best) {best=rr; base=at+2u; v=d;}
    }
    if (base==0u) return vec4(0.);
    float r=sqrt(best);
    float a=v.x==0. ? 8.*sign(v.y) : atan(v.y,v.x)*(32./6.283185307179586);
    uint k=uint(int(floor(a))+32)&31u;
    uint x=base+2u*k,y=base+2u*((k+1u)&31u);
    uvec4 sites=uvec4(surfaceGI.words[x],surfaceGI.words[x+1u],
                      surfaceGI.words[y],surfaceGI.words[y+1u]);
    if (any(equal(sites,uvec4(0xffffffffu)))) return vec4(0.);
    float t=clamp((r-.008)/.492,0.,1.);
    vec3 lo=mix(giPolarTexel(sites.x),giPolarTexel(sites.y),t);
    vec3 hi=mix(giPolarTexel(sites.z),giPolarTexel(sites.w),t);
    return vec4(mix(lo,hi,fract(a)),1.-smoothstep(.50,1.,r));
}
#endif
// Each convex ring is CCW. Interpolate from the interior to consecutive
// edge knots. Coordinates are relative to the unit cell, not world space.
vec3 giFanLight(uint at, vec2 uv, vec2 pos) {
    uint n = surfaceGI.words[at];
    vec2 c = giFanPoint(at+1u);
    vec2 scale = 1./vec2(textureSize(giChartAtlas,0));
    vec2 p = pos-c;
    uint first = at+3u;
    uint left = at+3u*n;
    vec2 a = giFanPoint(left)-c;
#ifdef KAIJU_SURFACE_RING
    // The geometric centre is the arithmetic mean of the edge knots.
    // Apply that same linear functional to incident light, so a narrow
    // patch never reintroduces the wider private footprint at its centre.
    vec3 sum = vec3(0.), edge = vec3(0.);
    vec3 prev = giFanSite(left,uv,scale);
    vec3 last = prev;
    float weight = -1.;
    for (uint j=0u;j<n;j++) {
        uint right = first+3u*j;
        vec2 b = giFanPoint(right)-c;
        vec3 sampleRGB = j+1u==n ? last : giFanSite(right,uv,scale);
        sum+=sampleRGB;
        float area = giFanDet(a,b);
        float l = giFanDet(p,b), r = giFanDet(a,p);
        if (weight<0. && area>0. && l>=0. && r>=0.) {
            float total = max(area,l+r);
            edge=prev*(l/total)+sampleRGB*(r/total);
            weight=max(0.,total-(l+r))/total;
        }
        a=b;
        prev=sampleRGB;
    }
    if (weight>=0.) return edge+sum*(weight/float(n));
#else
    for (uint j=0u;j<n;j++) {
        uint right = first+3u*j;
        vec2 b = giFanPoint(right)-c;
        float area = giFanDet(a,b);
        float l = giFanDet(p,b), r = giFanDet(a,p);
        if (area>0. && l>=0. && r>=0.) {
            float total = max(area,l+r);
            vec3 centre = textureLod(giChartAtlas,(uv+c)*scale,0.).rgb;
            return (centre*max(0.,total-(l+r))+giFanSite(left,uv,scale)*l+giFanSite(right,uv,scale)*r)/total;
        }
        left=right;
        a=b;
    }
#endif
    return textureLod(giChartAtlas,(uv+clamp(pos,vec2(0.),vec2(1.)))*scale,0.).rgb;
}
#endif

#ifdef KAIJU_SURFACE_PROBE
// Diagnostic-only fragment classification. Zero means no piece lookup.
uint giProbeBranch = 0u;
#define GI_PROBE(x) giProbeBranch = (x)
#else
#define GI_PROBE(x)
#endif

#ifdef KAIJU_SURFACE_CENTRE
// For a refused key, intersect the true centre ray with the original
// axis-aligned receiver. Perspective interpolation of a large triangle
// can lose the last few micrometres at its boundary. Solve the two
// screen equations locally, retaining cancellation in the residual.
vec2 giCompensatedDot(vec4 row,vec3 p) {
    precise float s = row.w, e = 0.;
    for (int j=0;j<3;j++) {
        precise float a = row[j]*p[j];
        precise float t = s+a;
        precise float b = t-s;
        e += ((s-(t-b))+(a-b))+fma(row[j],p[j],-a);
        s=t;
    }
    return vec2(s,e);
}
float giScreenResidual(vec2 x,vec2 z,float lens,float size,float px) {
    precise float t=x.x*lens;
    precise float r=fma(x.x,lens,-t)+x.y*lens;
    precise float a=t*size;
    precise float rem=fma(t,size,-a)+r*size;
    precise float result=fma(z.x,px,a)+(rem+z.y*px);
    return result;
}

bool giCentrePosition(uint band, inout vec3 pos, out bool strip) {
    strip=false;
    if (band==0u || band+26u>uint(surfaceGI.words.length()) ||
        surfaceGI.words[band+4u]!=0x43454e31u ||
        cameraPosition.w!=0. || any(notEqual(projection[2].xy,vec2(0.)))) return false;
    vec3 a=cacheVector(band+5u), b=cacheVector(band+8u), c=cacheVector(band+11u);
    int m=0;
    while (m<3 && (a[m]!=b[m] || a[m]!=c[m])) m++;
    if (m>=3) return false;
    int u=(m+1)%3, v=(m+2)%3;
    pos[m]=a[m];
    vec2 px=gl_FragCoord.xy*2.-screenSize;
    mat4 rows=transpose(view);
    vec2 z=giCompensatedDot(rows[2],pos);
    vec2 lens=vec2(projection[0][0],projection[1][1]);
    vec2 residual=vec2(giScreenResidual(giCompensatedDot(rows[0],pos),z,lens.x,screenSize.x,px.x),
                       giScreenResidual(giCompensatedDot(rows[1],pos),z,lens.y,screenSize.y,px.y));
    vec2 du=view[u].xy*lens*screenSize+view[u].z*px;
    vec2 dv=view[v].xy*lens*screenSize+view[v].z*px;
    float det=giFanDet(du,dv);
    if (!(abs(det)>.05*max(dot(du,du),dot(dv,dv)))) return false;
    vec2 stepUV=vec2(giFanDet(dv,residual),giFanDet(residual,du))/det;
    if (!all(lessThan(abs(stepUV),vec2(.00025)))) return false;
    pos[u]+=stepUV.x;
    pos[v]+=stepUV.y;

    // At a finite outer edge the raster may snap coverage outside
    // the mathematical triangle. Only use a certified interior strip.
    bool invalid=false;
    for (uint i=0u;i<3u;i++) {
        uint at=band+14u+4u*i;
        uint code=surfaceGI.words[at];
        if (code==0u) continue;
        uint axis=code&3u, along=(code>>2u)&3u;
        vec3 limits=cacheVector(at+1u);
        if (abs(pos[axis]-limits.x)<.000032 &&
            pos[along]>limits.y && pos[along]<limits.z) {
            float side=(code&16u)!=0u ? 1. : -1.;
            invalid=invalid || strip || side*(cameraPosition[axis]-limits.x)<=.0005;
            pos[axis]=limits.x+side*.00025;
            strip=true;
        }
    }
    if (invalid) return false;
    if (strip) {
        vec4 clip=projection*(view*vec4(pos,1.));
        if (!(clip.w>0. && all(lessThan(abs(clip.xy/clip.w*screenSize-px),vec2(.95))))) return false;
    }
    vec2 p=vec2(pos[u],pos[v]);
    vec2 A=vec2(a[u],a[v])-p, B=vec2(b[u],b[v])-p, C=vec2(c[u],c[v])-p;
    vec3 signs=vec3(giFanDet(A,B),giFanDet(B,C),giFanDet(C,A));
    return all(greaterThan(signs,vec3(0.))) || all(lessThan(signs,vec3(0.)));
}
#endif

// Resolve a convex receiver before interpolation. No bilinear tap can
// leave the selected rectangle, including on an exact dividing chord.
vec3 giPieceLight(vec3 position) {
    uint a = giChartBounds.x;
    GI_PROBE(1u);
    if (a == 0u) return vec3(0);
#ifdef KAIJU_SURFACE_CENTRE
    precise vec3 p = vec3(0.);
    uint key = 0xffffffffu;
    uint rects = a + surfaceGI.words[a+11u];
    bool strip=false;
    for (uint attempt=0u;attempt<2u;attempt++) {
    vec3 delta = position - vec3(giCacheU.w,giCacheV.w,uintBitsToFloat(giChartBounds.y));
    p = vec3(dot(delta,giCacheU.xyz),dot(delta,giCacheV.xyz),1.);
    key = surfaceGI.words[a+3u];
    uint info = surfaceGI.words[a+7u];
#else
    vec3 delta = position - vec3(giCacheU.w,giCacheV.w,uintBitsToFloat(giChartBounds.y));
    precise vec3 p = vec3(dot(delta,giCacheU.xyz),dot(delta,giCacheV.xyz),1.);
    uint key = surfaceGI.words[a+3u];
    uint info = surfaceGI.words[a+7u];
    uint rects = a + surfaceGI.words[a+11u];
#endif
    uint nodes = a + info;
#ifdef KAIJU_SURFACE_BANDS
    uint band = 0u;
    if ((info & 0xc0000000u) == 0x40000000u) {
        band = a + (info & 0x3fffffffu);
        key = surfaceGI.words[band];
        nodes = a + surfaceGI.words[band+1u];
    }
#endif
    // Old readers see an unknown root and fail closed. New readers
    // use the offset to a triangle-local directory of reduced cuts.
    if ((info & 0x80000000u) != 0u) {
        uint bins = a + (info & 0x7fffffffu);
        uint shape = surfaceGI.words[bins];
        uvec2 dims = uvec2(shape & 65535u,shape >> 16);
        uvec2 b = uvec2(clamp(p.xy*2.,vec2(0.),vec2(dims-1u)));
        key = surfaceGI.words[bins+1u+b.y*dims.x+b.x];
        nodes = rects;
    }
    for (uint depth=0u; depth<16u && key>=0x80000000u; ++depth) {
#ifdef KAIJU_SURFACE_BANDS
        if (key == 0xffffffffu) break;
#else
        if (key == 0xffffffffu) return vec3(0);
#endif
        uint at = nodes + (key & 0x7fffffffu);
        precise float side = dot(cacheVector(at),p);
        key = surfaceGI.words[at+(side<0. ? 3u : 4u)];
    }
#ifdef KAIJU_SURFACE_BANDS
    // Evaluate only inside a guard band, using the original world
    // position before the lossy projection onto large floor triangles.
#ifdef KAIJU_SURFACE_CENTRE
    // A recalculated point alone cannot justify crossing an internal
    // partition. Only a certified strip can retry the ordinary tree.
    if (attempt!=0u && !strip) key=0xffffffffu;
    float slack=attempt==0u ? 0. : 8e-8*(1.+max(abs(position.x),max(abs(position.y),abs(position.z))));
#endif
    if (key == 0xffffffffu && band != 0u) {
        uint k = band + surfaceGI.words[band+3u];
        uint n = surfaceGI.words[band+2u];
        for (uint i=0u; i<n; ++i,k+=16u) {
            precise vec3 v = position - cacheVector(k);
            precise float u = dot(v,cacheVector(k+4u));
            precise float d = dot(v,cacheVector(k+8u));
#ifndef KAIJU_SURFACE_CENTRE
            if (u > uintBitsToFloat(surfaceGI.words[k+7u]) &&
                u < uintBitsToFloat(surfaceGI.words[k+11u]) &&
                d > uintBitsToFloat(surfaceGI.words[k+12u]) &&
                d < uintBitsToFloat(surfaceGI.words[k+13u])) {
#else
            if (u-slack > uintBitsToFloat(surfaceGI.words[k+7u]) &&
                u+slack < uintBitsToFloat(surfaceGI.words[k+11u]) &&
                d-slack > uintBitsToFloat(surfaceGI.words[k+12u]) &&
                d+slack < uintBitsToFloat(surfaceGI.words[k+13u])) {
#endif
                uint xy = surfaceGI.words[k+3u];
                GI_PROBE(3u);
#ifdef KAIJU_SURFACE_CENTRE
                if (key!=0xffffffffu) {
                    key=0xffffffffu;
                    break;
                }
                key=0x40000000u|xy;
                if (attempt==0u) break;
#else
                return texelFetch(giChartAtlas,ivec2(xy&65535u,xy>>16),0).rgb;
#endif
            }
        }
    }
#endif
#ifdef KAIJU_SURFACE_CENTRE
        if (key!=0xffffffffu || attempt!=0u) break;
        if (!giCentrePosition(band,position,strip)) break;
    }
#endif
    GI_PROBE(2u);
    if (key >= 0x80000000u) return vec3(0);
    if (key >= 0x40000000u) {
        GI_PROBE(4u);
        return texelFetch(giChartAtlas,ivec2(key&65535u,(key>>16)&16383u),0).rgb;
    }
    uint rect = rects + 3u*key;
    uint corner = surfaceGI.words[rect], size = surfaceGI.words[rect+1u];
    uint origin = surfaceGI.words[rect+2u];
    GI_PROBE(5u);
    if (size == 0u) return vec3(0);
#ifdef KAIJU_SURFACE_FANS
    uint fan = 0u;
    if ((corner&0x80000000u)!=0u) {
        fan=rect+(corner&0x7fffffffu);
        corner=surfaceGI.words[fan];
    }
#endif
    vec2 first = vec2(corner&65535u,corner>>16);
    vec2 end = vec2(size&65535u,size>>16)-1.;
    vec2 start = vec2(ivec2(int(origin<<16)>>16,int(origin)>>16));
#ifdef KAIJU_SURFACE_FANS
#ifdef KAIJU_SURFACE_POLAR
    vec4 polar=vec4(0.);
#endif
    if (fan!=0u) {
#ifdef KAIJU_SURFACE_POLAR
        polar=giPolarLight(fan,p.xy);
        if (polar.w==1.) return polar.rgb;
#endif
        vec2 cell = clamp(floor(p.xy-start),vec2(0.),end-1.);
        uint offset = surfaceGI.words[fan+1u+uint(cell.y)*uint(end.x)+uint(cell.x)];
        GI_PROBE(7u);
#ifdef KAIJU_SURFACE_POLAR
        if (offset!=0u) return mix(giFanLight(fan+offset,first+cell+0.5,p.xy-start-cell),polar.rgb,polar.w);
#else
        if (offset!=0u) return giFanLight(fan+offset,first+cell+0.5,p.xy-start-cell);
#endif
    }
#endif
    GI_PROBE(6u);
    vec2 q = first + clamp(p.xy-start,vec2(0.),end) + 0.5;
#ifdef KAIJU_SURFACE_POLAR
    return mix(textureLod(giChartAtlas,q/vec2(textureSize(giChartAtlas,0)),0.).rgb,polar.rgb,polar.w);
#else
    return textureLod(giChartAtlas,q/vec2(textureSize(giChartAtlas,0)),0.).rgb;
#endif
}

vec3 giCacheLight(vec3 position) {
    if (giChartBounds.x == 0u) return vec3(0.);
    vec2 uv = vec2(dot(giCacheU,vec4(position,1)), dot(giCacheV,vec4(position,1)));
    uvec2 dims = uvec2(giChartBounds.y & 65535u, giChartBounds.y >> 16u);
    uvec2 cell = uvec2(clamp(uv,vec2(0),vec2(dims-1u)));
    uint at = giChartBounds.x + 4u*(cell.y*dims.x+cell.x);
    uvec2 tap = uvec2(surfaceGI.words[at],surfaceGI.words[at+1u]);
    uint h = surfaceGI.words[at+3u];
    if (h >= cachePair) {
        uint leaf = cacheResolve(at+tap.x,h,uv);
        uint light = at + tap.y + 2u*leaf;
        tap = uvec2(surfaceGI.words[light],surfaceGI.words[light+1u]);
    }
    return vec3(unpackHalf2x16(tap.x),unpackHalf2x16(tap.y).x);
}

vec3 giChartIncident(vec2 texel, uvec2 bounds) {
    uvec2 first = uvec2(bounds.x & 65535u, bounds.x >> 16u);
    uvec2 last = uvec2(bounds.y & 65535u, bounds.y >> 16u);
    uvec2 size = uvec2(textureSize(giChartAtlas, 0));
    // A compact chart spans at least two centers per axis. The vertex
    // fallback supplies zero bounds, which must never address a neighbor.
    if (any(lessThanEqual(last, first)) || any(greaterThanEqual(last, size))) return vec3(0);
    vec2 q = clamp(texel, vec2(first) + 0.5, vec2(last) + 0.5);
    return textureLod(giChartAtlas, q / vec2(size), 0.0).rgb;
}
#endif

vec3 giVector(int a) {
    return uintBitsToFloat(uvec3(surfaceGI.words[a], surfaceGI.words[a+1], surfaceGI.words[a+2]));
}

// Each triangle owns its taps, including all three boundaries. Coordinates
// are measured in lattice intervals. Flip the upper half of each rhombus.
vec3 giInterpolate(int base, vec2 p, int n) {
    vec2 q = max(p, vec2(0));
    q *= float(n) / max(1.0, q.x + q.y);
    ivec2 ij = ivec2(q);
    if (ij.x + ij.y >= n) {
        if (ij.x > 0) ij.x--;
        else ij.y--;
    }
    vec2 f = q - vec2(ij);
    int a = base + 3 * (ij.x * (2*n+3-ij.x) / 2 + ij.y);
    int b = a + 3 * (n + 1 - ij.x);
    vec3 u = giVector(b);
    vec3 v = giVector(a + 3);
    if (ij.x + ij.y < n - 1 && f.x + f.y > 1.0)
        return giVector(b+3) * (f.x+f.y-1.0) + u*(1.0-f.y) + v*(1.0-f.x);
    return giVector(a) * max(0.0,1.0-f.x-f.y) + u*f.x + v*f.y;
}

// One world grid projected onto oriented surface layers. Reconstruct
// only from covered cells on this plane, renormalizing at open edges.
vec3 giPatchIncident(vec3 world, vec3 normal) {
    float stepSize = uintBitsToFloat(surfaceGI.words[20]);
    int a = int(surfaceGI.words[22]);
    for (uint i=0u; i<surfaceGI.words[3]; ++i, a+=10) {
        vec3 n = giVector(a);
        if (dot(n,normal)<=0. || abs(dot(world,n)-uintBitsToFloat(surfaceGI.words[a+3]))>.0002) continue;
        int u = int(surfaceGI.words[a+4]);
        vec2 pos = vec2(world[u],world[(u+1)%3])/stepSize -
            vec2(ivec2(surfaceGI.words[a+5],surfaceGI.words[a+6]));
        ivec2 dims = ivec2(surfaceGI.words[a+7],surfaceGI.words[a+8]);
        if (any(lessThan(pos,vec2(-.001))) || any(greaterThan(pos,vec2(dims)+.001))) continue;
        ivec2 base = ivec2(floor(pos-.5));
        vec2 f = fract(pos-.5);
        vec4 sum = vec4(0);
        for (int j=0; j<4; ++j) {
            ivec2 offset = ivec2(j&1,j>>1);
            ivec2 cell = base+offset;
            if (any(lessThan(cell,ivec2(0))) || any(greaterThanEqual(cell,dims))) continue;
            uint id = surfaceGI.words[int(surfaceGI.words[a+9])+cell.y*dims.x+cell.x];
            if (id==0u) continue;
            vec2 w = mix(1.-f,f,vec2(offset));
            int site = int(surfaceGI.words[19])+10*(int(id)-1);
            sum += vec4(giVector(site+6),1.)*(w.x*w.y);
        }
        if (sum.w>0.) return sum.rgb/sum.w;
    }
    return vec3(0);
}

// Reconstruct only from sites that agree with the receiver plane.
vec4 giReconstruct(vec3 world, vec3 normal, vec3 pos, float pitch, int side, int table, int orientation) {
    ivec3 base=ivec3(floor(pos-.5));
    vec3 f=fract(pos-.5);
    vec4 light=vec4(0.);
    for (int j=0; j<8; j++) {
        ivec3 offset=ivec3(j&1,(j>>1)&1,j>>2);
        ivec3 cell=base+offset;
        if (any(lessThan(cell,ivec3(0))) || any(greaterThanEqual(cell,ivec3(side)))) continue;
        int index=cell.x+side*(cell.y+side*cell.z);
        uint id=surfaceGI.words[table+index*6+orientation];
        if (id==0u) continue;
        int a=int(surfaceGI.words[19])+10*(int(id)-1);
        vec3 n=giVector(a+3);
        float plane=abs(dot(world-giVector(a),n));
        if (dot(n,normal)<.5 || plane>pitch*.2) continue;
        vec3 w=mix(1.-f,f,vec3(offset));
        light+=vec4(giVector(a+6),1.)*(w.x*w.y*w.z);
    }
    return light;
}

// Run successive bilateral passes as part of the full-resolution resolve.
// Each pass updates the pixel using a new symmetric pair in its tangent
// plane. Missing samples have zero weight, including out-of-grid lookups.
vec3 giDenoise(vec3 result, vec3 world, vec3 normal, vec3 pos, float pitch, int side, int table, int orientation) {
    uint passes=surfaceGI.words[14];
    if (passes==0u) return result;
    vec3 u=normalize(cross(normal,abs(normal.y)<.9 ? vec3(0,1,0) : vec3(1,0,0)));
    vec3 v=cross(normal,u);
    for (uint i=0u;i<passes;i++) {
        float angle=float(i)*3.14159265/float(passes);
        vec3 delta=(cos(angle)*u+sin(angle)*v)*.55;
        vec4 sum=vec4(result,1.)*2.;
        for (int j=-1;j<=1;j+=2) {
            vec3 offset=float(j)*delta;
            vec4 tap=giReconstruct(world+pitch*offset,normal,pos+offset,pitch,side,table,orientation);
            if (tap.w<=0.) continue;
            vec3 sampleLight=tap.rgb/tap.w;
            vec3 diff=sampleLight-result;
            float w=1./(1.+dot(diff,diff)/(.0025+dot(result,result)));
            sum+=vec4(sampleLight,1.)*w;
        }
        result=sum.rgb/sum.w;
    }
    return result;
}

vec3 giProbe(int at, vec3 n) {
    vec3 x=giVector(at+(n.x<0. ? 4 : 0));
    vec3 y=giVector(at+(n.y<0. ? 12 : 8));
    vec3 z=giVector(at+(n.z<0. ? 20 : 16));
    return x*n.x*n.x+y*n.y*n.y+z*n.z*n.z;
}

vec3 giCascadeIncident(vec3 world, vec3 normal) {
    vec3 center=giVector(4);
    float stepSize=uintBitsToFloat(surfaceGI.words[20]);
    int side=int(surfaceGI.words[7]);
    int table=int(surfaceGI.words[22]);
    vec3 axis=abs(normal);
    int face=axis.y>axis.x ? 1 : 0;
    if (axis.z>max(axis.x,axis.y)) face=2;
    int orientation=face*2+int(normal[face]<0.);
    int probe=int(surfaceGI.words[13]);
    float edge=0.;
    for (uint level=0u; level<surfaceGI.words[3]; ++level) {
        vec3 pos=(world-center)/stepSize+float(side/2);
        if (probe!=0 && level+1u==surfaceGI.words[3]) {
            vec3 r=abs(pos-float(side/2));
            edge=smoothstep(float(side/2)-2.,float(side/2),max(max(r.x,r.y),r.z));
        }
        if (all(greaterThanEqual(pos,vec3(0.))) && all(lessThan(pos,vec3(side)))) {
            vec4 light=giReconstruct(world,normal,pos,stepSize,side,table,orientation);
            if (light.w>0.) {
                vec3 local=giDenoise(light.rgb/light.w,world,normal,pos,stepSize,side,table,orientation);
                if (edge>0.) local=mix(local,giProbe(probe,normal),edge);
                return local;
            }
        }
        table+=6*side*side*side;
        stepSize*=2.;
    }
    if (probe!=0 && edge>=1.) return giProbe(probe,normal);
    return vec3(0);
}

vec3 giIncident(vec3 world, vec3 normal) {
    if (surfaceGI.words[2]==0x53475032u) return giCascadeIncident(world,normal);
    if (surfaceGI.words[2]==0x53475031u) return giPatchIncident(world,normal);
    int dim = int(surfaceGI.words[2]);
    vec3 p = (world - giVector(4)) * giVector(8);
    if (any(lessThan(p,vec3(0))) || any(greaterThanEqual(p,vec3(dim)))) return vec3(0);
    ivec3 c = ivec3(p);
    int cell = 12 + c.x + dim * (c.y + dim * c.z);
    int end = int(surfaceGI.words[cell+1]);
    for (int k = int(surfaceGI.words[cell]); k < end; ++k) {
        int a = int(surfaceGI.words[k]);
        vec3 delta = world - giVector(a);
        vec3 face = giVector(a+4);
        if (dot(face,normal) <= 0.0 || abs(dot(face,delta)) > 0.0002) continue;
        vec2 uv = vec2(dot(delta,giVector(a+8)),dot(delta,giVector(a+12)));
        if (min(uv.x,uv.y) >= -0.00001 && uv.x+uv.y <= 1.00001)
            return giInterpolate(int(surfaceGI.words[a+3]), uv, int(surfaceGI.words[1]));
    }
    return vec3(0);
}
