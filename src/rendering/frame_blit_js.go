// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"math"
	"syscall/js"
)

// Mipmap generation and the final world-to-display resolve use one fullscreen
// triangle. Source textures are in top-left coordinates throughout the engine.
const webTriangle = `
struct Vertex { @builtin(position) pos: vec4f, @location(0) uv: vec2f }
@vertex fn vs(@builtin(vertex_index) id:u32)->Vertex{
    let uv=vec2f(f32((id<<1u)&2u),f32(id&2u));
    return Vertex(vec4f(uv*vec2f(2.,-2.)+vec2f(-1.,1.),0.,1.),uv);
}
@group(0) @binding(0) var src:texture_2d<f32>;
@group(0) @binding(1) var samp:sampler;
`
const webDownsample = `
@fragment fn fs(in:Vertex)->@location(0) vec4f{
    return textureSample(src,samp,in.uv);
}
`

// Corresponds to the grade, exposure and vignette of post.glsl. UI is drawn
// after conversion. Unlit 2D projects already supply display-space colors.
const webDisplay = `
struct Camera { sky:vec4f, horizon:vec4f, grade:vec4f, tint:vec4f, lens:vec4f, cube:array<vec4u,54> }
@group(0) @binding(2) var<uniform> camera:Camera;
@group(0) @binding(3) var bloom:texture_2d<f32>;
fn point(i:u32)->vec3f{
    let word=camera.cube[i/4u][i%4u];
    return vec3f(vec3u(word,word>>10u,word>>20u)&vec3u(1023u))/1023.;
}
fn plane(i:u32,t:vec2f)->vec3f{
    return mix(mix(point(i),point(i+1u),t.x),mix(point(i+6u),point(i+7u),t.x),t.y);
}
@fragment fn fs(in:Vertex)->@location(0) vec4f{
    let scene=textureSampleLevel(src,samp,in.uv,0.);
    if(camera.sky.w<=0.){return scene;}
    var c=max(vec3f(0.),scene.rgb + (1.-scene.a)*mix(camera.sky.rgb,camera.horizon.rgb,in.uv.y));
    let g=camera.grade;
    if(camera.lens.x>0.){
        c+=textureSampleLevel(bloom,samp,in.uv*vec2f(textureDimensions(src))*.25/vec2f(textureDimensions(bloom)),0.).rgb*camera.lens.x;
    }
    c*=camera.horizon.w;
    if(g.w>0.){
        let r=2.*in.uv-vec2f(1.);
        c*=camera.tint.rgb*g.x*(1.-camera.tint.w*smoothstep(.18,2.,dot(r,r)));
    }
    if(g.w<=1.){
        c=clamp((c*(2.51*c+.03))/(c*(2.43*c+.59)+.14),vec3f(0.),vec3f(1.));
    }else if(g.w==2.){
        let peak=max(c.r,max(c.g,c.b));
        if(peak>.75){
            let roll=1.-.0625/(peak-.5);
            c=mix(c*(roll/peak),vec3f(roll),1.-1./(1.+.12*(peak-roll)));
        }
    }else if(g.w==3.){
        c=c/(1.+c);
    }else{c=clamp(c,vec3f(0.),vec3f(1.));}
    c=select(1.055*pow(c,vec3f(1./2.4))-.055,12.92*c,c<=vec3f(.0031308));
    if(g.w>0.){
        c=mix(vec3f(dot(c,vec3f(.2126,.7152,.0722))),c,g.y);
        c=clamp((c-.5)*g.z+.5,vec3f(0.),vec3f(1.));
        if(camera.lens.z>0.){
            let b=min(vec3u(c*5.),vec3u(4u));
            let t=c*5.-vec3f(b);
            let i=b.x+6u*b.y+36u*b.z;
            c=mix(c,mix(plane(i,t.xy),plane(i+36u,t.xy),t.z),camera.lens.z);
        }
    }
    return vec4f(c,1.);
}
`

func webEntry(binding int, value any) webDict { return webDict{"binding": binding, "resource": value} }
func (b *webGPU) blit(encoder, src, dst js.Value, format string, u *GlobalShaderData) {
	key := format
	wgsl := webDownsample
	entries := []any{webEntry(0, src), webEntry(1, b.sceneSampler)}
	if u != nil {
		key += ":display"
		wgsl = webDisplay
		words := [20 + 216]float32{}
		for i := range 4 {
			words[i] = float32(u.SceneSky[i])
			words[i+4] = float32(u.SceneHorizon[i])
			words[i+8] = float32(u.Post.Grade[i])
			words[i+12] = float32(u.Post.Tint[i])
			words[i+16] = float32(u.Post.Lens[i])
		}
		for i, v := range u.Post.Cube {
			words[i+20] = math.Float32frombits(v)
		}
		bloomView := src
		if u.Post.Lens[0] > 0 {
			w, h := int(u.ScreenSize[0]), int(u.ScreenSize[1])
			t := b.resize(&b.bloom, (w+3)/4, (h+3)/4, "rgba16float", 8)
			bloomView = t.view
			bright := b.resize(&b.bloomSource, t.width+4, t.height+4, t.format, t.bpp)
			b.filter(encoder, bright.view, bright.format, "bloomSource", webBloomSource, []any{
				webEntry(0, src), webEntry(2, b.upload(webBytes(words[16:20])).resource(b)),
			})
			b.filter(encoder, t.view, t.format, "bloom", webBloom, []any{webEntry(0, bright.view)})
		}
		r := b.upload(webBytes(words[:]))
		if b.frameOps.Truthy() {
			p := b.filterPipeline(format, key, wgsl)
			b.frameOps.Call("display", encoder, p, dst, src, b.sceneSampler, b.arena[r.page].buffer, r.offset, r.size, bloomView)
			return
		}
		entries = append(entries, webEntry(2, r.resource(b)), webEntry(3, bloomView))
	}
	b.filter(encoder, dst, format, key, wgsl, entries)
}

func (b *webGPU) filterPipeline(format, key, wgsl string) js.Value {
	p := b.blits[key]
	if !p.Truthy() {
		module := b.device.Call("createShaderModule", webDict{"code": webTriangle + wgsl, "label": key})
		p = b.device.Call("createRenderPipeline", webDict{"layout": "auto",
			"vertex":   webDict{"module": module, "entryPoint": "vs"},
			"fragment": webDict{"module": module, "entryPoint": "fs", "targets": []any{webDict{"format": format}}},
		})
		b.blits[key] = p
	}
	return p
}

func (b *webGPU) filter(encoder, dst js.Value, format, key, wgsl string, entries []any) {
	p := b.filterPipeline(format, key, wgsl)
	group := b.device.Call("createBindGroup", webDict{"layout": p.Call("getBindGroupLayout", 0), "entries": entries})
	pass := encoder.Call("beginRenderPass", webDict{"colorAttachments": []any{webDict{"view": dst, "loadOp": "clear", "storeOp": "store"}}})
	pass.Call("setPipeline", p)
	pass.Call("setBindGroup", 0, group)
	pass.Call("draw", 3)
	pass.Call("end")
}
