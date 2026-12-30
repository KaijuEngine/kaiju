// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

const webProbeBinding = "@group(0) @binding(29) var<storage,read> giProbes:array<vec4u>;"

// Mirrors baked_probes.glsl and lighting.ProbeField.Sample. Packed half
// coefficients are decoded to f32 without requiring the shader-f16 feature.
const webProbeSample = webProbeBinding + `
fn probeTap(a:u32,f:vec3f,n:vec3f,corner:vec3f)->vec4f {
    let d=f-corner;
    let t=1.-abs(d);
    let behind=dot(d,n);
    let w=t.x*t.y*t.z*(1.-smoothstep(0.,.25,behind));
    if(w<=0.){return vec4f(0);}
    let lo=giProbes[a];
    let hi=giProbes[a+1u];
    let xy=unpack4x8unorm(hi.z);
    let z=unpack4x8unorm(hi.w);
    let reach=mix(vec3f(xy.xz,z.x),vec3f(xy.yw,z.y),corner);
    let limit=select(reach+.01,select(reach-.002,vec3f(1),reach>=vec3f(1)),behind>0.);
    if(any(abs(d)>limit) || z.w==0.){return vec4f(0);}
    let aa=unpack2x16float(lo.x);
    let ab=unpack2x16float(lo.y);
    let bb=unpack2x16float(lo.z);
    let cc=unpack2x16float(lo.w);
    let cd=unpack2x16float(hi.x);
    let dd=unpack2x16float(hi.y);
    let rgb=vec3f(aa,ab.x)+vec3f(ab.y,bb)*n.x+vec3f(cc,cd.x)*n.y+vec3f(cd.y,dd)*n.z;
    return (w*z.w)*vec4f(rgb,1);
}
fn bakedIrradiance(pos:vec3f,n:vec3f)->vec4f {
    var result=vec4f(0);
    let count=giProbes[0].x;
    for(var i=0u;i<count;i++){
        let grid=bitcast<vec4f>(giProbes[1u+2u*i]);
        let size=giProbes[2u+2u*i];
        let p=(pos-grid.xyz)*grid.w;
        let border=min(p,vec3f(size.xyz)-1.-p);
        let edge=min(border.x,min(border.y,border.z));
        if(edge<=0.){continue;}
        let q=vec3u(p);
        let f=fract(p);
        let row=2u*size.x;
        let plane=row*size.y;
        let a=(size.w>>2u)+2u*q.x+row*q.y+plane*q.z;
        let sum=probeTap(a,f,n,vec3f(0,0,0))
               +probeTap(a+2u,f,n,vec3f(1,0,0))
               +probeTap(a+row,f,n,vec3f(0,1,0))
               +probeTap(a+row+2u,f,n,vec3f(1,1,0))
               +probeTap(a+plane,f,n,vec3f(0,0,1))
               +probeTap(a+plane+2u,f,n,vec3f(1,0,1))
               +probeTap(a+plane+row,f,n,vec3f(0,1,1))
               +probeTap(a+plane+row+2u,f,n,vec3f(1,1,1));
        if(sum.w<1e-5){continue;}
        let fade=(1.-result.w)*smoothstep(0.,1.,edge);
        result+=fade*vec4f(max(sum.xyz/sum.w,vec3f(0)),1);
        if(result.w>=1.){break;}
    }
    return result;
}
// Negative coverage is an instance-wide opt-out shared by all vertices.
fn vertexProbe(p:vec3f,n:vec3f,flags:u32)->vec4f {
    if((flags&4u)!=0u){return vec4f(0,0,0,-1);}
    if(-g[685].z>=128. && g[698].w<=0.){return bakedIrradiance(p,n);}
    return vec4f(0);
}
`
