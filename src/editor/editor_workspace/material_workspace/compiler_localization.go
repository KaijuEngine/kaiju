package material_workspace

import (
	"regexp"

	"kaijuengine.com/localization"
)

// Material diagnostics also appear in CLI output and automation. Translate
// known messages only in Studio and keep graph paths and shader stages intact.
var (
	compilerEditPrefix       = regexp.MustCompile(`^edit ([0-9]+) \(([\w.-]+)\): (.+)$`)
	compilerContext          = regexp.MustCompile(`^(?:(?:(?:nodes|parameters|functions|material|outputs)(?:/[\w.-]*)*(?: \((?:vertex|fragment|compute)\))?|vertex|fragment|compute|\[[^\]\n]*\] \([\w.-]+\)): )+`)
	compilerVersion          = regexp.MustCompile(`^unsupported version (-?\d+)$`)
	compilerDomain           = regexp.MustCompile(`^unknown domain ("(?:[^"\\]|\\.)*")$`)
	compilerInvalidUniform   = regexp.MustCompile(`^invalid uniform ("(?:[^"\\]|\\.)*")$`)
	compilerUnknownFunction  = regexp.MustCompile(`^unknown function ("(?:[^"\\]|\\.)*")$`)
	compilerRecursive        = regexp.MustCompile(`^recursive function ("(?:[^"\\]|\\.)*")$`)
	compilerResult           = regexp.MustCompile(`^result ("(?:[^"\\]|\\.)*") has type ("(?:[^"\\]|\\.)*"), expected ("(?:[^"\\]|\\.)*")$`)
	compilerMissingNode      = regexp.MustCompile(`^input (-?\d+) references missing node ("(?:[^"\\]|\\.)*")$`)
	compilerNoInputs         = regexp.MustCompile(`^([a-zA-Z0-9_.-]+) takes no inputs$`)
	compilerUnknownParameter = regexp.MustCompile(`^unknown parameter ("(?:[^"\\]|\\.)*")$`)
	compilerUnknownInput     = regexp.MustCompile(`^unknown input ("(?:[^"\\]|\\.)*")$`)
	compilerArguments        = regexp.MustCompile(`^([a-zA-Z0-9_.-]+) expects (-?\d+) arguments$`)
	compilerInputType        = regexp.MustCompile(`^input ([a-zA-Z0-9_.-]+) expects ([a-zA-Z0-9_.-]+), got ([a-zA-Z0-9_.-]+)$`)
	compilerGraphs           = regexp.MustCompile(`^([a-zA-Z0-9_.-]+) unavailable in ([a-zA-Z0-9_.-]+) graphs$`)
	compilerUnknownOp        = regexp.MustCompile(`^unknown operation ("(?:[^"\\]|\\.)*")$`)
	compilerNodeType         = regexp.MustCompile(`^node ("(?:[^"\\]|\\.)*") has type ("(?:[^"\\]|\\.)*"), expected ([a-zA-Z0-9_.-]+)$`)
	compilerUnsupported      = regexp.MustCompile(`^([a-zA-Z0-9_.-]+) does not support ([a-zA-Z0-9_.-]+)$`)
	compilerUnavailable      = regexp.MustCompile(`^([a-zA-Z0-9_.-]+) unavailable in this stage$`)
	compilerActive           = regexp.MustCompile(`^([\w./-]+): no active ([\w./-]+) value at this path$`)
	compilerMaterialVersion  = regexp.MustCompile(`^unsupported material version (-?\d+)$`)
	compilerComponents       = regexp.MustCompile(`^invalid ("(?:[^"\\]|\\.)*") literal: expected (-?\d+) components, got (-?\d+)$`)
	compilerInputs           = regexp.MustCompile(`^(\[[^\]\n]*\]): ([a-zA-Z0-9_.-]+) expects (-?\d+) inputs, received (-?\d+)$`)
	compilerInvalidReference = regexp.MustCompile(`^(\[[^\]\n]*\]): invalid reference (-?\d+)$`)
	compilerUnsupportedType  = regexp.MustCompile(`^(\[[^\]\n]*\]): unsupported type ("(?:[^"\\]|\\.)*")$`)
	compilerInvalidOutput    = regexp.MustCompile(`^invalid ([a-zA-Z0-9_.-]+) output (-?\d+)$`)
	compilerVarying          = regexp.MustCompile(`^missing varying ("(?:[^"\\]|\\.)*")$`)
	compilerBakeInput        = regexp.MustCompile(`^unexpected bake input ("(?:[^"\\]|\\.)*")$`)
	compilerInvalidBakeInput = regexp.MustCompile(`^invalid bake input ("(?:[^"\\]|\\.)*")$`)
	compilerBinding          = regexp.MustCompile(`^unknown binding ("(?:[^"\\]|\\.)*")$`)
	compilerUnknownVarying   = regexp.MustCompile(`^unknown varying ("(?:[^"\\]|\\.)*")$`)
	compilerBakeOutput       = regexp.MustCompile(`^invalid Bake Output ("(?:[^"\\]|\\.)*")$`)
	compilerTimeDependency   = regexp.MustCompile(`^([a-zA-Z0-9_.-]+) at (\[[^\]\n]*\]) uses time; connect a constant to bake_time or override ([a-zA-Z0-9_.-]+)$`)
	compilerLiveDependency   = regexp.MustCompile(`^([a-zA-Z0-9_.-]*) at (\[[^\]\n]*\]) depends on live ([a-zA-Z0-9_.-]*) ([a-zA-Z0-9_.-]*); connect a static value to ([a-zA-Z0-9_.-]*)$`)
	compilerStatic           = regexp.MustCompile(`^Bake Output requires static material channels: (.+)$`)
	compilerLibrary          = regexp.MustCompile(`^missing or mismatched library function ("(?:[^"\\]|\\.)*")$`)
	compilerStage            = regexp.MustCompile(`^([a-zA-Z0-9_.-]+) unavailable in ([a-zA-Z0-9_.-]+) stage \(allowed: (\[[^\]\n]*\])\)$`)
	compilerExpectedInputs   = regexp.MustCompile(`^([a-zA-Z0-9_.-]+) expects (-?\d+) inputs, got (-?\d+)$`)
	compilerPort             = regexp.MustCompile(`^([a-zA-Z0-9_. /-]+) input (-?\d+) \(([a-zA-Z0-9_. /-]+)\): got ([a-zA-Z0-9_. /-]+), expected one of (\[[^\]\n]*\])$`)
	compilerUniformSize      = regexp.MustCompile(`^uniform block size (-?\d+) does not match layout size (-?\d+)$`)
	compilerSamplerOrder     = regexp.MustCompile(`^invalid or unordered virtual sampler slot (-?\d+)$`)
	compilerResident         = regexp.MustCompile(`^sampler slot (-?\d+) must stay resident for vertex or runtime virtual texture reads$`)
	compilerDepth            = regexp.MustCompile(`^([a-zA-Z0-9_.-]+) materials cannot write depth$`)
	compilerBlend            = regexp.MustCompile(`^unsupported blend ("(?:[^"\\]|\\.)*")$`)
	compilerMeshDomain       = regexp.MustCompile(`^mesh renderer does not support domain ("(?:[^"\\]|\\.)*")$`)
	compilerInstance         = regexp.MustCompile(`^invalid instance input ([a-zA-Z0-9_.-]+) or default$`)
	compilerOutputReference  = regexp.MustCompile(`^invalid output reference (-?\d+)$`)
	compilerSamplerReference = regexp.MustCompile(`^(\[[^\]\n]*\]): invalid sampler references$`)
	compilerPair             = regexp.MustCompile(`^(\[[^\]\n]*\]): invalid texture/sampler pair ("(?:[^"\\]|\\.)*")$`)
	compilerResponseInput    = regexp.MustCompile(`^invalid ([a-zA-Z0-9_.-]+) input for ([a-zA-Z0-9_.-]+)$`)
	compilerResponse         = regexp.MustCompile(`^invalid or duplicate response ("(?:[^"\\]|\\.)*")$`)
	compilerResponseDefault  = regexp.MustCompile(`^invalid default for response ([a-zA-Z0-9_.-]+)$`)
	compilerResponseRange    = regexp.MustCompile(`^invalid response type or input range for ("(?:[^"\\]|\\.)*")$`)
	compilerResponseKeys     = regexp.MustCompile(`^([a-zA-Z0-9_.-]+): expected a unique numeric, color or boolean parameter and at least two keys for ("(?:[^"\\]|\\.)*")$`)
	compilerKey              = regexp.MustCompile(`^([a-zA-Z0-9_.-]+): ([a-zA-Z0-9_.-]+) key (-?\d+) needs an increasing position in \[0,1\], a valid mode \(step for discrete types\) and (-?\d+) values$`)
	compilerKeyValue         = regexp.MustCompile(`^([a-zA-Z0-9_.-]+): invalid ([a-zA-Z0-9_.-]+) key (-?\d+) value$`)
	compilerRvt              = regexp.MustCompile(`^RVT Output: invalid ([a-zA-Z0-9_.-]+)$`)
	compilerRvtReference     = regexp.MustCompile(`^RVT Output: invalid reference (-?\d+)$`)
	compilerRvtType          = regexp.MustCompile(`^RVT Output: unsupported type ([a-zA-Z0-9_.-]+)$`)
	compilerRvtEvaluate      = regexp.MustCompile(`^RVT Output cannot evaluate ("(?:[^"\\]|\\.)*") on a projected surface$`)
	compilerRvtOp            = regexp.MustCompile(`^RVT Output: invalid ([a-zA-Z0-9_.-]+) instruction$`)
	compilerInvalidBlend     = regexp.MustCompile(`^invalid blend ("(?:[^"\\]|\\.)*")$`)
	compilerExistsParam      = regexp.MustCompile(`^parameter ("(?:[^"\\]|\\.)*") already exists$`)
	compilerExistsFunction   = regexp.MustCompile(`^function ("(?:[^"\\]|\\.)*") already exists$`)
	compilerExistsNode       = regexp.MustCompile(`^node ("(?:[^"\\]|\\.)*") already exists$`)
	compilerUnknownNode      = regexp.MustCompile(`^unknown node ("(?:[^"\\]|\\.)*")$`)
	compilerInvalidNode      = regexp.MustCompile(`^invalid node ("(?:[^"\\]|\\.)*")$`)
	compilerPin              = regexp.MustCompile(`^unknown pin ([a-zA-Z0-9_.-]+)$`)
	compilerDuplicateNode    = regexp.MustCompile(`^unknown or duplicate node ("(?:[^"\\]|\\.)*")$`)
	compilerGroup            = regexp.MustCompile(`^unknown or ambiguous group ("(?:[^"\\]|\\.)*")$`)
	compilerUnknownEdit      = regexp.MustCompile(`^unknown material edit ("(?:[^"\\]|\\.)*")$`)
)

