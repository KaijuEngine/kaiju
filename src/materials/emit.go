// Copyright (c) 2015-present Brent Farris. MIT License.

package materials

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// GLSL emits independent Vulkan GLSL 4.50 shader stages.
type GLSL struct{}

// WGSL emits independent WebGPU shader modules.
type WGSL struct{}

func (GLSL) Name() string { return "glsl" }
func (WGSL) Name() string { return "wgsl" }

func (GLSL) Supports(c Capability) bool {
	switch c {
	case Derivatives, SceneColor, SceneDepth, Storage:
		return true
	}
	return false
}
func (WGSL) Supports(c Capability) bool { return GLSL{}.Supports(c) }

func (GLSL) Emit(p Program) ([]Source, error) { return emitModules(p, false) }
func (WGSL) Emit(p Program) ([]Source, error) { return emitModules(p, true) }

// The two built-in targets share a shader ABI. Only numeric indices enter the
// generated identifiers. Material names are unrestricted by shader keywords
// and cannot inject code into a module.
type emitter struct {
	Module
	Reflection
	wgsl         bool
	vertexColor  bool
	objectNormal bool // transport the original mesh normal to the fragment shader
	code         strings.Builder
	lines        map[int][]string
	line         int
	values       []string
	params       map[string]string
	rvtLookups   map[[5]string]string
	rvtFeedback  bool
}

func emitModules(p Program, wgsl bool) ([]Source, error) {
	if p.Domain == DomainCamera {
		return nil, fmt.Errorf("use the camera effect backend for camera graphs")
	}
	sources := make([]Source, 0, len(p.Modules))
	vertexColor := p.UsesVertexColor()
	objectNormal := p.fragmentObjectNormal()
	for _, m := range p.Modules {
		e := emitter{Module: m, Reflection: p.Reflection, wgsl: wgsl, vertexColor: vertexColor, objectNormal: objectNormal,
			lines: make(map[int][]string), params: make(map[string]string)}
		if err := e.module(); err != nil {
			return nil, fmt.Errorf("%s: %w", m.Stage, err)
		}
		sources = append(sources, Source{Stage: m.Stage, Code: e.code.String(), Lines: e.lines})
	}
	return sources, nil
}

func (p Program) fragmentObjectNormal() bool {
	for _, m := range p.Modules {
		if m.Stage == Fragment {
			for _, ins := range m.Instructions {
				if ins.Op == "object_normal" {
					return true
				}
			}
		}
	}
	return false
}

// UsesVertexColor reports whether the graph requires the optional per-vertex
// color stream. Standalone backends reserve mesh location 3 when needed.
func (p Program) UsesVertexColor() bool {
	for _, m := range p.Modules {
		for _, ins := range m.Instructions {
			if ins.Op == "vertex_color" {
				return true
			}
		}
	}
	return false
}

func (e *emitter) write(format string, args ...any) {
	fmt.Fprintf(&e.code, format, args...)
	e.code.WriteByte('\n')
	e.line++
}

func (e *emitter) syntax(glsl, wgsl string) string {
	if e.wgsl {
		return wgsl
	}
	return glsl
}

func (e *emitter) typ(t Type) string {
	switch t {
	case Float:
		return e.syntax("float", "f32")
	case Int:
		return e.syntax("int", "i32")
	case Bool:
		return "bool"
	case Vec2, UV:
		return e.syntax("vec2", "vec2f")
	case Vec3, Color, WorldNormal, ObjectNormal, TangentNormal, WorldPosition, ObjectPosition, WorldDirection:
		return e.syntax("vec3", "vec3f")
	case Vec4, Surface:
		return e.syntax("vec4", "vec4f")
	case Mat3:
		return e.syntax("mat3", "mat3x3f")
	case Mat4:
		return e.syntax("mat4", "mat4x4f")
	case Texture2D, ColorTexture:
		return e.syntax("texture2D", "texture_2d<f32>")
	case Sampler:
		return "sampler"
	case Light:
		return "KaijuLight"
	}
	return ""
}

