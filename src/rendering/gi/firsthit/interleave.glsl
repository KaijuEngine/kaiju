// Copyright (c) 2015-present Brent Farris. MIT License.

// Each 8x8 window contains every lane exactly once. Both lane permutations
// are bijections mod 64. Reversing the rank's six bits makes a Hammersley
// net. Jitter within each stratum uses the full raster coordinate.
vec2 interleavePair(uvec2 pixel, bool sphere) {
    uint lane=(pixel.x&7u)|((pixel.y&7u)<<3u);
    uint rank=sphere ? (lane*45u+17u)&63u : (lane*27u+39u)&63u;
    rank^=rank>>3u;
    uint az=(bitfieldReverse(rank)>>26u)^(sphere ? 43u : 21u);
    uint h=(pixel.x*0x9e3779b9u)^(pixel.y*0x85ebca6bu)^(sphere ? 0x7f4a7c15u : 0x94d049bbu);
    h^=h>>16u;
    h*=0x7feb352du;
    h^=h>>15u;
    h*=0x846ca68bu;
    h^=h>>16u;
    vec2 jitter=(vec2(h&65535u,h>>16u)+0.5)/65536.;
    return (vec2(rank,az)+jitter)/64.;
}

// RGB and geometric gain. The first-hit test from the other proposal
// determines support. The lifted segment independently tests illumination.
vec4 interleavePath(vec3 x, vec3 nx, vec3 dir, bool sphere, bool powered) {
    vec2 uv, unused;
    uint id=trace(sphere ? lamp.position : x,dir,false,uv);
    if(id==miss)return vec4(0.);
    uint f=words[2]+12u*id;
    vec3 n=normalAt(f);
    if(dot3(n,dir)>=0.)return vec4(0.);
    vec3 a=load3(f);
    precise vec3 p=a+(load3(f+4u)-a)*uv.x+(load3(f+8u)-a)*uv.y;
    vec3 delta=p-x;
    float rr=dot3(delta,delta);
    if(!(rr>0.))return vec4(0.);
    vec3 d=delta*(1./sqrt(rr));
    float angular=clamp(dot3(nx,d),0.,1.)*clamp(-dot3(n,d),0.,1.);
    if(!(angular>0.))return vec4(0.);
    if(sphere && trace(x,d,false,unused)!=id)return vec4(0.);

    vec3 v=powered ? lamp.position-p : vec3(0.);
    float ll=dot3(v,v);
    float dist=sqrt(ll);
    vec3 l=dist>0. ? v*(1./dist) : vec3(0.);
    float cosine=clamp(dot3(n,l),0.,1.);
    if(sphere && !(cosine>0.))return vec4(0.);
    // Area densities angular/(pi*rr) and cosine/(4*pi*ll). Cross
    // multiply to avoid singular densities. The cosine sample carries
    // unit weight where sampling from the lamp has no support.
    float w=1.;
    if(cosine>0. && (sphere || trace(lamp.position,-l,false,unused)==id)) {
        float q=4.*angular*ll;
        float total=q+cosine*rr;
        if(!(total>0.))return vec4(0.);
        w=q/total;
    }
    vec3 rho, emitted;
    donorMaterial(words[3],id,uv,rho,emitted);
    if(cosine>0. && rho!=vec3(0.) && (lamp.radius<=0. || dist<lamp.radius)) {
        precise vec3 o=p+n*uintBitsToFloat(words[f+3u]);
        if(trace(o,lamp.position-o,true,unused)==miss) {
            precise float att=1./max(.0001,lamp.base+dist*(lamp.linearTerm+dist*lamp.quadraticTerm));
            if(lamp.radius>0. && dist>.9*lamp.radius) {
                float t=clamp((dist/lamp.radius-.9)*10.,0.,1.);
                att*=1.-t*t*(3.-2.*t);
            }
            emitted+=lamp.radiance*(cosine*att*(1./3.141592653589793))*rho;
        }
    }
    return vec4(emitted*w,w);
}

vec3 estimateAt(vec3 p, uint face, uvec2 pixel) {
    bool powered=lamp.sources!=0u && lamp.radiance!=vec3(0.);
    if(!powered && words[11]==0u)return vec3(0.);
    uint f=words[2]+12u*face;
    vec3 n=normalAt(f);
    precise vec3 x=p+n*uintBitsToFloat(words[f+3u]);
    vec3 axis=abs(n.x)>.8 ? vec3(0.,1.,0.) : vec3(1.,0.,0.);
    vec3 u=normalize(cross(axis,n)), v=cross(n,u);
    vec2 pair=interleavePair(pixel,false);
    float angle=pair.y*6.283185307179586;
    vec3 d=sqrt(pair.x)*(cos(angle)*u+sin(angle)*v)+sqrt(1.-pair.x)*n;
    vec4 sum=interleavePath(x,n,d,false,powered);
    if(powered) {
        pair=interleavePair(pixel,true);
        angle=pair.y*6.283185307179586;
        float y=1.-2.*pair.x, r=sqrt(1.-y*y);
        vec3 s=vec3(r*cos(angle),y,r*sin(angle));
        sum+=interleavePath(x,n,s,true,true);
    }
    // Include black and shadowed surfaces. Never brighten misses.
    return sum.rgb/max(1.,sum.w);
}
