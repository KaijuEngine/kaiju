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
		want := 4 + len(layout.Attributes)
		if sd.InstanceLayout != nil && sd.InstanceLayout.ReceiverFlags {
			want++
		}
		if sd.InstanceLayout == nil || len(sd.InstanceLayout.Attributes) != want || len(sd.SamplerLabels) != count {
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
		var flags uint32
		if sd.InstanceLayout.ReceiverFlags {
			flags = sd.InstanceLayout.Stride/4 - 1
		}
		sd.WGSL = webLinkMesh(body, sd.InstanceLayout.Stride, count, shadow, opt.Skinned, opt.PBR, flags)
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
	body := materials.MeshCode{Vertex: "    let vertexPosition = meshPosition; let vertexUV = meshUV;"}
	lit := strings.HasPrefix(name, "pbr") || strings.HasPrefix(name, "basic")
	if shadow {
		if name == "light_depth_masked" && textureCount > 0 {
			body.Fragment = "    if (textureSample(tex0, smp0, fin.uv0).a < read1(base+17u)) { discard; }"
		}
	} else {
		if strings.HasPrefix(name, "unlit") {
			body.Vertex = "    let vertexPosition = meshPosition; let vertexUV = atlasUV(meshUV, read4(base+20u));"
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
			body.Fragment += "\n    let rgb = shade(fin.vertexGI,fin.worldPos,n,linearColor(pixel.rgb)*tint.rgb,orm.b*info.x,orm.g*info.y,orm.r,emission,0.0);"
			if strings.Contains(d.Name, "transparent") {
				body.Fragment += "\n    return vec4f(rgb, pixel.a * tint.a);"
			} else {
				body.Fragment += "\n    return vec4f(rgb, 1.0);"
			}
		case lit:
			body.Fragment += "\n    return vec4f(shade(fin.vertexGI,fin.worldPos, normalize(fin.worldNormal), linearColor(pixel.rgb)*tint.rgb, 0.0, 0.6, 1.0, vec3f(0.0), 0.0), pixel.a*tint.a);"
		default:
			body.Fragment += "\n    let col = select(pixel.rgb, linearColor(pixel.rgb), g[680].w > 0.0);"
			if strings.HasPrefix(name, "unlit") && !strings.Contains(name, "transparent") {
				body.Fragment += "\n    if ((instanceWord(base+24u) & 4u)==0u && pixel.a*tint.a<0.5) { discard; }"
			}
			body.Fragment += "\n    return vec4f(col,pixel.a)*tint;"
		}
	}
	flags := uint32(20)
	if strings.HasPrefix(name, "pbr") {
		flags = 24
	}
	return webLinkMesh(body, stride, textureCount, shadow, skinned, lit, flags), nil
}

// Material texture/sampler pairs use distinct slots. Array declarations of
// opaque resources would require optional bindless capabilities.
func webBindings(textures int) string {
	return webBindingsForStride(textures, 0)
}

func webBindingsForStride(textures int, stride uint32) string {
	var b strings.Builder
	// The model starts at the first word of every record. Use the widest
	// aligned storage load shared by all records in this draw; an 88-byte
	// stride, for example, starts alternate matrices halfway into a vec4.
	// Scalar parameter offsets still follow the unpadded native layout.
	switch {
	case stride > 0 && stride%16 == 0:
		b.WriteString(webQuadInstances)
	case stride > 0 && stride%8 == 0:
		b.WriteString(webPairInstances)
	default:
		b.WriteString(webWordInstances)
	}
	b.WriteString(webMeshBindings)
	for i := 0; i < textures; i++ {
		fmt.Fprintf(&b, "@group(0) @binding(%d) var tex%d: texture_2d<f32>;\n@group(0) @binding(%d) var smp%d: sampler;\n", 3+i, i, 11+i, i)
	}
	return b.String()
}

