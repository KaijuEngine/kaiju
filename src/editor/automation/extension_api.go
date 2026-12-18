package automation

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"kaijuengine.com/automation/session"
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
	lightingPatch := []luaField{opt("preset", "'off'|'performance'|'balanced'|'ultra'"), opt("shadows", "table"), opt("skylight", "table"), opt("atmosphere", "table"), opt("reflections", "table"), opt("post", "KaijuPost"), opt("rayTracing", "KaijuRayTracing")}
	renderOptions := []luaField{opt("width", "integer"), opt("height", "integer"), opt("camera", "string"), opt("eye", "number[]"), opt("lookAt", "number[]"), opt("time", "number"), opt("frames", "integer"), opt("settle", "integer"), opt("budgets", "table<string, number>")}
	transform := []luaField{opt("position", "KaijuVec3"), opt("rotation", "KaijuVec3"), opt("scale", "KaijuVec3")}
	options := entityOptions()
	return map[string][]luaField{
		"KaijuDrawOrder":           {opt("camera", "string"), opt("width", "integer"), opt("height", "integer")},
		"KaijuArrange":             {field("ids", "string[]"), field("operation", "'left'|'right'|'top'|'bottom'|'centerX'|'centerY'|'distributeX'|'distributeY'")},
		"KaijuSnap":                {field("id", "string"), opt("targets", "string[]"), opt("edges", "boolean"), opt("centers", "boolean"), opt("guidesX", "number[]"), opt("guidesY", "number[]"), opt("grid", "number[]"), opt("degrees", "number"), opt("tolerance", "number"), opt("camera", "string"), opt("width", "integer"), opt("height", "integer")},
		"KaijuFraming":             {field("camera", "string"), field("width", "integer"), field("height", "integer")},
		"KaijuDisplayOptions":      {opt("viewDistance", "number"), opt("grid", "KaijuViewportGrid"), opt("markers", "KaijuViewportMarkers"), opt("environment", "KaijuViewportEnvironment"), opt("helpers", "boolean")},
		"KaijuDiagnostics2D":       {field("mode", "'order'|'overdraw'|'batches'|'atlas'|'geometry'|'collision'|'lights'|'off'")},
		"KaijuViewportMarkers":     {opt("enabled", "boolean"), opt("size", "number"), opt("occlusion", "'ghost'|'visible'|'occluded'"), opt("lights", "boolean"), opt("cameras", "boolean"), opt("effects", "boolean"), opt("audio", "boolean")},
		"KaijuViewportGrid":        {opt("visible", "boolean"), opt("contrast", "'auto'|'light'|'dark'|'custom'"), opt("color", "number[]"), opt("opacity", "number"), opt("scale", "'adaptive'|'fixed'|'snap'"), opt("spacing", "number"), opt("majorDivisions", "integer"), opt("thickness", "number"), opt("axes", "boolean"), opt("axisOpacity", "number")},
		"KaijuViewportEnvironment": {opt("background", "'sky'|'neutral'|'custom'|'hidden'"), opt("color", "number[]"), opt("brightness", "number"), opt("fog", "boolean"), opt("shafts", "boolean"), opt("cameraEffects", "boolean"), opt("cameraPasses", "boolean")},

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
		"KaijuPlaytestJob":    {field("jobId", "string")},
		"KaijuSDKSearch":      {field("query", "string"), opt("limit", "integer")},
		"KaijuSDKSymbol":      {field("symbol", "string")},
		"KaijuCollisionFit":   {field("id", "string"), opt("type", "'box'"), opt("descendants", "boolean"), opt("padding", "number"), opt("replace", "boolean")},
		"KaijuTime":           {field("id", "string"), field("time", "number")},
		"KaijuSequenceKey":    {field("time", "number"), field("value", "any"), opt("interpolation", "string"), opt("in", "number[]"), opt("out", "number[]")},
		"KaijuSequenceTrack":  {opt("target", "string"), field("property", "string"), field("keys", "KaijuSequenceKey[]")},
		"KaijuChildClip":      {field("clip", "string"), opt("target", "string"), field("start", "number"), field("speed", "number")},
		"KaijuSequenceClip":   {field("id", "string"), field("name", "string"), field("mode", "string"), field("speed", "number"), field("duration", "number"), opt("tracks", "KaijuSequenceTrack[]"), opt("children", "KaijuChildClip[]")},
		"KaijuSequence":       {field("root", "string"), field("autoplay", "boolean"), field("clips", "KaijuSequenceClip[]")},
		"KaijuSequenceEdit":   {field("id", "string"), field("document", "KaijuSequence")},
		"KaijuTimeline":       {field("id", "string"), opt("name", "string"), opt("mode", "'once'|'loop'|'pingpong'"), opt("speed", "number"), opt("autoplay", "boolean"), opt("duration", "number"), opt("keyframes", "KaijuKey[]")},
		"KaijuKey":            append(transform, field("time", "number"), opt("interpolation", "string")),
		"KaijuFrame":          append(transform, field("id", "string"), field("time", "number"), opt("interpolation", "string")),
		"KaijuImport":         {field("source", "string"), field("path", "string"), opt("revision", "string"), opt("metadata", "boolean")},
		"KaijuModelReview":    {field("id", "string"), opt("source", "string"), opt("remap", "table"), opt("material", "string"), opt("metadata", "boolean")},
		"KaijuModelPlacement": {field("id", "string"), opt("name", "string"), opt("position", "KaijuVec3"), opt("rotation", "KaijuVec3"), opt("scale", "KaijuVec3"), opt("parent", "string"), opt("material", "string"), opt("linked", "boolean"), opt("metadata", "boolean")},
		"KaijuOperation":      {field("name", "string")},
		"KaijuLighting":       append(slices.Clone(lightingPatch), opt("stage", "boolean"), opt("platform", "string"), opt("remove", "boolean")),
		"KaijuLightingPatch":  lightingPatch,
		"KaijuPost":           {opt("enabled", "boolean"), opt("autoExposure", "boolean"), opt("toneMap", "'aces'|'neutral'|'reinhard'"), opt("exposure", "number"), opt("bloom", "number"), opt("threshold", "number"), opt("contrast", "number"), opt("saturation", "number"), opt("vignette", "number"), opt("tint", "number[]"), opt("lutStrength", "number"), opt("volumes", "table[]"), opt("bypassPasses", "boolean"), opt("passes", "KaijuCameraPass[]")},
		"KaijuCameraPass":     {field("id", "string"), field("effect", "string"), opt("asset", "string"), opt("params", "table"), opt("disabled", "boolean")},
		"KaijuRenderProbe":    {opt("probe", "boolean")},
		"KaijuRenderPose":     {opt("camera", "string"), opt("eye", "number[]"), opt("lookAt", "number[]"), opt("hold", "integer")},
		"KaijuRenderProfile":  append(slices.Clone(renderOptions), opt("poses", "KaijuRenderPose[]")),
		"KaijuRenderRoute":    append(slices.Clone(renderOptions), field("poses", "KaijuRenderPose[]")),
		"KaijuRenderCompare":  append(slices.Clone(renderOptions), opt("poses", "KaijuRenderPose[]"), opt("before", "KaijuLightingPatch"), field("after", "KaijuLightingPatch"), opt("maxRMSE", "number")),
		"KaijuRayTracing": {
			opt("backend", "'auto'|'query'|'pipeline'"), opt("debug", "'off'|'shadows'|'ao'|'reflections'|'gi'|'raw'|'filtered'"),
			opt("enabled", "boolean"), opt("quality", "'off'|'low'|'medium'|'high'|'advanced'"),
			opt("reflections", "boolean"), opt("globalIllumination", "boolean"),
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

		"KaijuEnvironment":     {opt("stage", "boolean"), opt("platform", "string"), opt("path", "string"), opt("remove", "boolean"), opt("probe", "integer")},
		"KaijuLUT":             {opt("stage", "boolean"), opt("platform", "string"), opt("path", "string"), opt("remove", "boolean")},
		"KaijuUIEdit":          {field("op", "string"), opt("key", "string"), opt("keys", "string[]"), opt("value", "string"), opt("name", "string"), opt("selector", "string"), opt("parent", "string"), opt("before", "string"), opt("state", "string"), opt("maxWidth", "integer"), opt("timeline", "string")},
		"KaijuUIInputStep":     {field("op", "'move'|'click'|'scroll'|'wait'|'Tab'|'Shift+Tab'|'Enter'|'Escape'|'Space'"), opt("x", "number"), opt("y", "number"), opt("delta", "number"), opt("seconds", "number")},
		"KaijuUIPlay":          {field("revision", "string"), opt("width", "integer"), opt("height", "integer"), opt("dpr", "number"), opt("time", "number"), opt("backdrop", "string"), opt("data", "table"), opt("measure", "string[]"), opt("steps", "KaijuUIInputStep[]")},
		"KaijuUIPatch":         {field("revision", "string"), field("edits", "KaijuUIEdit[]")},
		"KaijuUIView":          {field("width", "integer"), field("height", "integer"), field("dpr", "number"), opt("seconds", "number"), opt("backdrop", "string")},
		"KaijuUIRequirement":   {field("kind", "'visible'|'absent'|'safe'|'inside'|'separate'|'focus'|'reachable'|'hit'|'action'|'metric'|'style'|'accessible'|'performance'|'hud'"), opt("path", "string"), opt("other", "string"), opt("property", "string"), opt("value", "string"), opt("min", "number"), opt("max", "number")},
		"KaijuUIResolution":    {field("width", "integer"), field("height", "integer"), opt("dpr", "number")},
		"KaijuUIScenario":      {field("name", "string"), field("view", "KaijuUIView"), opt("data", "table"), opt("steps", "KaijuUIInputStep[]"), opt("inputs", "table[]"), opt("safe", "table"), opt("requirements", "KaijuUIRequirement[]"), opt("tolerance", "number")},
		"KaijuUICheck":         {field("revision", "string"), opt("suiteRevision", "string"), opt("name", "string"), opt("variation", "string"), opt("scenario", "KaijuUIScenario"), opt("widths", "integer[]"), opt("resolutions", "KaijuUIResolution[]"), opt("measure", "string[]"), opt("requireBaseline", "boolean")},
		"KaijuUIPin":           {field("revision", "string"), field("suiteRevision", "string"), field("scenario", "KaijuUIScenario")},
		"KaijuUIVariation":     {field("name", "string"), field("revision", "string"), opt("data", "table")},
		"KaijuUICompare":       {field("name", "string"), opt("against", "string"), opt("source", "boolean"), opt("version", "string")},
		"KaijuUIVersion":       {field("name", "string"), field("version", "string")},
		"KaijuUIAccept":        {field("name", "string"), field("version", "string"), opt("changes", "integer[]")},
		"KaijuLayout":          {field("path", "string"), opt("source", "string"), opt("html", "string"), opt("css", "string")},
		"KaijuLayoutSource":    {opt("html", "string"), opt("css", "string")},
		"KaijuLayoutTarget":    {opt("key", "string"), opt("path", "string"), opt("id", "string")},
		"KaijuChild":           {opt("parent", "string"), field("tag", "string"), opt("id", "string"), opt("attrs", "table"), opt("style", "table"), opt("text", "string")},
		"KaijuElement":         {field("id", "string"), opt("attrs", "table"), opt("style", "table"), opt("text", "string")},
		"KaijuTemplateData":    {opt("data", "table")},
		"KaijuAtlas":           {field("path", "string"), opt("inputs", "string[]"), opt("pageSize", "integer"), opt("padding", "integer"), opt("extrusion", "integer"), opt("revision", "string"), opt("confirmRemoved", "boolean")},
		"KaijuArtworkImport":   {field("path", "string"), opt("source", "string"), opt("texture", "string"), opt("images", "string[]"), opt("revision", "string")},
		"KaijuSpriteLayer":     {field("id", "string"), field("name", "string"), opt("texture", "string"), opt("region", "string"), field("pivot", "number[]"), field("offset", "number[]"), field("visible", "boolean"), field("tint", "number[]"), field("opacity", "number"), field("order", "integer")},
		"KaijuVariation":       {field("id", "string"), field("name", "string"), field("layers", "string[]")},
		"KaijuBorders":         {field("insets", "number[]"), opt("x", "string"), opt("y", "string"), field("fill", "boolean")},
		"KaijuFrameAttachment": {field("name", "string"), field("position", "number[]")},
		"KaijuSpriteFrame":     {field("region", "string"), opt("hold", "integer"), opt("duration", "integer"), opt("event", "string"), opt("attachments", "KaijuFrameAttachment[]")},
		"KaijuFrameClip":       {field("id", "string"), field("name", "string"), field("fps", "number"), opt("loop", "boolean"), opt("pingPong", "boolean"), field("frames", "KaijuSpriteFrame[]")},
		"KaijuTerrainPreview":  {field("id", "string"), field("terrain", "string"), opt("neighbors", "table"), opt("x", "integer"), opt("y", "integer"), opt("seed", "integer")},
		"KaijuTerrainMatch":    {field("matched", "boolean"), opt("tile", "string"), opt("candidates", "string[]"), opt("message", "string")},
		"KaijuSpriteSample":    {field("id", "string"), field("clip", "string"), field("time", "number")},
		"KaijuDialogueOpen":    {opt("path", "string")},
		"KaijuDialogueRead":    {opt("path", "string"), opt("document", "table")},
		"KaijuDialoguePreview": {opt("path", "string"), opt("document", "table"), opt("node", "string"), opt("choice", "string"), opt("locale", "string"), opt("flags", "table<string, boolean>")},
		"KaijuDialogueSave":    {opt("path", "string"), opt("revision", "string"), field("document", "table")},
		"KaijuDialogueImport":  {field("script", "string")},
		"KaijuSpriteRig":       {field("id", "string"), opt("rig", "table"), opt("options", "KaijuRigOptions"), opt("mesh", "KaijuRigMeshEdit")},
		"KaijuRigMeshEdit":     {field("id", "string"), opt("layer", "string"), opt("region", "string"), opt("columns", "integer"), opt("rows", "integer"), opt("autoWeight", "boolean"), opt("normalize", "boolean"), opt("paint", "KaijuRigStroke[]")},
		"KaijuRigStroke":       {field("vertex", "integer"), field("bone", "string"), field("weight", "number")},
		"KaijuRigOptions":      {opt("clip", "string"), opt("time", "number"), opt("pose", "string"), opt("blendClip", "string"), opt("blend", "number"), opt("additiveClip", "string"), opt("additive", "number"), opt("parameters", "table<string, number>")},
		"KaijuTile":            {field("id", "string"), field("name", "string"), field("region", "string"), field("pivot", "number[]"), opt("offset", "number[]"), opt("allowRotate", "boolean"), opt("allowFlipX", "boolean"), opt("allowFlipY", "boolean"), opt("metadata", "table"), opt("collision", "string"), opt("terrain", "string"), opt("neighbors", "table"), opt("weight", "integer"), opt("clip", "string")},
		"KaijuShape2D":         {field("kind", "'rectangle'|'circle'|'capsule'|'polygon'|'edge'|'chain'"), opt("center", "number[]"), opt("size", "number[]"), opt("radius", "number"), opt("height", "number"), opt("points", "number[][]")},
		"KaijuQuery2D":         {opt("point", "number[]"), opt("from", "number[]"), opt("to", "number[]"), opt("min", "number[]"), opt("max", "number[]"), opt("tolerance", "number")},
		"KaijuLighting2D":      {field("point", "number[]"), opt("layer", "integer"), opt("normal", "number[]")},
		"KaijuTraceShape":      {field("id", "string"), opt("threshold", "integer"), opt("tolerance", "number")},
		"KaijuTilePoint":       {field("x", "integer"), field("y", "integer")},
		"KaijuTileCell":        {field("x", "integer"), field("y", "integer"), field("tile", "string"), opt("rotation", "integer"), opt("flipX", "boolean"), opt("flipY", "boolean")},
		"KaijuTileInspect":     {field("id", "string"), field("x", "integer"), field("y", "integer")},
		"KaijuTileCopy":        {field("id", "string"), field("from", "KaijuTilePoint"), field("to", "KaijuTilePoint")},
		"KaijuTilePaint":       {field("id", "string"), opt("tool", "'brush'|'erase'|'rectangle'|'fill'|'move'|'duplicate'|'paste'|'clear'|'replace'|'line'|'ellipse'|'pattern'|'scatter'|'terrain'|'terrainErase'|'entity'|'convert'"), opt("seed", "integer"), opt("density", "integer"), opt("template", "string"), opt("tile", "string"), opt("stamp", "KaijuTileCell[]"), opt("x", "integer"), opt("y", "integer"), opt("path", "KaijuTilePoint[]"), opt("from", "KaijuTilePoint"), opt("to", "KaijuTilePoint"), opt("rotation", "integer"), opt("flipX", "boolean"), opt("flipY", "boolean")},
		"KaijuSpriteOpen":      {field("id", "string")},
		"KaijuSpriteSlice":     {field("mode", "'single'|'rect'|'grid'|'alpha'"), opt("rect", "integer[]"), opt("cell", "integer[]"), opt("margin", "integer[]"), opt("offset", "integer[]"), opt("spacing", "integer[]"), opt("trim", "boolean"), opt("threshold", "integer")},
		"KaijuSpriteRegion":    {field("id", "string"), field("name", "string"), field("source", "integer[]"), field("size", "integer[]"), field("trim", "integer[]"), field("pivot", "number[]"), opt("borders", "KaijuBorders"), opt("packed", "boolean")},
		"KaijuSpritePreview":   {opt("id", "string"), opt("texture", "string"), opt("path", "string"), field("slice", "KaijuSpriteSlice")},
		"KaijuSpriteSave":      {opt("id", "string"), opt("texture", "string"), opt("path", "string"), opt("revision", "string"), opt("slice", "KaijuSpriteSlice"), opt("regions", "KaijuSpriteRegion[]"), opt("layers", "KaijuSpriteLayer[]"), opt("variations", "KaijuVariation[]"), opt("clips", "KaijuFrameClip[]"), opt("tiles", "KaijuTile[]"), opt("tileShapes", "table<string, KaijuShape2D>"), opt("rig", "table"), opt("clearRig", "boolean"), opt("pixelsPerUnit", "number"), opt("confirmRemoved", "boolean"), opt("duplicate", "string"), opt("prefix", "string"), opt("start", "integer")},
		"KaijuInputBinding":    {opt("key", "string"), opt("button", "string"), opt("axis", "string"), opt("scale", "number"), opt("device", "integer"), opt("deadzone", "number")},
		"KaijuInputAction":     {field("name", "string"), field("bindings", "KaijuInputBinding[]"), opt("repeatDelay", "number"), opt("repeatInterval", "number")},
		"KaijuActionMap":       {field("actions", "KaijuInputAction[]")},
		"KaijuVFXSource":       {opt("path", "string"), opt("id", "string"), opt("variation", "string")},
		"KaijuVFXCreate":       {opt("path", "string"), opt("name", "string"), opt("preset", "string"), opt("recipe", "string"), opt("layer", "string"), opt("source", "string|table")},
		"KaijuVFXPatch":        {opt("layer", "string"), field("set", "table"), opt("revision", "string")},
		"KaijuVFXBakeSurface":  {field("layer", "string"), field("mesh", "string"), opt("revision", "string")},
		"KaijuVFXInspect":      {opt("path", "string"), opt("id", "string"), opt("variation", "string"), opt("layer", "string"), opt("source", "string|table")},
		"KaijuVFXProfile":      {opt("path", "string"), opt("id", "string"), opt("variation", "string"), opt("layer", "string"), opt("time", "number"), opt("solo", "string|string[]"), opt("moving", "boolean"), opt("trigger", "string"), opt("parameters", "table<string, number|number[]>")},
		"KaijuVFXBounds":       {opt("path", "string"), opt("id", "string"), opt("variation", "string"), opt("layer", "string"), opt("time", "number"), opt("times", "number[]"), opt("solo", "string|string[]"), opt("moving", "boolean"), opt("trigger", "string"), opt("parameters", "table<string, number|number[]>")},
		"KaijuVFXOptimize":     {field("layer", "string"), opt("time", "number"), opt("times", "number[]"), opt("moving", "boolean"), opt("trigger", "string"), opt("parameters", "table<string, number|number[]>"), opt("yaw", "number"), opt("pitch", "number"), opt("maxInstances", "integer"), opt("maxError", "number"), opt("maxMotionError", "number"), opt("revision", "string")},
		"KaijuVFXPlatform":     {field("platform", "'desktop'|'handheld'|'mobile'"), opt("revision", "string")},
		"KaijuVFXCompose":      {field("group", "string"), opt("path", "string"), opt("source", "string|table"), opt("preset", "string"), opt("layer", "string"), opt("revision", "string")},
		"KaijuVFXRecipe":       {field("layer", "string"), field("action", "'create'|'update'|'detach'"), opt("name", "string"), opt("revision", "string")},
		"KaijuVFXContext":      {opt("entity", "string"), opt("joint", "string"), opt("volume", "boolean"), opt("environment", "string")},
	}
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
		switch op.Name {
		case "operations.describe":
			options, result, optional = "KaijuOperation", "table", false
		case "project.validate":
			return []luaFunction{fn("kaiju.project.validate", "table")}
		case "stage.references":
			return []luaFunction{fn("kaiju.stage.references", "table")}
		case "playtest.results":
			options, result, optional = "KaijuPlaytestJob", "table", false
		case "sdk.search":
			options, result, optional = "KaijuSDKSearch", "table", false
		case "sdk.describe":
			options, result, optional = "KaijuSDKSymbol", "table", false
		case "stage.bounds":
			options, result, optional = "KaijuStageBounds", "table", false
		case "stage.query2d":
			options, result, optional = "KaijuQuery2D", "table", false
		case "stage.lighting2d":
			options, result, optional = "KaijuLighting2D", "table", false
		case "stage.trace_shape":
			options, result, optional = "KaijuTraceShape", "table", false
		case "stage.tile", "stage.connected_tiles":
			options, result, optional = "KaijuTileInspect", "table", false
		case "stage.tiles":
			options, result, optional = "KaijuID", "table", false
		case "stage.copy_tiles":
			options, result, optional = "KaijuTileCopy", "KaijuTileCell[]", false
		case "stage.paint_tiles", "stage.preview_tiles":
			options, result, optional = "KaijuTilePaint", "table", false
		case "stage.draw_order":
			options, result = "KaijuDrawOrder", "table[]"
		case "stage.arrange":
			options, result, optional = "KaijuArrange", "table", false
		case "stage.snap":
			options, result, optional = "KaijuSnap", "table", false
		case "stage.framing":
			options, result, optional = "KaijuFraming", "table", false
		case "stage.plan_collision", "stage.generate_collision":
			options, result, optional = "KaijuCollisionFit", "table", false
		case "atlas.preview":
			options, result, optional = "KaijuAtlas", "table", false
		case "atlas.pack":
			options, result, optional = "KaijuAtlas", "boolean", false
		case "sprite.preview_import":
			options, result, optional = "KaijuArtworkImport", "table", false
		case "sprite.apply_import":
			options, result, optional = "KaijuArtworkImport", "boolean", false
		case "sprite.terrain":
			options, result, optional = "KaijuTerrainPreview", "KaijuTerrainMatch", false
		case "sprite.sample":
			options, result, optional = "KaijuSpriteSample", "table", false
		case "sprite.rig":
			options, result, optional = "KaijuSpriteRig", "table", false
		case "sprite.open":
			options, result, optional = "KaijuSpriteOpen", "table", false
		case "dialogue.open":
			options, result, optional = "KaijuDialogueOpen", "table", false
		case "dialogue.validate":
			options, result, optional = "KaijuDialogueRead", "table", false
		case "dialogue.preview":
			options, result, optional = "KaijuDialoguePreview", "table", false
		case "dialogue.save":
			options, result, optional = "KaijuDialogueSave", "boolean", false
		case "dialogue.import_script":
			options, result, optional = "KaijuDialogueImport", "table", false
		case "dialogue.export_script":
			options, result, optional = "KaijuDialogueRead", "string", false
		case "sprite.preview":
			options, result, optional = "KaijuSpritePreview", "table", false
		case "sprite.save":
			options, result, optional = "KaijuSpriteSave", "boolean", false
		case "input.validate":
			options, result, optional = "KaijuActionMap", "table", false
		case "input.controls", "input.current":
			result = "table"
		case "extensions.list", "components.list", "animation.list":
			options, result = "KaijuList", "table[]"
		case "extensions.describe", "components.describe", "animation.get", "ui.remove":
			options, result, optional = "KaijuID", "table", false
		case "animation.clips":
			options, result, optional = "KaijuID", "table[]", false
		case "animation.sequence":
			options, result, optional = "KaijuID", "KaijuSequence", false
		case "animation.save_sequence":
			options, result, optional = "KaijuSequenceEdit", "KaijuSequence", false
		case "animation.sample_sequence":
			options, result, optional = "KaijuTime", "table[]", false
		case "animation.delete", "animation.remove_sequence":
			options, result, optional = "KaijuID", "boolean", false
		case "animation.create", "animation.set":
			options, result, optional = "KaijuTimeline", "table", false
		case "animation.sample", "animation.seek", "animation.remove_keyframe":
			options, result, optional = "KaijuTime", "table", false
		case "animation.keyframe":
			options, result, optional = "KaijuFrame", "table", false
		case "assets.plan_import":
			options, result, optional = "KaijuImport", "table", false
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
		case "viewport.configure":
			options, result, optional = "KaijuDisplayOptions", "table", false
		case "viewport.diagnostics":
			options, result, optional = "KaijuDiagnostics2D", "boolean", false
		case "viewport.display", "viewport.reset", "viewport.camera_status", "viewport.diagnostics_status":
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
		return []luaFunction{fn("kaiju.assets.list", "table[]", query)}
	case "history.list":
		op.Usage = "List existing private variations with kaiju.history.list()."
		return []luaFunction{fn("kaiju.history.list", "table[]")}
	case "session":
		return []luaFunction{fn("kaiju.session", "table")}
	case "selection":
		return []luaFunction{fn("kaiju.viewport.selection", "string[]")}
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
