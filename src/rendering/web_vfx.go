// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import "fmt"

// Effects retain their normal CPU player, animation curves, lifetime, lighting
// and frustum capture. Consume the packedSprite stream as four float4 rows.
func webVFXShader(stride uint32, textures int, cinematic bool) (string, error) {
	if stride != uint32(spriteStride) || textures < 1 {
		return "", fmt.Errorf("WebGPU VFX: invalid particle layout (%d bytes, %d textures)", stride, textures)
	}
	if !cinematic {
		return webBindings(textures) + webVFXStart + webVFXVertex + webVFXFragment + webVFXLast, nil
	}
	// Only cinematic materials have lighting push constants. Leave regular
	// sprites independent of the light grid, including their pipeline layout.
	code := webBindings(textures) + webLightingInputs + webSkySample + webLighting + webParticleLights +
		webVFXStart + webParticleFields + webVFXVertex + webParticlePosition + webVFXFragment + webParticleResponse
	if textures >= 2 {
		code += `        if(pushData[2].z>0.0){normal=textureSampleLevel(tex1,smp1,uvLight,0.).xyz*2.-1.;}
`
	}
	if textures >= 4 {
		code += `        if((u32(pushData[0].x)&3u)==2u) {
            positive=textureSampleLevel(tex2,smp2,uvLight,0.).rgb;
            negative=textureSampleLevel(tex3,smp3,uvLight,0.).rgb;
        }
`
	}
	return code + `        rgb*=particleLight(fin,normal,positive,negative,alpha);
    }
` + webVFXLast, nil
}

const webVFXStart = `
@group(0) @binding(23) var sceneDepth: texture_depth_2d;

// Invert the active clip transform for orthographic and perspective views.
fn eyeDepth(z:f32)->f32 {
    return (g[7].z-z*g[7].w)/(g[6].z-z*g[6].w);
}

struct Particle {
    @builtin(position) clip: vec4f,
    @location(0) uv: vec2f,
    @location(1) @interpolate(flat) color: vec4f,
    @location(2) @interpolate(flat) effect: vec4f,
    @location(3) @interpolate(flat) sheet: vec4f,
`

const webParticleFields = `
    @location(4) world: vec3f,
    @location(5) @interpolate(flat) right: vec2f,
    @location(6) @interpolate(flat) lighting: vec4f,
    @location(7) @interpolate(flat) records: vec4u,
`

const webVFXVertex = `
}

@vertex fn vsMain(mesh:Mesh, @builtin(instance_index) index:u32)->Particle {
    let base = index * 16u;
    let pos = read4(base);
    let size = read4(base+8u);
    let motion = read4(base+12u);
    let mode = u32(size.w);
    let shape = mode & 15u;
    let fade = (mode >> 5u) & 511u;
    let age = size.z;
    let view = globalsMatrix(0u);
    var center = view * vec4f(pos.xyz,1);
    var out: Particle;
    out.uv = mesh.uv;
    out.color = read4(base+4u);
    out.effect = vec4f(f32(shape),age,pos.w,select(0.,exp2((280.-f32(fade))/20.),fade>0u));
    if ((mode & 16u) != 0u) {
        let grid = vec2u((mode >> 14u) & 31u, mode >> 19u) + 1u;
        let count = grid.x * grid.y;
        let frame = min(u32(age * f32(count)),count-1u);
        out.sheet = vec4f(1.,1.,f32(frame % grid.x),f32(frame / grid.x)) / vec4f(grid.xyxy);
    }
    let offset = mesh.position.xy * size.xy;
    var up = vec2f(0.,1.);
    if (shape == 4u || shape == 9u) {
        let angle = age * 6.283185307;
        let axis = vec2f(cos(angle),sin(angle));
        let q = mat2x2f(axis,vec2f(-axis.y,axis.x)) * offset;
        center += view * vec4f(q.x,0.,-q.y,0.);
    } else {
        if (shape == 1u || shape == 3u) {
            let velocity = (view*vec4f(motion.xyz,0.)).xy;
            if (dot(velocity,velocity)>0.0001) { up = normalize(velocity); }
        } else if (shape == 2u) {
            let angle = motion.w * (age+1.);
            up = vec2f(sin(angle),cos(angle));
        }
        center += vec4f(mat2x2f(vec2f(up.y,-up.x),up)*offset,0.,0.);
    }
`

