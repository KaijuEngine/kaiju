package automation

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/rendering/lighting"
)

// Lua types refer to the names in Classes or LuaLS built-in types.
type luaField = session.Field

func field(name, typ string) luaField { return luaField{Name: name, Type: typ} }
func opt(name, typ string) luaField   { return luaField{Name: name, Type: typ, Optional: true} }

type luaFunction struct {
	Name       string         `json:"name"`
	Parameters []luaField     `json:"parameters,omitempty"`
	Returns    string         `json:"returns"`
	Usage      string         `json:"usage"`
	Operation  string         `json:"operation,omitempty"`
	Effect     session.Effect `json:"effect,omitempty"`
	EditorOnly bool           `json:"editorOnly,omitempty"`
}

type extensionSchema struct {
	APIVersion int                   `json:"apiVersion"`
	Classes    map[string][]luaField `json:"classes"`
	Functions  []luaFunction         `json:"functions"`
}

// ExtensionAPI builds fresh reference files without a project or live editor.
// Derive availability and effects from the same catalogs used by tool dispatch.
func ExtensionAPI() (map[string][]byte, error) {
	api := extensionSchema{APIVersion: 1, Classes: extensionClasses()}
	headless := map[string]bool{}
	for _, op := range Session("headless", nil, Permissions{}).ExtensionOperations() {
		headless[op.Name] = true
	}
	for _, op := range Session("editor", nil, Permissions{}).ExtensionOperations() {
		for _, f := range extensionSignatures(op) {
			f.Operation, f.Effect, f.EditorOnly = op.Name, op.Effect, !headless[op.Name]
			api.Functions = append(api.Functions, f)
		}
	}
	// Prelude helpers have no corresponding dispatchable catalog operation.
	api.Functions = append(api.Functions,
		luaFunction{Name: "kaiju.editor.tool", Parameters: []luaField{field("definition", "KaijuTool")}, Returns: "any", Usage: "Define exactly one tool at the top level. Return its result from the script."},
		luaFunction{Name: "kaiju.stage.current", Returns: "KaijuStage", Usage: "Access the current stage inside execute."},
		luaFunction{Name: "kaiju.supports", Parameters: []luaField{field("capability", "string")}, Returns: "boolean", Usage: "Check a session capability before using editor-only calls."},
		luaFunction{Name: "kaiju.help.search", Parameters: []luaField{opt("query", "string")}, Returns: "table[]", Usage: "Search session operations, including ones unavailable to registered tools."},
		luaFunction{Name: "kaiju.help.describe", Parameters: []luaField{opt("query", "string")}, Returns: "table[]", Usage: "Look up operation usage."},
		luaFunction{Name: "kaiju.describe", Parameters: []luaField{field("name", "string")}, Returns: "table", Usage: "Get the exact operation schema, including options and return types."},
		luaFunction{Name: "kaiju.history.transaction", Parameters: []luaField{field("label", "string"), field("callback", "function")}, Returns: "any", Usage: "Abort the script's stage edits if the callback fails."},
		luaFunction{Name: "vec3", Parameters: []luaField{opt("x", "number"), opt("y", "number"), opt("z", "number")}, Returns: "KaijuVec3", Usage: "Create a vector with x, y and z fields. Missing values default to zero."},
	)
	slices.SortFunc(api.Functions, func(a, b luaFunction) int { return cmp.Compare(a.Name, b.Name) })
	data, err := json.MarshalIndent(api, "", "  ")
	if err != nil {
		return nil, err
	}
	lua, md := api.references()
	return map[string][]byte{"kaiju-api.json": append(data, '\n'), "kaiju.d.lua": lua, "kaiju-api.md": md}, nil
}

// entityOptions is shared by stage.create help and the generated Lua API.
func entityOptions() []luaField {
	transform := []luaField{opt("position", "KaijuVec3"), opt("rotation", "KaijuVec3"), opt("scale", "KaijuVec3")}
	return append(transform, opt("worldPosition", "KaijuVec3"), opt("worldRotation", "KaijuVec3"), opt("worldScale", "KaijuVec3"),
		opt("name", "string"), opt("locked", "boolean"), opt("parent", "string|KaijuEntity"), opt("material", "string|table"), opt("mesh", "string|table"),
		opt("components", "table"), opt("fields", "table"), opt("shader", "table"), opt("textures", "table"))
}

