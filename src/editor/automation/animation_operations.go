package automation

import "kaijuengine.com/automation/session"

// The original animation.create/get/keyframe/... operations keep editing
// inline transform timelines. These operations edit reusable clip assets.
var animationMethods = []method{
	table("animation.new", session.Draft, "kaiju.animation.new{name='Open',duration=1,fps=60} starts a private .kanim draft. Optional owner, tracks, markers and cues. Publish with animation.preview or animation.save last.", animationCall),
	table("animation.open", session.Draft, "kaiju.animation.open{path='Content/Open.kanim'} loads a saved clip into a private draft. Pass path or asset id, optionally owner.", animationCall),
	table("animation.current", session.Read, "kaiju.animation.current() returns the working draft, unsaved editor document or last headless preview, including clip, states and revision. Optional path or id reads a saved clip separately.", animationCall),
	table("animation.targets", session.Read, "kaiju.animation.targets{owner='Door'} lists editable targets, animatable component fields and callable Go events with typed arguments. Omit owner to list Stage entities.", animationCall),
	table("animation.patch", session.Draft, "kaiju.animation.patch{revision=r,operations={{op='key',channel={property='rotation',axis='x'},key={time=0,value=0}}}} changes a draft atomically. Track and index are zero-based. Use channel to find/create a track, omit index to append a cue or marker. End with animation.preview or animation.save.", animationCall),
	table("animation.evaluate", session.Read, "kaiju.animation.evaluate{time=0.5} returns sampled scalar values by track, before applying reference poses. Use time in seconds or frame. Optional path or asset id.", animationCall),
	table("animation.trace", session.Read, "kaiju.animation.trace{from=0,to=2,mode='pingpong',start=true} predicts ordered cue crossings in elapsed seconds without executing Go. Set start=true to include initial cues at zero. Optional path or id.", animationCall),
	table("animation.preview", session.Command, "kaiju.animation.preview{owner='Door',links={Knob=entityID},time=0.5,isolated=true} publishes the draft or scrubs the current preview without changing Stage or firing events. Pass links={} to clear temporary links. Accepts frame instead of time. Set loop=false for one pass. Live editor supports playing and autoKey. Queue last.", animationCall),
	table("animation.undo", session.Command, "kaiju.animation.undo{revision=r} undoes a clip edit and publishes the result without changing Stage history.", animationCall),
	table("animation.redo", session.Command, "kaiju.animation.redo{revision=r} redoes a clip edit and publishes the result without changing Stage history.", animationCall),
	table("animation.save", session.Save, "kaiju.animation.save{path='Content/Open.kanim'} queues a new clip or saves a copy. Omit path to update the opened asset. Requires save permission. Read action.id after commit. Assign separately.", animationCall),
	table("animation.assign", session.Edit, "kaiju.animation.assign{owner='Door',id=assetID,name='Open',links={Knob=entityID}} binds a saved clip to a Stage player. Optional links map slots to entity IDs. Save Stage separately.", animationCall),
}

var animationSignatures = map[string]struct {
	options, result string
	optional        bool
}{
	"animation.new":      {"KaijuAnimationNew", "KaijuAnimationDraft", false},
	"animation.open":     {"KaijuAnimationOpen", "KaijuAnimationDraft", false},
	"animation.current":  {"KaijuAnimationSource", "KaijuAnimationDraft", true},
	"animation.targets":  {"KaijuAnimationTargets", "table[]", true},
	"animation.patch":    {"KaijuAnimationPatch", "KaijuAnimationDraft", false},
	"animation.evaluate": {"KaijuAnimationEvaluate", "table", true},
	"animation.trace":    {"KaijuAnimationTrace", "table", true},
	"animation.preview":  {"KaijuAnimationPreview", "KaijuAnimationDraft", true},
	"animation.undo":     {"KaijuAnimationRevision", "KaijuAnimationDraft", false},
	"animation.redo":     {"KaijuAnimationRevision", "KaijuAnimationDraft", false},
	"animation.save":     {"KaijuAnimationSave", "table", true},
	"animation.assign":   {"KaijuAnimationAssignment", "table", false},
}

