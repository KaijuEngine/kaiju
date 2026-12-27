// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"fmt"
	"strings"

	"kaijuengine.com/materials"
)

const webMaxTextures = 8

// CookWebMaterial links the selected Studio graph with the browser mesh
// pipelines at export. Keep the native reflection for host record layout,
// gameplay parameter writes, and sharing the native shader cache identities.
func CookWebMaterial(program *MaterialProgram, graph materials.Program, opt materials.MeshWGSL) error {
	layout, err := graph.RendererLayout()
	if err != nil {
		return err
	}
	count := len(layout.Samplers) + 2*len(program.VirtualTextures)
	if count > webMaxTextures {
		return fmt.Errorf("material uses %d texture slots including %d UDIM helper slots, WebGPU layout supports %d", count, 2*len(program.VirtualTextures), webMaxTextures)
	}
	opt.UDIM = nil
	for i, b := range program.VirtualTextures {
		if b.UDIMCols < 1 || b.UDIMRows < 1 || b.Slot < 0 || b.Slot >= len(layout.Samplers) || b.Table != len(layout.Samplers)+2*i || b.Atlas != b.Table+1 {
			return fmt.Errorf("invalid WebGPU UDIM binding %d", i)
		}
		opt.UDIM = append(opt.UDIM, materials.VirtualSample{Slot: b.Slot, UDIMCols: b.UDIMCols, UDIMRows: b.UDIMRows})
	}
	for _, module := range []*MaterialModule{&program.Surface, program.Shadow} {
		if module == nil {
			continue
		}
		sd := &module.Shader
		if sd.InstanceLayout == nil || len(sd.InstanceLayout.Attributes) != 4+len(layout.Attributes) || len(sd.SamplerLabels) != count {
			return fmt.Errorf("%s: stale material layout, save in Material Studio", sd.Name)
		}
		offsets := make([]uint32, len(layout.Attributes))
		for i, a := range layout.Attributes {
			field := sd.InstanceLayout.Attributes[i+4]
			if a.Type != field.Type || a.Location != field.Location || i >= len(sd.Properties) || sd.Properties[i].ID != a.Name {
				return fmt.Errorf("%s: changed parameter %s, save in Material Studio", sd.Name, a.Name)
			}
			offsets[i] = field.Offset
		}
		shadow := module == program.Shadow
		body, err := graph.WebMesh(opt, shadow, offsets)
		if err != nil {
			return err
		}
		sd.WGSL = webLinkMesh(body, sd.InstanceLayout.Stride, count, shadow, opt.Skinned, opt.PBR)
	}
	program.VirtualFeedback = nil
	for i := range program.VirtualTextures {
		program.VirtualTextures[i].Resident = true
	}
	return nil
}

func webShader(s *Shader, pass string, textureCount int) (string, error) {
	d := &s.data
	if textureCount < 0 || textureCount > webMaxTextures {
		return "", fmt.Errorf("%s: invalid WebGPU texture count %d", d.Name, textureCount)
	}
	if d.WGSL != "" {
		if textureCount < len(d.SamplerLabels) {
			return "", fmt.Errorf("%s: WebGPU material requires %d textures", d.Name, len(d.SamplerLabels))
		}
		return d.WGSL, nil
	}
	if strings.HasPrefix(d.Name, "material/") {
		return "", fmt.Errorf("%s: missing cooked WGSL, export with Build for Web", d.Name)
	}
	name := d.DrawInstanceDataName()
	shadow := pass == "shadow"
	skinned := strings.Contains(d.Name, "skinned") || strings.Contains(d.Vertex, "skinned")
	stride := d.Stride()
	if isVFXVertex(d.Vertex) {
		return webVFXShader(stride, textureCount, d.Vertex == "vfx_cinematic.vert.spv")
	}
	if !shadow && name == "motion" {
		return webMotionShader(stride, textureCount)
	}
	if !shadow && (strings.Contains(name, "text") || strings.HasPrefix(name, "ui") || name == "css_ui" || strings.HasPrefix(name, "sprite")) {
		return webUIShader(name, stride, textureCount)
	}
	body := materials.MeshCode{Vertex: "    vout.objPos = meshPosition; vout.uv0 = meshUV;"}
	lit := strings.HasPrefix(name, "pbr") || strings.HasPrefix(name, "basic")
	if shadow {
		if name == "light_depth_masked" && textureCount > 0 {
			body.Fragment = "    if (textureSample(tex0, smp0, fin.uv0).a < read1(base+17u)) { discard; }"
		}
	} else {
		if strings.HasPrefix(name, "unlit") {
			body.Vertex += "\n    vout.uv0 = atlasUV(meshUV, read4(base+20u));"
		}
		sample := "vec4f(1.0)"
		if textureCount > 0 {
			sample = "textureSample(tex0, smp0, fin.uv0)"
		}
		body.Fragment = "    let pixel = " + sample + ";\n    let tint = fin.meshTint;"
		if stride >= 80 {
			body.Fragment = strings.TrimSuffix(body.Fragment, ";") + " * read4(base+16u);"
		}
		switch {
		case strings.HasPrefix(name, "pbr") && textureCount >= 4:
			body.Fragment += webStockPBR
			if strings.Contains(d.Name, "masked") {
				body.Fragment += "\n    if (pixel.a * tint.a < 0.5) { discard; }"
			}
			if strings.Contains(d.Name, "transparent") {
				body.Fragment += "\n    return vec4f(rgb, pixel.a * tint.a);"
			} else {
				body.Fragment += "\n    return vec4f(rgb, 1.0);"
			}
		case lit:
			body.Fragment += "\n    return vec4f(shade(fin.worldPos, normalize(fin.worldNormal), linearColor(pixel.rgb)*tint.rgb, 0.0, 0.6, 1.0, vec3f(0.0), 0.0), pixel.a*tint.a);"
		default:
			body.Fragment += "\n    let col = select(pixel.rgb, linearColor(pixel.rgb), g[680].w > 0.0);"
			if strings.HasPrefix(name, "unlit") && !strings.Contains(name, "transparent") {
				body.Fragment += "\n    if ((instances[base+24u] & 4u)==0u && pixel.a*tint.a<0.5) { discard; }"
			}
			body.Fragment += "\n    return vec4f(col,pixel.a)*tint;"
		}
	}
	return webLinkMesh(body, stride, textureCount, shadow, skinned, lit), nil
}