func extensionClasses() map[string][]luaField {
	lightingPatch := []luaField{
		opt("preset", "'off'|'performance'|'balanced'|'ultra'|'2d'"),
		opt("maxAnisotropy", "0|1|2|4|8|16"), opt("giTargetFPS", "integer"),
		opt("streamingPoolMiB", "integer"), opt("streamingUploadsPerFrame", "integer"),
		opt("streamingCompression", "boolean"), opt("streamingCompressedPoolMiB", "integer"),
		opt("shadows", "table"), opt("skylight", "table"), opt("atmosphere", "table"),
		opt("reflections", "table"), opt("post", "KaijuPost"), opt("rayTracing", "KaijuRayTracing"),
		opt("bakedGI", "KaijuBakedGI"),
	}
	renderOptions := []luaField{opt("width", "integer"), opt("height", "integer"), opt("camera", "string"), opt("eye", "number[]"), opt("lookAt", "number[]"), opt("time", "number"), opt("frames", "integer"), opt("settle", "integer"), opt("budgets", "table<string, number>")}
	transform := []luaField{opt("position", "KaijuVec3"), opt("rotation", "KaijuVec3"), opt("scale", "KaijuVec3")}
	options := entityOptions()
	classes := map[string][]luaField{
		"KaijuMotionCanvas": {
			opt("version", "integer"), opt("fps", "number|KaijuMotionBinding"), opt("name", "string"),
			field("width", "integer|KaijuMotionBinding"), field("height", "integer|KaijuMotionBinding"), opt("background", "string|KaijuMotionGradient|KaijuMotionBinding"), opt("shapes", "KaijuMotionShape[]"),
			opt("duration", "number|KaijuMotionBinding"), opt("loop", "boolean"), opt("pingPong", "boolean"), opt("tracks", "KaijuMotionTrack[]"),
			opt("parameters", "table<string, number|KaijuMotionParameter>"), opt("script", "string"), opt("seed", "integer|KaijuMotionBinding"),
			opt("moments", "KaijuMotionMoment[]"), opt("events", "KaijuMotionEvent[]"),
		},
		"KaijuMotionParameter": {field("type", "'number'|'text'|'color'"), field("default", "number|string"), opt("min", "number"), opt("max", "number")},
		"KaijuMotionBinding":   {field("param", "string")},
		"KaijuMotionBounds":    {opt("id", "string"), opt("point", "number[]"), opt("time", "number")},
		"KaijuMotionPreview":   motionViewFields(opt("propose", "boolean")),
		"KaijuMotionWorkspace": motionViewFields(field("editorRevision", "string"), opt("history", "'undo'|'redo'"), opt("review", "'changes'|'canvas'|'before'|'after'|'accept'|'discard'"),
			opt("detail", "string"), opt("detailIndex", "integer"), opt("inputPage", "integer"), opt("output", "'open'|'cancel'|'close'"),
			opt("keyAt", "KaijuMotionKeyAt"), opt("unlinkKey", "KaijuMotionUnlinkKey"), opt("animate", "'move'|'fade'|'scale'|'rotate'|'slideIn'|'slideOut'|'pop'"),
			opt("ungroup", "boolean"), opt("reparent", "KaijuMotionReparent"), opt("tutorial", "'start'|'next'|'back'|'close'"), opt("lesson", "'move'|'type'|'sync'|'reuse'|'review'")),
		"KaijuMotionKeyAt":        {opt("id", "string"), opt("property", "string"), opt("track", "string"), opt("value", "number|string|table")},
		"KaijuMotionUnlinkKey":    {field("track", "string"), field("key", "integer")},
		"KaijuMotionReparent":     {field("id", "string"), field("parent", "string")},
		"KaijuMotionTutorial":     {field("active", "boolean"), field("lessons", "string[]"), opt("lesson", "string"), opt("step", "integer"), opt("total", "integer"), opt("focus", "string"), opt("instruction", "string")},
		"KaijuMotionChange":       {field("kind", "string"), field("id", "string"), field("field", "string"), opt("before", "any"), opt("after", "any")},
		"KaijuMotionProfileFrame": {field("time", "number"), opt("error", "string"), opt("cpuMs", "number"), opt("triangles", "integer"), opt("batches", "integer")},
		"KaijuMotionMoment":       {field("id", "string"), opt("name", "string"), field("time", "number|KaijuMotionBinding")},
		"KaijuMotionEvent":        {field("id", "string"), opt("name", "string"), opt("time", "number|KaijuMotionBinding"), opt("at", "string"), opt("offset", "number|KaijuMotionBinding")},
		"KaijuMotionPatch":        {field("revision", "string"), field("edits", "KaijuMotionEdit[]")},
		"KaijuMotionEdit":         {field("op", "string"), opt("id", "string"), opt("values", "table"), opt("unset", "string[]"), opt("parent", "string"), opt("before", "string")},
		"KaijuMotionHistory":      {field("revision", "string")},
		"KaijuMotionFreeze":       {field("revision", "string"), opt("time", "number")},
		"KaijuMotionTrack": {
			opt("id", "string"), opt("name", "string"), opt("startAt", "string"), opt("endAt", "string"), opt("offset", "number|KaijuMotionBinding"), opt("spread", "number|KaijuMotionBinding"),
			field("target", "string"), field("property", "'x'|'y'|'position'|'scaleX'|'scaleY'|'scale'|'pivot'|'rotation'|'opacity'|'fill'|'stroke'|'strokeWidth'|'width'|'height'|'radius'|'blur'|'tracking'|'size'|'trimStart'|'trimEnd'|'follow'|'number'"),
			opt("start", "number|KaijuMotionBinding"), opt("duration", "number|KaijuMotionBinding"), opt("ease", "string"), opt("keyframes", "KaijuMotionKey[]"),
			opt("from", "number|string|KaijuMotionBinding|table"), opt("to", "number|string|KaijuMotionBinding|table"), opt("unit", "'word'|'glyph'"), opt("stagger", "number|KaijuMotionBinding"), opt("reverse", "boolean"),
			opt("path", "table[]"), opt("orient", "boolean"),
		},
		"KaijuMotionKey":        {field("time", "number|KaijuMotionBinding"), field("value", "number|string|KaijuMotionBinding|table"), opt("ease", "string")},
		"KaijuMotionParameters": {field("parameters", "table<string, number|string>")},
		"KaijuMotionSeek":       {field("time", "number")},
		"KaijuMotionFrame":      {opt("time", "number"), opt("glyphs", "boolean")},
		"KaijuMotionProbe":      {field("name", "string")},
		"KaijuMotionOpen":       {opt("name", "string"), opt("id", "string"), opt("path", "string")},
		"KaijuMotionSave":       {opt("name", "string"), opt("path", "string"), opt("revision", "string")},
		"KaijuMotionValidate":   {opt("times", "number[]"), opt("width", "integer"), opt("height", "integer")},
		"KaijuMotionList":       {opt("offset", "integer"), opt("limit", "integer")},
		"KaijuMotionJob":        {field("jobId", "string")},
		"KaijuMotionExport":     {field("name", "string"), opt("async", "boolean"), opt("width", "integer"), opt("height", "integer"), opt("time", "number"), opt("fps", "integer"), opt("frames", "integer")},
		"KaijuMotionPlay":       {opt("speed", "number"), opt("loop", "boolean"), opt("pingPong", "boolean")},
		"KaijuMotionGradient":   {opt("linear", "(string|KaijuMotionBinding)[]"), opt("radial", "(string|KaijuMotionBinding)[]")},
		"KaijuMotionShadow":     {field("color", "string|KaijuMotionBinding"), field("blur", "number|KaijuMotionBinding"), opt("x", "number|KaijuMotionBinding"), opt("y", "number|KaijuMotionBinding")},
		"KaijuMotionGlyph":      {field("index", "integer|KaijuMotionBinding"), opt("offset", "(number|KaijuMotionBinding)[]"), opt("rotation", "number|KaijuMotionBinding"), opt("scale", "(number|KaijuMotionBinding)[]"), opt("opacity", "number|KaijuMotionBinding")},
		"KaijuMotionText":       {field("text", "string"), field("size", "number"), opt("font", "string"), opt("bold", "boolean"), opt("align", "'left'|'center'|'right'"), opt("tracking", "number"), opt("glyphs", "KaijuMotionGlyph[]")},
		"KaijuMotionSample":     {field("commands", "table[]"), field("t", "number")},
		"KaijuMotionShape": {
			field("type", "'rect'|'ellipse'|'circle'|'arc'|'line'|'path'|'image'|'text'|'group'|'instance'"), opt("id", "string"), opt("name", "string"),
			opt("asset", "string"), opt("overrides", "table"),
			opt("x", "number|KaijuMotionBinding"), opt("y", "number|KaijuMotionBinding"), opt("width", "number|KaijuMotionBinding"), opt("height", "number|KaijuMotionBinding"), opt("radius", "number|KaijuMotionBinding"),
			opt("x2", "number|KaijuMotionBinding"), opt("y2", "number|KaijuMotionBinding"), opt("rx", "number|KaijuMotionBinding"), opt("ry", "number|KaijuMotionBinding"), opt("start", "number|KaijuMotionBinding"), opt("sweep", "number|KaijuMotionBinding"),
			opt("commands", "table[]"), opt("trim", "(number|KaijuMotionBinding)[]"), opt("roundCaps", "boolean"), opt("roundJoins", "boolean"),
			opt("fill", "string|KaijuMotionGradient|KaijuMotionBinding"), opt("stroke", "string|KaijuMotionGradient|KaijuMotionBinding"), opt("strokeWidth", "number|KaijuMotionBinding"),
			opt("shadow", "KaijuMotionShadow"), opt("glow", "KaijuMotionShadow"), opt("blend", "'normal'|'additive'|'multiply'"),
			opt("text", "string|KaijuMotionBinding"), opt("size", "number|KaijuMotionBinding"), opt("font", "string"), opt("bold", "boolean"), opt("align", "'left'|'center'|'right'"), opt("tracking", "number|KaijuMotionBinding"), opt("glyphs", "KaijuMotionGlyph[]"),
			opt("key", "string"), opt("uv", "(number|KaijuMotionBinding)[]"), opt("opacity", "number|KaijuMotionBinding"), opt("rotation", "number|KaijuMotionBinding"), opt("pivot", "(number|KaijuMotionBinding)[]"), opt("scale", "(number|KaijuMotionBinding)[]"),
			opt("clip", "(number|KaijuMotionBinding)[]"), opt("order", "integer|KaijuMotionBinding"), opt("children", "KaijuMotionShape[]"),
		},
		"KaijuDisplayOptions":      {opt("viewDistance", "number"), opt("grid", "KaijuViewportGrid"), opt("markers", "KaijuViewportMarkers"), opt("environment", "KaijuViewportEnvironment"), opt("helpers", "boolean")},
		"KaijuViewportMarkers":     {opt("enabled", "boolean"), opt("size", "number"), opt("occlusion", "'ghost'|'visible'|'occluded'"), opt("lights", "boolean"), opt("cameras", "boolean"), opt("effects", "boolean"), opt("audio", "boolean")},
		"KaijuViewportGrid":        {opt("visible", "boolean"), opt("contrast", "'auto'|'light'|'dark'|'custom'"), opt("color", "number[]"), opt("opacity", "number"), opt("scale", "'adaptive'|'fixed'|'snap'"), opt("spacing", "number"), opt("majorDivisions", "integer"), opt("thickness", "number"), opt("axes", "boolean"), opt("axisOpacity", "number")},
		"KaijuViewportEnvironment": {opt("background", "'sky'|'neutral'|'custom'|'hidden'"), opt("color", "number[]"), opt("brightness", "number"), opt("fog", "boolean"), opt("shafts", "boolean"), opt("cameraEffects", "boolean"), opt("cameraPasses", "boolean"), opt("fullQuality", "boolean")},

		"KaijuTool":           {field("name", "string"), opt("parameters", "table<string, KaijuParameter>"), field("execute", "fun(p: table): any"), opt("ui", "KaijuExtensionUI"), opt("onEvent", "fun(event: KaijuEditorEvent): KaijuEventResult?")},
		"KaijuExtensionUI":    {opt("menu", "string"), opt("contextMenu", "boolean"), opt("inspector", "boolean"), opt("workspace", "string"), opt("html", "string"), opt("css", "string"), opt("viewport", "boolean"), opt("events", "('selectionChanged'|'contentSaved'|'actionExecuted')[]")},
		"KaijuEditorEvent":    {field("kind", "'panel'|'viewport'|'draw'|'selectionChanged'|'contentSaved'|'actionExecuted'"), field("preferences", "table"), opt("action", "string"), opt("values", "table"), opt("ids", "string[]"), opt("id", "string"), opt("source", "string"), opt("x", "number"), opt("y", "number"), opt("view", "string"), opt("origin", "number[]"), opt("direction", "number[]"), opt("position", "number[]"), opt("hit", "string"), opt("ctrl", "boolean"), opt("shift", "boolean")},
		"KaijuEventResult":    {opt("message", "string"), opt("preferences", "table<string, string|number|boolean>"), opt("overlay", "KaijuOverlaySegment[]")},
		"KaijuOverlaySegment": {field("from", "number[]|KaijuVec3"), field("to", "number[]|KaijuVec3"), opt("color", "number[]")},
		"KaijuParameter":      {field("type", "'int'|'float'|'bool'|'string'|'material'"), opt("default", "number|string|boolean"), opt("min", "number"), opt("max", "number")},
		"KaijuVec3":           {field("x", "number"), field("y", "number"), field("z", "number")},
		"KaijuStage":          {},
		"KaijuEntity":         append(slices.Clone(options), field("id", "string"), field("kind", "string"), field("children", "integer"), field("template", "string"), opt("shaderProperties", "table[]")),
		"KaijuEntityOptions":  options,
		"KaijuCreateOptions":  append(slices.Clone(options), opt("template", "string")),
		"KaijuQuery":          {opt("query", "string"), opt("kind", "string"), opt("center", "KaijuVec3"), opt("radius", "number"), opt("limit", "integer")},
		"KaijuList":           {opt("query", "string"), opt("limit", "integer")},
		"KaijuID":             {field("id", "string")},
		"KaijuStageBounds":    {field("id", "string"), opt("descendants", "boolean")},
		"KaijuRVTOpen":        {opt("id", "string"), opt("path", "string")},
		"KaijuRVTSettings":    {field("version", "integer"), field("tileSize", "integer"), field("border", "integer"), field("virtualSide", "integer"), field("physicalSide", "integer"), field("layout", "'color-height'|'surface'|'extended'"), field("uploadsPerFrame", "integer"), opt("writerMode", "'auto'|'gpu'|'cpu'"), opt("adaptive", "boolean"), opt("compression", "boolean")},
		"KaijuRVTSource":      {opt("id", "string"), field("path", "string"), opt("revision", "string"), field("settings", "KaijuRVTSettings"), opt("bakedLevels", "integer"), opt("bakedBytes", "integer"), opt("bakeIssue", "string")},
		"KaijuRVTBake":        {field("id", "string"), field("revision", "string"), field("levels", "integer")},
		"KaijuRVTFit":         {field("id", "string"), opt("selection", "string[]"), opt("terrain", "string"), opt("padding", "number")},
		"KaijuPlaytestJob":    {field("jobId", "string")},
		"KaijuSDKSearch":      {field("query", "string"), opt("limit", "integer")},
		"KaijuSDKSymbol":      {field("symbol", "string")},
		"KaijuCollisionFit":   {field("id", "string"), opt("type", "'box'"), opt("descendants", "boolean"), opt("padding", "number"), opt("replace", "boolean")},
		"KaijuTime":           {field("id", "string"), field("time", "number")},
		"KaijuTimeline":       {field("id", "string"), opt("name", "string"), opt("mode", "'once'|'loop'|'pingpong'"), opt("speed", "number"), opt("autoplay", "boolean"), opt("duration", "number"), opt("keyframes", "KaijuKey[]")},
		"KaijuKey":            append(transform, field("time", "number"), opt("interpolation", "string")),
		"KaijuFrame":          append(transform, field("id", "string"), field("time", "number"), opt("interpolation", "string")),
		"KaijuImport":         {field("source", "string"), field("path", "string"), opt("revision", "string"), opt("metadata", "boolean")},
		"KaijuAssetMove":      {field("id", "string"), field("folder", "string")},
		"KaijuAssetList":      {opt("kind", "string"), opt("query", "string"), opt("limit", "integer")},
		"KaijuAssetRename":    {field("id", "string"), field("name", "string")},
		"KaijuModelReview":    {field("id", "string"), opt("source", "string"), opt("remap", "table"), opt("material", "string"), opt("metadata", "boolean")},
		"KaijuModelPlacement": {field("id", "string"), opt("name", "string"), opt("position", "KaijuVec3"), opt("rotation", "KaijuVec3"), opt("scale", "KaijuVec3"), opt("parent", "string"), opt("material", "string"), opt("linked", "boolean"), opt("metadata", "boolean")},
		"KaijuOperation":      {field("name", "string")},
		"KaijuLighting":       append(slices.Clone(lightingPatch), opt("stage", "boolean"), opt("platform", "string"), opt("remove", "boolean")),
		"KaijuLightingPatch":  lightingPatch,
		"KaijuBakedGI": {
			opt("quality", "'draft'|'medium'|'high'|'production'"),
			opt("sampling", "'auto'|'pixel'|'vertex'"),
			opt("enabled", "boolean"), opt("autoPreview", "boolean"),
			opt("backend", "'auto'|'cpu'|'compute'|'hardware'"), opt("debug", "'off'|'gi'|'coverage'"),
			opt("spacing", "number"), opt("strength", "number"), opt("memoryMiB", "integer"),
			opt("samples", "integer"), opt("bounces", "integer"), opt("workers", "integer"), opt("seed", "integer"),
		},
		"KaijuGIBake":        {opt("platform", "string"), opt("preview", "boolean"), opt("async", "boolean"), opt("remove", "boolean")},
		"KaijuGIOverlay":     {opt("enabled", "boolean"), opt("platform", "string"), opt("focus", "string"), opt("section", "'main'|'quality'|'review'")},
		"KaijuGIInspect":     {opt("platform", "string"), opt("entity", "string"), opt("offset", "integer"), opt("limit", "integer"), opt("layout", "boolean")},
		"KaijuGIJob":         {field("jobId", "string")},
		"KaijuGIStatus":      {opt("jobId", "string")},
		"KaijuPost":          {opt("enabled", "boolean"), opt("autoExposure", "boolean"), opt("toneMap", "'aces'|'neutral'|'reinhard'|'none'"), opt("exposure", "number"), opt("bloom", "number"), opt("threshold", "number"), opt("contrast", "number"), opt("saturation", "number"), opt("vignette", "number"), opt("tint", "number[]"), opt("lutStrength", "number"), opt("volumes", "table[]"), opt("bypassPasses", "boolean"), opt("passes", "KaijuCameraPass[]")},
		"KaijuCameraPass":    {field("id", "string"), field("effect", "string"), opt("asset", "string"), opt("params", "table"), opt("disabled", "boolean")},
		"KaijuRenderProbe":   {opt("probe", "boolean")},
		"KaijuRenderPose":    {opt("camera", "string"), opt("eye", "number[]"), opt("lookAt", "number[]"), opt("hold", "integer")},
		"KaijuRenderProfile": append(slices.Clone(renderOptions), opt("poses", "KaijuRenderPose[]")),
		"KaijuRenderRoute":   append(slices.Clone(renderOptions), field("poses", "KaijuRenderPose[]")),
		"KaijuRenderCompare": append(slices.Clone(renderOptions), opt("poses", "KaijuRenderPose[]"), opt("before", "KaijuLightingPatch"), field("after", "KaijuLightingPatch"), opt("maxRMSE", "number")),
		"KaijuRayTracing": {
			opt("backend", "'auto'|'query'|'pipeline'"), opt("debug", "'off'|'shadows'|'ao'|'reflections'|'gi'|'raw'|'filtered'|'coverage'"),
			opt("enabled", "boolean"), opt("quality", "'off'|'low'|'medium'|'high'|'advanced'"),
			opt("reflections", "boolean"), opt("globalIllumination", "boolean"),
			opt("giQuality", "'"+strings.Join(lighting.GIQualities(), "'|'")+"'"),
			opt("reflectionDistance", "number"), opt("reflectionStrength", "number"), opt("maxRoughness", "number"),
			opt("giDistance", "number"), opt("giStrength", "number"), opt("indirectSamples", "integer"),
			opt("directionalShadows", "boolean"), opt("localShadows", "boolean"),
			opt("contactShadows", "boolean"), opt("ambientOcclusion", "boolean"),
			opt("animated", "boolean"), opt("foliage", "boolean"), opt("denoise", "boolean"),
			opt("samples", "integer"), opt("maxLights", "integer"),
			opt("shadowDistance", "number"), opt("sunRadius", "number"), opt("localRadius", "number"),
			opt("historyWeight", "number"), opt("contactDistance", "number"), opt("aoRadius", "number"),
			opt("aoStrength", "number"), opt("maxDistance", "number"),
		},

		"KaijuRenderRegression": append(slices.Clone(renderOptions), opt("poses", "KaijuRenderPose[]"), field("baseline", "table<string, number>"), opt("noise", "table<string, number>"), opt("maxIncreasePercent", "number"), opt("requirePass", "boolean")),
		"KaijuResponseState":    {field("name", "string"), opt("inputs", "table<string, number>")},
		"KaijuResponseStates":   {field("states", "KaijuResponseState[]"), opt("revision", "string"), opt("path", "string"), opt("id", "string"), opt("variation", "string")},

		"KaijuEnvironment":    {opt("stage", "boolean"), opt("platform", "string"), opt("path", "string"), opt("remove", "boolean"), opt("probe", "integer")},
		"KaijuLUT":            {opt("stage", "boolean"), opt("platform", "string"), opt("path", "string"), opt("remove", "boolean")},
		"KaijuUIEdit":         {field("op", "string"), opt("key", "string"), opt("keys", "string[]"), opt("value", "string"), opt("name", "string"), opt("selector", "string"), opt("parent", "string"), opt("before", "string"), opt("state", "string"), opt("maxWidth", "integer"), opt("timeline", "string")},
		"KaijuUIInputStep":    {field("op", "'move'|'click'|'scroll'|'wait'|'Tab'|'Shift+Tab'|'Enter'|'Escape'|'Space'"), opt("x", "number"), opt("y", "number"), opt("delta", "number"), opt("seconds", "number")},
		"KaijuUIPlay":         {field("revision", "string"), opt("width", "integer"), opt("height", "integer"), opt("dpr", "number"), opt("time", "number"), opt("backdrop", "string"), opt("data", "table"), opt("measure", "string[]"), opt("steps", "KaijuUIInputStep[]")},
		"KaijuUIPatch":        {field("revision", "string"), field("edits", "KaijuUIEdit[]")},
		"KaijuUIView":         {field("width", "integer"), field("height", "integer"), field("dpr", "number"), opt("seconds", "number"), opt("backdrop", "string")},
		"KaijuUIRequirement":  {field("kind", "'visible'|'absent'|'safe'|'inside'|'separate'|'focus'|'reachable'|'hit'|'action'|'metric'|'style'|'accessible'|'performance'|'hud'"), opt("path", "string"), opt("other", "string"), opt("property", "string"), opt("value", "string"), opt("min", "number"), opt("max", "number")},
		"KaijuUIResolution":   {field("width", "integer"), field("height", "integer"), opt("dpr", "number")},
		"KaijuUIScenario":     {field("name", "string"), field("view", "KaijuUIView"), opt("data", "table"), opt("steps", "KaijuUIInputStep[]"), opt("inputs", "table[]"), opt("safe", "table"), opt("requirements", "KaijuUIRequirement[]"), opt("tolerance", "number")},
		"KaijuUICheck":        {field("revision", "string"), opt("suiteRevision", "string"), opt("name", "string"), opt("variation", "string"), opt("scenario", "KaijuUIScenario"), opt("widths", "integer[]"), opt("resolutions", "KaijuUIResolution[]"), opt("measure", "string[]"), opt("requireBaseline", "boolean")},
		"KaijuUIPin":          {field("revision", "string"), field("suiteRevision", "string"), field("scenario", "KaijuUIScenario")},
		"KaijuUIVariation":    {field("name", "string"), field("revision", "string"), opt("data", "table")},
		"KaijuUICompare":      {field("name", "string"), opt("against", "string"), opt("source", "boolean"), opt("version", "string")},
		"KaijuUIVersion":      {field("name", "string"), field("version", "string")},
		"KaijuUIAccept":       {field("name", "string"), field("version", "string"), opt("changes", "integer[]")},
		"KaijuLayout":         {field("path", "string"), opt("source", "string"), opt("html", "string"), opt("css", "string")},
		"KaijuLayoutSource":   {opt("html", "string"), opt("css", "string")},
		"KaijuLayoutTarget":   {opt("key", "string"), opt("path", "string"), opt("id", "string")},
		"KaijuChild":          {opt("parent", "string"), field("tag", "string"), opt("id", "string"), opt("attrs", "table"), opt("style", "table"), opt("text", "string")},
		"KaijuElement":        {field("id", "string"), opt("attrs", "table"), opt("style", "table"), opt("text", "string")},
		"KaijuTemplateData":   {opt("data", "table")},
		"KaijuInputBinding":   {opt("key", "string"), opt("button", "string"), opt("axis", "string"), opt("gesture", "string"), opt("momentum", "boolean"), opt("scale", "number"), opt("device", "integer"), opt("deadzone", "number")},
		"KaijuInputAction":    {field("name", "string"), field("bindings", "KaijuInputBinding[]"), opt("repeatDelay", "number"), opt("repeatInterval", "number")},
		"KaijuActionMap":      {field("actions", "KaijuInputAction[]")},
		"KaijuVFXSource":      {opt("path", "string"), opt("id", "string"), opt("variation", "string")},
		"KaijuVFXCreate":      {opt("path", "string"), opt("name", "string"), opt("preset", "string"), opt("recipe", "string"), opt("layer", "string"), opt("source", "string|table")},
		"KaijuVFXPatch":       {opt("layer", "string"), field("set", "table"), opt("revision", "string")},
		"KaijuVFXBakeSurface": {field("layer", "string"), field("mesh", "string"), opt("revision", "string")},
		"KaijuVFXInspect":     {opt("path", "string"), opt("id", "string"), opt("variation", "string"), opt("layer", "string"), opt("source", "string|table")},
		"KaijuVFXProfile":     {opt("path", "string"), opt("id", "string"), opt("variation", "string"), opt("layer", "string"), opt("time", "number"), opt("solo", "string|string[]"), opt("moving", "boolean"), opt("trigger", "string"), opt("parameters", "table<string, number|number[]>")},
		"KaijuVFXBounds":      {opt("path", "string"), opt("id", "string"), opt("variation", "string"), opt("layer", "string"), opt("time", "number"), opt("times", "number[]"), opt("solo", "string|string[]"), opt("moving", "boolean"), opt("trigger", "string"), opt("parameters", "table<string, number|number[]>")},
		"KaijuVFXOptimize":    {field("layer", "string"), opt("time", "number"), opt("times", "number[]"), opt("moving", "boolean"), opt("trigger", "string"), opt("parameters", "table<string, number|number[]>"), opt("yaw", "number"), opt("pitch", "number"), opt("maxInstances", "integer"), opt("maxError", "number"), opt("maxMotionError", "number"), opt("revision", "string")},
		"KaijuVFXPlatform":    {field("platform", "'desktop'|'handheld'|'mobile'"), opt("revision", "string")},
		"KaijuVFXCompose":     {field("group", "string"), opt("path", "string"), opt("source", "string|table"), opt("preset", "string"), opt("layer", "string"), opt("revision", "string")},
		"KaijuVFXRecipe":      {field("layer", "string"), field("action", "'create'|'update'|'detach'"), opt("name", "string"), opt("revision", "string")},
		"KaijuVFXContext":     {opt("entity", "string"), opt("joint", "string"), opt("volume", "boolean"), opt("environment", "string")},
	}
	maps.Copy(classes, animationClasses)
	maps.Copy(classes, terrainClasses)
	maps.Copy(classes, terrainHandoffClasses)
	return classes
}