var animationClasses = map[string][]luaField{
	"KaijuAnimationNew":        {field("name", "string"), field("duration", "number"), opt("fps", "number"), opt("owner", "string"), opt("tracks", "KaijuAnimationTrack[]"), opt("markers", "KaijuAnimationMarker[]"), opt("cues", "KaijuAnimationCue[]")},
	"KaijuAnimationTrack":      {opt("target", "string"), opt("component", "string"), field("property", "string"), opt("axis", "string"), opt("mode", "'absolute'|'relative'"), opt("keys", "KaijuAnimationKey[]")},
	"KaijuAnimationKey":        {field("time", "number"), field("value", "number"), opt("interpolation", "'step'|'linear'|'in'|'out'|'inout'|'smooth'|'auto'|'cubic'"), opt("in", "number"), opt("out", "number")},
	"KaijuAnimationMarker":     {field("name", "string"), field("time", "number")},
	"KaijuAnimationCue":        {opt("target", "string"), field("component", "string"), field("event", "string"), field("time", "number"), opt("args", "any[]"), opt("reverse", "boolean")},
	"KaijuAnimationState":      {opt("locked", "boolean"), opt("muted", "boolean"), opt("solo", "boolean")},
	"KaijuAnimationDraft":      {field("revision", "string"), field("clip", "KaijuAnimationNew"), field("states", "KaijuAnimationState[]"), field("id", "string"), field("path", "string"), field("owner", "string"), opt("links", "table<string,string>"), field("dirty", "boolean"), field("canUndo", "boolean"), field("canRedo", "boolean"), field("time", "number"), field("playing", "boolean"), field("isolated", "boolean"), field("autoKey", "boolean"), field("loop", "boolean")},
	"KaijuAnimationSource":     {opt("path", "string"), opt("id", "string")},
	"KaijuAnimationOpen":       {opt("path", "string"), opt("id", "string"), opt("owner", "string")},
	"KaijuAnimationTargets":    {opt("owner", "string")},
	"KaijuAnimationPatch":      {field("revision", "string"), field("operations", "KaijuAnimationEdit[]")},
	"KaijuAnimationEdit":       {field("op", "'settings'|'key'|'removeKey'|'track'|'removeTrack'|'state'|'marker'|'removeMarker'|'cue'|'removeCue'|'move'|'duplicate'|'delete'|'ripple'|'stretch'"), opt("track", "integer"), opt("channel", "KaijuAnimationTrack"), opt("key", "KaijuAnimationKey"), opt("index", "integer"), opt("marker", "KaijuAnimationMarker"), opt("cue", "KaijuAnimationCue"), opt("state", "KaijuAnimationState"), opt("tracks", "integer[]"), opt("from", "number"), opt("to", "number"), opt("offset", "number"), opt("factor", "number"), opt("name", "string"), opt("duration", "number"), opt("fps", "number")},
	"KaijuAnimationEvaluate":   {opt("path", "string"), opt("id", "string"), opt("time", "number"), opt("frame", "integer"), opt("revision", "string")},
	"KaijuAnimationTrace":      {opt("path", "string"), opt("id", "string"), opt("from", "number"), opt("to", "number"), opt("start", "boolean"), opt("mode", "'once'|'loop'|'pingpong'"), opt("revision", "string")},
	"KaijuAnimationPreview":    {opt("owner", "string"), opt("links", "table<string,string>"), opt("time", "number"), opt("frame", "integer"), opt("playing", "boolean"), opt("isolated", "boolean"), opt("autoKey", "boolean"), opt("loop", "boolean"), opt("revision", "string")},
	"KaijuAnimationSave":       {opt("path", "string"), opt("revision", "string")},
	"KaijuAnimationAssignment": {field("owner", "string"), field("id", "string"), field("name", "string"), opt("links", "table<string,string>")},
	"KaijuAnimationRevision":   {field("revision", "string")},
}
