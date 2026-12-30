// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

// Directional and material incident-light inputs use the shared uniform
// prefix. Local records have the same seven columns in LocalLightGrid.
const webLightingInputs = `
struct KaijuLight { direction: vec3f, intensity: vec3f }
struct LightFields {
    pos:vec4f, dir:vec4f, ambient:vec4f, diffuse:vec4f,
    linear:f32, falloff:vec4f, extra:vec4u,
}
fn uniformLight(i:u32)->LightFields {
    let k=540u+i*7u;
    return LightFields(g[k],g[k+1u],g[k+2u],g[k+3u],g[k+4u].w,g[k+5u],bitcast<vec4u>(g[k+6u]));
}
fn lightFade(p:vec3f,info:LightFields)->f32 {
    let radius=bitcast<f32>(info.extra.y);
    if (radius<=0.0) {return 1.0;}
    return 1.0-smoothstep(0.9*radius,radius,distance(info.pos.xyz,p));
}
fn readLight(p:vec3f,info:LightFields,fade:f32)->KaijuLight {
    let kind = bitcast<i32>(info.falloff.w);
    let delta = select(info.pos.xyz-p,-info.dir.xyz,kind==0);
    let d = length(delta);
    let l = unit(delta,vec3f(0,1,0));
    var power = max(info.pos.w,0.0)*fade;
    if (kind!=0) {
        power /= max(0.0001,info.diffuse.w+info.linear*d+info.falloff.x*d*d);
        if (kind==2) {
            let theta = dot(unit(info.dir.xyz,-l),-l);
            power *= saturate((theta-info.ambient.w)/max(0.0001,info.dir.w-info.ambient.w));
        }
    }
    return KaijuLight(l,max(info.diffuse.rgb,vec3f(0))*power);
}
fn incidentLight(p:vec3f)->KaijuLight {
    for(var i=0u;i<20u;i++) {
        let info=uniformLight(i);
        if(info.pos.w>0.0) {return readLight(p,info,lightFade(p,info));}
    }
    return KaijuLight(vec3f(0,1,0),vec3f(0));
}
`

const webLightGridBinding = "@group(0) @binding(27) var<storage,read> lightGrid:array<u32>;"

const webSunVisibility = `
@group(0) @binding(19) var cascade0: texture_depth_2d;
@group(0) @binding(20) var cascade1: texture_depth_2d;
@group(0) @binding(21) var cascade2: texture_depth_2d;
@group(0) @binding(22) var shadowSampler: sampler_comparison;

fn shadowVisibility(p:vec3f,light:u32,receiver:vec3f)->f32 {
    let depth = -(globalsMatrix(0u)*vec4f(p,1)).z;
    let count = min(bitcast<u32>(g[18].z),3u);
    var layer = 0u;
    while (layer<count && depth>g[19][layer]) {layer++;}
    if (layer>=count || depth<0.0) {return 1.0;}
    let m = globalsMatrix(20u+26u*light+layer*4u);
    let q = m*vec4f(p,1);
    let uv = q.xy*0.5+0.5;
    if(any(uv<vec2f(0))||any(uv>vec2f(1))||q.z<0.0||q.z>1.0) {return 1.0;}
    let axes = transpose(m);
    // A linear depth comparison can reach a texel away on both axes.
    // Project the receiver plane into the orthographic cascade. Bound
    // the depth change over that footprint, including depth16 rounding.
    let x = axes[0].xyz;
    let y = axes[1].xyz;
    let z = axes[2].xyz;
    let dz = dot(z,z);
    let gradient = vec2f(dot(receiver,x),dot(receiver,y)) *
        (dz / max(abs(dot(receiver,z)),1e-20)) / vec2f(dot(x,x),dot(y,y));
    // Limit the offset at grazing incidence to avoid detaching shadows.
    let extent = min(abs(gradient.x)+abs(gradient.y),4.0*sqrt(dz/dot(x,x)));
    let bias = 2.0*extent / f32(textureDimensions(cascade0).x) + 1.0/65535.0;
    switch layer {
        case 0u: {return textureSampleCompareLevel(cascade0,shadowSampler,uv,q.z-bias);}
        case 1u: {return textureSampleCompareLevel(cascade1,shadowSampler,uv,q.z-bias);}
        default: {return textureSampleCompareLevel(cascade2,shadowSampler,uv,q.z-bias);}
    }
}
`