// Material texture/sampler pairs use distinct slots. Array declarations of
// opaque resources would require optional bindless capabilities.
func webBindings(textures int) string {
	var b strings.Builder
	b.WriteString(webMeshBindings)
	for i := 0; i < textures; i++ {
		fmt.Fprintf(&b, "@group(0) @binding(%d) var tex%d: texture_2d<f32>;\n@group(0) @binding(%d) var smp%d: sampler;\n", 3+i, i, 11+i, i)
	}
	return b.String()
}

func webLinkMesh(body materials.MeshCode, stride uint32, textures int, shadow, skinned, lit bool) string {
	var b strings.Builder
	b.WriteString(webBindings(textures))
	b.WriteString(webLightingInputs)
	if body.Scene {
		b.WriteString(webSceneInputs)
	}
	if lit && !shadow {
		b.WriteString(webSkySample)
		b.WriteString(webLighting)
	}
	if skinned {
		b.WriteString(webSkin)
	}
	b.WriteString(body.Helpers)
	b.WriteString(webMeshVertex)
	b.WriteString(body.Varyings)
	b.WriteString(`
}
@vertex fn vsMain(mesh: Mesh, @builtin(instance_index) index: u32) -> Varyings {
    var vout: Varyings;
    let meshPosition = mesh.position;
    let meshUV = mesh.uv;
    let meshColor = mesh.color;
    let meshNormal = mesh.normal;
`)
	fmt.Fprintf(&b, "    let base = index * %du;\n", stride/4)
	if skinned {
		b.WriteString("    let world = skinMatrix(mesh, index);\n")
	} else {
		b.WriteString("    let world = modelMatrix(base);\n")
	}
	b.WriteString(`    vout.base = base;
    vout.meshTint = meshColor;
    vout.objNormal = meshNormal;
    let cofactor = mat3x3f(cross(world[1].xyz, world[2].xyz), cross(world[2].xyz, world[0].xyz), cross(world[0].xyz, world[1].xyz));
    vout.worldNormal = unit(cofactor * meshNormal * sign(dot(world[0].xyz, cofactor[0])), vec3f(0,1,0));
`)
	b.WriteString(body.Vertex)
	b.WriteString(`
    let point = world * vec4f(vout.objPos, 1.0);
    vout.worldPos = point.xyz;
`)
	if shadow {
		b.WriteString(`    vout.clip = vec4f(2,2,2,1);
    if(bitcast<i32>(pushData[0].x)<0) {
        let localMatrix=mat4x4f(pushData[1],pushData[2],pushData[3],pushData[4]);
        vout.clip=toClip(localMatrix*point);
    } else {
        for (var i = 0u; i < 20u; i++) {
            let k = 540u + 7u*i;
            if (bitcast<i32>(g[k+5u].w)==0 && bitcast<i32>(g[k+6u].x)>=0 && length(g[k+1u].xyz)>0.0) {
                let layer = bitcast<u32>(pushData[0].x);
                vout.clip = toClip(globalsMatrix(20u+i*26u+layer*4u) * point);
                break;
            }
        }
    }
`)
	} else {
		b.WriteString("    vout.clip = toClip(globalsMatrix(4u) * globalsMatrix(0u) * point);\n")
	}
	b.WriteString("    return vout;\n}\n@fragment fn fsMain(fin: Varyings, @builtin(front_facing) front: bool)")
	if !shadow {
		b.WriteString(" -> @location(0) vec4f")
	}
	b.WriteString(" {\n    let base = fin.base;\n")
	b.WriteString(body.Fragment)
	b.WriteString("\n}\n")
	return b.String()
}