func (w *Workspace) compilerDiagnostic(text string) string {
	m := w.messages()
	if m.Locale() == "" {
		return text
	}
	if edit := compilerEditPrefix.FindStringSubmatch(text); edit != nil {
		reason := localizedCompilerMessage(m, edit[3])
		if reason == edit[3] {
			return text
		}
		return m.FormatLabel("editor.compiler.edit", "edit {index} ({op}): {error}", localization.Args{"index": edit[1], "op": edit[2], "error": reason})
	}
	return localizedCompilerMessage(m, text)
}

func localizedCompilerMessage(m *localization.Messages, text string) string {
	if f := compilerActive.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.active", "{path}: no active {stage} value at this path", localization.Args{"path": f[1], "stage": f[2]})
	}
	if f := compilerStatic.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.static", "Bake Output requires static material channels: {reason}", localization.Args{"reason": compilerMessageWithPath(m, f[1])})
	}
	return compilerMessageWithPath(m, text)
}

func compilerMessageWithPath(m *localization.Messages, text string) string {
	prefix := compilerContext.FindString(text)
	return prefix + compilerMessage(m, text[len(prefix):])
}

func compilerMessage(m *localization.Messages, text string) string {
	switch text {
	case "a project material asset is required":
		return m.Label("editor.compiler.edit.asset", text)
	case "a wire and bend position are required":
		return m.Label("editor.compiler.edit.bend", text)
	case "bake.output needs the main graph":
		return m.Label("editor.compiler.edit.bake", text)
	case "camera effects require an opaque display output without mesh settings, paint, responses or quality variants":
		return m.Label("editor.compiler.edit.camera", text)
	case "cutoff must be between 0 and 1":
		return m.Label("editor.compiler.edit.cutoff", text)
	case "expected a numeric value":
		return m.Label("editor.compiler.edit.numeric", text)
	case "expected a source node":
		return m.Label("editor.compiler.edit.source", text)
	case "expected an existing node id and position":
		return m.Label("editor.compiler.edit.nodeId", text)
	case "expected curve or gradient":
		return m.Label("editor.compiler.edit.curve", text)
	case "expected node with an explicit id":
		return m.Label("editor.compiler.edit.node", text)
	case "group needs a unique, nonempty label":
		return m.Label("editor.compiler.edit.group", text)
	case "missing function":
		return m.Label("editor.compiler.edit.function", text)
	case "missing layer properties":
		return m.Label("editor.compiler.edit.layer", text)
	case "missing lighting":
		return m.Label("editor.compiler.edit.lighting", text)
	case "missing mask":
		return m.Label("editor.compiler.edit.mask", text)
	case "missing parameter":
		return m.Label("editor.compiler.edit.parameter", text)
	case "missing response":
		return m.Label("editor.compiler.edit.response", text)
	case "missing settings":
		return m.Label("editor.compiler.edit.settings", text)
	case "parameter index out of range":
		return m.Label("editor.compiler.edit.index", text)
	case "rvt.output needs the main graph":
		return m.Label("editor.compiler.edit.rvt", text)
	case "rvt.sample needs an explicit id in the main graph":
		return m.Label("editor.compiler.edit.rvtSample", text)
	case "select at least one node":
		return m.Label("editor.compiler.edit.select", text)
	case "terrain.sample needs an explicit id in the main graph":
		return m.Label("editor.compiler.edit.terrain", text)
	case "texture parameters take an asset":
		return m.Label("editor.compiler.edit.texture", text)
	case "the output card cannot be moved":
		return m.Label("editor.compiler.edit.output", text)

	case "expected a Camera Effect graph":
		return m.Label("editor.compiler.camera", text)
	case "camera effect exceeds 1024 instructions":
		return m.Label("editor.compiler.limit", text)
	case "camera controls require a numeric default":
		return m.Label("editor.compiler.default", text)
	case "invalid or duplicate parameter ID":
		return m.Label("editor.compiler.parameter", text)
	case "camera effects use numeric controls and camera inputs":
		return m.Label("editor.compiler.controls", text)
	case "resource requires an asset, not numeric values":
		return m.Label("editor.compiler.resource", text)
	case "invalid parameter range":
		return m.Label("editor.compiler.range", text)
	case "invalid or duplicate function ID":
		return m.Label("editor.compiler.function", text)
	case "invalid or duplicate input":
		return m.Label("editor.compiler.input", text)
	case "invalid or duplicate node ID":
		return m.Label("editor.compiler.node", text)
	case "dependency cycle":
		return m.Label("editor.compiler.cycle", text)
	case "only const accepts a literal":
		return m.Label("editor.compiler.literal", text)
	case "unexpected reference":
		return m.Label("editor.compiler.reference", text)
	case "interpolate requires a vertex stage":
		return m.Label("editor.compiler.vertex", text)
	case "interpolate requires one scalar or vector":
		return m.Label("editor.compiler.scalar", text)
	case "camera effect requires display color":
		return m.Label("editor.compiler.display", text)
	case "compute requires value":
		return m.Label("editor.compiler.compute", text)
	case "expected surface or color":
		return m.Label("editor.compiler.surface", text)
	case "unexpected output":
		return m.Label("editor.compiler.output", text)
	case "connect a constant snapshot time in [0,86400] seconds":
		return m.Label("editor.compiler.time", text)
	case "material exceeds expansion budget":
		return m.Label("editor.compiler.expansion", text)
	case "select a scalar, vector or surface result":
		return m.Label("editor.compiler.select", text)
	case "trailing material data":
		return m.Label("editor.compiler.trailing", text)
	case "expected finite f32 value":
		return m.Label("editor.compiler.float", text)
	case "expected signed 32-bit integer":
		return m.Label("editor.compiler.int", text)
	case "expected boolean 0 or 1":
		return m.Label("editor.compiler.bool", text)
	case "use the camera effect backend for camera graphs":
		return m.Label("editor.compiler.backend", text)
	case "invalid shader stage":
		return m.Label("editor.compiler.shader", text)
	case "missing fragment output":
		return m.Label("editor.compiler.fragment", text)
	case "missing compute output":
		return m.Label("editor.compiler.computeOutput", text)
	case "expected a fully frozen compute bake with valid frame dimensions":
		return m.Label("editor.compiler.frozen", text)
	case "unsupported operation":
		return m.Label("editor.compiler.operation", text)
	case "RVT Sample requires bound table and atlas samplers":
		return m.Label("editor.compiler.rvtBound", text)
	case "Bake Output needs a fragment graph with at least one channel":
		return m.Label("editor.compiler.channels", text)
	case "Bake Output cannot depend on the camera":
		return m.Label("editor.compiler.cameraDependency", text)
	case "GI requires a surface or unlit graph":
		return m.Label("editor.compiler.gi", text)
	case "custom surface needs explicit bake_albedo and bake_opacity":
		return m.Label("editor.compiler.customSurface", text)
	case "invalid reflected uniform field":
		return m.Label("editor.compiler.reflected", text)
	case "unknown uniform":
		return m.Label("editor.compiler.uniform", text)
	case "editor picking and depth-only variants are mutually exclusive":
		return m.Label("editor.compiler.exclusive", text)
	case "motion requires an opaque or masked surface":
		return m.Label("editor.compiler.motion", text)
	case "alpha cutoff must be between zero and one":
		return m.Label("editor.compiler.alpha", text)
	case "mesh shaders require vertex and fragment modules":
		return m.Label("editor.compiler.mesh", text)
	case "motion requires a valid vertex position":
		return m.Label("editor.compiler.position", text)
	case "diagnostics require a surface pass":
		return m.Label("editor.compiler.diagnostic", text)
	case "receiver plane shadows require opaque PBR":
		return m.Label("editor.compiler.plane", text)
	case "PBR requires a surface material with a color output":
		return m.Label("editor.compiler.pbr", text)
	case "thin-sheet transmission requires masked blending":
		return m.Label("editor.compiler.thin", text)
	case "missing combined sampler":
		return m.Label("editor.compiler.sampler", text)
	case "expected color and opacity":
		return m.Label("editor.compiler.opacity", text)
	case "RVT Sample needs vt0Table with nearest and vt1Atlas with linear filtering":
		return m.Label("editor.compiler.filters", text)
	case "RVT Sample requires an exclusive table and atlas sampler pair":
		return m.Label("editor.compiler.atlas", text)
	case "web mesh record does not match graph":
		return m.Label("editor.compiler.webGraph", text)
	case "web mesh exceeds 16 interstage locations":
		return m.Label("editor.compiler.webLimit", text)
	case "scene reads require a transparent WebGPU surface":
		return m.Label("editor.compiler.scene", text)
	case "RVT Output requires a fragment graph with 1–512 instructions":
		return m.Label("editor.compiler.rvtLimit", text)
	case "RVT Output: invalid texture reference":
		return m.Label("editor.compiler.rvtTexture", text)
	case "RVT Output: invalid constant":
		return m.Label("editor.compiler.rvtConstant", text)
	case "RVT Output: invalid parameter":
		return m.Label("editor.compiler.rvtParameter", text)
	case "RVT Output: invalid texture slot":
		return m.Label("editor.compiler.rvtSlot", text)
	case "interpolate is only valid in fragment evaluation":
		return m.Label("editor.compiler.interpolate", text)
	}
	if f := compilerVersion.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.version", "unsupported version {version}", localization.Args{"version": f[1]})
	}
	if f := compilerDomain.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.domain", "unknown domain {domain}", localization.Args{"domain": f[1]})
	}
	if f := compilerInvalidUniform.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.invalidUniform", "invalid uniform {uniform}", localization.Args{"uniform": f[1]})
	}
	if f := compilerUnknownFunction.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.unknownFunction", "unknown function {name}", localization.Args{"name": f[1]})
	}
	if f := compilerRecursive.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.recursive", "recursive function {name}", localization.Args{"name": f[1]})
	}
	if f := compilerResult.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.result", "result {name} has type {actual}, expected {expected}", localization.Args{"name": f[1], "actual": f[2], "expected": f[3]})
	}
	if f := compilerMissingNode.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.missingNode", "input {index} references missing node {node}", localization.Args{"index": f[1], "node": f[2]})
	}
	if f := compilerNoInputs.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.noInputs", "{op} takes no inputs", localization.Args{"op": f[1]})
	}
	if f := compilerUnknownParameter.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.unknownParameter", "unknown parameter {name}", localization.Args{"name": f[1]})
	}
	if f := compilerUnknownInput.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.unknownInput", "unknown input {name}", localization.Args{"name": f[1]})
	}
	if f := compilerArguments.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.arguments", "{name} expects {count} arguments", localization.Args{"name": f[1], "count": f[2]})
	}
	if f := compilerInputType.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.inputType", "input {name} expects {expected}, got {actual}", localization.Args{"name": f[1], "expected": f[2], "actual": f[3]})
	}
	if f := compilerGraphs.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.graphs", "{op} unavailable in {domain} graphs", localization.Args{"op": f[1], "domain": f[2]})
	}
	if f := compilerUnknownOp.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.unknownOp", "unknown operation {name}", localization.Args{"name": f[1]})
	}
	if f := compilerNodeType.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.nodeType", "node {node} has type {actual}, expected {expected}", localization.Args{"node": f[1], "actual": f[2], "expected": f[3]})
	}
	if f := compilerUnsupported.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.unsupported", "{target} does not support {feature}", localization.Args{"target": f[1], "feature": f[2]})
	}
	if f := compilerUnavailable.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.unavailable", "{op} unavailable in this stage", localization.Args{"op": f[1]})
	}
	if f := compilerMaterialVersion.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.materialVersion", "unsupported material version {version}", localization.Args{"version": f[1]})
	}
	if f := compilerComponents.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.components", "invalid {type} literal: expected {expected} components, got {actual}", localization.Args{"type": f[1], "expected": f[2], "actual": f[3]})
	}
	if f := compilerInputs.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.inputs", "{path}: {op} expects {expected} inputs, received {actual}", localization.Args{"path": f[1], "op": f[2], "expected": f[3], "actual": f[4]})
	}
	if f := compilerInvalidReference.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.invalidReference", "{path}: invalid reference {index}", localization.Args{"path": f[1], "index": f[2]})
	}
	if f := compilerUnsupportedType.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.unsupportedType", "{path}: unsupported type {type}", localization.Args{"path": f[1], "type": f[2]})
	}
	if f := compilerInvalidOutput.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.invalidOutput", "invalid {name} output {index}", localization.Args{"name": f[1], "index": f[2]})
	}
	if f := compilerVarying.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.varying", "missing varying {name}", localization.Args{"name": f[1]})
	}
	if f := compilerBakeInput.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.bakeInput", "unexpected bake input {name}", localization.Args{"name": f[1]})
	}
	if f := compilerInvalidBakeInput.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.invalidBakeInput", "invalid bake input {name}", localization.Args{"name": f[1]})
	}
	if f := compilerBinding.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.binding", "unknown binding {name}", localization.Args{"name": f[1]})
	}
	if f := compilerUnknownVarying.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.unknownVarying", "unknown varying {name}", localization.Args{"name": f[1]})
	}
	if f := compilerBakeOutput.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.bakeOutput", "invalid Bake Output {name}", localization.Args{"name": f[1]})
	}
	if f := compilerTimeDependency.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.timeDependency", "{output} at {path} uses time; connect a constant to bake_time or override {target}", localization.Args{"output": f[1], "path": f[2], "target": f[3]})
	}
	if f := compilerLiveDependency.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.liveDependency", "{output} at {path} depends on live {op} {name}; connect a static value to {target}", localization.Args{"output": f[1], "path": f[2], "op": f[3], "name": f[4], "target": f[5]})
	}
	if f := compilerLibrary.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.library", "missing or mismatched library function {name}", localization.Args{"name": f[1]})
	}
	if f := compilerStage.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.stage", "{op} unavailable in {stage} stage (allowed: {allowed})", localization.Args{"op": f[1], "stage": f[2], "allowed": f[3]})
	}
	if f := compilerExpectedInputs.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.expectedInputs", "{op} expects {expected} inputs, got {actual}", localization.Args{"op": f[1], "expected": f[2], "actual": f[3]})
	}
	if f := compilerPort.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.port", "{op} input {index} ({name}): got {actual}, expected one of {expected}", localization.Args{"op": f[1], "index": f[2], "name": f[3], "actual": f[4], "expected": f[5]})
	}
	if f := compilerUniformSize.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.uniformSize", "uniform block size {actual} does not match layout size {expected}", localization.Args{"actual": f[1], "expected": f[2]})
	}
	if f := compilerSamplerOrder.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.samplerOrder", "invalid or unordered virtual sampler slot {slot}", localization.Args{"slot": f[1]})
	}
	if f := compilerResident.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.resident", "sampler slot {slot} must stay resident for vertex or runtime virtual texture reads", localization.Args{"slot": f[1]})
	}
	if f := compilerDepth.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.depth", "{blend} materials cannot write depth", localization.Args{"blend": f[1]})
	}
	if f := compilerBlend.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.blend", "unsupported blend {mode}", localization.Args{"mode": f[1]})
	}
	if f := compilerMeshDomain.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.meshDomain", "mesh renderer does not support domain {domain}", localization.Args{"domain": f[1]})
	}
	if f := compilerInstance.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.instance", "invalid instance input {type} or default", localization.Args{"type": f[1]})
	}
	if f := compilerOutputReference.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.outputReference", "invalid output reference {index}", localization.Args{"index": f[1]})
	}
	if f := compilerSamplerReference.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.samplerReference", "{path}: invalid sampler references", localization.Args{"path": f[1]})
	}
	if f := compilerPair.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.pair", "{path}: invalid texture/sampler pair {texture}", localization.Args{"path": f[1], "texture": f[2]})
	}
	if f := compilerResponseInput.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.responseInput", "invalid {type} input for {id}", localization.Args{"type": f[1], "id": f[2]})
	}
	if f := compilerResponse.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.response", "invalid or duplicate response {id}", localization.Args{"id": f[1]})
	}
	if f := compilerResponseDefault.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.responseDefault", "invalid default for response {id}", localization.Args{"id": f[1]})
	}
	if f := compilerResponseRange.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.responseRange", "invalid response type or input range for {id}", localization.Args{"id": f[1]})
	}
	if f := compilerResponseKeys.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.responseKeys", "{id}: expected a unique numeric, color or boolean parameter and at least two keys for {parameter}", localization.Args{"id": f[1], "parameter": f[2]})
	}
	if f := compilerKey.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.key", "{id}: {parameter} key {index} needs an increasing position in [0,1], a valid mode (step for discrete types) and {count} values", localization.Args{"id": f[1], "parameter": f[2], "index": f[3], "count": f[4]})
	}
	if f := compilerKeyValue.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.keyValue", "{id}: invalid {parameter} key {index} value", localization.Args{"id": f[1], "parameter": f[2], "index": f[3]})
	}
	if f := compilerRvt.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.rvt", "RVT Output: invalid {name}", localization.Args{"name": f[1]})
	}
	if f := compilerRvtReference.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.rvtReference", "RVT Output: invalid reference {index}", localization.Args{"index": f[1]})
	}
	if f := compilerRvtType.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.rvtType", "RVT Output: unsupported type {type}", localization.Args{"type": f[1]})
	}
	if f := compilerRvtEvaluate.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.rvtEvaluate", "RVT Output cannot evaluate {op} on a projected surface", localization.Args{"op": f[1]})
	}
	if f := compilerRvtOp.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.rvtOp", "RVT Output: invalid {op} instruction", localization.Args{"op": f[1]})
	}
	if f := compilerInvalidBlend.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.invalidBlend", "invalid blend {name}", localization.Args{"name": f[1]})
	}
	if f := compilerExistsParam.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.existsParam", "parameter {name} already exists", localization.Args{"name": f[1]})
	}
	if f := compilerExistsFunction.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.existsFunction", "function {name} already exists", localization.Args{"name": f[1]})
	}
	if f := compilerExistsNode.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.existsNode", "node {name} already exists", localization.Args{"name": f[1]})
	}
	if f := compilerUnknownNode.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.unknownNode", "unknown node {name}", localization.Args{"name": f[1]})
	}
	if f := compilerInvalidNode.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.invalidNode", "invalid node {name}", localization.Args{"name": f[1]})
	}
	if f := compilerPin.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.pin", "unknown pin {name}", localization.Args{"name": f[1]})
	}
	if f := compilerDuplicateNode.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.duplicateNode", "unknown or duplicate node {name}", localization.Args{"name": f[1]})
	}
	if f := compilerGroup.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.group", "unknown or ambiguous group {name}", localization.Args{"name": f[1]})
	}
	if f := compilerUnknownEdit.FindStringSubmatch(text); f != nil {
		return m.FormatLabel("editor.compiler.unknownEdit", "unknown material edit {name}", localization.Args{"name": f[1]})
	}
	return text
}