const webLighting = webLightGridBinding + webSunVisibility + `
@group(0) @binding(28) var localDepth:texture_depth_2d;

fn materialNormal(sampled:vec3f,n:vec3f,p:vec3f,uv:vec2f)->vec3f {
    let px=dpdx(p); let py=dpdy(p);
    let ux=dpdx(uv); let uy=dpdy(uv);
    if (all(sampled>vec3f(.999))) { return n; }
    let orientation=sign(ux.x*uy.y-ux.y*uy.x);
    let tangent=(px*uy.y-py*ux.y)*orientation;
    let bitangent=(py*ux.x-px*uy.x)*orientation;
    let t=unit(tangent-n*dot(n,tangent),vec3f(0));
    let crossT=cross(n,t);
    let b=crossT*sign(dot(crossT,bitangent));
    return unit(mat3x3f(t,b,n)*(sampled*2.0-1.0),n);
}

fn irradiance(y:f32)->vec3f {
    let even=mix(0.21220659,1.0/3.0,y*y);
    return g[680].rgb*(even+y/3.0)+g[682].rgb*(even-y/3.0)+g[681].rgb*(1.0-2.0*even);
}
fn gridVec(k:u32)->vec4f {
    return bitcast<vec4f>(vec4u(lightGrid[k],lightGrid[k+1u],lightGrid[k+2u],lightGrid[k+3u]));
}
fn gridLight(i:u32)->LightFields {
    let k=16u+28u*i;
    return LightFields(gridVec(k),gridVec(k+4u),gridVec(k+8u),gridVec(k+12u),
        bitcast<f32>(lightGrid[k+19u]),gridVec(k+20u),bitcast<vec4u>(gridVec(k+24u)));
}
fn gridRange(p:vec3f)->vec2u {
    let start=lightGrid[1];
    if(start==0u){return vec2u(0u,lightGrid[0]);}
    let dims=vec3u(lightGrid[2],lightGrid[3],lightGrid[4]);
    let eye=globalsMatrix(0u)*vec4f(p,1);
    let clip=globalsMatrix(4u)*eye;
    let tile=vec2u(saturate(clip.xy/clip.w*0.5+0.5)*vec2f(dims.xy));
    let z=select(-eye.z,log2(max(-eye.z,1e-30)),g[16].w==0.0);
    let slice=u32(max(z*bitcast<f32>(lightGrid[5])+bitcast<f32>(lightGrid[6]),0.0));
    let cell=min(vec3u(tile,slice),dims-1u);
    let k=start+2u*(cell.x+dims.x*(cell.y+dims.y*cell.z));
    return vec2u(lightGrid[k],lightGrid[k+1u]);
}

fn pointFace(d:vec3f)->u32 {
    let a=abs(d);
    if(a.x>=max(a.y,a.z)){return select(0u,1u,d.x<0.0);}
    if(a.y>=a.z){return select(2u,3u,d.y<0.0);}
    return select(4u,5u,d.z<0.0);
}
fn localVisibility(p:vec3f,info:LightFields,plane:vec3f)->f32 {
    var k=info.extra.w;
    if(k==0u || textureDimensions(localDepth).x<=1u){return 1.0;}
    let kind=bitcast<i32>(info.falloff.w);
    if(kind==1 || (kind==2 && info.ambient.w<=0.001)){k+=28u*pointFace(p-info.pos.xyz);}
    let flags=gridVec(k+24u);
    if(flags.y<=0.0){return 0.0;}
    let projection=mat4x4f(gridVec(k),gridVec(k+4u),gridVec(k+8u),gridVec(k+12u));
    let clip=projection*vec4f(p,1);
    if(clip.w<=0.0){return 1.0;}
    let q=clip.xyz/clip.w;
    if(any(abs(q.xy)>vec2f(1))||q.z<=0.0||q.z>1.0){return 1.0;}
    if(flags.z>0.0 && q.z>=flags.x) {
        let rect=gridVec(k+20u);
        if(all(q.xy>=rect.xy)&&all(q.xy<=rect.zw)){return 0.0;}
    }
    let tile=gridVec(k+16u);
    let size=tile.xy/flags.w;
    let center=q.xy*size;
    let bounded=clamp(center,1.0-size,size-1.0);
    let texel=bounded+tile.zw/flags.w-0.5;
    let pixel=vec2i(floor(texel));
    let f=fract(texel);
    // As in local_lights.glsl, depth = A + B/w. The receiver plane gives
    // the slope of 1/w in NDC. Limit it for nearly edge-on receivers.
    let axes=transpose(projection);
    let x=axes[0].xyz;
    let y=axes[1].xyz;
    let b=(q.z-dot(axes[2].xyz,axes[3].xyz))*clip.w;
    let h=dot(plane,p-info.pos.xyz);
    let denom=max(abs(h),max(1e-20,clip.w*length(plane)/64.0));
    let dz=vec2f(dot(plane,x),dot(plane,y))*(b*sign(h)/denom)/(size*vec2f(dot(x,x),dot(y,y)));
    // A comparison sampler has only one reference for all four taps.
    // Test the depth at each texel center before bilinear interpolation.
    let z=q.z+dot(bounded-center-f,dz)-1.0/65535.0;
    let reference=z+vec4f(0.0,dz.x,dz.y,dz.x+dz.y);
    let depths=vec4f(textureLoad(localDepth,pixel,0),
        textureLoad(localDepth,pixel+vec2i(1,0),0),
        textureLoad(localDepth,pixel+vec2i(0,1),0),
        textureLoad(localDepth,pixel+vec2i(1,1),0));
    // A tap extrapolated beyond the far plane must still pass clear depth.
    let lit=step(min(reference,vec4f(1)),depths);
    return mix(mix(lit.x,lit.y,f.x),mix(lit.z,lit.w,f.x),f.y);
}

// reflectionUniforms already carries RGB9E5 octahedral grids and a
// split-sum BRDF LUT. Interpolate the packed levels just as in reflection.glsl.
fn mapUV(axis:vec3f,settings:vec4f)->vec2f {
    var uv=mat2x2f(vec2f(settings.z,-settings.y),settings.yz)*axis.xz;
    uv/=max(abs(uv.x)+abs(uv.y)+abs(axis.y),1e-6);
    if(axis.y<0.0){uv=(1.0-abs(uv.yx))*select(vec2f(-1),vec2f(1),uv>=vec2f(0));}
    return saturate(0.5+0.5*uv);
}
fn mapRGB(i:u32)->vec3f {
    let packed=bitcast<u32>(g[705u+i/4u][i%4u]);
    let channels=(vec3u(packed)>>vec3u(0,9,18)) & vec3u(511);
    return vec3f(channels)*bitcast<f32>(((packed>>27u)+103u)<<23u);
}
fn mapLevel(start:u32,side:u32,uv:vec2f)->vec3f {
    let coord=uv*f32(side-1u);
    let cell=min(vec2u(coord),vec2u(side-2u));
    let t=coord-vec2f(cell);
    let i=start+cell.y*side+cell.x;
    return mix(mix(mapRGB(i),mapRGB(i+1u),t.x),mix(mapRGB(i+side),mapRGB(i+side+1u),t.x),t.y);
}
fn brdfAt(i:u32)->vec2f {return unpack2x16unorm(bitcast<u32>(g[849u+i/4u][i%4u]));}
fn envFresnel(f0:vec3f,nv:f32,rough:f32)->vec3f {
    let coord=vec2f(sqrt(nv)*15.0,rough*7.0);
    let cell=min(vec2u(coord),vec2u(14,6));
    let i=cell.y*16u+cell.x;
    let t=coord-vec2f(cell);
    let ab=mix(mix(brdfAt(i),brdfAt(i+1u),t.x),mix(brdfAt(i+16u),brdfAt(i+17u),t.x),t.y);
    let average=f0+(1.0-f0)/21.0;
    return saturate((f0*ab.x+ab.y)/max(vec3f(1e-5),1.0-average*max(0.0,1.0-ab.x-ab.y)));
}
struct Environment { diffuse:vec3f, specular:vec3f }
fn mapLighting(start:u32,settings:vec4f,n:vec3f,ray:vec3f,rough:f32,transmission:f32)->Environment {
    let uv=mapUV(ray,settings);
    let middle=mapLevel(start+100u,8u,uv);
    var spec:vec3f;
    if(rough<0.6) {
        spec=mix(mapLevel(start,10u,uv),middle,max(0.0,(rough-0.24)/0.36));
    } else {
        spec=mix(middle,mapLevel(start+164u,5u,uv),(rough-0.6)/0.4);
    }
    var diff=mapLevel(start+164u,5u,mapUV(n,settings));
    if(transmission>0.0){diff=mix(diff,mapLevel(start+164u,5u,mapUV(-n,settings)),transmission);}
    return Environment(diff,spec);
}
fn localEnvironment(p:vec3f,n:vec3f,ray:vec3f,rough:f32,transmission:f32,sky:Environment)->Environment {
    var total=Environment(vec3f(0),vec3f(0));
    var weight=0.0;
    for(var i=0u; i<min(2u,u32(g[699].w));i++) {
        let sphere=g[701u+i];
        let d=distance(p,sphere.xyz);
        if(d>=sphere.w){continue;}
        let w=1.0-smoothstep(0.5,1.0,d/sphere.w);
        let settings=g[703u+i];
        let sample=mapLighting(192u*(i+1u),settings,n,ray,rough,transmission);
        total.diffuse+=sample.diffuse*(w*settings.x);
        total.specular+=sample.specular*(w*settings.x);
        weight+=w;
    }
    // A fully covering local probe replaces the environment map, including
    // its twelve packed RGB9E5 fetches for diffuse and roughness levels.
    var env=sky;
    if(weight<1.0 && g[700].w>0.0){env=mapLighting(0u,g[700],n,ray,rough,transmission);}
    let scale=max(0.0,1.0-weight)*g[700].x;
    let gain=g[700].x/max(1.0,weight);
    return Environment(scale*env.diffuse+gain*total.diffuse,scale*env.specular+gain*total.specular);
}
fn fog(p:vec3f,color:vec3f)->vec3f {
    let params=g[881];
    if(params.w<=0.0){return color;}
    let eye=g[16].xyz;
    let len=length(p-eye);
    let ray=(p-eye)/max(1e-6,len);
    let d=max(0.0,len-g[882].a);
    let low=eye.y-params.y+ray.y*g[882].a+min(ray.y*d,0.0);
    let span=abs(ray.y)*d;
    let below=saturate(-low/max(span,1e-5));
    let delta=params.z*span*(1.0-below);
    let mean=select(1.0-0.5*delta,(1.0-exp(-delta))/max(delta,1e-6),delta>=0.001);
    var tau=d*params.x*mix(exp(-params.z*max(0.0,low))*mean,1.0,below);
    if((u32(g[883].w)&1u)!=0u){tau*=tau;}
    var scatter=g[882].rgb*tau;
    for(var i=0u;i<min(4u,u32(g[883].z));i++){
        let sphere=g[884u+i];
        let v=sphere.xyz-eye;
        let closest=dot(v,ray);
        let off=v-ray*closest;
        let rr=sphere.w*sphere.w;
        let h2=rr-dot(off,off);
        if(h2<=0.0){continue;}
        let h=sqrt(h2);
        let a=max(-h,-closest);
        let b=min(h,len-closest);
        let medium=g[888u+i];
        let w=medium.a*max(0.0,b-a)*max(0.0,h2-(a*a+a*b+b*b)/3.0)/rr;
        tau+=w;
        scatter+=medium.rgb*w;
    }
    return mix(scatter/max(1e-6,tau),color,exp(-tau));
}
`