func (e *emitter) storageType(t Type) string {
	if t == Bool {
		return e.syntax("uint", "u32")
	}
	return e.typ(t)
}

func (e *emitter) binding(group, binding int, name, typ string) {
	if e.wgsl {
		e.write("@group(%d) @binding(%d) var %s: %s;", group, binding, name, typ)
	} else {
		e.write("layout(set = %d, binding = %d) uniform %s %s;", group, binding, typ, name)
	}
}

func (e *emitter) declarations() {
	if !e.wgsl {
		e.write("#version 450")
	}
	e.write("%s", e.syntax("struct KaijuLight { vec3 direction; vec3 intensity; };",
		"struct KaijuLight { direction: vec3f, intensity: vec3f }"))
	// Group 0 is the material. Explicitly pad small fields to whole slots so
	// std140, WGSL and host-side reflection agree even for vec3 + scalar.
	if len(e.Fields) > 0 {
		if e.wgsl {
			e.write("struct Params {")
		} else {
			e.write("layout(std140, set = 0, binding = %d) uniform Params {", e.UniformBinding)
		}
		for i, f := range e.Fields {
			name := "p" + strconv.Itoa(i)
			if e.wgsl {
				e.write("    @align(16) %s: %s,", name, e.storageType(f.Type))
			} else {
				e.write("    layout(offset = %d) %s %s;", f.Offset, e.storageType(f.Type), name)
			}
			access := "params." + name
			if f.Type == Bool {
				access = "(" + access + " != 0u)"
			}
			e.params[f.Name] = access
		}
		e.write("%s", e.syntax("} params;", "}"))
		if e.wgsl {
			e.write("@group(0) @binding(%d) var<uniform> params: Params;", e.UniformBinding)
		}
	}
	// Textures and samplers have no local assignment to map, so attach
	// their authoring paths to the corresponding binding declarations.
	handles := make(map[string][]string)
	for _, ins := range e.Instructions {
		if ins.Op == "param" && resourceType(ins.Type) {
			handles[ins.Name] = ins.Origins
		}
	}
	for _, r := range e.Resources {
		name := "r" + strconv.Itoa(r.Binding)
		e.binding(0, r.Binding, name, e.typ(r.Type))
		e.params[r.Name] = name
		if origins, ok := handles[r.Name]; ok {
			e.lines[e.line] = origins
		}
	}
	if e.Stage == Compute {
		e.write("%s", e.syntax("layout(std430, set = 0, binding = 0) writeonly buffer Results { vec4 data[]; } results;",
			"@group(0) @binding(0) var<storage, read_write> results: array<vec4f>;"))
	}
	// Group 1 belongs to the renderer. The normal matrix is supplied by the
	// host, avoiding an inverse per vertex and keeping the two targets alike.
	inputs := e.RendererInputs()
	if inputs.Frame {
		e.write("%s", e.syntax("layout(std140, set = 1, binding = 0) uniform Frame {", "struct Frame {"))
		e.write("%s", e.syntax("    mat4 model; mat4 viewProjection; mat3 normalMatrix;",
			"    model: mat4x4f, viewProjection: mat4x4f, normalMatrix: mat3x3f,"))
		e.write("%s", e.syntax("    vec4 eyeTime; vec4 lightDirection; vec4 lightIntensity;",
			"    eyeTime: vec4f, lightDirection: vec4f, lightIntensity: vec4f,"))
		e.write("%s", e.syntax("} frame;", "}"))
		if e.wgsl {
			e.write("@group(1) @binding(0) var<uniform> frame: Frame;")
		}
	}
	if inputs.SceneColor {
		e.binding(1, 1, "sceneColor", e.typ(Texture2D))
	}
	if inputs.SceneDepth {
		e.binding(1, 2, "sceneDepth", e.typ(Texture2D))
	}
	if inputs.SceneColor || inputs.SceneDepth {
		e.binding(1, 3, "sceneSampler", "sampler")
	}
	for _, ins := range e.Instructions {
		if ins.Op == "noise" {
			e.noiseHelpers()
			break
		}
	}
}

