// Copyright (c) 2015-present Brent Farris. MIT License.

package materials

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"kaijuengine.com/matrix"
)

// RendererGLSL emits mesh stages for Kaiju's Vulkan renderer. The shader
// builder resolves the same includes as the native shaders. A zero value
// produces an opaque, rigid mesh with author-supplied final color.
type RendererGLSL struct {
	Skinned            bool
	Blend              string // opaque (default), masked, transparent (weighted OIT) or additive (One, One)
	TwoSided           bool
	PBR                bool         // apply stock lighting to a surface document's linear base color
	ReceiverPlane      bool         // opaque PBR with native per-tap shadow correction
	PrimaryDirectional bool         // specialize an active directional light in slot zero
	UniformMaps        bool         // optional fragment push constants for uniform stock PBR textures
	AlphaCutoff        matrix.Float // zero selects the stock masked threshold (0.5)
	DepthOnly          bool         // camera depth prepass
	Shadow             bool         // depth only, directional cascade selected by push constant
	Picking            bool         // camera coverage with uint editor object ID appended to the host record
	Motion             bool         // camera coverage with current and previous displaced positions
	DiagnosticOutput   *DiagnosticOutput
}

// IsBlended reports whether a surface uses a depth-tested, non-depth-writing pass.
func IsBlended(blend string) bool {
	return blend == "transparent" || blend == "additive"
}

func (b RendererGLSL) coverageOnly() bool { return b.DepthOnly || b.Shadow || b.Picking || b.Motion }

func (RendererGLSL) Name() string { return "kaiju-mesh-glsl" }
func (b RendererGLSL) Supports(c Capability) bool {
	switch c {
	case Derivatives:
		return true
	case SurfaceLighting:
		return b.PBR
	case SceneColor, SceneDepth:
		return b.Blend == "transparent" && !b.DepthOnly && !b.Shadow
	}
	return false
}

