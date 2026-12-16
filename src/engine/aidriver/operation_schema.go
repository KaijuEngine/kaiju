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
		d.Parameters = []session.Field{opt("after", "integer"), opt("id", "string"), opt("trigger", "string"), opt("limit", "integer")}
	case "game.audio_mix":
		d.Parameters = []session.Field{opt("music", "number"), opt("sound", "number"), opt("master", "number"), opt("reset", "boolean")}
		d.Example = "return kaiju.game.audio_mix{reset=true}"
	case "game.ui":
		d.Parameters = []session.Field{opt("asset", "string"), opt("instance", "integer"), opt("path", "string"), opt("after", "integer"), opt("limit", "integer")}
	case "game.input", "game.gamepad":
		d.Parameters = []session.Field{req("actions", "KaijuInputEvent[]"), opt("coordinate_space", "'framebuffer'|'window'"), opt("settle_frames", "integer")}
		d.Defaults = session.Args{"coordinate_space": spaceFramebuffer, "settle_frames": 0}
		d.Classes = map[string][]session.Field{"KaijuInputEvent": {req("type", "string"), opt("x", "number"), opt("y", "number"), opt("dx", "number"), opt("dy", "number"), opt("button", "string"), opt("key", "string"), opt("text", "string"), opt("hold_frames", "integer"), opt("frames", "integer"), opt("device", "integer"), opt("axis", "string"), opt("value", "number")}}
		d.ResultFields = []session.Field{frame, req("actions", "integer"), opt("warnings", "string[]")}
		d.Example = `return kaiju.game.input{actions={{type="key_press",key="Space"}}}`
		if op.Name == "game.gamepad" {
			d.Example = op.Usage
		}
	case "game.checkpoint":
		d.Parameters = []session.Field{req("name", "string"), opt("entities", "string[]"), opt("fields", "string[]"), opt("width", "integer"), opt("height", "integer"), opt("tick", "integer")}
		d.Defaults = session.Args{"fields": []string{"active", "position", "rotation", "scale"}}
		d.ResultFields = []session.Field{width, height, req("tick", "integer"), req("step", "number"), req("entities", "table"), opt("camera", "table")}
		d.Example = `kaiju.game.pause() return kaiju.game.checkpoint{name="start"}`
	case "game.resize":
		d.Parameters = []session.Field{width, height, opt("settle_frames", "integer")}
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
	case "game.timeline", "game.play", "game.pause_timeline", "components.describe", "game.entity":
		d.Parameters = []session.Field{id}
		d.Example = "return kaiju." + op.Name + "(kaiju.params())"
		if op.Name == "game.entity" {
			d.Example = `return kaiju.game.find("Player")`
		}
	case "game.seek":
		d.Parameters = []session.Field{id, req("time", "number")}
		d.Example = `return kaiju.game.seek{id="Player",time=0.5}`
	case "render.configure":
		d.Parameters = []session.Field{opt("rayTracing", "table"), opt("preset", "string"), opt("shadows", "table"), opt("skylight", "table"), opt("atmosphere", "table"), opt("reflections", "table"), opt("post", "table")}
		d.Example = `return kaiju.render.configure{preset="balanced"}`
	case "render.profile":
		d.Parameters = []session.Field{opt("frames", "integer"), opt("settle", "integer"), opt("budgets", "table")}
		d.Defaults = session.Args{"frames": 30, "settle": 4}
	}
	return d
}