// Even uniform branches can reserve registers for all eight probe taps
// and environment lookups on mobile GPUs. Specialize only two variants.
// Use the final uploaded values so absent fields and diagnostics follow
// the same decisions in the pipeline key and the shader.
func webVertexOnlyGI(u *GlobalShaderData) bool {
	mode := -u.SceneIndirect[2]
	return (mode <= 0 || mode >= 128) && u.reflectionUniforms.settings[0] <= 0
}

const webMeshShade = webProbeSample + `
override sampleFragmentProbes:bool = true;
fn shade(vertexGI:vec4f,p:vec3f,n:vec3f,color:vec3f,metallic:f32,roughness:f32,ao:f32,emission:vec3f,transmission:f32)->vec3f {
    // Compute derivatives before divergent light selection. Normal maps
    // affect shading but do not change the surface rasterized into depth.
    let receiver = cross(dpdx(p),dpdy(p));
    let albedo=saturate(color);
    let metal=saturate(metallic);
    let rough=clamp(roughness,0.045,1.0);
    let v=unit(g[16].xyz-p,n);
    let nv=clamp(dot(n,v),1e-4,1.0);
    let f0=mix(vec3f(.04),albedo,metal);
    let sky=g[680].w>0.0;
    var ambient=.03*albedo;
    if (sky) {
        let front=irradiance(n.y);
        let y=reflect(-v,n).y;
        let reflected=mix(mix(g[681].rgb,select(g[682].rgb,g[680].rgb,y>0.0),abs(y)),front,rough*rough);
        var spec:vec3f;
        var env=Environment(mix(front,irradiance(-n.y),transmission),reflected);
        if(sampleFragmentProbes && g[699].x>0.0) {
            spec=envFresnel(f0,nv,rough);
            env=localEnvironment(p,n,reflect(-v,n),rough,transmission,env);
        } else {
            let r=rough*vec4f(-1,-.0275,-.572,.022)+vec4f(1,.0425,1.04,-.04);
            let a=min(r.x*r.x,exp2(-9.28*nv))*r.x+r.y;
            let ab=vec2f(-1.04,1.04)*a+r.zw;
            spec=saturate(f0*ab.x+ab.y);
        }
        ambient=(1.0-spec)*(1.0-metal)*albedo*env.diffuse+spec*env.specular;
    }
    ambient*=saturate(ao);
    if(g[697].x>0.0){
        let field=skyVisibility(p,n);
        let bent=normalize(field.xyz*2.0-1.0);
        let directional=saturate(field.w+dot(n.xz,bent.xz)*min(field.w,1.0-field.w));
        let visibility=mix(1.0,directional,g[697].y);
        let light=mix(g[697].z,g[697].w,visibility);
        let gain=select(min(g[697].w,light/max(ao,1e-5)),light,light>=g[697].w);
        ambient*=g[698].rgb*gain;
        if(g[698].w==1.0){return vec3f(field.w);}
        if(g[698].w==2.0){return bent*0.5+0.5;}
        if(g[698].w>0.0){return vec3f(1.0-min(visibility,ao));}
    }
    // Same packed mode and diagnostic precedence as pbr_shade.glsl.
    var mode=-g[685].z;
    if(mode>0. && g[698].w<=0.){
        var gi=vec4f(0);
        let vertex=mode>=128.;
        if(vertex){mode-=128.;}
        if(vertexGI.w>=0.){
            if(vertex){gi=vertexGI;}else if(sampleFragmentProbes){gi=bakedIrradiance(p,n);}
        }
        let bounce=gi.rgb*(mode%32.);
        if(mode>64.){return vec3f(1.-gi.w,gi.w,0);}
        if(mode>32.){return bounce;}
        ambient+=bounce*albedo*((1.-metal)*(1.-transmission)*saturate(ao));
    }
    var radiance = ambient+emission;
    let a2=rough*rough*rough*rough;
    let viewMask=sqrt(nv*nv*(1.0-a2)+a2);
    let region=gridRange(p);
    var suns=lightGrid[8];
    var cursor=0u;
    while(suns!=0u || cursor<region.y) {
        var i=0u;
        var info:LightFields;
        var fade=1.0;
        if(suns!=0u) {
            i=firstTrailingBit(suns);
            suns &= suns-1u;
            info=uniformLight(i);
        } else {
            i=cursor;
            if(region.x!=0u){i=lightGrid[region.x+cursor];}
            cursor++;
            info=gridLight(i);
            fade=lightFade(p,info);
            if(fade<=0.0){continue;}
        }
        if(!sky) {radiance+=max(info.ambient.rgb,vec3f(0))*albedo*(ao*fade);}
        if(info.pos.w<=0.0) {continue;}
        let light=readLight(p,info,fade);
        if(all(light.intensity==vec3f(0))){continue;}
        let l=light.direction;
        let nl=dot(n,l);
        if(nl<=0.0 && transmission<=0.0){continue;}
        var visibility=1.0;
        if(bitcast<i32>(info.falloff.w)==0) {
            if(bitcast<i32>(info.extra.x)>=0){visibility=shadowVisibility(p,i,receiver);}
        } else {
            visibility=localVisibility(p,info,receiver);
        }
        if(visibility==0.0){continue;}
        if (nl<=0.0) {
            radiance+=albedo*light.intensity*(visibility*transmission*(1.0-metal)*.96*(-nl)/3.14159265);
            continue;
        }
        let h=unit(v+l,n);
        let nh=saturate(dot(n,h));
        let d=1.0-nh*nh+nh*nh*a2;
        let lambdaV=nl*viewMask;
        let lambdaL=nv*sqrt(nl*nl*(1.0-a2)+a2);
        let ggx=(.5*a2)/(3.14159265*d*d*max(lambdaV+lambdaL,1e-6));
        let f=1.0-saturate(dot(h,v));
        let f2=f*f;
        let fresnel=f0+(1.0-f0)*(f2*f2*f);
        let diffuse=(1.0-fresnel)*(1.0-metal)*(1.0-transmission)*albedo/3.14159265;
        radiance+=(diffuse+ggx*fresnel)*light.intensity*(nl*visibility);
    }
    if(sky){return clamp(fog(p,radiance),vec3f(0),vec3f(65504));}
    let mapped=saturate((radiance*(2.51*radiance+0.03))/(radiance*(2.43*radiance+0.59)+0.14));
    return select(1.055*pow(mapped,vec3f(1.0/2.4))-0.055,12.92*mapped,mapped<=vec3f(0.0031308));
}
`