func (b RendererGLSL) Emit(p Program) ([]Source, error) {
	layout, err := p.RendererLayout()
	if err != nil {
		return nil, err
	}
	if b.Picking && (b.Shadow || b.DepthOnly) {
		return nil, problem("material", "editor picking and depth-only variants are mutually exclusive")
	}
	if b.Motion && (b.Picking || b.Shadow || b.DepthOnly || IsBlended(b.Blend)) {
		return nil, problem("material", "motion requires an opaque or masked surface")
	}
	switch b.Blend {
	case "", "opaque", "masked":
	case "transparent", "additive":
		if b.DepthOnly || b.Shadow {
			return nil, problem("material", "%s materials cannot write depth", b.Blend)
		}
	default:
		return nil, problem("material", "unsupported blend %q", b.Blend)
	}
	if b.AlphaCutoff == 0 {
		b.AlphaCutoff = 0.5
	}
	if !(b.AlphaCutoff > 0 && b.AlphaCutoff <= 1) {
		return nil, problem("material", "alpha cutoff must be between zero and one")
	}
	if len(p.Modules) != 2 || p.Modules[0].Stage != Vertex || p.Modules[1].Stage != Fragment {
		return nil, problem("material", "mesh shaders require vertex and fragment modules")
	}
	if b.Motion {
		if ok, _, _ := p.VertexMotion(); !ok {
			return nil, problem("outputs/position", "motion requires a valid vertex position")
		}
	}
	fragment := p.Modules[1]
	if b.DiagnosticOutput != nil && b.coverageOnly() {
		return nil, problem("material", "diagnostics require a surface pass")
	}
	if b.ReceiverPlane && (!b.PBR || b.Blend != "" && b.Blend != "opaque") {
		return nil, problem("material", "receiver plane shadows require opaque PBR")
	}
	if b.PBR {
		if _, ok := fragment.Outputs["color"]; !ok || p.Domain != DomainSurface {
			return nil, problem("outputs", "PBR requires a surface material with a color output")
		}
		if _, ok := fragment.Outputs["transmission"]; ok && b.Blend != "masked" {
			return nil, problem("outputs/transmission", "thin-sheet transmission requires masked blending")
		}
	}
	for _, cap := range p.Reflection.Requirements {
		if !b.Supports(cap) {
			return nil, problem("outputs", "%s does not support %s", b.Name(), cap)
		}
	}
	// A standalone vertex optimizer cannot see which varyings a depth
	// shader discards. Trim the linked interface before splitting stages.
	if b.coverageOnly() {
		// The motion pass tests the surface depth, including masked holes.
		p = p.depthVariant(b.Blend == "masked" && !b.Motion)
		fragment = p.Modules[1]
	}
	// Transport only parameters actually consumed by the pixel shader.
	_, normalMap := fragment.Outputs["normal_map"]
	// The GI builder only evaluates the stock PBR graph. Omit both the
	// lattice and the spatial lookup so the renderer sees an unsupported
	// lit draw and falls back for the view, preserving ordinary lighting.
	customPBR := b.PBR && !b.coverageOnly() && (b.Blend == "" || b.Blend == "opaque") && !p.MatchesStockPBR()
	active := meshInterface{
		fields:  map[string]bool{},
		custom:  customPBR,
		lattice: b.PBR && !b.coverageOnly() && !b.Skinned && !customPBR && b.DiagnosticOutput == nil && (b.Blend == "" || b.Blend == "opaque"),
		world:   !b.coverageOnly() && (!IsBlended(b.Blend) || b.PBR || b.DiagnosticOutput != nil),
		normal:  !b.coverageOnly(),
		uv:      normalMap || b.DiagnosticOutput != nil,
	}
	for _, ins := range fragment.Instructions {
		switch ins.Op {
		case "param":
			active.fields[ins.Name] = true
		case "normal":
			active.normal = true
		case "uv":
			active.uv = true
		case "position":
			active.object = true
		case "view", "light":
			active.world = true
		}
	}
	var sources []Source
	vertexColor := p.UsesVertexColor()
	objectNormal := p.fragmentObjectNormal()
	slots := make(map[[2]string]int, len(layout.Samplers))
	for i, s := range layout.Samplers {
		slots[[2]string{s.Texture.Name, s.Sampler.Name}] = i
	}
	for _, m := range p.Modules {
		e := rendererEmitter{RendererGLSL: b, RendererLayout: layout, slots: slots, emitter: emitter{
			Module: m, Reflection: p.Reflection, vertexColor: vertexColor, objectNormal: objectNormal, params: make(map[string]string), lines: make(map[int][]string),
		}}
		if err := e.stage(active); err != nil {
			return nil, fmt.Errorf("%s: %w", m.Stage, err)
		}
		sources = append(sources, Source{Stage: m.Stage, Code: e.code.String(), Lines: e.lines})
	}
	return sources, nil
}

func (p Program) depthVariant(masked bool) Program {
	// Retain the complete host layout. Only the instructions and interstage
	// values are private to this permutation.
	fragment := p.Modules[1]
	outputs := map[string]int{}
	if masked {
		if id, ok := fragment.Outputs["opacity"]; ok {
			outputs["opacity"] = id
		} else if id, ok := fragment.Outputs["surface"]; ok {
			outputs["opacity"] = fragment.Instructions[id].Args[1]
		}
	}
	fragment = fragment.withOutputs(outputs)
	needed := map[string]bool{}
	for _, ins := range fragment.Instructions {
		if ins.Op == "varying" {
			needed[ins.Name] = true
		}
		if ins.Op == "uv" {
			needed["uv"] = true
		}
	}
	p.Reflection.Varyings = slices.DeleteFunc(slices.Clone(p.Reflection.Varyings), func(v Varying) bool {
		return !needed[v.Name]
	})
	for i := range p.Reflection.Varyings {
		p.Reflection.Varyings[i].Location = 3 + i
	}
	vertex := p.Modules[0]
	outputs = map[string]int{}
	for name, id := range vertex.Outputs {
		if name == "position" || needed[name] {
			outputs[name] = id
		}
	}
	p.Modules = []Module{vertex.withOutputs(outputs), fragment}
	return p
}

func (m Module) withOutputs(outputs map[string]int) Module {
	m.Outputs = outputs
	m.Instructions = slices.Clone(m.Instructions)
	for i := range m.Instructions {
		m.Instructions[i].Args = slices.Clone(m.Instructions[i].Args)
	}
	b := stageBuilder{Module: m}
	b.prune()
	return b.Module
}

