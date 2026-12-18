package automation

import (
	"regexp"
	"strings"

	"kaijuengine.com/automation/session"
)

// The Lua and inspect APIs share the extension API's type definitions. Expand
// only the classes reachable from this operation, including nested options.
var className = regexp.MustCompile(`\bKaiju\w+`)

func describeOperation(op session.Operation) session.Schema {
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
	case "stage.framing":
		d.ResultFields = []luaField{id, field("position", "number[]"), field("min", "number[]"), field("max", "number[]"), field("viewport", "number[]"), field("safeArea", "number[]"), field("scale", "number"), field("spritePPU", "number")}
		d.Example = "return kaiju.stage.framing{camera='Frame',width=640,height=360}"
	case "stage.snap":
		d.ResultFields = []luaField{id, field("position", "number[]"), field("rotation", "number[]"), field("delta", "number[]"), field("guide", "number[]"), field("active", "boolean[]")}
		d.Example = "return kaiju.stage.snap{id=kaiju.params().id,grid={0.5,0.5}}"
	case "stage.arrange":
		d.Example = "return kaiju.stage.arrange{ids=kaiju.params().ids,operation='left'}"
	case "stage.draw_order":
		d.Example = "return kaiju.stage.draw_order{}"
	case "project.validate":
		d.ResultFields = []luaField{field("valid", "boolean"), field("stages", "integer"), field("templates", "integer"), field("entities", "integer"), field("components", "integer"), field("materials", "integer"), field("editableMaterials", "integer"), field("sourceRoundTrips", "string[]"), field("issues", "table[]")}
	case "stage.references":
		d.ResultFields = []luaField{field("valid", "boolean"), field("roles", "table"), field("issues", "table[]")}
	case "stage.save":
		d.Parameters = []luaField{opt("name", "string")}
		d.Returns = "boolean"
		d.Example = stage + `return s:save("Main")`
	case "assets.list":
		d.Parameters = []luaField{query, limit, opt("kind", "string")}
	case "assets.import":
		d.Parameters = classes["KaijuImport"]
		d.Returns = "boolean"
	case "assets.reimport":
		d.Parameters = append(classes["KaijuModelReview"], revision)
		d.Returns = "boolean"
	case "assets.set_texture_filter":
		d.Parameters = []luaField{id, field("mode", "'Nearest'|'Linear'|'Inherit'")}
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
	case "history":
		d.Parameters = []luaField{field("label", "string"), field("callback", "function")}
		d.Example = `return kaiju.history.transaction("Edit",function() return kaiju.stage.current():summary() end)`
	case "viewport.camera":
		d.Parameters = []luaField{opt("width", "integer"), opt("height", "integer")}
		d.Workspaces = []string{"stage", "lighting"}
		d.Example = "return kaiju.viewport.camera{width=1280,height=720}"
		d.Returns = "boolean"
	case "viewport.camera_status":
		d.Workspaces = []string{"stage", "lighting"}
	case "viewport.diagnostics":
		d.RequiredWorkspace = "stage"
		d.Parameters = []luaField{field("mode", "'order'|'overdraw'|'batches'|'atlas'|'geometry'|'collision'|'lights'|'off'")}
		d.Example = "return kaiju.viewport.diagnostics{mode='atlas'}"
		d.Returns = "boolean"
	case "viewport.diagnostics_status":
		d.RequiredWorkspace = "stage"
		d.Returns = "table"
		d.ResultFields = []luaField{field("mode", "string"), field("batches", "integer"), field("transparent", "integer"), field("bindingChanges", "integer"), field("instances", "integer"), field("vertices", "integer"), field("triangles", "integer"), field("textures", "integer"), field("textureChanges", "integer"), field("coveredSamples", "integer"), field("meanCoverage", "number"), field("peakCoverage", "integer"), field("incomplete", "boolean"), field("outlines", "integer"), field("edges", "integer"), field("layer", "integer"), field("probe", "number[]"), opt("lights", "table[]"), opt("rows", "table[]")}
		d.ResultFields = append(d.ResultFields, opt("cursorBatches", "integer[]"))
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
