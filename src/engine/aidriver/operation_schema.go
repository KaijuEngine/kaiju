package aidriver

import "kaijuengine.com/automation/session"

func describeOperation(op session.Operation) session.Schema {
	req := func(name, typ string) session.Field { return session.Field{Name: name, Type: typ} }
	opt := func(name, typ string) session.Field { return session.Field{Name: name, Type: typ, Optional: true} }
	d := session.Schema{Parameters: []session.Field{}, Returns: "table", Example: "return kaiju." + op.Name + "()"}
	id := req("id", "string")
	width, height := req("width", "integer"), req("height", "integer")
	frame := req("frame", "integer")
	switch op.Name {
	case "game.nav_overlay", "game.nav_overlay_status":
		if op.Name == "game.nav_overlay" {
			d.Parameters = overlayFields()
			d.Example = `return kaiju.game.nav_overlay{visible=true,tiles=true,clearance=true,xRay=true}`
		}
		d.ResultFields = []session.Field{req("visible", "boolean"), req("options", "table"), opt("primitives", "integer"), opt("truncated", "boolean"), opt("metrics", "table"), opt("probe", "table"), opt("error", "string")}
	case "game.navigation":
		d.ResultFields = []session.Field{req("enabled", "boolean"), opt("agents", "string[]"), opt("routes", "string[]"), opt("profiles", "table[]"), opt("defaultProfile", "string"), opt("silhouettes", "table"), opt("bindings", "table"), opt("streaming", "boolean"), opt("sectors", "table[]"), opt("pendingLayers", "integer"), opt("runtimeBytes", "integer"), opt("error", "string")}
		d.ResultFields = append(d.ResultFields, opt("budget", "integer"), opt("sectorSize", "integer"), opt("needed", "table[]"), opt("metrics", "table"))
	case "game.nav_status", "game.cancel_move", "game.move_to", "game.set_silhouette", "game.follow_route":
		d.Parameters = []session.Field{id}
		d.Example = "return kaiju." + op.Name + `{id="Walker"}`
		switch op.Name {
		case "game.nav_status":
			d.ResultFields = []session.Field{id, req("name", "string"), req("position", "number[]"), req("status", "string"), opt("profile", "string"), opt("goal", "number[]"), opt("velocity", "number[]"), opt("feet", "number[]"), opt("steering", "table"), opt("route", "table"), opt("remaining", "table[]")}
		case "game.move_to":
			d.Parameters = append(d.Parameters, req("goal", "number[]"), opt("profile", "string"))
			d.Example = `return kaiju.game.move_to{id="Walker",goal={5,0,2}}`
		case "game.set_silhouette":
			d.Parameters = append(d.Parameters, req("enabled", "boolean"))
			d.Example = `return kaiju.game.set_silhouette{id="Gate",enabled=false}`
		case "game.follow_route":
			d.Parameters = append(d.Parameters, req("route", "string"))
			d.Example = `return kaiju.game.follow_route{id="Walker",route="Patrol"}`
		}
	case "game.nav_probe":
		d.Parameters = []session.Field{req("start", "number[]"), req("goal", "number[]"), opt("profile", "string"), opt("budget", "integer")}
		d.Example = `return kaiju.game.nav_probe{start={1,0,2},goal={5,0,2}}`
	case "game.nav_polygons":
		d.Parameters = []session.Field{opt("profile", "string"), opt("min", "number[]"), opt("max", "number[]"), opt("offset", "integer"), opt("limit", "integer")}
	case "game.nav_stream":
		d.Parameters = []session.Field{req("sectors", "table[]")}
		d.Example = `return kaiju.game.nav_stream{sectors={{x=0,z=0}}}`
	case "game.state":
		d.ResultFields = []session.Field{frame, req("window", "table"), req("framebuffer", "table"), req("scale", "table"), req("focused", "boolean"), req("runtime", "number"), req("physics", "boolean"), req("coordinate_space", "string"), req("simulation", "table"), opt("camera", "table"), opt("gameplay", "table")}
	case "game.actions":
		d.ResultFields = []session.Field{frame, req("configured", "boolean"), req("actions", "table")}
	case "game.step", "game.pause", "game.resume":
		if op.Name == "game.step" {
			d.Parameters = []session.Field{opt("frames", "integer")}
			d.Defaults = session.Args{"frames": 1}
			d.Example = "return kaiju.game.step(1)"
		}
		d.ResultFields = []session.Field{frame, req("paused", "boolean"), req("step", "number"), req("seconds", "number")}
	case "game.audio":
		d.Parameters = []session.Field{opt("after", "integer"), opt("directAfter", "integer"), opt("id", "string"), opt("trigger", "string"), opt("limit", "integer")}
		d.ResultFields = []session.Field{req("backend", "string"), opt("mixer", "table"), req("sources", "table[]"), req("events", "table[]"), req("cursor", "integer"), req("historyLost", "boolean"), req("truncated", "boolean"), req("direct", "table")}
	case "game.audio_mix":
		d.Parameters = []session.Field{opt("music", "number"), opt("sound", "number"), opt("master", "number"), opt("reset", "boolean")}
		d.Example = "return kaiju.game.audio_mix{reset=true}"
	case "game.ui":
		d.Parameters = []session.Field{opt("asset", "string"), opt("instance", "integer"), opt("path", "string"), opt("after", "integer"), opt("limit", "integer")}
	case "game.input", "game.gamepad":
		d.Parameters = []session.Field{req("actions", "KaijuInputEvent[]"), opt("coordinate_space", "'framebuffer'|'window'"), opt("settle_frames", "integer")}
		d.Defaults = session.Args{"coordinate_space": spaceFramebuffer, "settle_frames": 0}
		d.Classes = map[string][]session.Field{"KaijuInputEvent": {req("type", "string"), opt("gesture", "string"), opt("sequence", "integer"), opt("momentum", "boolean"), opt("phase", "string"), opt("x", "number"), opt("y", "number"), opt("dx", "number"), opt("dy", "number"), opt("button", "string"), opt("key", "string"), opt("text", "string"), opt("hold_frames", "integer"), opt("frames", "integer"), opt("device", "integer"), opt("axis", "string"), opt("value", "number")}}
		d.ResultFields = []session.Field{frame, req("actions", "integer"), opt("warnings", "string[]")}
		d.Example = `return kaiju.game.input{actions={{type="key_press",key="Space"}}}`
		if op.Name == "game.gamepad" {
			d.Example = op.Usage
		}
	case "game.checkpoint":
		d.Parameters = []session.Field{req("name", "string"), opt("entities", "string[]"), opt("fields", "string[]"), opt("width", "integer"), opt("height", "integer"), opt("tick", "integer"), opt("region", "table"), opt("hud", "table")}
		d.Defaults = session.Args{"fields": []string{"active", "position", "rotation", "scale"}}
		d.ResultFields = []session.Field{width, height, req("tick", "integer"), req("step", "number"), req("entities", "table"), opt("camera", "table"), opt("hud", "table")}
		d.Example = `kaiju.game.pause() return kaiju.game.checkpoint{name="start"}`
	case "game.check_resolutions":
		d.Parameters = []session.Field{req("name", "string"), req("sizes", "KaijuWindowSize[]"), opt("entities", "string[]"), opt("fields", "string[]"), opt("hud", "table")}
		d.Classes = map[string][]session.Field{"KaijuWindowSize": {width, height}}
		d.ResultFields = []session.Field{req("passed", "boolean"), req("cases", "table[]")}
		d.Example = `kaiju.game.pause() return kaiju.game.check_resolutions{name="start",sizes={{width=960,height=540},{width=800,height=600}}}`
	case "game.hud":
		d.Parameters = []session.Field{opt("minContrast", "number"), opt("margin", "number")}
		d.Defaults = session.Args{"minContrast": 4.5, "margin": 0}
		d.ResultFields = []session.Field{frame, width, height, req("passed", "boolean"), req("checked", "integer"), req("failures", "table[]"), req("warnings", "table[]")}
	case "game.inspect_entity", "game.assert_entity", "game.assert_visible":
		d.Parameters = []session.Field{opt("id", "string"), opt("name", "string")}
		d.ResultFields = []session.Field{id, req("name", "string"), req("active", "boolean"), req("activeDrawings", "integer"), req("drawings", "table[]"), req("warnings", "string[]")}
		d.Example = `return kaiju.game.inspect_entity{name="Hero"}`
		switch op.Name {
		case "game.assert_entity":
			d.Parameters = append(d.Parameters, opt("active", "boolean"), opt("activeDrawings", "integer"), opt("rendered", "boolean"))
			d.Example = `return kaiju.game.assert_entity{name="Hero",active=true}`
		case "game.assert_visible":
			d.Parameters = append(d.Parameters, opt("minimumPixels", "integer"), opt("maximumPixels", "integer"))
			d.Example = `kaiju.game.pause() return kaiju.game.assert_visible{name="Hero",minimumPixels=1}`
		}
		if op.Name != "game.inspect_entity" {
			d.Parameters = append(d.Parameters, opt("region", "table"), opt("tolerance", "integer"))
			d.ResultFields = append(d.ResultFields, opt("changedPixels", "integer"))
			d.Defaults = session.Args{"tolerance": 2}
		}
	case "game.resize":
		d.Parameters = []session.Field{width, height, opt("settle_frames", "integer"), opt("preview", "boolean")}
		d.ResultFields = []session.Field{frame, width, height}
		d.Example = "return kaiju.game.resize{width=1280,height=720}"
	case "game.record":
		d.Parameters = []session.Field{req("callback", "function")}
		d.Example = `return kaiju.game.record(function() kaiju.game.step(1) end)`
		d.Returns = "table[]"
	case "game.quit":
		d.Returns = "boolean"
	case "game.list", "components.list":
		d.Parameters = []session.Field{opt("query", "string"), opt("limit", "integer")}
		d.Returns = "table[]"
		if op.Name == "game.list" {
			d.Defaults = session.Args{"limit": 100}
		}
	case "components.describe", "game.entity":
		d.Parameters = []session.Field{id}
		d.Example = "return kaiju." + op.Name + "(kaiju.params())"
		if op.Name == "game.entity" {
			d.Example = `return kaiju.game.find("Player")`
		}
	case "game.timeline", "game.play", "game.pause_timeline", "game.stop_timeline", "game.seek":
		d.Parameters = []session.Field{id}
		d.Example = "return kaiju." + op.Name + `{id="Player"}`
		d.ResultFields = []session.Field{id, req("name", "string"), req("duration", "number"), req("time", "number"), req("playing", "boolean"), req("mode", "string"), req("speed", "number"), opt("clips", "string[]"), opt("error", "string")}
		switch op.Name {
		case "game.play":
			d.Parameters = append(d.Parameters, opt("clip", "string"))
			d.Example = `return kaiju.game.play{id="Player",clip="Open"}`
		case "game.seek":
			d.Parameters = append(d.Parameters, req("time", "number"))
			d.Example = `return kaiju.game.seek{id="Player",time=0.5}`
		}
	case "render.configure":
		d.Parameters = []session.Field{opt("rayTracing", "table"), opt("preset", "string"), opt("shadows", "table"), opt("skylight", "table"), opt("atmosphere", "table"), opt("reflections", "table"), opt("post", "table")}
		d.Example = `return kaiju.render.configure{preset="balanced"}`
	case "render.regression":
		d.Parameters = []session.Field{req("baseline", "table"), opt("frames", "integer"), opt("settle", "integer"), opt("budgets", "table"), opt("noise", "table"), opt("maxIncreasePercent", "number"), opt("requirePass", "boolean")}
		d.Defaults = session.Args{"frames": 30, "settle": 4, "maxIncreasePercent": 0, "requirePass": false}
		d.Example = `return kaiju.render.regression{baseline={gpuP95MS=8},maxIncreasePercent=10}`
	case "render.profile":
		d.Parameters = []session.Field{opt("frames", "integer"), opt("settle", "integer"), opt("budgets", "table")}
		d.Defaults = session.Args{"frames": 30, "settle": 4}
	}
	return d
}