type rendererEmitter struct {
	RendererGLSL
	RendererLayout
	emitter
	slots          map[[2]string]int
	materialTexels bool
}

type meshInterface struct {
	fields                             map[string]bool
	normal, uv, object, world, lattice bool
	custom                             bool
}

// Multiline helpers also count towards the source map.
func (e *rendererEmitter) block(code string) {
	e.write("%s", code)
	e.line += strings.Count(code, "\n")
}

// meshDeclarations reserves locations for geometry and custom interpolants,
// returning the first available flat parameter location.
func (e *rendererEmitter) meshDeclarations(active meshInterface) int {
	vertex := e.Stage == Vertex
	lit := e.PBR && !e.coverageOnly()
	e.write("#version 460")
	switch {
	case vertex:
		e.write("#define VERTEX_SHADER")
		if e.Skinned || e.Motion {
			e.write("#define SKINNING")
		}
	case e.coverageOnly():
		e.write("#define KAIJU_GLOBALS_ONLY")
		e.write("#define FRAG_INOUT in")
	default:
		e.write("#define FRAGMENT_SHADER")
		if e.Blend == "additive" && e.DiagnosticOutput == nil {
			e.write("#define KAIJU_ADDITIVE")
		} else {
			e.write("#define HAS_GBUFFER")
		}
		if e.TwoSided {
			e.write("#define KAIJU_TWO_SIDED")
		}
		e.write("#define fragFlags 0u")
		if e.Blend == "transparent" && e.DiagnosticOutput == nil {
			e.write("#define OIT")
		}
		if lit {
			e.write("#define SHADOW_SAMPLERS")
			e.write("#define KAIJU_MATERIAL_LIGHT_MASK")
			if e.PrimaryDirectional && !IsBlended(e.Blend) {
				e.write("#define KAIJU_PRIMARY_DIRECTIONAL")
			}
			if active.custom {
				e.write("#define KAIJU_NO_SURFACE_GI")
			}
			if e.ReceiverPlane {
				e.write("#define KAIJU_OPAQUE")
				e.write("layout(early_fragment_tests) in;")
			}
		}
	}
	if e.Blend == "masked" {
		e.write("#define MASKED")
	}
	if len(e.Samplers) > 0 {
		e.write("#define SAMPLER_COUNT %d", len(e.Samplers))
		for _, ins := range e.Instructions {
			if ins.Op == "param" && resourceType(ins.Type) {
				e.lines[e.line] = append(e.lines[e.line], ins.Origins...)
				e.params[ins.Name] = ins.Name // only used to look up combined array slots
			}
		}
	}
	location := 3 + len(e.Varyings)
	if active.world {
		e.write("#define LAYOUT_FRAG_POS %d", location)
		location++
	}
	e.write("#include \"kaiju.glsl\"")
	if active.lattice {
		e.write("layout(location = %d) FRAG_INOUT vec3 giVertexIncident;", location)
		e.write("layout(location = %d) flat FRAG_INOUT uvec2 giChartBounds;", location+1)
		e.write("layout(location = %d) flat FRAG_INOUT vec4 giCacheU;", location+2)
		e.write("layout(location = %d) flat FRAG_INOUT vec4 giCacheV;", location+3)
		location += 4
		if vertex {
			e.write("#include \"surface_gi_vertex.glsl\"")
		} else {
			e.write("#define KAIJU_SURFACE_LATTICE")
			e.write("#define KAIJU_SURFACE_CHART")
		}
	}
	if !vertex && e.DiagnosticOutput != nil && !e.DiagnosticOutput.Coverage {
		e.write("layout(location = 3) out vec4 probeMaterial;")
		e.write("layout(location = 4) out vec4 probeTangent;")
		e.write("layout(location = 5) out vec4 probeValue;")
		e.write("layout(location = 6) out vec4 probeLight;")
	}
	inputs := e.RendererInputs()
	if inputs.SceneColor {
		e.write("layout(set = 0, binding = 10) uniform sampler2D sceneColor;")
	}
	if inputs.SceneDepth {
		e.write("layout(set = 0, binding = 11) uniform sampler2D sceneDepth;")
	}
	if e.Shadow && vertex {
		e.write("layout(push_constant) uniform ShadowProjection { uint ProjectionIndex; };")
	}
	if e.Picking {
		if vertex {
			e.write("layout(location = %d) in uint pickID;", 12+len(e.Attributes))
		} else {
			e.write("layout(location = 0) out uint outPickID;")
		}
		e.write("layout(location = %d) flat FRAG_INOUT uint fragPickID;", location)
		location++
	}
	if lit && !vertex {
		e.write("#include \"pbr_lighting.glsl\"")
		e.write("#include \"scene_indirect.glsl\"")
		e.write("#include \"sky_visibility.glsl\"")
		// pbr_shade.glsl shares the native call signature. The material
		// variant ignores its instance IDs in favor of a per-view mask.
		e.write("const ivec4 fragLightIds = ivec4(-1);")
		if _, ok := e.Outputs["normal_map"]; ok {
			e.block(meshNormal)
		}
	}
	if e.vertexColor {
		e.write("layout(location = %d) FRAG_INOUT vec4 meshTint;", location)
		location++
	}
	if e.objectNormal {
		e.write("layout(location = %d) FRAG_INOUT vec3 objNormal;", location)
		location++
	}
	if active.object {
		e.write("layout(location = 0) FRAG_INOUT vec3 objPos;")
	}
	if active.normal {
		e.write("layout(location = 1) FRAG_INOUT vec3 worldNormal;")
	}
	if active.uv {
		e.write("layout(location = 2) FRAG_INOUT vec2 uv0;")
	}
	if e.DiagnosticOutput != nil && !e.DiagnosticOutput.Coverage {
		// The UV optimizer may have moved a material-specific rotation into
		// the vertex shader. Painting always needs the original mesh channel.
		e.write("layout(location = %d) FRAG_INOUT vec2 probeUV;", location)
		location++
	}
	for _, v := range e.Varyings {
		flat := ""
		if v.Type == Bool || v.Type == Int {
			flat = "flat "
		}
		e.write("layout(location = %d) %sFRAG_INOUT %s io%d;", v.Location, flat, e.storageType(v.Type), v.Location)
	}
	return location
}

