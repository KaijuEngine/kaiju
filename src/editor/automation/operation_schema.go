package automation

import (
	"regexp"
	"strings"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor/automation/navlab"
)

// The Lua and inspect APIs share the extension API's type definitions. Expand
// only the classes reachable from this operation, including nested options.
var className = regexp.MustCompile(`\bKaiju\w+`)

const virtualTextureModes = "'off'|'srgb'|'linear'|'normal'|'udim-srgb'|'udim-linear'|'udim-normal'"

func describeOperation(op session.Operation) session.Schema {
	if strings.HasPrefix(op.Name, "navigation.") {
		return navlab.Describe(op.Name)
	}
	classes := extensionClasses()
	d := session.Schema{Classes: map[string][]luaField{}}
	for _, f := range extensionSignatures(op) {
		d.Signatures = append(d.Signatures, session.Signature{Name: f.Name, Parameters: f.Parameters, Returns: f.Returns})
	}
	if len(d.Signatures) > 0 {
		sig := d.Signatures[0]
		d.Parameters, d.Returns = sig.Parameters, sig.Returns
		if len(sig.Parameters) == 1 && sig.Parameters[0].Name == "options" {
			d.Parameters = classes[sig.Parameters[0].Type]
		}
		if !strings.Contains(sig.Name, ":") && !op.Bind {
			args := []string{}
			for _, p := range sig.Parameters {
				if !p.Optional {
					args = append(args, "kaiju.params()."+p.Name)
				}
			}
			d.Example = "return " + sig.Name + "(" + strings.Join(args, ",") + ")"
		}
	}
	const stage = "local s=kaiju.stage.current() "
	id, name, revision := field("id", "string"), field("name", "string"), field("revision", "string")
	query, limit := opt("query", "string"), opt("limit", "integer")
	switch op.Name {
	case "terrain.inspector", "terrain.set_tool", "terrain.tool_action":
		d.RequiredWorkspace = "mesh-terrain"
		switch op.Name {
		case "terrain.inspector":
			d.Example = "return kaiju.terrain.inspector()"
			d.ResultFields = []luaField{id, revision, field("documentRevision", "string"), field("tool", "string"), field("layer", "integer"), field("operation", "integer"), field("loaded", "boolean"), field("trial", "boolean"), field("replace", "boolean"), field("proposal", "boolean"), field("busy", "boolean"), field("controls", "string[]"), field("settings", "table"), opt("source", "table"), opt("raster", "table"), opt("point", "integer"), opt("species", "integer"), opt("pin", "integer"), field("foliageMode", "string"), field("candidates", "integer[]")}
			d.ResultFields = append(d.ResultFields, opt("speciesSettings", "KaijuTerrainSpecies"), field("path", "string"), field("dirty", "boolean"), opt("detail", "table"), opt("previewAction", "string"), opt("placement", "integer"), opt("vertex", "integer"), opt("face", "integer"), opt("sample", "integer"))
			d.ResultFields = append(d.ResultFields, opt("output", "integer"), opt("sourceChannel", "string"), field("workspace", "KaijuTerrainWorkspace"), field("presets", "table[]"))
		case "terrain.set_tool":
			d.Example = "local t=kaiju.terrain return t.set_tool{revision=t.inspector().revision,tool='heightSculpt',settings={radius=4}}"
		case "terrain.tool_action":
			d.Example = "local t=kaiju.terrain return t.tool_action{revision=t.inspector().revision,action='preview'}"
		}
	case "terrain.current", "terrain.review", "terrain.trial", "terrain.create", "terrain.open", "terrain.patch", "terrain.write", "terrain.spawn", "terrain.inspect", "terrain.undo", "terrain.redo":
		d.ResultFields = []luaField{id, name, revision, field("path", "string"), field("active", "integer"), field("vertices", "integer"), field("triangles", "integer"), field("placements", "integer"), field("layerCount", "integer"), field("dirty", "boolean")}
		switch op.Name {
		case "terrain.create":
			d.Example = "return kaiju.terrain.create{name='Ridge'}"
			d.Defaults = session.Args{"name": "Terrain", "width": 64, "depth": 64, "rows": 64, "columns": 64}
		case "terrain.patch":
			d.Example = "local t=kaiju.terrain local d=t.create() return t.patch{revision=d.revision,edits={{op='tool',tool='heightSculpt',center={0,0,0},radius=10,strength=3,falloff=1}}}"
		case "terrain.current", "terrain.open", "terrain.inspect", "terrain.review", "terrain.trial":
			d.ResultFields = append(d.ResultFields, opt("assetId", "string"))
			if op.Name == "terrain.current" || op.Name == "terrain.review" || op.Name == "terrain.trial" {
				d.RequiredWorkspace = "mesh-terrain"
			}
			metadata := field
			d.ResultFields = append(d.ResultFields, opt("water", "table[]"))
			d.ResultFields = append(d.ResultFields, opt("textureChannels", "string"), opt("channelTexelWidth", "number"))
			d.ResultFields = append(d.ResultFields, opt("runtimeVirtualTexture", "string"))
			d.ResultFields = append(d.ResultFields, opt("additionalVirtualTextures", "string[]"))
			d.ResultFields = append(d.ResultFields, opt("streamDistance", "number"), opt("hlodDistance", "number"), opt("hlodCellSize", "number"), opt("hlodEdgeLength", "number"))
			d.ResultFields = append(d.ResultFields, opt("hlodLevels", "KaijuTerrainHLODLevel[]"))
			if op.Name != "terrain.open" {
				// Paged inspection returns a detail page in place of the full stack.
				metadata = opt
			}
			d.ResultFields = append(d.ResultFields, metadata("presets", "table[]"), metadata("profiles", "table[]"), metadata("gridSize", "number"), metadata("outputChannels", "string"), metadata("base", "table"), metadata("material", "string"), metadata("collision", "boolean"), metadata("foliage", "KaijuTerrainSpecies[]"), metadata("foliageCounts", "table[]"), metadata("layers", "table[]"), metadata("channels", "string[]"), metadata("sections", "table[]"), metadata("pivot", "number[]"))
			if op.Name != "terrain.open" {
				d.ResultFields = append(d.ResultFields, opt("detail", "table"))
			}
		}
	case "terrain.apply", "terrain.accept", "terrain.discard", "terrain.preview", "terrain.show", "terrain.view", "terrain.pick", "terrain.set_view":
		d.RequiredWorkspace = "mesh-terrain"
		d.Undoable = op.Name == "terrain.apply" || op.Name == "terrain.accept"
		switch op.Name {
		case "terrain.view":
			d.ResultFields = []luaField{id, field("mode", "string"), field("modes", "string[]"), field("channel", "string"), field("channels", "string[]"), field("eye", "number[]"), field("target", "number[]"), field("yaw", "number"), field("pitch", "number"), field("zoom", "number"), field("width", "integer"), field("height", "integer"), field("ready", "boolean"), field("busy", "boolean"), field("trial", "boolean"), field("proposal", "boolean"), field("dirty", "boolean"), opt("bounds", "table")}
			d.ResultFields = append(d.ResultFields, field("rvtTarget", "integer"), field("rvtTargets", "string[]"), opt("runtimeVirtualTexture", "string"), opt("rvt", "table"), opt("building", "boolean"))
			d.ResultFields = append(d.ResultFields, field("foliageMainPass", "integer"), field("rvtFoliageWriters", "integer"), opt("status", "string"))
		case "terrain.pick":
			d.ResultFields = []luaField{field("hit", "boolean"), field("origin", "number[]"), field("direction", "number[]"), opt("point", "number[]"), opt("normal", "number[]"), opt("hitFace", "integer"), opt("face", "integer"), opt("section", "integer"), opt("barycentric", "number[]"), opt("weight", "number"), opt("distance", "number")}
			d.ResultFields = append(d.ResultFields, opt("indices", "integer[]"), opt("vertexNormal", "number[]"), opt("uv", "number[]"), opt("color", "number[]"), opt("weights", "table<string, number>"))
		}
	case "terrain.query":
		d.ResultFields = []luaField{revision, field("layer", "integer"), opt("subpriority", "integer"), field("min", "number[]"), field("max", "number[]"), field("points", "KaijuTerrainPoint[]")}
	case "terrain.sample":
		d.ResultFields = []luaField{field("position", "number[]"), field("normal", "number[]"), field("weights", "table<string, number>"), field("color", "number[]"), opt("uv", "number[]")}
	case "terrain.trace":
		d.ResultFields = []luaField{field("hits", "table[]"), field("count", "integer"), revision}
	case "terrain.place":
		d.Example = "return kaiju.terrain.place{assetId=kaiju.params().assetId,position=vec3(12,0,6)}"
		d.ResultFields = []luaField{field("root", "string"), field("asset", "string"), field("assets", "string[]"), field("sections", "integer"), field("foliage", "integer")}
		d.ResultFields = append(d.ResultFields, opt("weightMaps", "string[][]"), opt("waterAssets", "string[]"), opt("collisionAssets", "string[]"))
		d.ResultFields = append(d.ResultFields, opt("hlodAssets", "string[]"), opt("hlodAssetLevels", "integer[]"), opt("hlodWeightMaps", "string[][]"))
	case "terrain.compile":
		d.ResultFields = []luaField{field("ids", "string[]"), field("sections", "integer"), revision, opt("weightMaps", "string[][]"), opt("waterAssets", "string[]"), opt("collisionAssets", "string[]")}
		d.ResultFields = append(d.ResultFields, opt("hlodAssets", "string[]"), opt("hlodAssetLevels", "integer[]"), opt("hlodWeightMaps", "string[][]"))
	case "motion.current":
		d.Example = "return kaiju.motion.current()"
		d.ResultFields = []luaField{id, field("path", "string"), revision, field("draftRevision", "string"), field("editorRevision", "string"),
			field("drawing", "KaijuMotionCanvas"), field("time", "number"), field("playing", "boolean"), field("loop", "boolean"),
			field("dirty", "boolean"), field("selection", "string[]"), field("track", "string"), field("mode", "string"), field("scope", "string"), field("snap", "boolean"),
			field("panel", "string"), field("allTracks", "boolean"), field("pan", "number[]"), field("scale", "number"),
			field("autoKey", "boolean"), opt("key", "integer"), opt("moment", "string"), opt("event", "string"), field("tutorial", "KaijuMotionTutorial"),
			field("detail", "string"), field("detailIndex", "integer"), field("inputPage", "integer"), field("output", "table"),
			field("timelineStart", "number"), field("timelineSpan", "number"), field("timelineScroll", "integer"), field("collapsed", "string[]"),
			field("locked", "string[]"), field("hidden", "string[]"), field("solo", "string"), field("proposal", "boolean"), field("after", "boolean"), field("viewingChanges", "boolean"),
			field("linkedRevisions", "table<string, string>"), opt("proposalLinkedRevisions", "table<string, string>"),
			opt("proposedDrawing", "KaijuMotionCanvas"), opt("proposalChanges", "KaijuMotionChange[]"), opt("previewError", "string")}
	case "motion.workspace":
		d.Example = "local m=kaiju.motion; return m.workspace{editorRevision=m.current().editorRevision,fit=true}"
	case "motion.preview":
		d.Example = "return kaiju.motion.preview{time=.5,playing=false}"
	case "motion.bounds":
		d.Example = "return kaiju.motion.bounds{point={120,60},time=.5}"
		d.ResultFields = []luaField{id, field("time", "number"), field("min", "number[]"), field("max", "number[]"), field("visible", "boolean")}
	case "motion.timing":
		d.Example = "return kaiju.motion.timing()"
		d.ResultFields = []luaField{field("duration", "number"), field("fps", "number"), field("tracks", "table<string, table>"), field("moments", "table<string, number>"), field("events", "table<string, number>")}
	case "motion.list":
		d.Example = "return kaiju.motion.list()"
		d.ResultFields = []luaField{field("items", "table[]"), field("total", "integer")}
	case "motion.probe":
		d.Example = "return kaiju.motion.probe{name='Intro.mp4'}"
		d.ResultFields = []luaField{field("name", "string"), field("path", "string"), field("codec", "string"), field("width", "integer"), field("height", "integer"), field("fps", "number"), field("frames", "integer"), field("duration", "number"), field("bytes", "integer")}
	case "motion.status", "motion.cancel":
		d.Example = "return kaiju." + op.Name + "{jobId='...'}"
		d.ResultFields = []luaField{field("jobId", "string"), field("path", "string"), field("state", "string"), field("completed", "integer"), field("frames", "integer"), opt("error", "string")}
	case "motion.open":
		d.Example = `return kaiju.motion.open{name="Intro"}`
		d.ResultFields = []luaField{revision, opt("id", "string"), opt("path", "string"), opt("draftRevision", "string"), field("width", "integer"), field("height", "integer"), field("target", "string"), field("duration", "number")}
	case "motion.save":
		d.Example = `return kaiju.motion.save{name="Intro"}`
		d.ResultFields = []luaField{field("path", "string")}
	case "motion.export":
		d.Example = `return kaiju.motion.export{name="Intro.mp4",fps=30,frames=90}`
		d.ResultFields = []luaField{field("path", "string")}
	case "motion.validate":
		d.Example = `return kaiju.motion.validate{times={0,.5,1}}`
		d.ResultFields = []luaField{field("valid", "boolean"), field("frames", "table[]"), field("tracks", "integer"), field("width", "integer"), field("height", "integer"), field("duration", "number")}
	case "motion.profile":
		d.Example = `return kaiju.motion.profile{times={0,.5,1}}`
		d.ResultFields = []luaField{field("valid", "boolean"), field("frames", "KaijuMotionProfileFrame[]"), field("tracks", "integer"), field("width", "integer"), field("height", "integer"), field("duration", "number"), field("animated", "boolean"), field("procedural", "boolean")}
	case "motion.draw":
		d.Example = `return kaiju.motion.draw{width=640,height=360,parameters={goal=500},shapes={{id="dot",type="circle",radius=40,x=320,y=180}},tracks={{target="dot",property="x",from=320,to="$goal",duration=1}}}`
		d.ResultFields = []luaField{field("width", "integer"), field("height", "integer"), field("target", "string"), field("duration", "number"), opt("draftRevision", "string")}
	case "motion.inspect", "motion.play", "motion.pause", "motion.seek", "motion.set", "motion.animate", "motion.sample", "motion.patch", "motion.undo", "motion.redo", "motion.freeze":
		d.ResultFields = []luaField{field("time", "number"), field("duration", "number"), field("playing", "boolean"), field("speed", "number"), field("loop", "boolean"), field("pingPong", "boolean")}
		if op.Name != "motion.sample" {
			d.ResultFields = append(d.ResultFields, opt("id", "string"), opt("path", "string"), opt("revision", "string"), opt("draftRevision", "string"), opt("editorRevision", "string"))
		}
		switch op.Name {
		case "motion.patch":
			d.Example = `local m=kaiju.motion; return m.patch{revision=m.inspect().draftRevision,edits={{op="shape.update",id="dot",values={x=200}}}}`
		case "motion.freeze":
			d.Example = "local m=kaiju.motion; return m.freeze{revision=m.inspect().draftRevision,time=.5}"
		case "motion.undo", "motion.redo":
			d.Example = "return kaiju." + op.Name + "{revision=kaiju.motion.inspect().draftRevision}"
		case "motion.inspect":
			d.Example = "return kaiju.motion.inspect()"
			for i := range d.ResultFields {
				d.ResultFields[i].Optional = true
			}
			d.ResultFields = append(d.ResultFields, field("ready", "boolean"), opt("drawing", "KaijuMotionCanvas"))
		case "motion.sample":
			d.Example = "return kaiju.motion.sample{time=.5}"
			d.ResultFields = append(d.ResultFields, field("objects", "table<string, table>"))
		case "motion.animate":
			d.Example = `return kaiju.motion.animate{target="dot",property="opacity",from=0,to=1,duration=.5}`
		case "motion.set":
			d.Example = "return kaiju.motion.set{parameters={goal=550}}"
		case "motion.seek":
			d.Example = "return kaiju.motion.seek{time=.5}"
		case "motion.play":
			d.Example = "return kaiju.motion.play{speed=1,loop=true}"
		case "motion.pause":
			d.Example = "return kaiju.motion.pause()"
		}
	case "motion.path":
		d.Example = `return kaiju.motion.path{commands={{"M",0,0},{"L",30,40}},t=.5}`
		d.ResultFields = []luaField{field("length", "number"), field("point", "number[]"), field("tangent", "number[]")}
	case "motion.measure":
		d.Example = `return kaiju.motion.measure{text="Hello",size=24}`
		d.ResultFields = []luaField{field("width", "number"), field("height", "number")}
	case "sdk.search":
		d.Example = `return kaiju.sdk.search{query="dynamic mesh",limit=5}`
		d.Defaults = session.Args{"limit": 10}
		d.ResultFields = []luaField{field("total", "integer"), field("matches", "table[]")}
	case "sdk.describe":
		d.Example = `return kaiju.sdk.describe{symbol="rendering.MeshCache.DynamicMesh"}`
		d.ResultFields = []luaField{field("symbol", "string"), field("kind", "string"), field("importPath", "string"), field("signature", "string"), opt("doc", "string"), opt("members", "string[]"), field("file", "string"), field("line", "integer")}
	case "stage.create":
		d.Parameters = append([]luaField{field("kind", "string")}, classes["KaijuCreateOptions"]...)
		d.Example = stage + `return s:create("cube",{name="Box"})`
	case "stage.set":
		d.Parameters = append([]luaField{id}, entityOptions()...)
		d.Example = stage + `return s:get(kaiju.params().id):set{position=vec3(0,1,0)}`
	case "stage.duplicate", "stage.delete":
		d.Parameters = []luaField{id}
		d.Example = stage + "return s:get(kaiju.params().id):" + strings.TrimPrefix(op.Name, "stage.") + "()"
	case "stage.get", "assets.get":
		d.Parameters = []luaField{id}
		d.Example = stage + "return s:get(kaiju.params().id)"
		if op.Name == "assets.get" {
			d.Parameters = append(d.Parameters, opt("kind", "string"))
			d.ResultFields = append(d.ResultFields, opt("virtualTexture", virtualTextureModes), opt("udimAvailable", "boolean"), opt("udim", "table"), opt("udimError", "string"))
			d.Example = "return kaiju.assets.get(kaiju.params().id)"
		}
	case "stage.components":
		d.Parameters = []luaField{query, limit}
	case "stage.list":
		d.Example = stage + `return s:query{kind="cube",limit=10}`
	case "stage.summary":
		d.ResultFields = []luaField{name, id, field("count", "integer"), field("kinds", "table"), field("roots", "integer")}
		d.Example = stage + "return s:summary()"
	case "stage.bounds":
		d.ResultFields = []luaField{id, field("min", "number[]"), field("max", "number[]"), field("center", "number[]"), field("size", "number[]")}
		d.Defaults = session.Args{"descendants": true}
		d.Example = "return kaiju.stage.bounds{id=kaiju.params().id}"
	case "project.android_render":
		d.ResultFields = []luaField{field("percent", "integer")}
	case "project.set_android_render":
		d.Parameters = []luaField{field("percent", "integer")}
		d.Returns = "boolean"
	case "project.ppu":
		d.ResultFields = []luaField{field("pixelsPerUnit", "number")}
	case "rvt.open":
		d.ResultFields = classes["KaijuRVTSource"]
		d.Example = "return kaiju.rvt.open()"
	case "rvt.save":
		d.Example = "local a=kaiju.rvt.open() a.path='Content/Valley.rvt' a.settings.writerMode='gpu' a.settings.adaptive=true a.settings.compression=true return kaiju.rvt.save(a)"
	case "rvt.bake":
		d.Example = "local a=kaiju.rvt.open{path='Content/Valley.rvt'} return kaiju.rvt.bake{id=a.id,revision=a.revision,levels=2}"
	case "rvt.fit":
		d.Defaults = session.Args{"padding": 1}
		d.Example = "return kaiju.rvt.fit{id='Valley volume',selection={'Meadow'}}"
		d.ResultFields = []luaField{id, field("min", "number[]"), field("max", "number[]")}
	case "project.set_ppu":
		d.Parameters = []luaField{field("pixelsPerUnit", "number")}
		d.Returns = "boolean"
	case "project.validate":
		d.ResultFields = []luaField{field("valid", "boolean"), field("stages", "integer"), field("templates", "integer"), field("entities", "integer"), field("components", "integer"), field("materials", "integer"), field("editableMaterials", "integer"), field("sourceRoundTrips", "string[]"), field("issues", "table[]"), opt("warnings", "table[]")}
	case "stage.references":
		d.ResultFields = []luaField{field("valid", "boolean"), field("roles", "table"), field("issues", "table[]")}
	case "stage.save":
		d.Parameters = []luaField{opt("name", "string")}
		d.Returns = "boolean"
		d.Example = stage + `return s:save("Main")`
	case "compression.inspect", "compression.analyze", "compression.status", "compression.cancel", "compression.plan", "compression.compare", "compression.apply":
		d.Parameters = []luaField{opt("target", "string"), opt("id", "string"), opt("async", "boolean"), opt("offset", "integer"), limit, opt("jobId", "string"), opt("changes", "table[]"), opt("revision", "string")}
		d.Returns = "table"
		d.ResultFields = []luaField{opt("revision", "string"), opt("rows", "table[]"), opt("jobId", "string"), opt("state", "string"), opt("capture", "table"), opt("changes", "table[]")}
		if op.Name == "compression.apply" {
			d.Returns = "boolean"
			d.ResultFields = nil
		}
	case "assets.list":
		d.Parameters = []luaField{query, limit, opt("kind", "string")}
	case "assets.move":
		d.Example = "kaiju.assets.move{id=kaiju.params().id,folder='Content/World'}"
	case "assets.rename":
		d.Example = "kaiju.assets.rename{id=kaiju.params().id,name='Cliffs'}"
	case "assets.import":
		d.Parameters = classes["KaijuImport"]
		d.Returns = "boolean"
	case "assets.reimport":
		d.Parameters = append(classes["KaijuModelReview"], revision)
		d.Returns = "boolean"
	case "assets.always_package":
		d.Parameters = []luaField{}
		d.Returns = "table"
		d.ResultFields = []luaField{field("assets", "table[]"), field("warnings", "string[]")}
	case "assets.set_always_package":
		d.Parameters = []luaField{opt("id", "string"), opt("folder", "string"), field("enabled", "boolean")}
		d.Returns = "boolean"
	case "assets.set_texture_filter":
		d.Parameters = []luaField{id, field("mode", "'Nearest'|'Linear'|'Inherit'")}
		d.Returns = "boolean"
	case "assets.set_virtual_texture":
		d.Parameters = []luaField{id, field("mode", virtualTextureModes)}
		d.Returns = "boolean"
		d.Example = "kaiju.assets.set_virtual_texture{id=kaiju.params().id,mode='srgb'}"
	case "texture.meta":
		d.ResultFields = []luaField{
			field("id", "string"), field("path", "string"), field("name", "string"),
			field("width", "integer"), field("height", "integer"), field("filter", "string"), field("isSprite", "boolean"),
			opt("virtualTexture", virtualTextureModes), opt("udimAvailable", "boolean"), opt("udim", "table"), opt("udimError", "string"),
			field("pixelsPerUnit", "number"), field("pixelsPerUnitOverride", "number"), field("inheritsPixelsPerUnit", "boolean"),
			field("spriteCount", "integer"), field("sprites", "table[]"), field("animations", "table[]"), opt("nineSlice", "table"), opt("borderImageSlice", "string"),
		}
		d.Parameters = []luaField{opt("id", "string"), opt("path", "string")}
		d.Returns = "table"
	case "texture.plan_detect", "texture.detect_sprites":
		d.Parameters = []luaField{
			opt("id", "string"), opt("path", "string"),
			opt("mode", "'alpha'|'color'"), opt("alphaThreshold", "integer"),
			opt("autoCorner", "boolean"), opt("bgColor", "string|integer[]"),
			opt("tolerance", "integer"), opt("mergeDistance", "integer"),
			opt("minSize", "integer"), opt("padding", "integer"),
			opt("eightConnected", "boolean"), opt("prefix", "string"),
			opt("replace", "boolean"),
		}
		if op.Name == "texture.plan_detect" {
			d.Returns = "table"
		} else {
			d.Returns = "boolean"
		}
	case "texture.slice_grid":
		d.Parameters = []luaField{
			opt("id", "string"), opt("path", "string"),
			opt("cols", "integer"), opt("rows", "integer"),
			opt("cellWidth", "integer"), opt("cellHeight", "integer"),
			opt("offsetX", "integer"), opt("offsetY", "integer"),
			opt("paddingX", "integer"), opt("paddingY", "integer"),
			opt("skipEmpty", "boolean"), opt("prefix", "string"),
			opt("replace", "boolean"),
		}
		d.Returns = "boolean"
	case "texture.set_meta":
		d.Parameters = []luaField{
			opt("id", "string"), opt("path", "string"),
			opt("isSprite", "boolean"), opt("pixelsPerUnit", "number"),
			opt("spriteKey", "string"), opt("nineSlice", "table|boolean"),
			opt("sprites", "table[]"), opt("animations", "table[]"),
		}
		d.Returns = "boolean"
	case "texture.upsert_sprite":
		d.Parameters = []luaField{
			opt("id", "string"), opt("path", "string"),
			opt("key", "string"), opt("name", "string"),
			opt("x", "integer"), opt("y", "integer"),
			opt("width", "integer"), opt("height", "integer"),
			opt("pivot", "number[]"), opt("nineSlice", "table"),
		}
		d.Returns = "boolean"
	case "texture.delete_sprites", "texture.combine_sprites":
		d.Parameters = []luaField{opt("id", "string"), opt("path", "string"), field("keys", "string[]")}
		d.Returns = "boolean"
	case "texture.set_animation":
		d.Parameters = []luaField{
			opt("id", "string"), opt("path", "string"),
			field("name", "string"), opt("fps", "number"),
			opt("loop", "'loop'|'once'|'pingpong'"), opt("frames", "table"),
		}
		d.Returns = "boolean"
	case "texture.delete_animation":
		d.Parameters = []luaField{opt("id", "string"), opt("path", "string"), field("name", "string")}
		d.Returns = "boolean"
	case "input.save":
		d.Parameters = append(classes["KaijuActionMap"], revision)
		d.Returns = "boolean"
	case "input.controls", "ui.context", "ui.current", "ui.resume":
		d.Parameters = []luaField{}
		d.Returns = "table"
	case "input.current":
		d.Parameters = []luaField{}
		d.ResultFields = []luaField{revision, field("path", "string"), field("actions", "KaijuInputAction[]")}
	case "actions.run":
		d.Parameters = []luaField{id, opt("params", "table")}
		d.Example = `return actions.run("editor.runPlaytest",{profile="default"})`
		d.Returns = "boolean"
		d.Async = true
	case "actions.status":
		d.ResultFields = []luaField{id, field("state", "string"), opt("revision", "string"), opt("report", "string"), opt("error", "string")}
	case "playtest.results":
		d.Parameters = []luaField{field("jobId", "string")}
		d.Returns = "table"
		d.ResultFields = []luaField{field("jobId", "string"), field("state", "string"), field("report", "table"), field("final", "boolean"), field("checkpoints", "string[]"), field("captures", "table")}
	case "editor.state":
		d.Returns = "table"
		d.Parameters = []luaField{}
		d.ResultFields = []luaField{field("workspace", "string"), field("workspaces", "string[]"), field("stage", "table"), field("captures", "table"), opt("previewReady", "boolean"), opt("previewDirty", "boolean"), opt("camera", "table")}
		d.ResultFields = append(d.ResultFields, opt("viewportReady", "boolean"), opt("cameraReady", "boolean"), opt("playtestAllowed", "boolean"))
		d.ResultFields = append(d.ResultFields, opt("renderer", "string"), opt("rendererPreference", "string"))
	case "history":
		d.Parameters = []luaField{field("label", "string"), field("callback", "function")}
		d.Example = `return kaiju.history.transaction("Edit",function() return kaiju.stage.current():summary() end)`
	case "viewport.camera":
		d.Parameters = []luaField{opt("width", "integer"), opt("height", "integer"), opt("preset", "string")}
		d.RequiredWorkspace = "stage"
		d.Example = "return kaiju.viewport.camera{width=1280,height=720}"
		d.Returns = "boolean"
	case "viewport.camera_status":
		d.RequiredWorkspace = "stage"
	case "viewport.mode":
		d.Parameters = []luaField{field("mode", "'normal'|'unlit'|'profile'|'wireframe'")}
		d.Returns = "boolean"
		d.Example = `return kaiju.viewport.mode("normal")`
	case "viewport.frame_all":
		d.Returns = "boolean"
		d.Example = "return kaiju.viewport.frame_all()"
	case "render.camera_passes":
		d.Parameters = []luaField{}
		d.Returns = "table"
		d.Example = "return kaiju.render.camera_passes{}"
	case "render.settings":
		d.Parameters = []luaField{opt("platform", "string")}
		d.Returns = "table"
		d.ResultFields = []luaField{field("config", "table"), field("effective", "table"), field("bake", "table"), field("slotBytes", "integer"), field("stage", "string"), field("platform", "string"), field("reservedMiB", "integer"), field("virtualTextures", "table")}
		d.Example = "return kaiju.render.settings().virtualTextures"
	case "render.bake":
		d.Parameters = []luaField{opt("center", "number[]"), opt("platform", "string"), opt("remove", "boolean")}
		d.Returns = "table"
	case "render.save":
		d.Parameters = []luaField{}
		d.Returns = "boolean"
	case "ui.variations":
		d.Parameters = []luaField{}
		d.Returns = "table[]"
	case "ui.discard":
		d.Returns = "boolean"
	case "ui.share":
		d.Returns = "table"
	case "ui.library", "ui.capabilities":
		d.Parameters = []luaField{query}
		d.Returns = "table"
	case "ui.scenarios":
		d.Parameters = []luaField{opt("path", "string"), opt("name", "string")}
		d.Returns = "table"
		d.ResultFields = []luaField{revision, field("suiteRevision", "string"), opt("scenario", "table"), opt("scenarios", "table[]")}
	case "ui.undo", "ui.redo":
		d.Parameters = []luaField{revision}
		d.Returns = "table"
	case "ui.apply":
		d.Parameters = []luaField{revision, opt("data", "table")}
		d.Returns = "table"
		d.Undoable = true
	case "ui.preview", "ui.save", "ui.validate":
		d.Parameters = []luaField{opt("revision", "string"), opt("data", "table")}
		d.Returns = "table"
	case "vfx.replace":
		d.Parameters = []luaField{field("source", "table|string"), opt("revision", "string")}
	case "vfx.add":
		d.Parameters = []luaField{name, opt("recipe", "string"), opt("revision", "string")}
	case "vfx.remove":
		d.Parameters = []luaField{field("layer", "string"), opt("revision", "string")}
	case "vfx.variation", "vfx.discard", "vfx.share":
		d.Parameters = []luaField{name, opt("revision", "string")}
		d.Returns = "boolean"
	case "vfx.save":
		d.Parameters = []luaField{opt("path", "string"), opt("revision", "string")}
		d.Returns = "table"
	case "vfx.preview", "vfx.seek":
		d.Returns = "boolean"
		d.Parameters = []luaField{opt("time", "number"), opt("playing", "boolean"), opt("solo", "string|string[]"), opt("moving", "boolean"), opt("parameters", "table"), opt("trigger", "string")}
		if op.Name == "vfx.seek" {
			d.Parameters[0].Optional = false
		} else {
			d.Parameters = append(d.Parameters, opt("variation", "string"))
		}
		if op.Mode == "editor" {
			d.Parameters = append(d.Parameters, opt("resolution", "string"), opt("qualityPercent", "integer"), opt("overdraw", "boolean"))
		}
	case "vfx.gpu_profile":
		d.Parameters = []luaField{opt("frames", "integer")}
		d.Returns = "boolean"
	default:
		if strings.HasPrefix(op.Name, "material.") {
			describeMaterial(&d, op)
		}
	}
	var visit func(string)
	visit = func(typ string) {
		for _, name := range className.FindAllString(typ, -1) {
			if _, ok := d.Classes[name]; ok {
				continue
			}
			if fields, exists := classes[name]; exists {
				d.Classes[name] = fields
				for _, f := range fields {
					visit(f.Type)
				}
			}
		}
	}
	visit(d.Returns)
	for _, list := range [][]luaField{d.Parameters, d.ResultFields} {
		for _, p := range list {
			visit(p.Type)
		}
	}
	for i, sig := range d.Signatures {
		if sig.Returns == "any" {
			d.Signatures[i].Returns = d.Returns
		}
		for _, p := range sig.Parameters {
			visit(p.Type)
		}
	}
	return d
}
