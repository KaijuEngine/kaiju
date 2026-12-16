package automation

import (
	"fmt"
	"strings"

	"kaijuengine.com/editor/authoring"
)

// Keep the operation index small. Resolve schemas only for a specific kind,
// or for one of the grouped searches. Names preserve their Lua spelling.
func stageHelp(query string) []Args {
	query = strings.TrimPrefix(query, "stage.create.")
	var topics []Args
	for _, kind := range authoring.StageKinds() {
		audio := kind == "sound" || kind == "music"
		gameplay := kind == "patrol" || kind == "cover" || kind == "waypoint" || kind == "pickup"
		if !strings.EqualFold(query, kind) && !(audio && query == "audio") && !(gameplay && query == "gameplay") {
			continue
		}
		spec, err := authoring.StageKindSpec(kind)
		if err != nil {
			topics = append(topics, Args{"name": kind, "error": err.Error()})
			continue
		}
		const stage = "local s=kaiju.stage.current() "
		example := fmt.Sprintf("return s:create(%q)", kind)
		switch kind {
		case "mesh", "template":
			example = fmt.Sprintf("return s:create(%q,{%s=kaiju.params().asset})", kind, kind)
		case "sound":
			example = "return s:create('sound',{name='KeyCue',fields={SoundId='Content/key.wav',Trigger='key',Volume=0.7}})"
			spec["notes"] = "Use an imported Sound asset. Radius 0 is global. With stageaudio imported from kaijuengine.com/engine_entity_data/engine_entity_data_audio, call stageaudio.Trigger(entity, \"key\") in Go. Leave Trigger blank for autoplay."
		case "music":
			example = "return s:create('music',{fields={MusicId='Content/score.ogg',Loop=true,Volume=0.3}})"
			spec["notes"] = "Use an imported Music asset. An empty Trigger starts playback on load. Search help for assets.plan_import and assets.import for new clips."
		case "patrol", "waypoint":
			example = "local g=s:create('patrol',{fields={Speed=2}}) local stop=s:create('waypoint',{parent=g,position=vec3(3,0,0),fields={Order=1}}) return {g.id,stop.id}"
		case "cover":
			example = "return s:create('cover',{fields={Size={3,1.5}}})"
		case "pickup":
			example = "return s:create('pickup',{fields={Kind='key',Radius=0.75}})"
		case "effect":
			spec["notes"] = "Parameters also accepts a Lua table with overrides for the assigned effect."
		}
		if gameplay {
			spec["notes"] = "See docs/examples/automation/patrol.lua and docs/engine/gameplay_components.md. In Go use gameplay.Route before moving a guard, cover.Box for obstacles, and patrol.Sees and patrol.Fan for matching sight tests and previews."
		}
		if strings.EqualFold(query, kind) {
			options := entityOptions()
			if kind == "template" {
				options = append(options, field("template", "string"))
			} else if kind == "mesh" {
				for i := range options {
					if options[i].Name == "mesh" {
						options[i].Optional = false
					}
				}
			}
			spec["options"] = options
		}
		spec["example"] = stage + example
		topics = append(topics, spec)
	}
	return topics
}