func (e *rendererEmitter) attributes(active meshInterface, location int) []string {
	vertex := e.Stage == Vertex
	var copies []string
	index := 0
	for _, f := range e.Fields {
		_, _, columns := rendererAttributeShape(f.Type)
		parts := make([]string, columns)
		for i := range columns {
			attr := e.Attributes[index]
			name := "attr" + strconv.Itoa(index)
			if e.Motion {
				name = motionAttribute(index, attr.Type)
			} else if vertex {
				e.write("layout(location = %d) in %s %s;", attr.Location, attr.Type, name)
			}
			if active.fields[f.Name] {
				varying := "flatAttr" + strconv.Itoa(index)
				e.write("layout(location = %d) flat FRAG_INOUT %s %s;", location, attr.Type, varying)
				location++
				if vertex {
					copies = append(copies, varying+" = "+name+";")
				} else {
					name = varying
				}
			}
			parts[i] = name
			index++
		}
		access := parts[0]
		if columns > 1 {
			access = callExpr(e.typ(f.Type), parts...)
		}
		if f.Type == Bool {
			access = "(" + access + " != 0u)"
		}
		e.params[f.Name] = access
	}
	return copies
}

func (e *rendererEmitter) stage(active meshInterface) error {
	vertex := e.Stage == Vertex
	if e.Motion && !vertex {
		e.write("#version 460")
		e.write("#include \"motion.glsl\"")
		return nil
	}
	location := e.meshDeclarations(active)
	// Only the rigid stock surface uses this ABI. The mask is uniform for
	// the draw, keeping implicit derivatives valid for ordinary samples.
	e.UniformMaps = e.UniformMaps && active.lattice && !vertex && len(e.slots) == 4
	if e.UniformMaps {
		e.write("#define KAIJU_DRAW_LATTICE_MASK")
		e.write("layout(push_constant) uniform ConstantMaps { uvec4 rgba; uint mask; } flatMaps;")
	}
	e.materialTexels = active.lattice && !vertex && !e.UniformMaps && len(e.slots) == 4
	if e.materialTexels {
		e.write(`#include "material_texels.glsl"`)
	}
	copies := e.attributes(active, location)
	if slices.ContainsFunc(e.Instructions, func(i Instruction) bool { return i.Op == "noise" }) {
		e.noiseHelpers()
	}
	if (e.Stage == Fragment && e.DiagnosticOutput != nil) || slices.ContainsFunc(e.Instructions, func(i Instruction) bool { return i.Op == "light" }) {
		if e.Motion {
			e.write("#include \"motion_light.glsl\"")
		}
		e.block(meshLight)
	}
	if slices.ContainsFunc(e.Instructions, func(i Instruction) bool { return (i.Op == "sample" || i.Op == "sample_level") && i.Type == Color }) {
		// Kaiju uploads source color textures as UNORM, matching pbr.frag.
		e.write("vec3 decodeColor(vec3 c) { return %s; }", e.decodeColor("c"))
	}
	if e.Motion {
		e.write("vec4 motionPoint(uint recordBase, uvec2 joints, vec4 eyeTime) {")
	} else {
		e.write("void main() {")
	}
	if vertex {
		switch {
		case e.Motion && e.Skinned:
			e.write("    mat4 world = skinMatrix(joints);")
		case e.Motion:
			e.write("    mat4 world = skinJoint(uvec2(recordBase, 1u), 0);")
		case e.Skinned:
			e.write("    mat4 world = skinMatrix();")
		default:
			e.write("    mat4 world = model;")
		}
		e.write("    vec3 meshPosition = Position;")
		e.write("    vec2 meshUV = UV0;")
		if e.vertexColor {
			e.write("    vec4 meshColor = Color;")
		}
		if active.normal {
			e.write("    worldNormal = normalize(transpose(inverse(mat3(world))) * Normal);")
		} else if slices.ContainsFunc(e.Instructions, func(i Instruction) bool { return i.Op == "normal" }) {
			e.write("    vec3 worldNormal = normalize(transpose(inverse(mat3(world))) * Normal);")
		}
		for _, c := range copies {
			e.write("    %s", c)
		}
	}
	if err := e.emitInstructions(e.meshExpression); err != nil {
		return err
	}
	if vertex {
		pos := e.output("position", "meshPosition")
		if e.Motion {
			e.write("    return world * vec4(%s, 1.0);", pos)
			e.write("}")
			e.write("#include \"motion_vertex.glsl\"")
			return nil
		}
		if active.object {
			e.write("    objPos = %s;", pos)
		}
		if e.objectNormal {
			e.write("    objNormal = Normal;")
		}
		if active.uv {
			e.write("    uv0 = %s;", e.output("uv", "meshUV"))
		}
		if e.DiagnosticOutput != nil && !e.DiagnosticOutput.Coverage {
			e.write("    probeUV = meshUV;")
		}
		e.write("    vec4 point = world * vec4(%s, 1.0);", pos)
		if active.lattice {
			e.write("    giVertexIncident = giVertexLookup();")
		}
		if active.world {
			e.write("    fragPos = point.xyz;")
		}
		if e.Shadow {
			e.block(meshShadowPosition)
		} else {
			e.write("    gl_Position = projection * view * point;")
		}
		if e.Picking {
			e.write("    fragPickID = pickID;")
		}
		if err := e.emitVaryings(""); err != nil {
			return err
		}
	} else if err := e.fragment(); err != nil {
		return err
	}
	e.write("}")
	return nil
}