// The first 892 vec4s of GlobalShaderData are common to game and editor.
// Keep explicit vec4 indexing to match the packed float32 ABI (including
// vec3 + scalar and integer fields), independent of host precision.
const webMeshBindings = `
@group(0) @binding(0) var<uniform> g: array<vec4f,892>;
@group(0) @binding(1) var<storage,read> instances: array<u32>;
@group(0) @binding(2) var<uniform> pushData: array<vec4f,8>;
struct Mesh {
    @location(0) position: vec3f,
    @location(1) normal: vec3f,
    @location(2) tangent: vec4f,
    @location(3) uv: vec2f,
    @location(4) color: vec4f,
    @location(5) joints: vec4i,
    @location(6) weights: vec4f,
    @location(7) morph: vec3f,
}
fn read1(i:u32)->f32 {return bitcast<f32>(instances[i]);}
fn read2(i:u32)->vec2f {return vec2f(read1(i),read1(i+1u));}
fn read3(i:u32)->vec3f {return vec3f(read2(i),read1(i+2u));}
fn read4(i:u32)->vec4f {return vec4f(read2(i),read2(i+2u));}
fn modelMatrix(i:u32)->mat4x4f {return mat4x4f(read4(i),read4(i+4u),read4(i+8u),read4(i+12u));}
fn globalsMatrix(i:u32)->mat4x4f {return mat4x4f(g[i],g[i+1u],g[i+2u],g[i+3u]);}
fn toClip(p:vec4f)->vec4f {return vec4f(p.x,-p.y,p.zw);}
fn atlasUV(uv:vec2f, r:vec4f)->vec2f {return uv*r.zw + vec2f(r.x,1.0-r.w-r.y);}
fn unit(a:vec3f,fallback:vec3f)->vec3f {
    let l = dot(a,a);
    return select(fallback, a*inverseSqrt(max(l,1e-20)), l>1e-20);
}
fn linearColor(c:vec3f)->vec3f {return select(pow((max(c,vec3f(0))+0.055)/1.055,vec3f(2.4)), c/12.92, c<=vec3f(0.04045));}
`

const webSceneInputs = `
@group(0) @binding(23) var sceneDepth: texture_depth_2d;
@group(0) @binding(24) var sceneColor: texture_2d<f32>;
@group(0) @binding(25) var sceneSampler: sampler;
fn sceneDepthAt(uv:vec2f)->f32 {
    let size=vec2i(textureDimensions(sceneDepth));
    return textureLoad(sceneDepth,clamp(vec2i(uv*vec2f(size)),vec2i(0),size-1),0);
}
`

const webSkin = `
@group(0) @binding(36) var<storage,read> skinData: array<vec4u>;
fn joint(palette:vec2u,id:i32)->mat4x4f {
    if (u32(id)>=palette.y) {return mat4x4f(vec4f(1,0,0,0),vec4f(0,1,0,0),vec4f(0,0,1,0),vec4f(0,0,0,1));}
    let i = palette.x+u32(id)*4u;
    return mat4x4f(bitcast<vec4f>(skinData[i]),bitcast<vec4f>(skinData[i+1u]),bitcast<vec4f>(skinData[i+2u]),bitcast<vec4f>(skinData[i+3u]));
}
fn skinMatrix(m:Mesh, index:u32)->mat4x4f {
    let p = skinData[index].xy;
    return joint(p,m.joints.x)*m.weights.x + joint(p,m.joints.y)*m.weights.y + joint(p,m.joints.z)*m.weights.z + joint(p,m.joints.w)*m.weights.w;
}
`

const webMeshVertex = `
struct Varyings {
    @builtin(position) clip: vec4f,
    @location(0) objPos: vec3f,
    @location(1) worldNormal: vec3f,
    @location(2) uv0: vec2f,
    @location(3) worldPos: vec3f,
    @location(4) meshTint: vec4f,
    @location(5) objNormal: vec3f,
    @location(6) @interpolate(flat) base: u32,
`

const webStockPBR = `
    let info = read4(base+20u);
    let normalMap = textureSample(tex1,smp1,fin.uv0);
    let orm = textureSample(tex2,smp2,fin.uv0);
    let emission = linearColor(textureSample(tex3,smp3,fin.uv0).rgb) * info.z;
    let n = materialNormal(normalMap.rgb, normalize(fin.worldNormal), fin.worldPos, fin.uv0);
    let rgb = shade(fin.worldPos,n,linearColor(pixel.rgb)*tint.rgb,orm.b*info.x,orm.g*info.y,orm.r,emission,0.0);
`