func (e *emitter) interfaceDecl() {
	if e.Stage == Compute {
		if e.wgsl {
			e.write("@compute @workgroup_size(64, 1, 1)")
			e.write("fn main(@builtin(global_invocation_id) gid: vec3u) {")
			e.write("    if (gid.x >= arrayLength(&results)) { return; }")
		} else {
			e.write("layout(local_size_x = 64, local_size_y = 1, local_size_z = 1) in;")
			e.write("void main() {")
			e.write("    if (gl_GlobalInvocationID.x >= uint(results.data.length())) { return; }")
		}
		return
	}
	vertex := e.Stage == Vertex
	secondary := slices.ContainsFunc(e.Instructions, func(i Instruction) bool { return i.Op == "uv1" })
	if e.wgsl {
		e.write("struct Interstage {")
		e.write("    @builtin(position) clip: vec4f,")
	} else if vertex {
		e.write("layout(location = 0) in vec3 meshPosition;")
		e.write("layout(location = 1) in vec3 meshNormal;")
		e.write("layout(location = 2) in vec2 meshUV;")
		if secondary {
			e.write("layout(location = 4) in vec2 meshUV1;")
		}
		if e.vertexColor {
			e.write("layout(location = 3) in vec4 meshColor;")
		}
	}
	declare := func(loc int, name string, t Type) {
		flat := ""
		if t == Int || t == Bool {
			flat = e.syntax("flat ", "@interpolate(flat) ")
		}
		if e.wgsl {
			e.write("    @location(%d) %s%s: %s,", loc, flat, name, e.storageType(t))
		} else {
			dir := "in"
			if vertex {
				dir = "out"
			}
			e.write("layout(location = %d) %s%s %s %s;", loc, flat, dir, e.storageType(t), name)
		}
	}
	declare(0, "objPos", ObjectPosition)
	declare(1, "worldNormal", WorldNormal)
	declare(2, "uv0", UV)
	for _, v := range e.Varyings {
		declare(v.Location, "io"+strconv.Itoa(v.Location), v.Type)
	}
	next := 3 + len(e.Varyings)
	if e.vertexColor {
		declare(next, "meshTint", Vec4)
		next++
	}
	if e.objectNormal {
		declare(next, "objNormal", ObjectNormal)
	}
	if e.wgsl {
		e.write("}")
		if vertex {
			color := ""
			if e.vertexColor {
				color = ", @location(3) meshColor: vec4f"
			}
			if secondary {
				color += ", @location(4) meshUV1: vec2f"
			}
			e.write("@vertex fn main(@location(0) meshPosition: vec3f, @location(1) meshNormal: vec3f, @location(2) meshUV: vec2f%s) -> Interstage {", color)
			e.write("    var vout: Interstage;")
		} else {
			e.write("@fragment fn main(fin: Interstage) -> @location(0) vec4f {")
		}
	} else {
		if !vertex {
			e.write("layout(location = 0) out vec4 fragColor;")
		}
		e.write("void main() {")
	}
}

func (e *emitter) module() error {
	if e.Stage != Vertex && e.Stage != Fragment && e.Stage != Compute {
		return fmt.Errorf("invalid shader stage")
	}
	e.declarations()
	e.interfaceDecl()
	if err := e.emitInstructions(e.expression); err != nil {
		return err
	}
	return e.emitOutputs()
}