func (e *rendererEmitter) meshExpression(ins Instruction, args []string) (string, error) {
	pos := "fragPos"
	if e.Stage == Vertex {
		pos = "(world * vec4(Position, 1.0)).xyz"
	}
	switch ins.Op {
	case "normal":
		return "normalize(worldNormal)", nil
	case "object_normal":
		if e.Stage == Vertex {
			return "normalize(Normal)", nil
		}
		return "normalize(objNormal)", nil
	case "view":
		if e.Motion {
			return "normalize(eyeTime.xyz - " + pos + ")", nil
		}
		return "normalize(cameraPosition.xyz - " + pos + ")", nil
	case "time":
		if e.Motion {
			return "eyeTime.w", nil
		}
		return "time", nil
	case "light":
		if e.Motion {
			return "incidentLight(" + pos + ", recordBase)", nil
		}
		return "incidentLight(" + pos + ")", nil
	case "scene_color":
		return callExpr("textureLod", "sceneColor", args[0], "0.0") + ".rgb", nil
	case "scene_depth":
		return callExpr("textureLod", "sceneDepth", args[0], "0.0") + ".r", nil
	case "sample", "sample_level":
		slot, ok := e.slots[[2]string{args[0], args[1]}]
		if !ok {
			return "", fmt.Errorf("missing combined sampler")
		}
		sampler := "textures[" + strconv.Itoa(slot) + "]"
		expr := callExpr("texture", sampler, args[2])
		if ins.Op == "sample_level" {
			expr = callExpr("textureLod", sampler, args[2], args[3])
		} else if e.UniformMaps {
			expr = fmt.Sprintf("((flatMaps.mask & %du) != 0u ? unpackUnorm4x8(flatMaps.rgba[%d]) : %s)", 1<<slot, slot, expr)
		}
		if e.materialTexels && ins.Op == "sample" {
			expr = fmt.Sprintf("(hasMaterialTexels(%du) ? readMaterialTexel(%du, %s) : %s)", slot, slot, args[2], expr)
		}
		if ins.Type == Color {
			expr = callExpr("decodeColor", expr+".rgb")
		}
		return expr, nil
	}
	return e.expression(ins, args)
}

