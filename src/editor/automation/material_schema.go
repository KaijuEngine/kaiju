package automation

import "kaijuengine.com/automation/session"

// Discovery describes the public Lua selectors and command arguments. The
// material operations validate conditional combinations against the draft.
func describeMaterial(d *session.Schema, op session.Operation) {
	selector := []luaField{opt("path", "string"), opt("id", "string"), opt("variation", "string"), opt("preset", "string")}
	name := field("name", "string")
	variation := field("variation", "string")
	profile := opt("profile", "string")
	p := []luaField{}
	d.Returns = "table"
	switch op.Name {
	case "material.library", "material.operations":
		p = []luaField{opt("query", "string")}
		if op.Name == "material.operations" {
			p = append(p, opt("domain", "'camera'"))
			d.Returns = "table[]"
		}
	case "material.clips":
		p = []luaField{field("mesh", "string")}
	case "material.style":
		p = selector
	case "material.validate":
		p = append(selector, opt("source", "table"))
	case "material.profile":
		p = append(selector, profile)
	case "material.open", "material.inspect":
		p = append(selector, opt("compact", "boolean"))
		d.Example = `return kaiju.` + op.Name + `{preset="vertex-toon",compact=true}`
	case "material.create":
		p = []luaField{opt("name", "string"), opt("preset", "string"), opt("source", "table")}
	case "material.current":
		p = []luaField{opt("compact", "boolean")}
	case "material.graph":
		p = append(selector, opt("scope", "string"))
	case "material.patch":
		p = []luaField{field("edits", "table[]")}
		d.ResultFields = []luaField{field("revision", "string"), field("changes", "table[]")}
	case "material.expose":
		p = []luaField{field("id", "string"), opt("scope", "string")}
	case "material.arrange":
		p = []luaField{opt("scope", "string"), opt("nodes", "string[]")}
	case "material.compile":
		p = append(selector, opt("backend", "'mesh'|'camera'|'glsl'|'wgsl'"), opt("stage", "string"), opt("pass", "string"))
		d.Defaults = Args{"backend": "mesh", "pass": "surface"}
	case "material.preview":
		p = []luaField{opt("variation", "string"), opt("mesh", "string"), opt("shadows", "boolean"), opt("ground", "boolean"), opt("pose", "table")}
		if op.Mode == "editor" {
			p = append(p, opt("rig", "string"), opt("node", "string"), opt("scope", "string"), opt("compare", "boolean"), opt("exposure", "number"), opt("playing", "boolean"), opt("speed", "number"))
		}
		d.Async = op.Mode == "editor"
	case "material.lock":
		p = []luaField{field("locks", "table[]")}
	case "material.unlock":
		p = []luaField{opt("locks", "table[]"), opt("all", "boolean")}
	case "material.variation", "material.discard":
		p = []luaField{name}
	case "material.variations":
		d.Returns = "table[]"
	case "material.compare":
		p = []luaField{variation, opt("against", "string"), opt("proposalRevision", "string")}
	case "material.accept":
		p = []luaField{variation, opt("paths", "string[]"), opt("proposalRevision", "string")}
	case "material.save":
		p = []luaField{opt("path", "string")}
	case "material.apply":
		p = []luaField{field("entity", "string"), opt("id", "string"), opt("path", "string")}
	case "material.bind":
		p = []luaField{field("entity", "string"), field("response", "string"), opt("component", "string"), opt("field", "string"), opt("min", "number"), opt("max", "number"), opt("remove", "boolean")}
	case "material.gallery":
		p = []luaField{opt("id", "string"), opt("path", "string"), opt("branch", "string")}
	case "material.fork", "material.share":
		p = []luaField{name, opt("description", "string"), opt("parent", "string"), opt("galleryRevision", "string")}
		if op.Name == "material.share" {
			p[0].Optional = true
			p = append(p, variation)
		}
	case "material.checkout":
		p = []luaField{field("branch", "string"), opt("merge", "boolean"), opt("paths", "string[]"), opt("blend", "number")}
	case "material.transplant":
		p = []luaField{field("branch", "string"), field("layer", "string")}
	case "material.generate":
		p = []luaField{opt("seed", "integer"), opt("ranges", "table"), opt("protect", "table[]")}
	case "material.paint":
		p = []luaField{field("mask", "table"), opt("mode", "string")}
	case "material.response":
		p = []luaField{opt("preset", "string"), opt("response", "table"), opt("lighting", "table")}
	case "material.sample":
		p = []luaField{field("input", "string"), field("value", "number")}
	case "material.audition":
		p = []luaField{opt("input", "string"), opt("value", "number")}
	case "material.trace":
		p = append(selector, opt("origin", "string"))
	case "material.probe", "material.gpu_profile", "material.overdraw":
		p = append(selector, opt("width", "integer"), opt("height", "integer"), opt("rig", "string"), opt("mesh", "string"), opt("exposure", "number"), opt("time", "number"), opt("eye", "number[]"), opt("lookAt", "number[]"), opt("pose", "table"), opt("shadows", "boolean"), opt("ground", "boolean"))
		if op.Name == "material.probe" {
			p = append(p, field("x", "integer"), field("y", "integer"), opt("origin", "string"), opt("differences", "boolean"))
		}
		if op.Name == "material.gpu_profile" {
			p = append(p, opt("frames", "integer"), opt("withoutLayer", "string"))
			d.Defaults = Args{"frames": 30}
		}
	case "material.quality":
		p = append(selector, profile)
	case "material.budget":
		p = []luaField{profile, field("budget", "table")}
	case "material.bake", "material.optimize":
		p = []luaField{profile, opt("recipe", "table"), opt("restore", "boolean"), opt("rebake", "boolean")}
	case "material.approve":
		p = []luaField{profile, opt("asset", "string"), opt("clear", "boolean")}
	case "material.publish":
		p = []luaField{field("path", "string")}
	}
	d.Parameters = p
	switch op.Name {
	case "material.operations", "material.library", "material.variations", "material.edits", "material.validate", "material.profile", "material.compile":
	default:
		d.Parameters = append(p, opt("revision", "string"))
	}
	if op.Effect == session.Command {
		d.Returns = "boolean"
	}
}
