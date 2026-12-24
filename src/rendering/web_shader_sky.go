// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

// Mirrors sky_visibility.comp. Each cascade receives one row of workgroups.
// Density and solved visibility are separate regions of the same field.
const webSkySolve = `
@group(0) @binding(0) var<storage, read_write> field:array<u32>;
fn edgeLimit(x:i32,p:i32,n:i32)->i32 {
    return select(select(p,n-p-1,x>0),n,x==0);
}
@compute @workgroup_size(64) fn main(@builtin(global_invocation_id) id:vec3u) {
    let level=i32(id.y);
    let off=2+level*7;
    let n=i32(field[0]);
    let i=i32(id.x);
    if(i>=i32(field[off+6])){return;}
    let sx=i32(field[off+3]);
    let sy=i32(field[off+4]);
    let p=vec3i(vec3u(field[off],field[off+1],field[off+2]))+vec3i(i%sx,(i/sx)%sy,i/(sx*sy));
    let cells=n*n*n;
    let start=16+level*cells+p.x+n*(p.y+n*p.z);
    var moment=vec3f(0);
    var total=0.0;
    let steps=min(n-p.y-1,select(n/4,n,level==0));
    for(var z=-1;z<=1;z++){for(var x=-1;x<=1;x++){
        var addr=start+2*cells;
        let stride=x+n*(1+n*z);
        var tr=1.0;
        var prev=0.0;
        let limit=min(steps,min(edgeLimit(x,p.x,n),edgeLimit(z,p.z,n)));
        for(var k=0;k<limit;k++){
            addr+=stride;
            let opacity=f32(field[addr]);
            if(opacity>prev){tr*=(255.0-opacity)/(255.0-prev);}
            if(tr<0.003){break;}
            prev=opacity;
        }
        moment+=normalize(vec3f(vec3i(x,1,z)))*tr;
        total+=tr;
    }}
    let bent=select(normalize(moment),vec3f(0,1,0),total<0.001);
    field[start]=pack4x8unorm(vec4f(bent*0.5+0.5,total/9.0));
}
`

const webSkySample = `
@group(0) @binding(26) var<storage,read> probes:array<u32>;
fn skyRow(a:i32,t:f32)->vec4f {
    return mix(unpack4x8unorm(probes[a]),unpack4x8unorm(probes[a+1]),t);
}
fn skyGrid(cell:vec3f,level:i32,n:i32)->vec4f {
    let q=clamp(cell-0.5,vec3f(0),vec3f(f32(n)-1.001));
    let k=vec3i(q);
    let f=fract(q);
    var a=16+level*n*n*n+k.x+n*(k.y+n*k.z);
    let z0=mix(skyRow(a,f.x),skyRow(a+n,f.x),f.y);
    a+=n*n;
    let z1=mix(skyRow(a,f.x),skyRow(a+n,f.x),f.y);
    return mix(z0,z1,f.z);
}
fn skyCoverage(p:vec3f,n:f32)->f32 {
    let edge=min(p,n-p);
    return smoothstep(1.0,n*0.21,min(edge.x,min(edge.y,edge.z)));
}
fn skyVisibility(p:vec3f,normal:vec3f)->vec4f {
    let n=g[697].x;
    let offset=vec3f(normal.x*0.3,0.5,normal.z*0.3);
    let coarse=(p-g[696].xyz)*g[696].w+offset;
    let farWeight=skyCoverage(coarse,n);
    let clearSky=vec4f(0.5,1,0.5,1);
    if(farWeight<=0.0){return clearSky;}
    var sky=mix(clearSky,skyGrid(coarse,1,i32(n)),farWeight);
    let fine=(p-g[695].xyz)*g[695].w+offset;
    let nearWeight=skyCoverage(fine,n);
    if(nearWeight>0.0){
        var detail=skyGrid(fine,0,i32(n));
        detail.w=min(detail.w,mix(sky.w,1.0,0.3));
        sky=mix(sky,detail,nearWeight);
    }
    return sky;
}
`