func (e *rendererEmitter) fragment() error {
	if e.coverageOnly() {
		if _, ok := e.Outputs["opacity"]; ok {
			e.write("    if (%s < %s) discard;", e.output("opacity", "1.0"), strconv.FormatFloat(float64(e.AlphaCutoff), 'g', -1, 32))
		}
		if e.Picking {
			e.write("    outPickID = fragPickID;")
		}
		return nil
	}
	val, err := e.fragmentValue()
	if err != nil {
		return err
	}
	// The tangent frame and normal spread require quad derivatives. Compute
	// both before the first potentially nonuniform branch (alpha rejection).
	e.write("    vec3 N = normalize(%s);", e.output("normal", "worldNormal"))
	if e.DiagnosticOutput != nil && !e.DiagnosticOutput.Coverage {
		e.block(probeFrame)
	}
	if e.PBR {
		if e.ReceiverPlane {
			e.write("    vec3 face = cross(dFdx(fragPos), dFdy(fragPos));")
			e.write("    receiverPlane = face * inversesqrt(max(dot(face, face), 1e-30));")
		}
		e.write("    float variance = 0.0;")
		e.write("    if (reflectionSettings.y > 0.0) {")
		e.write("        vec3 dx = dFdx(N), dy = dFdy(N);")
		e.write("        variance = (dot(dx, dx) + dot(dy, dy)) / 12.0;")
		e.write("    }")
		if id, ok := e.Outputs["normal_map"]; ok {
			e.write("    N = materialNormal(%s.rgb, N, dFdx(fragPos), dFdy(fragPos), dFdx(uv0), dFdy(uv0), variance);", e.values[id])
		}
	}
	if e.Blend == "masked" {
		e.write("    if ((%s).a < %s) discard;", val, strconv.FormatFloat(float64(e.AlphaCutoff), 'g', -1, 32))
	}
	e.write("    vec4 materialValue = %s;", val)
	if e.PBR {
		e.write("    float roughness = clamp(%s, PBR_MIN_ROUGHNESS, 1.0);", e.output("roughness", "0.5"))
		e.write("    float metallic = clamp(%s, 0.0, 1.0);", e.output("metallic", "0.0"))
		e.write("    float occlusion = clamp(%s, 0.0, 1.0);", e.output("occlusion", "1.0"))
		e.write("    float transmission = clamp(%s, 0.0, 1.0);", e.output("transmission", "0.0"))
		e.write("    vec3 emission = %s;", e.output("emission", "vec3(0.0)"))
		e.block(meshLighting)
	} else if e.Blend != "additive" || e.DiagnosticOutput != nil {
		if e.TwoSided {
			e.write("    if (!gl_FrontFacing) N = -N;")
		}
		e.write("    processGBuffer(N);")
	}
	if e.DiagnosticOutput != nil {
		return e.emitDiagnostic()
	}
	if e.Blend == "transparent" {
		e.write("    processFinalColor(vec4(materialValue.rgb, clamp(materialValue.a, 0.0, 1.0)));")
	} else {
		e.write("    outColor = vec4(materialValue.rgb, 1.0);")
	}
	return nil
}