func (e *emitter) emitInstructions(expression func(Instruction, []string) (string, error)) error {
	for i, ins := range e.Instructions {
		if op, ok := operationTable[ins.Op]; ok && len(op.Inputs) != len(ins.Args) {
			return fmt.Errorf("%v: %s expects %d inputs, received %d", ins.Origins, ins.Op, len(op.Inputs), len(ins.Args))
		}
		args := make([]string, len(ins.Args))
		for j, ref := range ins.Args {
			if ref < 0 || ref >= i {
				return fmt.Errorf("%v: invalid reference %d", ins.Origins, ref)
			}
			args[j] = e.values[ref]
		}
		expr, err := expression(ins, args)
		if err != nil {
			return fmt.Errorf("%v (%s): %w", ins.Origins, ins.Op, err)
		}
		// Opaque handles must be used directly; neither backend allows
		// separate textures or samplers in ordinary local variables.
		switch ins.Type {
		case Sampler, Texture2D, ColorTexture:
			e.values = append(e.values, expr)
		default:
			typ := e.typ(ins.Type)
			if typ == "" {
				return fmt.Errorf("%v: unsupported type %q", ins.Origins, ins.Type)
			}
			name := "n" + strconv.Itoa(i)
			if e.wgsl {
				e.write("    let %s: %s = %s;", name, typ, expr)
			} else {
				e.write("    %s %s = %s;", typ, name, expr)
			}
			e.lines[e.line] = ins.Origins
			e.values = append(e.values, name)
		}
	}
	for k, id := range e.Outputs {
		if id < 0 || id >= len(e.values) {
			return fmt.Errorf("invalid %s output %d", k, id)
		}
	}
	return nil
}

func (e *emitter) output(name, fallback string) string {
	if id, ok := e.Outputs[name]; ok {
		return e.values[id]
	}
	return fallback
}

func (e *emitter) emitVaryings(prefix string) error {
	if e.vertexColor {
		e.write("    %smeshTint = meshColor;", prefix)
	}
	for _, v := range e.Varyings {
		id, ok := e.Outputs[v.Name]
		if !ok {
			return fmt.Errorf("missing varying %q", v.Name)
		}
		val := e.values[id]
		if v.Type == Bool {
			val = e.syntax("("+val+" ? 1u : 0u)", "select(0u, 1u, "+val+")")
		}
		e.write("    %sio%d = %s;", prefix, v.Location, val)
	}
	return nil
}

func (e *emitter) normalMapUV(id int, fallback string) string {
	ins := e.Instructions[id]
	if ins.Op == "scale_normal_map" {
		ins = e.Instructions[ins.Args[0]]
	}
	if ins.Op == "sample" || ins.Op == "sample_level" {
		return e.values[ins.Args[2]]
	}
	return fallback
}

func (e *emitter) fragmentValue() (string, error) {
	if id, ok := e.Outputs["surface"]; ok {
		return e.values[id], nil
	}
	if id, ok := e.Outputs["color"]; ok {
		return fmt.Sprintf("%s(%s, %s)", e.typ(Vec4), e.values[id], e.output("opacity", "1.0")), nil
	}
	return "", fmt.Errorf("missing fragment output")
}

func (e *emitter) emitOutputs() error {
	switch e.Stage {
	case Vertex:
		prefix := e.syntax("", "vout.")
		pos := e.output("position", "meshPosition")
		e.write("    %sobjPos = %s;", prefix, pos)
		e.write("    %sworldNormal = normalize(frame.normalMatrix * meshNormal);", prefix)
		if e.objectNormal {
			e.write("    %sobjNormal = meshNormal;", prefix)
		}
		e.write("    %suv0 = %s;", prefix, e.output("uv", "meshUV"))
		e.write("    %s = frame.viewProjection * frame.model * %s(%s, 1.0);", e.syntax("gl_Position", "vout.clip"), e.typ(Vec4), pos)
		if err := e.emitVaryings(prefix); err != nil {
			return err
		}
		if e.wgsl {
			e.write("    return vout;")
		}
	case Fragment:
		val, err := e.fragmentValue()
		if err != nil {
			return err
		}
		e.write("    %s%s;", e.syntax("fragColor = ", "return "), val)
	case Compute:
		id, ok := e.Outputs["value"]
		if !ok {
			return fmt.Errorf("missing compute output")
		}
		e.write("    %s = %s;", e.syntax("results.data[gl_GlobalInvocationID.x]", "results[gid.x]"), e.values[id])
	}
	e.write("}")
	return nil
}