const webParticlePosition = `
    out.right=vec2f(up.y,-up.x);
    out.world=transpose(mat3x3f(view[0].xyz,view[1].xyz,view[2].xyz))*(center.xyz-view[3].xyz);
    let selection=selectParticleLights(pos.xyz,size.xy,shape);
    out.records=selection.records;
    out.lighting=selection.lighting;
`

const webVFXFragment = `
    out.clip = toClip(globalsMatrix(4u) * center);
    return out;
}

fn particleHash(p:vec2f)->f32 {
    var v = fract(p.xyx * vec3f(.1031,.1030,.0973));
    v+=vec3f(dot(v,v.yzx+33.33));
    return fract((v.x+v.y)*v.z);
}
fn noise(p:vec2f)->f32 {
    let i=floor(p);
    let f=fract(p);
    let t=f*f*(3.-2.*f);
    return mix(mix(particleHash(i),particleHash(i+vec2f(1,0)),t.x),
               mix(particleHash(i+vec2f(0,1)),particleHash(i+1.),t.x),t.y);
}
fn crack(y:f32, seed:f32)->f32 {
    let u=vec2f(y,seed);
    return noise(u)-.5+.47*(noise(u*2.9)-.5)+.18*(noise(u*8.3)-.5)+.075*(noise(u*23.1)-.5);
}
fn stroke(d:f32, width:f32, aa:f32)->f32 {
    return 1.-smoothstep(width-aa,width+aa,abs(d));
}

@fragment fn fsMain(fin:Particle)->@location(0) vec4f {
    let shape = u32(fin.effect.x);
    let age = fin.effect.y;
    let phase = fin.effect.z;
    var rgb = fin.color.rgb;
    var alpha = fin.color.a;
    let p = fin.uv*2.-1.;
    let r = dot(p,p);
    let d = length(p);
    let aa = max(fwidth(d),.004);
    if (fin.effect.w>0.) {
        let z=textureLoad(sceneDepth,vec2i(fin.clip.xy),0);
        if (select((z < 1.), (z > 0.), g[6].z > 0.)) {
            let separation=eyeDepth(z)-eyeDepth(fin.clip.z);
            alpha *= smoothstep(0.,1.,separation*fin.effect.w);
        }
    }
    if (fin.sheet.x>0.) {
        let inset = .5/vec2f(textureDimensions(tex0));
        let uv = fin.sheet.zw + mix(inset,fin.sheet.xy-inset,fin.uv);
        let pixel = textureSampleLevel(tex0,smp0,uv,0.);
        if (shape == 6u || shape == 12u || shape == 13u) {
            rgb *= pixel.rgb;
            alpha *= pixel.a;
        } else { alpha *= pixel.r; }
    }
    let uv = p*2.1+vec2f(phase*125.,age*3.);
    switch shape {
    case 0u: { alpha *= exp(-4.8*r)*(1.-smoothstep(.45,1.,r)); }
    case 1u: {
        let h = .5-p.y*.5;
        let n = noise(uv)+.38*noise(uv*2.7);
        let q = vec2f((p.x+(n-.69)*(.4+h))*(.85+1.55*h*h),p.y);
        alpha *= (1.-smoothstep(.05,1.,dot(q,q)+.35*(n-.69))) * (1.-smoothstep(.74,1.,r));
    }
    case 2u: {
        let n = noise(uv)+.5*noise(uv*2.)+.25*noise(uv*4.);
        alpha *= (1.-smoothstep(.02,1.,r))*smoothstep(.19,1.3,n);
    }
    case 3u: { alpha *= exp(-3.8*r)*(1.-smoothstep(.5,1.,r)); }
    case 5u: {
        let t = age*7.+phase*14.;
        let q = p/max(d,.001)*4.+vec2f(t,-t*.77);
        let n = noise(q)+.48*noise(q*3.)+.2*noise(q*8.);
        let edge = d-.61-.15*(n-.82);
        let corona = exp(-17.*abs(edge))+.55*exp(-7.*abs(edge));
        let flare = stroke(edge,.015,aa);
        let inside = 1.-smoothstep(-aa,aa,edge);
        let split = smoothstep(.69,1.,age);
        let fault = abs(p.x+.155*crack(p.y*4.,t*.4)-.06*p.y);
        let fissure = stroke(fault,.01+.09*split,aa)+.82*exp(-19.*fault);
        let shards = abs(fract((n+1.1*d)*1.72)-.5);
        let veins = stroke(shards,.028,.035)*(.025+.39*split);
        let energy = (veins+fissure)*inside+corona+.45*flare;
        rgb = rgb*(.015+.11*d+energy)+vec3f(1.,.68,1.)*(flare+fissure*inside)*.8;
        alpha *= max(inside,min(1.,corona))*(1.-smoothstep(.86,1.,d));
    }
    case 9u: {
        let wave = d-.81-.1*crack(atan2(p.y,p.x+1e-7)*9.,age*2.);
        alpha *= (stroke(wave,.009,aa)+.48*exp(-26.*abs(wave))+.14*exp(-9.*abs(wave))) *
                 (1.-smoothstep(.90,1.,d));
    }
    default: {}
    }
`
const webVFXLast = `
    return vec4f(rgb,clamp(alpha,0.,1.));
}
`

