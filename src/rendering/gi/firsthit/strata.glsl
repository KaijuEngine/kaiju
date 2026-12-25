// One workgroup per receiver only on first publication. Each lane
// compacts its own contiguous range, then a parallel inclusive scan
// supplies the rank of every original successful hit. Never count a
// back-facing blocker as a transmissive path.
shared uvec3 hits[1024];
shared uint prefix[64];

uint savedRow(uint row) {
    return field(7)+3u+4u*field(1)+48u*row;
}

void compactFronts(uint row) {
    uint lane=gl_LocalInvocationIndex;
    uint query=field(7)+3u+4u*row;
    uint f=field(5)+12u*words[query+3u];
    vec3 n=normalAt(f),p=load3(query);
    precise vec3 o=p+n*uintBitsToFloat(words[f+3]);
    uvec3 key=floatBitsToUint(p);
    key=mix(key,uvec3(0u),equal(key,uvec3(0x80000000u)));
    uint seed=key.x^(key.y*0x85ebca6bu)^(key.z*0xc2b2ae35u);
    uint count=0u;
    for(uint k=0u;k<16u;k++) {
        vec3 d=sampleDirection(n,seed,16u*lane+k);
        vec2 uv;
        uint id=trace(o,d,false,uv);
        if(id!=miss&&dot3(normalAt(field(5)+12u*id),d)<0.) {
            hits[16u*lane+count++]=uvec3(id,floatBitsToUint(uv));
        }
    }
    prefix[lane]=count;
    barrier();
    for(uint delta=1u;delta<64u;delta*=2u) {
        uint add=lane>=delta ? prefix[lane-delta] : 0u;
        barrier();
        prefix[lane]+=add;
        barrier();
    }
    if(lane>=16u)return;
    uint total=prefix[63];
    uint first=total*lane/16u;
    uint len=total*(lane+1u)/16u-first;
    uvec3 h=uvec3(0u);
    if(len!=0u) {
        uint s=(seed*0x9e3779b9u)^((lane+1u)*0x9e3779b9u);
        uint rank=first+((s*0x85ebca6bu)>>16u)%len;
        uint lo=0u,hi=63u;
        while(lo<hi){
            uint m=(lo+hi)/2u;
            if(prefix[m]<=rank)lo=m+1u;
            else hi=m;
        }
        uint local=rank-(lo==0u?0u:prefix[lo-1u]);
        h=hits[16u*lo+local];
        h.x|=len<<16u;
    }
    uint dst=savedRow(row)+3u*lane;
    words[dst]=h.x;
    words[dst+1u]=h.y;
    words[dst+2u]=h.z;
}

void main(){
    if(lamp.phase!=0xffffffffu) {
        uint group=gl_WorkGroupID.x+gl_WorkGroupID.y*gl_NumWorkGroups.x;
        if(group<field(1))compactFronts(group);
        return;
    }
    uint lane=gl_LocalInvocationIndex;
    uint row=gl_GlobalInvocationID.x>>4u;
    bool valid=row<field(1);
    vec3 reflected=vec3(0.);
    if(valid && (lamp.sources!=0u||words[field(7)+2u]!=0u)) {
        uint at=savedRow(row)+3u*(lane&15u);
        uint entry=words[at];
        uint mass=entry>>16u;
        if(mass!=0u) {
            reflected=directAt(entry&65535u,donorUV(at+1u))*(float(mass)/64.);
        }
    }