func webLinkMesh(body materials.MeshCode, stride uint32, textures int, shadow, skinned, lit bool, flags uint32) string {
	var b strings.Builder
	b.WriteString(webBindingsForStride(textures, stride))
	b.WriteString(webLightingInputs)
	if body.Scene {
		b.WriteString(webSceneInputs)
	}
	if lit && !shadow {
		b.WriteString(webSkySample)
		b.WriteString(webLighting)
		b.WriteString(webMeshShade)
	}
	if skinned {
		b.WriteString(webSkin)
	}
	b.WriteString(body.Helpers)
	// Keep graph vertex temporaries separate from the values exported to
	// the rasterizer. In particular an opaque depth pass needs only clip
	// position, even when the graph displaces vertices along the normal.
	b.WriteString("struct Varyings {\n    @builtin(position) clip: vec4f,\n")
	var outputs strings.Builder
	slot := 15
	front := strings.Contains(body.Fragment, "!front")
	inputs := strings.Count(body.Varyings, "@location(")
	if front {
		inputs++
	}
	var used [len(webMeshFields)]bool
	for i, field := range webMeshFields {
		ref := "fin." + field.name
		if field.name == "base" {
			ref = "base"
		}
		used[i] = strings.Contains(body.Fragment, ref)
		if !used[i] {
			slot = i
		} else {
			inputs++
		}
	}
	// Graph varyings occupy slots 7..15. Front-facing also counts toward
	// the fragment input limit. At capacity, use spare mesh vector lanes.
	packGI := lit && !shadow && inputs >= 16
	if lit && !shadow {
		value := "0u"
		if flags != 0 && flags < stride/4 {
			value = fmt.Sprintf("instanceWord(base+%du)", flags)
		}
		fmt.Fprintf(&outputs, "    let probeValue = vertexProbe(point.xyz,vertexNormal,%s);\n", value)
		if !packGI {
			fmt.Fprintf(&b, "    @location(%d) vertexGI: vec4f,\n", slot)
			outputs.WriteString("    vout.vertexGI = probeValue;\n")
		}
	}
	var lanes []string
	for i, field := range webMeshFields {
		if !used[i] {
			continue
		}
		if packGI && len(lanes) < 4 && (strings.Contains(field.decl, "vec3f") || field.name == "uv0") {
			ref := "fin." + field.name
			from, to, mask, lane := "vec3f", "vec4f", ".xyz", ".w"
			if field.name == "uv0" {
				from, to, mask, lane = "vec2f", "vec3f", ".xy", ".z"
			}
			body.Fragment = strings.ReplaceAll(body.Fragment, ref, ref+mask)
			field.decl = strings.Replace(field.decl, from, to, 1)
			field.value = fmt.Sprintf("%s(%s,probeValue[%d])", to, field.value, len(lanes))
			lanes = append(lanes, ref+lane)
		}
		b.WriteString(field.decl)
		fmt.Fprintf(&outputs, "    vout.%s = %s;\n", field.name, field.value)
	}
	if packGI {
		body.Fragment = strings.ReplaceAll(body.Fragment, "fin.vertexGI", "vec4f("+strings.Join(lanes, ",")+")")
	}
	b.WriteString(body.Varyings)
	b.WriteString("}\n")
	b.WriteString(`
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
	if lit && !shadow || strings.Contains(body.Vertex, "vertexNormal") || strings.Contains(body.Fragment, "fin.worldNormal") {
		b.WriteString(`    let cofactor = mat3x3f(cross(world[1].xyz, world[2].xyz), cross(world[2].xyz, world[0].xyz), cross(world[0].xyz, world[1].xyz));
    let vertexNormal = unit(cofactor * meshNormal * sign(dot(world[0].xyz, cofactor[0])), vec3f(0,1,0));
`)
	}
	b.WriteString(body.Vertex)
	b.WriteString("\n    let point = world * vec4f(vertexPosition, 1.0);\n")
	b.WriteString(outputs.String())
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
		b.WriteString("    vout.clip = toClip(globalsMatrix(4u) * (globalsMatrix(0u) * point));\n")
	}
	b.WriteString("    return vout;\n}\n")
	if shadow && strings.TrimSpace(body.Fragment) == "" {
		return b.String()
	}
	b.WriteString("@fragment fn fsMain(fin: Varyings")
	if front {
		b.WriteString(", @builtin(front_facing) front: bool")
	}
	b.WriteString(")")
	if !shadow {
		b.WriteString(" -> @location(0) vec4f")
	}
	b.WriteString(" {\n")
	if strings.Contains(body.Fragment, "base") {
		b.WriteString("    let base = fin.base;\n")
	}
	b.WriteString(body.Fragment)
	b.WriteString("\n}\n")
	return b.String()
}

const webWordInstances = `
@group(0) @binding(1) var<storage,read> instances: array<u32>;
fn instanceWord(i:u32)->u32 {return instances[i];}
fn modelMatrix(i:u32)->mat4x4f {return mat4x4f(read4(i),read4(i+4u),read4(i+8u),read4(i+12u));}
`

const webPairInstances = `
@group(0) @binding(1) var<storage,read> instances: array<vec2u>;
fn instanceWord(i:u32)->u32 {return instances[i/2u][i%2u];}
fn modelColumn(k:u32)->vec4f {return bitcast<vec4f>(vec4u(instances[k],instances[k+1u]));}
fn modelMatrix(i:u32)->mat4x4f {
    let k=i/2u;
    return mat4x4f(modelColumn(k),modelColumn(k+2u),modelColumn(k+4u),modelColumn(k+6u));
}
`

const webQuadInstances = `
@group(0) @binding(1) var<storage,read> instances: array<vec4u>;
fn instanceWord(i:u32)->u32 {return instances[i/4u][i%4u];}
fn modelMatrix(i:u32)->mat4x4f {
    let k=i/4u;
    return mat4x4f(bitcast<vec4f>(instances[k]),bitcast<vec4f>(instances[k+1u]),
        bitcast<vec4f>(instances[k+2u]),bitcast<vec4f>(instances[k+3u]));
}
`

// The first 892 vec4s of GlobalShaderData are common to game and editor.
// Keep explicit vec4 indexing to match the packed float32 ABI (including
// vec3 + scalar and integer fields), independent of host precision.
const webMeshBindings = `
@group(0) @binding(0) var<uniform> g: array<vec4f,892>;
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
fn read1(i:u32)->f32 {return bitcast<f32>(instanceWord(i));}
fn read2(i:u32)->vec2f {return vec2f(read1(i),read1(i+1u));}
fn read3(i:u32)->vec3f {return vec3f(read2(i),read1(i+2u));}
fn read4(i:u32)->vec4f {return vec4f(read2(i),read2(i+2u));}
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
    let z = textureLoad(sceneDepth,clamp(vec2i(uv*vec2f(size)),vec2i(0),size-1),0);
    return select(z, 1.0-z, g[6].z>0.0);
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

var webMeshFields = [...]struct{ name, value, decl string }{
	{"objPos", "vertexPosition", "    @location(0) objPos: vec3f,\n"},
	{"worldNormal", "vertexNormal", "    @location(1) worldNormal: vec3f,\n"},
	{"uv0", "vertexUV", "    @location(2) uv0: vec2f,\n"},
	{"worldPos", "point.xyz", "    @location(3) worldPos: vec3f,\n"},
	{"meshTint", "meshColor", "    @location(4) meshTint: vec4f,\n"},
	{"objNormal", "meshNormal", "    @location(5) objNormal: vec3f,\n"},
	{"base", "base", "    @location(6) @interpolate(flat) base: u32,\n"},
}

const webStockPBR = `
    let info = read4(base+20u);
    let normalMap = textureSample(tex1,smp1,fin.uv0);
    let orm = textureSample(tex2,smp2,fin.uv0);
    let emission = linearColor(textureSample(tex3,smp3,fin.uv0).rgb) * info.z;
    let n = materialNormal(normalMap.rgb, normalize(fin.worldNormal), fin.worldPos, fin.uv0);
`