const webParticleResponse = `
    if(pushData[0].x>0.0 && pushData[2].w==0.0 && alpha>0.0){
        var normal=vec3f(p.x,-p.y,sqrt(max(0.,1.-r)));
        var positive=vec3f(1.);
        var negative=vec3f(1.);
        let uvLight=select(fin.uv,fin.sheet.zw+fin.sheet.xy*fin.uv,fin.sheet.x>0.);
`

// Match vfx_light_selection.glsl. For large sprites at reduced quality,
// rank lights at the common center and interpolate the selection flat.
// Record indices are one-based so zero means an unused detail slot.
const webParticleLights = `
struct ParticleSelection { records:vec4u, lighting:vec4f }
fn selectParticleLights(center:vec3f,size:vec2f,shape:u32)->ParticleSelection {
    var result:ParticleSelection;
    let tier=u32(pushData[0].x)>>2u;
    if(tier==0u){return result;}
    let limit=4u>>(tier-1u);
    if(lightGrid[0]<=limit){return result;}
    let clip=globalsMatrix(4u)*(globalsMatrix(0u)*vec4f(center,1));
    let scale=abs(vec2f(g[4].x,g[5].y))*.5;
    let extent=scale*size*g[18].xy;
    if(extent.x*extent.y<256.*clip.w*clip.w){return result;}
    let radius=.5*length(size);
    var region=vec2u(0u,lightGrid[0]);
    if(lightGrid[1]!=0u && shape<=3u && clip.w>.00001){
        let tiles=vec2f(f32(lightGrid[2]),f32(lightGrid[3]));
        let uv=fract((clip.xy/clip.w*.5+.5)*tiles);
        if(all(scale*radius*tiles<min(uv,1.-uv)*clip.w)){
            region=gridRange(center);
        }
    }
    var scores:vec4f;
    var kept:array<vec3f,4>;
    var fill=vec3f(0);
    for(var i=0u;i<region.y;i++){
        var index=i;
        if(region.x!=0u){index=lightGrid[region.x+i];}
        let info=gridLight(index);
        if(info.pos.w<=0.){continue;}
        let delta=center-info.pos.xyz;
        let d=length(delta);
        let range=bitcast<f32>(info.extra.y);
        if(range>0. && d>=range+radius){continue;}
        let denominator=info.diffuse.w+d*(info.linear+d*info.falloff.x);
        var energy=max(info.diffuse.rgb,vec3f(0))*(info.pos.w/max(.0001,denominator)/3.14159265);
        var score=max(energy.x,max(energy.y,energy.z));
        energy*=lightFade(center,info);
        if(bitcast<i32>(info.falloff.w)==2){
            let theta=dot(info.dir.xyz,delta)*inverseSqrt(max(1e-8,dot(info.dir.xyz,info.dir.xyz)*dot(delta,delta)));
            let cutoff=max(info.dir.w-info.ambient.w,.0001);
            energy*=saturate((theta-info.ambient.w)/cutoff);
            score*=saturate((theta+radius/max(d,.0001)-info.ambient.w)/cutoff);
        }
        var weakest=0u;
        for(var j=1u;j<limit;j++){
            if(scores[j]<scores[weakest]){weakest=j;}
        }
        if(score>scores[weakest]){
            fill+=kept[weakest];
            kept[weakest]=energy;
            scores[weakest]=score;
            result.records[weakest]=index+1u;
        }else{fill+=energy;}
    }
    result.lighting=vec4f(fill,f32(limit));
    return result;
}

fn particleLight(fin:Particle,normal:vec3f,positive:vec3f,negative:vec3f,opacity:f32)->vec3f {
    let view=mat3x3f(g[0].xyz,g[1].xyz,g[2].xyz);
    let axis=fin.right;
    let basis=transpose(view)*mat3x3f(vec3f(axis,0),vec3f(-axis.y,axis.x,0),vec3f(0,0,1));
    let n=unit(basis*normal,basis[2]);
    let eye=select(unit(g[16].xyz-fin.world,basis[2]),basis[2],g[16].w!=0.);
    var rgb=vec3f(.04);
    if(g[680].w>0.0){rgb+=irradiance(n.y);}
    let optics=pushData[0];
    let sixWay=(u32(optics.x)&3u)==2u;
    let limit=u32(fin.lighting.w);
    var region=vec2u(0u,limit);
    if(limit==0u){
        region=gridRange(fin.world);
    }else{
        let mean=select(.5,dot(positive+negative,vec3f(1./6.)),sixWay);
        rgb+=fin.lighting.rgb*(mean*exp(-pushData[1].x*opacity));
    }
    var suns=lightGrid[8];
    var cursor=0u;
    while(suns!=0u || cursor<region.y){
        var light:KaijuLight;
        var vis=1.;
        if(suns!=0u){
            let i=firstTrailingBit(suns);
            suns&=suns-1u;
            let info=uniformLight(i);
            light=readLight(fin.world,info,1.);
            if(bitcast<i32>(info.extra.x)>=0){vis=shadowVisibility(fin.world,i,light.direction);}
        }else{
            var i=cursor;
            cursor++;
            if(limit!=0u){
                let record=fin.records[i];
                if(record==0u){continue;}
                i=record-1u;
            }else if(region.x!=0u){i=lightGrid[region.x+i];}
            let info=gridLight(i);
            let fade=lightFade(fin.world,info);
            if(fade<=0.0||info.pos.w<=0.0){continue;}
            light=readLight(fin.world,info,fade);
            // Particles receive shadows without a solid receiver plane.
            vis=localVisibility(fin.world,info,vec3f(0));
        }
        let nl=dot(n,light.direction);
        var response=.2+.8*max(0.,.75*nl+.25);
        if(sixWay){
            let l=light.direction*basis;
            response=dot(l*l,select(negative,positive,l>vec3f(0)));
        }
        let mu=clamp(-dot(light.direction,eye),-1.,1.);
        let inv=inverseSqrt(max(1.+optics.w*optics.w-2.*optics.w*mu,.0025));
        let phase=(1.-optics.w*optics.w)*inv*inv*inv;
        rgb+=light.intensity*(vis*response*phase*exp(-pushData[1].x*opacity*(1.-nl)*2.)/3.14159265);
    }
    return rgb;
}
`
