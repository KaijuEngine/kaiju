// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import "fmt"

// Effects retain their normal CPU player, animation curves, lifetime, lighting
// and frustum capture. Consume the packedSprite stream as four float4 rows.
func webVFXShader(stride uint32, textures int) (string, error) {
	if stride != uint32(spriteStride) || textures < 1 {
		return "", fmt.Errorf("WebGPU VFX: invalid particle layout (%d bytes, %d textures)", stride, textures)
	}
	return webBindings(textures) + webVFX, nil
}

const webVFX = `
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
    if (shape == 4u || shape == 9u) {
        let angle = age * 6.283185307;
        let axis = vec2f(cos(angle),sin(angle));
        let q = mat2x2f(axis,vec2f(-axis.y,axis.x)) * offset;
        center += view * vec4f(q.x,0.,-q.y,0.);
    } else {
        var up = vec2f(0.,1.);
        if (shape == 1u || shape == 3u) {
            let velocity = (view*vec4f(motion.xyz,0.)).xy;
            if (dot(velocity,velocity)>0.0001) { up = normalize(velocity); }
        } else if (shape == 2u) {
            let angle = motion.w * (age+1.);
            up = vec2f(sin(angle),cos(angle));
        }
        center += vec4f(mat2x2f(vec2f(up.y,-up.x),up)*offset,0.,0.);
    }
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
        if (z<1.) {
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
    return vec4f(rgb,clamp(alpha,0.,1.));
}
`