// Signatures describe the Lua-facing wrappers, including entity methods whose
// receiver supplies the id. New bound operations work with an options table
// even before a more specific type is documented.
func extensionSignatures(op session.Operation) []luaFunction {
	fn := func(name, result string, params ...luaField) luaFunction {
		return luaFunction{Name: name, Parameters: params, Returns: result, Usage: op.Usage}
	}
	key := field("key", "string")
	query := opt("query", "string")
	if op.Bind {
		options, result, optional := "table", "any", true
		if spec, ok := animationSignatures[op.Name]; ok {
			return []luaFunction{fn("kaiju."+op.Name, spec.result, luaField{Name: "options", Type: spec.options, Optional: spec.optional})}
		}
		switch op.Name {
		case "operations.describe":
			options, result, optional = "KaijuOperation", "table", false
		case "project.set_ppu", "project.set_android_render":
			options, result, optional = "table", "boolean", false
		case "project.validate", "project.ppu", "project.android_render":
			return []luaFunction{fn("kaiju."+op.Name, "table")}
		case "stage.references":
			return []luaFunction{fn("kaiju.stage.references", "table")}
		case "playtest.results":
			options, result, optional = "KaijuPlaytestJob", "table", false
		case "sdk.search":
			options, result, optional = "KaijuSDKSearch", "table", false
		case "motion.draw":
			options, result, optional = "KaijuMotionCanvas", "table", false
		case "motion.list":
			options, result, optional = "KaijuMotionList", "table", true
		case "motion.status", "motion.cancel":
			options, result, optional = "KaijuMotionJob", "table", false
		case "motion.probe":
			options, result, optional = "KaijuMotionProbe", "table", false
		case "motion.patch":
			options, result, optional = "KaijuMotionPatch", "table", false
		case "motion.freeze":
			options, result, optional = "KaijuMotionFreeze", "table", false
		case "motion.undo", "motion.redo":
			options, result, optional = "KaijuMotionHistory", "table", false
		case "motion.open":
			options, result, optional = "KaijuMotionOpen", "table", false
		case "motion.save":
			options, result, optional = "KaijuMotionSave", "table", false
		case "motion.validate", "motion.profile":
			options, result, optional = "KaijuMotionValidate", "table", true
		case "motion.export":
			options, result, optional = "KaijuMotionExport", "table", false
		case "motion.measure":
			options, result, optional = "KaijuMotionText", "table", false
		case "motion.path":
			options, result, optional = "KaijuMotionSample", "table", false
		case "motion.preview":
			options, result, optional = "KaijuMotionPreview", "boolean", true
		case "motion.workspace":
			options, result, optional = "KaijuMotionWorkspace", "boolean", false
		case "motion.bounds":
			options, result, optional = "KaijuMotionBounds", "table", false
		case "motion.inspect", "motion.pause", "motion.current", "motion.timing":
			return []luaFunction{fn("kaiju."+op.Name, "table")}
		case "motion.animate":
			options, result, optional = "KaijuMotionTrack", "table", false
		case "motion.set":
			options, result, optional = "KaijuMotionParameters", "table", false
		case "motion.seek":
			options, result, optional = "KaijuMotionSeek", "table", false
		case "motion.sample":
			options, result, optional = "KaijuMotionFrame", "table", true
		case "motion.play":
			options, result, optional = "KaijuMotionPlay", "table", true
		case "sdk.describe":
			options, result, optional = "KaijuSDKSymbol", "table", false
		case "stage.bounds":
			options, result, optional = "KaijuStageBounds", "table", false
		case "rvt.open":
			options, result, optional = "KaijuRVTOpen", "KaijuRVTSource", true
		case "rvt.save":
			options, result, optional = "KaijuRVTSource", "boolean", false
		case "rvt.bake":
			options, result, optional = "KaijuRVTBake", "boolean", false
		case "rvt.fit":
			options, result, optional = "KaijuRVTFit", "table", false
		case "stage.plan_collision", "stage.generate_collision":
			options, result, optional = "KaijuCollisionFit", "table", false
		case "input.validate":
			options, result, optional = "KaijuActionMap", "table", false
		case "terrain.list":
			options, result = "KaijuTerrainList", "string[]"
		case "terrain.select_foliage":
			options, result, optional = "KaijuTerrainPick", "integer[]", false
		case "terrain.sample":
			options, result, optional = "KaijuTerrainSample", "table", false
		case "terrain.trace":
			options, result, optional = "KaijuTerrainTrace", "table", false
		case "terrain.current", "terrain.review", "terrain.trial":
			options, result, optional = "KaijuTerrainDetail", "table", true
		case "terrain.set_tool":
			options, result, optional = "KaijuTerrainSetTool", "boolean", false
		case "terrain.tool_action":
			options, result, optional = "KaijuTerrainToolAction", "boolean", false
		case "terrain.inspector":
			options, result, optional = "KaijuTerrainInspector", "table", true
		case "terrain.view":
			return []luaFunction{fn("kaiju."+op.Name, "table")}
		case "terrain.tools":
			options, result, optional = "KaijuTerrainTools", "table", true
		case "terrain.show":
			options, result, optional = "KaijuTerrainShow", "boolean", false
		case "terrain.set_view":
			options, result, optional = "KaijuTerrainView", "boolean", false
		case "terrain.pick":
			options, result, optional = "KaijuTerrainRay", "table", true
		case "terrain.create":
			options, result = "KaijuTerrainCreate", "table"
		case "terrain.open":
			options, result, optional = "KaijuTerrainPath", "table", false
		case "terrain.inspect":
			options, result = "KaijuTerrainInspect", "table"
		case "terrain.patch":
			options, result, optional = "KaijuTerrainPatch", "table", false
		case "terrain.query":
			options, result, optional = "KaijuTerrainQuery", "table", false
		case "terrain.write":
			options, result, optional = "KaijuTerrainWrite", "table", false
		case "terrain.spawn":
			options, result, optional = "KaijuTerrainSpawn", "table", false
		case "terrain.place":
			options, result, optional = "KaijuTerrainPlace", "table", false
		case "terrain.undo", "terrain.redo":
			options, result, optional = "KaijuTerrainRevision", "table", false
		case "terrain.apply", "terrain.compile", "terrain.preview", "terrain.accept", "terrain.discard":
			options, result, optional = "KaijuTerrainRevision", "boolean", false
		case "terrain.save":
			options, result, optional = "KaijuTerrainSave", "boolean", false
		case "terrain.save_definition":
			options, result, optional = "KaijuTerrainSaveDefinition", "boolean", false
		case "input.controls", "input.current":
			result = "table"
		case "extensions.list", "components.list", "animation.list":
			options, result = "KaijuList", "table[]"
		case "extensions.describe", "components.describe", "animation.get", "ui.remove":
			options, result, optional = "KaijuID", "table", false
		case "animation.clips", "animation.morphs":
			options, result, optional = "KaijuID", "table[]", false
		case "animation.delete":
			options, result, optional = "KaijuID", "boolean", false
		case "animation.create", "animation.set":
			options, result, optional = "KaijuTimeline", "table", false
		case "animation.sample", "animation.seek", "animation.remove_keyframe":
			options, result, optional = "KaijuTime", "table", false
		case "animation.keyframe":
			options, result, optional = "KaijuFrame", "table", false
		case "assets.plan_import":
			options, result, optional = "KaijuImport", "table", false
		case "assets.move":
			options, result, optional = "KaijuAssetMove", "boolean", false
		case "assets.rename":
			options, result, optional = "KaijuAssetRename", "boolean", false
		case "assets.plan_reimport":
			options, result, optional = "KaijuModelReview", "table", false
		case "assets.place_model":
			options, result, optional = "KaijuModelPlacement", "table", false
		case "render.capabilities":
			options, result, optional = "KaijuRenderProbe", "table", true
		case "render.profile":
			options, result, optional = "KaijuRenderProfile", "table", true
		case "render.regression":
			options, result, optional = "KaijuRenderRegression", "table", false
		case "material.response_states":
			options, result, optional = "KaijuResponseStates", "table", false
		case "render.traverse":
			options, result, optional = "KaijuRenderRoute", "table", false
		case "render.compare":
			options, result, optional = "KaijuRenderCompare", "table", false
		case "render.configure":
			options, result = "KaijuLighting", "table"
		case "render.gi_bake":
			options, result, optional = "KaijuGIBake", "table", true
		case "render.gi_inspect":
			options, result, optional = "KaijuGIInspect", "table", true
		case "render.gi_cancel", "render.gi_apply":
			options, result, optional = "KaijuGIJob", "table", false
		case "render.gi_status":
			options, result, optional = "KaijuGIStatus", "table", true
		case "viewport.configure":
			options, result, optional = "KaijuDisplayOptions", "table", false
		case "viewport.gi_probes":
			options, result, optional = "KaijuGIOverlay", "boolean", false
		case "viewport.display", "viewport.reset", "viewport.camera_status", "viewport.gi_status":
			return []luaFunction{fn("kaiju."+op.Name, "table")}
		case "render.environment":
			options, result, optional = "KaijuEnvironment", "table", false
		case "render.lut":
			options, result, optional = "KaijuLUT", "table", false
		case "ui.patch":
			options, result, optional = "KaijuUIPatch", "table", false
		case "ui.play":
			options, result, optional = "KaijuUIPlay", "table", false
		case "ui.check":
			options, result, optional = "KaijuUICheck", "table", false
		case "ui.scenario":
			options, result, optional = "KaijuUIPin", "table", false
		case "ui.variation":
			options, result, optional = "KaijuUIVariation", "table", false
		case "ui.compare":
			options, result, optional = "KaijuUICompare", "table", false
		case "ui.accept":
			options, result, optional = "KaijuUIAccept", "table", false
		case "ui.share", "ui.discard":
			options, optional = "KaijuUIVersion", false
		case "ui.create":
			options, result, optional = "KaijuLayout", "table", false
		case "ui.open", "ui.inspect", "ui.source", "ui.bindings":
			options, result, optional = "KaijuLayoutTarget", "table", op.Name != "ui.open"
			if op.Name == "ui.source" {
				result = "string"
			}
		case "ui.replace":
			options, result, optional = "KaijuLayoutSource", "table", false
		case "ui.validate":
			options, result = "KaijuTemplateData", "table"
		case "ui.set":
			options, result, optional = "KaijuElement", "table", false
		case "ui.append":
			options, result, optional = "KaijuChild", "table", false
		case "vfx.create":
			options, result = "KaijuVFXCreate", "table"
		case "vfx.open":
			options, result, optional = "KaijuVFXSource", "table", false
		case "vfx.source":
			options, result = "KaijuVFXSource", "string"
		case "vfx.inspect", "vfx.validate":
			options, result = "KaijuVFXInspect", "table"
		case "vfx.profile":
			options, result = "KaijuVFXProfile", "table"
		case "vfx.bounds":
			options, result = "KaijuVFXBounds", "table"
		case "vfx.optimize":
			options, result, optional = "KaijuVFXOptimize", "table", false
		case "vfx.bake_platform":
			options, result, optional = "KaijuVFXPlatform", "table", false
		case "vfx.patch":
			options, result, optional = "KaijuVFXPatch", "table", false
		case "vfx.bake_surface":
			options, result, optional = "KaijuVFXBakeSurface", "table", false
		case "vfx.compose":
			options, result, optional = "KaijuVFXCompose", "table", false
		case "vfx.recipe":
			options, result, optional = "KaijuVFXRecipe", "table", false
		case "vfx.context":
			options, result, optional = "KaijuVFXContext", "boolean", false
		case "vfx.remove", "vfx.replace", "vfx.add":
			result, optional = "table", false
		case "vfx.current":
			return []luaFunction{fn("kaiju.vfx.current", "table")}
		case "vfx.schema":
			return []luaFunction{fn("kaiju.vfx.schema", "string")}
		case "vfx.library":
			return []luaFunction{fn("kaiju.vfx.library", "table")}
		case "vfx.variations":
			return []luaFunction{fn("kaiju.vfx.variations", "table[]")}
		}
		return []luaFunction{fn("kaiju."+op.Name, result, luaField{Name: "options", Type: options, Optional: optional})}
	}
	switch op.Name {
	case "stage.create":
		return []luaFunction{fn("KaijuStage:create", "KaijuEntity", field("kind", "string"), opt("options", "KaijuCreateOptions"))}
	case "stage.list":
		return []luaFunction{fn("KaijuStage:query", "KaijuEntity[]", opt("options", "KaijuQuery")), fn("KaijuStage:find", "KaijuEntity[]", query), fn("KaijuStage:find_in_radius", "KaijuEntity[]", field("center", "KaijuVec3"), field("radius", "number"))}
	case "stage.get":
		return []luaFunction{fn("KaijuStage:get", "KaijuEntity", key), fn("KaijuEntity:describe", "table")}
	case "stage.summary":
		return []luaFunction{fn("KaijuStage:summary", "table")}
	case "stage.set":
		return []luaFunction{fn("KaijuEntity:set", "KaijuEntity", field("options", "KaijuEntityOptions"))}
	case "stage.delete":
		return []luaFunction{fn("KaijuEntity:delete", "boolean")}
	case "stage.duplicate":
		return []luaFunction{fn("KaijuEntity:duplicate", "KaijuEntity")}
	case "stage.components":
		return []luaFunction{fn("kaiju.stage.components", "table[]", opt("options", "table"))}
	case "assets.get":
		return []luaFunction{fn("kaiju.assets.get", "table", key)}
	case "assets.list":
		return []luaFunction{fn("kaiju.assets.list", "table[]", opt("query", "string|KaijuAssetList"))}
	case "history.list":
		op.Usage = "List existing private variations with kaiju.history.list()."
		return []luaFunction{fn("kaiju.history.list", "table[]")}
	case "session":
		return []luaFunction{fn("kaiju.session", "table")}
	case "selection":
		return []luaFunction{fn("kaiju.viewport.selection", "string[]")}
	case "viewport.pick_all":
		return []luaFunction{fn("kaiju.viewport.pick_all", "table", field("x", "number"), field("y", "number"))}
	case "viewport.pick":
		return []luaFunction{fn("kaiju.viewport.pick", "table|nil", field("x", "number"), field("y", "number"))}
	case "viewport.preset":
		return []luaFunction{fn("kaiju.viewport.preset", "table", field("name", "'editing'|'modeling'|'production'"))}
	case "actions.list":
		return []luaFunction{fn("actions.list", "table[]", query)}
	case "actions.definitions":
		return []luaFunction{fn("actions.definitions", "table[]")}
	case "actions.can_run":
		return []luaFunction{fn("actions.can_run", "table", field("id", "string"), opt("params", "table"))}
	case "actions.status":
		return []luaFunction{fn("actions.status", "table", field("id", "string"))}
	}
	return nil
}

