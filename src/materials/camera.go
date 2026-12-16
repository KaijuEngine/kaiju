package materials

import (
	"fmt"
	"slices"
	"strings"
)

// AllowedInDomain is shared by the graph palette and the type checker.
func AllowedInDomain(domain Domain, op string) bool {
	def, ok := operationTable[op]
	if !ok {
		return true
	} // Structural nodes are checked separately.
	if def.Domain != "" {
		return def.Domain == domain
	}
	if domain != DomainCamera {
		return true
	}
	switch op {
	case "index", "sample_level", "light", "light_direction", "light_intensity", "surface":
		return false
	}
	return slices.Contains(def.Stages, Compute)
}

// CameraGLSL targets the same push range and descriptor layout as camera.comp.
// The ABI only reads the stable prefix of the global uniform block. Numeric
// controls specialize the published program. Pass mix is adjustable per use.
type CameraGLSL struct{}

func (CameraGLSL) Name() string             { return "camera" }
func (CameraGLSL) Supports(Capability) bool { return false }

func (p Program) CameraHistory() bool {
	for _, m := range p.Modules {
		for _, v := range m.Instructions {
			if v.Op == "history_color" || v.Op == "history_valid" {
				return true
			}
		}
	}
	return false
}

func (CameraGLSL) Emit(p Program) ([]Source, error) {
	if p.Domain != DomainCamera || len(p.Modules) != 1 || p.Modules[0].Stage != Compute {
		return nil, fmt.Errorf("expected a Camera Effect graph")
	}
	e := emitter{Module: p.Modules[0], Reflection: p.Reflection, params: map[string]string{}, lines: map[int][]string{}}
	if len(e.Instructions) > 1024 {
		return nil, problem("nodes", "camera effect exceeds 1024 instructions")
	}
	for _, field := range e.Fields {
		value, err := e.literal(Instruction{Type: field.Type, Value: field.Default})
		if err != nil {
			return nil, problem("parameters/"+field.Name, "camera controls require a numeric default")
		}
		e.params[field.Name] = value
	}
	for _, line := range strings.Split(cameraHeader, "\n") {
		e.write("%s", line)
	}
	e.noiseHelpers()
	e.write("void main() {")
	e.write("    ivec2 p = ivec2(gl_GlobalInvocationID.xy);")
	e.write("    if (any(greaterThanEqual(p,ivec2(screenSize)))) return;")
	e.write("    vec2 screenUV = (vec2(p)+0.5)/screenSize;")
	err := e.emitInstructions(func(ins Instruction, a []string) (string, error) {
		switch ins.Op {
		case "screen_uv":
			return "screenUV", nil
		case "pixel_size":
			return "1.0 / screenSize", nil
		case "previous_pass":
			return "cameraSample(src," + a[0] + ")", nil
		case "camera_depth":
			return "cameraDepth(" + a[0] + ")", nil
		case "history_color":
			return "cameraSample(history == 0u ? src : history-1u," + a[0] + ")", nil
		case "history_valid":
			return "history != 0u", nil
		case "frame_delta":
			return "frameDelta", nil
		case "time":
			return "time", nil
		}
		return e.expression(ins, a)
	})
	if err != nil {
		return nil, err
	}
	e.write("    vec3 c = mix(cameraPixel(src,p), %s, strength);", e.output("color", "vec3(0)"))
	e.write("    if (any(isnan(c)) || any(isinf(c))) c = cameraPixel(src,p);")
	e.write("    c = clamp(c,0.0,1.0);")
	e.write("    pixels[dst+pixelIndex(p)] = uvec2(packHalf2x16(c.rg),packHalf2x16(vec2(c.b,1.0)));")
	e.write("}")
	return []Source{{Stage: Compute, Code: e.code.String(), Lines: e.lines}}, nil
}

const cameraHeader = `#version 460
layout(local_size_x=8,local_size_y=8) in;
layout(binding=0) uniform Frame {
    mat4 view, projection, uiView, uiProjection;
    vec4 cameraPosition;
    vec3 uiCameraPosition;
    float time;
    vec2 screenSize;
};
layout(binding=1) uniform sampler2D textures[4];
layout(std430,binding=3) buffer CameraImages { uvec2 pixels[]; };
layout(push_constant) uniform CameraPass {
    uint history, src, dst, reserved;
    float strength;
    layout(offset=32) float frameDelta;
};
uint pixelIndex(ivec2 p) { return uint(p.y)*uint(screenSize.x)+uint(p.x); }
ivec2 edge(ivec2 p) { return clamp(p,ivec2(0),ivec2(screenSize)-1); }
vec3 cameraPixel(uint start,ivec2 p) {
    uvec2 v = pixels[start+pixelIndex(edge(p))];
    return vec3(unpackHalf2x16(v.x),unpackHalf2x16(v.y).x);
}
vec3 cameraSample(uint start,vec2 uv) {
    vec2 p = clamp(uv,0.,1.)*screenSize-.5;
    ivec2 b = ivec2(floor(p));
    vec2 f = fract(p);
    return mix(mix(cameraPixel(start,b),cameraPixel(start,b+ivec2(1,0)),f.x),
               mix(cameraPixel(start,b+ivec2(0,1)),cameraPixel(start,b+1),f.x),f.y);
}
float cameraDepth(vec2 uv) {
    vec4 pos = texelFetch(textures[1],edge(ivec2(clamp(uv,0.,1.)*screenSize)),0);
    if ((floatBitsToUint(pos.w)&0x40000000u)==0u) return 0.;
    return max(0.,-(view*vec4(pos.xyz,1.)).z);
}`
