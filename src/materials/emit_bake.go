// Copyright (c) 2015-present Brent Farris. MIT License.
package materials

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
)

// BakeGLSL specializes a checked compute graph for the offscreen storage-
// buffer runner. The caller supplies float buffers in this order: output,
// one mesh channel per reflected field, then one pyramid per texture in
// reflected order. Posed mesh sequences have one set of channels per atlas
// texel. Static mesh channels are shared by every frame. Texture levels
// are tightly packed, largest first. Only integers enter generated code.
type BakeGLSL struct {
	AnimatedMesh              bool
	Width, Height, AtlasWidth int // frame dimensions and row stride
	Images                    map[string]BakeImage
	Nearest                   map[[2]string]bool // texture + sampler
}

type BakeImage struct {
	Width, Height, Levels int
	Gray                  bool // Single float per texel, sampled as (r, r, r, 1).
}

const BakeThreads = 128

const bakeSampling = `struct Mip { ivec2 size; int base; };
Mip seekMip(ivec2 size,int level) {
    int base = 0;
    for (int i=0; i<level; ++i) {
        base += size.x*size.y;
        size = max(ivec2(1),size/2);
    }
    return Mip(size,base);
}
int address(Mip mip,ivec2 p) {
    ivec2 q = (p + mip.size) % mip.size;
    return mip.base + q.y*mip.size.x + q.x;
}`

func (BakeGLSL) Name() string               { return "bake-glsl" }
func (BakeGLSL) Supports(c Capability) bool { return c == Storage }

func (b BakeGLSL) Emit(p Program) ([]Source, error) {
	if p.Domain != DomainCompute || len(p.Modules) != 1 || p.Modules[0].Stage != Compute ||
		p.Modules[0].RendererInputs().Frame || b.Width < 1 || b.Height < 1 || b.Width > 2048 || b.Height > 2048 || b.AtlasWidth < b.Width || b.AtlasWidth > 4096 || b.AtlasWidth%b.Width != 0 {
		return nil, errors.New("expected a fully frozen compute bake with valid frame dimensions")
	}
	e := emitter{Module: p.Modules[0], Reflection: p.Reflection, params: map[string]string{}, lines: map[int][]string{}}
	e.write("#version 450")
	e.write("layout(std430, binding=0) writeonly buffer Results { vec4 data[]; } results;")
	binding := 1
	for _, f := range e.Fields {
		if f.Type != ObjectPosition && f.Type != WorldNormal && f.Type != ObjectNormal && f.Type != Vec4 {
			return nil, fmt.Errorf("unexpected bake input %q", f.Name)
		}
		e.write("layout(std430, binding=%d) readonly buffer Field%d { vec4 data[]; } field%d;", binding, binding, binding)
		access := fmt.Sprintf("field%d.data[meshIndex]", binding)
		if f.Type != Vec4 {
			access += ".xyz"
		}
		e.params[f.Name] = access
		binding++
	}
	if len(b.Images) > 0 {
		e.write("%s", bakeSampling)
		e.write("vec3 toLinear(vec3 c) { return %s; }", e.decodeColor("c"))
	}
	for _, resource := range e.Resources {
		if resource.Type == Sampler {
			e.params[resource.Name] = ""
			continue
		}
		img := b.Images[resource.Name]
		if img.Width < 1 || img.Width > 8192 || img.Height < 1 || img.Height > 8192 || img.Levels < 1 || img.Levels > 14 {
			return nil, fmt.Errorf("invalid bake input %q", resource.Name)
		}
		name := "image" + strconv.Itoa(binding)
		if img.Gray {
			e.write("layout(std430, binding=%d) readonly buffer Input%d { float data[]; } %s;", binding, binding, name)
			e.write("vec4 texel%d(int i) { return vec4(vec3(%s.data[i]),1.0); }", binding, name)
		} else {
			e.write("layout(std430, binding=%d) readonly buffer Input%d { vec4 data[]; } %s;", binding, binding, name)
			e.write("vec4 texel%d(int i) { return %s.data[i]; }", binding, name)
		}
		e.write("vec4 fetch%d(vec2 uv,int level,bool nearest) {", binding)
		e.write("    Mip mip = seekMip(ivec2(%d,%d),level);", img.Width, img.Height)
		e.write("    vec2 p = fract(uv)*vec2(mip.size);")
		e.write("    if (nearest) return texel%d(address(mip,ivec2(p)));", binding)
		e.write("    ivec2 a = ivec2(floor(p-0.5)); vec2 f = fract(p-0.5);")
		for j := range 4 {
			e.write("    vec4 c%d = texel%d(address(mip,a+ivec2(%d,%d)));", j, binding, j%2, j/2)
		}
		e.write("    return mix(mix(c0,c1,f.x),mix(c2,c3,f.x),f.y);")
		e.write("}")
		e.write("vec4 sample%d(vec2 uv,float lod,bool nearest) {", binding)
		e.write("    if (any(isnan(uv)) || any(isinf(uv)) || isnan(lod)) return vec4(uintBitsToFloat(0x7fc00000u));")
		e.write("    lod = clamp(lod,0.0,%d.0);", img.Levels-1)
		e.write("    if (nearest) return fetch%d(uv,int(lod+0.5),true);", binding)
		e.write("    vec4 c = fetch%d(uv,int(lod),false);", binding)
		e.write("    if (fract(lod) == 0.0) return c;")
		e.write("    return mix(c,fetch%d(uv,int(ceil(lod)),false),fract(lod));", binding)
		e.write("}")
		e.params[resource.Name] = "sample" + strconv.Itoa(binding)
		binding++
	}
	if slices.ContainsFunc(e.Instructions, func(i Instruction) bool { return i.Op == "noise" }) {
		e.noiseHelpers()
	}
	e.write("layout(local_size_x=%d) in;", BakeThreads)
	e.write("void main() {")
	e.write("    uint i = gl_GlobalInvocationID.x;")
	e.write("    if (i >= uint(results.data.length())) return;")
	if len(e.Fields) > 0 && b.AnimatedMesh {
		e.write("    uint meshIndex = i;")
	} else if len(e.Fields) > 0 {
		e.write("    uint meshIndex = i %% %du + ((i / %du) %% %du) * %du;", b.Width, b.AtlasWidth, b.Height, b.Width)
	}
	err := e.emitInstructions(func(ins Instruction, a []string) (string, error) {
		if ins.Op != "sample_level" {
			return e.expression(ins, a)
		}
		key := [2]string{e.Instructions[ins.Args[0]].Name, e.Instructions[ins.Args[1]].Name}
		expr := callExpr(a[0], a[2], a[3], strconv.FormatBool(b.Nearest[key]))
		if ins.Type == Color {
			expr = callExpr("toLinear", expr+".rgb")
		}
		return expr, nil
	})
	if err != nil {
		return nil, err
	}
	if err := e.emitOutputs(); err != nil {
		return nil, err
	}
	return []Source{{Stage: Compute, Code: e.code.String(), Lines: e.lines}}, nil
}