func (api extensionSchema) references() ([]byte, []byte) {
	var lua, md strings.Builder
	lua.WriteString("---@meta\n-- Generated Kaiju extension declarations. Do not execute this file.\n\n")
	fmt.Fprintf(&md, "# Kaiju Lua extension API %d\n\n", api.APIVersion)
	md.WriteString("Return one `kaiju.editor.tool{...}` per file. Call the operations below inside `execute(p)`. Changes to the stage commit together. Drafts last one invocation. Tools cannot save files, dispatch editor commands or run other tools.\n\n")
	md.WriteString("Use `local s = kaiju.stage.current()` for stage methods and `local e = s:get(key)` for entity methods. Check `kaiju.supports('viewport')` and `kaiju.supports('actions')` before using editor-only features. A question mark marks optional inputs.\n\n## Functions\n\n")
	var fields strings.Builder
	for _, class := range slices.Sorted(maps.Keys(api.Classes)) {
		fmt.Fprintf(&lua, "---@class %s\n", class)
		fmt.Fprintf(&fields, "### %s\n\n", class)
		for _, f := range api.Classes[class] {
			fmt.Fprintf(&lua, "---@field %s %s\n", f.Label(), f.Type)
			fmt.Fprintf(&fields, "- `%s` (%s)\n", f.Label(), "`"+f.Type+"`")
		}
		if class == "KaijuStage" || class == "KaijuEntity" {
			fmt.Fprintf(&lua, "local %s = {}\n", class)
		}
		if len(api.Classes[class]) == 0 {
			fields.WriteString("See stage methods above.\n")
		}
		fields.WriteString("\n")
		lua.WriteString("\n")
	}
	lua.WriteString("kaiju = {}\nactions = {}\nkaiju.editor = {}\nkaiju.editor.actions = actions\n")
	ns := map[string]bool{"editor": true}
	for _, f := range api.Functions {
		parts := strings.Split(f.Name, ".")
		if len(parts) == 3 && !ns[parts[1]] {
			fmt.Fprintf(&lua, "kaiju.%s = {}\n", parts[1])
			ns[parts[1]] = true
		}
	}
	for _, f := range api.Functions {
		var args, typed []string
		label := string(f.Effect)
		if f.EditorOnly {
			label += ", editor only"
		}
		if label != "" {
			label = "[" + label + "] "
		}
		fmt.Fprintf(&lua, "\n---%s%s\n", label, strings.ReplaceAll(f.Usage, "\n", "\n---"))
		for _, p := range f.Parameters {
			fmt.Fprintf(&lua, "---@param %s %s\n", p.Label(), p.Type)
			args = append(args, p.Name)
			typed = append(typed, p.Label()+" "+p.Type)
		}
		fmt.Fprintf(&lua, "---@return %s\nfunction %s(%s) end\n", f.Returns, f.Name, strings.Join(args, ", "))
		fmt.Fprintf(&md, "### `%s(%s) → %s`\n\n%s%s\n\n", f.Name, strings.Join(typed, ", "), f.Returns, label, f.Usage)
	}
	md.WriteString("## Types\n\n" + fields.String())
	// The scaffold also contains tests/*.lua. Keep the invocation helper
	// separate so it is never advertised as callable from execute(p).
	lua.WriteString("\n---For test scripts only. Unavailable inside a registered tool.\n---@param name string\n---@param args? table\n---@return any\nfunction kaiju.editor.run_tool(name, args) end\n")
	md.WriteString("## Testing\n\nCall `kaiju.editor.run_tool(name, args)` once per test script with the qualified command name and optional arguments. This helper is unavailable inside a registered tool.\n")
	return []byte(lua.String()), []byte(md.String())
}
