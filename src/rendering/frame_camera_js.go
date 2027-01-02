// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

// Gather the same contributions post.comp distributes to adjacent centers.
// The two extra centers on each side use clamped HDR texels so the blur
// sees the viewport edge even for a partial last block.
const webBloomSource = `
@group(0) @binding(2) var<uniform> lens:vec4f;
@fragment fn fs(in:Vertex)->@location(0) vec4f {
    let last=vec2i(textureDimensions(src))-vec2i(1);
    let start=4*vec2i(in.pos.xy)-vec2i(10);
    let knee=max(.001,lens.y*.5);
    var sum=vec3f(0.);
    for(var y=0;y<8;y++){
        for(var x=0;x<8;x++){
            let p=clamp(start+vec2i(x,y),vec2i(0),last);
            let c=max(textureLoad(src,p,0).rgb,vec3f(0.));
            let a=max(dot(c,vec3f(.2126,.7152,.0722)),.0001);
            let t=clamp(a-lens.y+knee,0.,2.*knee);
            let gain=max(a-lens.y,t*t/(4.*knee))/a;
            let w=vec2f(1.)-abs(vec2f(f32(x),f32(y))-vec2f(3.5))*.25;
            sum+=min(c*gain,vec3f(64.))*w.x*w.y;
        }
    }
    return vec4f(sum/16.,1.);
}
`

const webBloom = `
@fragment fn fs(in:Vertex)->@location(0) vec4f {
    let w=array<f32,5>(1.,4.,6.,4.,1.);
    var sum=vec3f(0.);
    for(var y=0;y<5;y++){
        for(var x=0;x<5;x++){
            let p=vec2i(in.pos.xy)+vec2i(x,y);
            sum+=textureLoad(src,p,0).rgb*w[x]*w[y];
        }
    }
    return vec4f(sum/256.,1.);
}
`

// The kernel numbers and parameter order are shared with camera.comp.
const webCamera = `
struct CameraPass{ params:vec4f, kernel:f32, time:f32 }
@group(0) @binding(2) var<uniform> passData: CameraPass;
fn pixel(p:vec2f)->vec3f {
    return textureSampleLevel(src,samp,p/vec2f(textureDimensions(src)),0.).rgb;
}
fn apply(p:vec2f)->vec3f {
    let c=pixel(p);
    let center=vec2f(textureDimensions(src))*.5;
    let delta=p-center;
    let r=delta/length(center);
    let a=passData.params;
    switch u32(passData.kernel){
        case 1u:{
            let scale=(1.+min(0.,a.x))/((1.+a.x*dot(r,r))*a.y);
            return pixel(center+delta*scale);
        }
        case 2u:{
            let cell=vec2u(floor((p-.5)/a.y));
            let frame=u32(floor(max(passData.time,0.)*a.z));
            var h=(cell.x*0x1f1f1f1fu) ^ (cell.y*0x85ebca6bu) ^ (frame*0x9e3779b9u) ^ u32(a.w);
            h^=h>>16u; h*=0x7feb352du; h^=h>>15u; h*=0x846ca68bu; h^=h>>16u;
            let l=dot(c,vec3f(.2126,.7152,.0722));
            return c+(f32(h&65535u)/65535.-.5)*a.x*l*(1.-l);
        }
        case 3u:{
            let d=round(a.x);
            return pixel(floor((floor((p-.5)/d)+.5)*d)+.5);
        }
        case 4u:{
            let d=vec2f(a.x*.5);
            let e=vec2f(d.x,-d.y);
            return mix(c,(pixel(p-d)+pixel(p+d)+pixel(p-e)+pixel(p+e))*.25,a.y);
        }
        case 5u:{
            let x=vec2f(1,0);let y=vec2f(0,1);
            return c+a.x*(c-(pixel(p-x)+pixel(p+x)+pixel(p-y)+pixel(p+y))*.25);
        }
        case 6u:{
            let offset=r*a.x;
            return vec3f(pixel(p+offset).r,c.g,pixel(p-offset).b);
        }
        default:{return c;}
    }
}
@fragment fn fs(in:Vertex)->@location(0) vec4f {
    return vec4f(clamp(apply(in.pos.xy),vec3f(0.),vec3f(1.)),1.);
}
`

func (b *webGPU) display(world, color *webTexture, u *GlobalShaderData, plan *cameraPlan) {
	dst := color
	if plan.count > 0 {
		dst = b.resize(&b.filters[0], color.width, color.height, "rgba16float", 8)
	}
	b.blit(b.encoder, world.view, dst.view, dst.format, u)
	for i := 1; i <= plan.count; i++ {
		src := dst
		if i == plan.count {
			dst = color
		} else {
			dst = b.resize(&b.filters[i%2], color.width, color.height, "rgba16float", 8)
		}
		step := plan.steps[i]
		params := [8]float32{float32(step.params[0]), float32(step.params[1]), float32(step.params[2]), float32(step.params[3]), float32(step.kernel), u.Time}
		b.filter(b.encoder, dst.view, dst.format, dst.format+":filter", webCamera, []any{
			webEntry(0, src.view), webEntry(1, b.sceneSampler), webEntry(2, b.upload(webBytes(params[:])).resource(b)),
		})
	}
}
