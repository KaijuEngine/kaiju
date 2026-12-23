// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"fmt"
	"strings"
)

// The glyph path uses the native device-pixel mask / MSDF distinction.
// Pass the instance word offset flat, rather than sending every border and
// clipping field through an interpolator.
func webUIShader(name string, stride uint32, textures int) (string, error) {
	if textures == 0 {
		return "", fmt.Errorf("missing WebGPU UI texture for %s", name)
	}
	text := strings.Contains(name, "text")
	world := strings.HasPrefix(name, "text3d")
	css := strings.HasPrefix(name, "css")
	sprite := strings.HasPrefix(name, "sprite")
	prelude := fmt.Sprintf(`
const stride=%du;
const css=%t;
const sprite=%t;
const panel=%t;
const worldText=%t;
`, stride/4, css, sprite, !text && !sprite, world)
	body := webPanel
	switch {
	case text:
		body = webText
	case sprite:
		body = "return textureSample(tex0,smp0,fin.uv)*fin.tint;"
	}
	return webBindings(textures) + prelude + webUI + body + "\n}\n", nil
}

const webUI = `
struct UIOut {
    @builtin(position) clip:vec4f,
    @location(0) uv:vec2f,
    @location(1) tint:vec4f,
    @location(2) point:vec2f,
    @location(3) @interpolate(flat) base:u32,
    @location(4) local:vec2f,
}
@vertex fn vsMain(mesh:Mesh,@builtin(instance_index) index:u32)->UIOut {
    let base=index*stride;
    var point=modelMatrix(base)*vec4f(mesh.position,1);
    if(css) {point += vec4f(pushData[0].xy,0,0);}
    if(panel) {
        let outline=read2(base+66u);
        point += vec4f(sign(mesh.position.xy)*max(outline.x+outline.y,0.0),0,0);
        if(!css){point=vec4f(round(point.xy),point.zw);}
    }
    var vp=globalsMatrix(12u)*globalsMatrix(8u);
    if(worldText){vp=globalsMatrix(4u)*globalsMatrix(0u);}
    return UIOut(toClip(vp*point),atlasUV(mesh.uv,read4(base+16u)),mesh.color*read4(base+20u),point.xy,base,mesh.uv);
}
fn sliceAxis(x:f32, size:f32, original:f32, edge:f32)->f32 {
    if (edge<=0.0 || original<=0.0) {return x;}
    let len=edge/size;
    if(x<len){return x*size/original;}
    if(x>1.0-len){return 1.0-(1.0-x)*size/original;}
    let border=edge/original;
    return (x-len)*(1.0-2.0*border)/max(1.0-2.0*len,1e-6)+border;
}
@fragment fn fsMain(fin:UIOut)->@location(0) vec4f {
    let base=fin.base;
    if(!sprite && !worldText) {
        var clip=read4(base+28u);
        if(css) {
            clip+=pushData[0].xyxy;
            clip=vec4f(max(clip.xy,pushData[1].xy),min(clip.zw,pushData[1].zw));
            for(var i=2u;i<8u;i++){
                let axis=pushData[i];
                if(abs(dot(axis.xy,fin.point)+axis.z)>axis.w){discard;}
            }
        }
        if(any(fin.point<clip.xy)||any(fin.point>clip.zw)){discard;}
    }
`

const webText = `
    let glyph=textureSampleLevel(tex0,smp0,fin.uv,0.0);
    let dist=max(min(glyph.r,glyph.g),min(max(glyph.r,glyph.g),glyph.b))-0.5;
    let rangePx=read2(base+32u);
    let texRange=rangePx/vec2f(textureDimensions(tex0));
    let screenRange=max(0.5*dot(texRange,1.0/max(fwidth(fin.uv),vec2f(1e-6))),1.0);
    var alpha=select(saturate(dist*screenRange+0.5),glyph.a,rangePx.x==0.0);
    let bg=read4(base+24u);
    if(bg.a<0.0) {
        if(alpha<0.5){discard;}
        return vec4f(fin.tint.rgb,1);
    }
    if(!worldText) {
        alpha=mix(alpha,smoothstep(0.0,1.0,alpha),0.5);
        let brightness=dot(fin.tint.rgb,vec3f(0.2126,0.7152,0.0722));
        alpha+=0.9*smoothstep(0.25,1.0,brightness)*alpha*(1.0-alpha);
    }
    if(bg.a<=0.0){return vec4f(fin.tint.rgb,alpha*fin.tint.a);}
    return mix(bg,fin.tint,alpha);
`

const webPanel = `
    let dim=read4(base+32u);
    let size=max(dim.xy,vec2f(0.0001));
    let outline=max(read2(base+66u),vec2f(0));
    let extent=outline.x+outline.y;
    let pos=fin.local*(size+2.0*extent)-extent;
    let p=pos-size*0.5;
    let scale=max(max(fwidth(pos.x),fwidth(pos.y)),0.001);
    let edge=read2(base+60u);
    let local=pos/size;
    let uv=atlasUV(vec2f(sliceAxis(local.x,size.x,dim.z,edge.x),sliceAxis(local.y,size.y,dim.w,edge.y)),read4(base+16u));
    let pixel=textureSample(tex0,smp0,uv);
    if(css && dim.z<0.0){return vec4f(pixel.rgb/max(pixel.a,1e-6),pixel.a*fin.tint.a);}
    let radii=read4(base+36u);
    let corner=select(select(2u,1u,p.y<0.0),select(3u,0u,p.y<0.0),p.x>0.0);
    let rx=radii[corner];
    let ry=rx+select(0.0,read4(base+24u)[corner],css);
    let r=vec2f(rx,ry);
    let delta=abs(p)-size*0.5;
    var distanceToBox=max(delta.x,delta.y);
    if(all(r>vec2f(0)) && all(delta> -r)){
        let q=(delta+r)/r;
        distanceToBox=(length(q)-1.0)/max(length(normalize(q)/r),0.00001);
    }
    let aa=0.4*scale;
    var color=pixel*fin.tint;
    let widths=read4(base+40u);
    let distances=vec4f(pos,size-pos);
    var closest=1e6;
    var side=0u;
    for(var i=0u;i<4u;i++) {
        let ratio=distances[i]/max(widths[i],1e-6);
        if(widths[i]>0.0 && ratio<closest){side=i;closest=ratio;}
    }
    if(closest<1.0 || (distanceToBox> -widths[side] && widths[side]>0.0)) {
        color=read4(base+44u+4u*side);
    }
    if(outline.x>0.0 && distanceToBox>outline.y) {
        color=read4(base+62u);
        color.a *= 1.0-smoothstep(extent-aa,extent+aa,distanceToBox);
    } else {
        color.a *= 1.0-smoothstep(-aa,aa,distanceToBox);
    }
    return color;
`
