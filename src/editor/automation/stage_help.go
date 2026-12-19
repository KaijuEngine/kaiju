package automation

import (
	"fmt"
	"strings"

	"kaijuengine.com/editor/authoring"
)

// Keep the operation index small. Resolve schemas only for a specific kind,
// or for the audio group. Names preserve their Lua spelling.
func stageHelp(query string) []Args {
	query = strings.TrimPrefix(query, "stage.create.")
	var topics []Args
	for _, kind := range authoring.StageKinds() {
		audio := kind == "sound" || kind == "music"
		if !strings.EqualFold(query, kind) && !(audio && query == "audio") {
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
		case "animationPlayer":
			example = "return s:create('animationPlayer',{fields={Default='Open'},components={animationClip={Name='Open',Clip=kaiju.params().asset}}})"
			spec["notes"] = "Assign .kanim clips and target slots on this entity or descendants. Nested players have their own scope. Self is implicit."
		case "animationClip":
			example = "return s:create('animationClip',{parent=kaiju.params().player,fields={Name='Open',Clip=kaiju.params().asset}})"
			spec["notes"] = "Use a unique name within the player and an imported Animation asset. Add more named clips on child entities."
		case "animationTarget":
			example = "return s:create('animationTarget',{parent=kaiju.params().player,fields={Slot='Lid',Target=kaiju.params().lid}})"
			spec["notes"] = "Use a unique slot within the nearest player. Component optionally requires a component ID on the target."
		case "mesh", "template":
			example = fmt.Sprintf("return s:create(%q,{%s=kaiju.params().asset})", kind, kind)
			if kind == "mesh" {
				spec["notes"] = "Keep scenery editable with a named entity per object. For procedural meshes, export a GLB with KaijuMeshSet.Serialize in the game project, review assets.plan_import, then use assets.import and assets.place_model. Use stage.bounds and capture to check placement."
			}
		case "sound":
			example = "return s:create('sound',{name='KeyCue',fields={SoundId='Content/key.wav',Trigger='key',Volume=0.7}})"
			spec["notes"] = "Use an imported Sound asset. Radius 0 is global. With stageaudio imported from kaijuengine.com/engine_entity_data/engine_entity_data_audio, call stageaudio.Trigger(entity, \"key\") in Go. Leave Trigger blank for autoplay."
		case "music":
			example = "return s:create('music',{fields={MusicId='Content/score.ogg',Loop=true,Volume=0.3}})"
			spec["notes"] = "Use an imported Music asset. An empty Trigger starts playback on load. Search help for assets.plan_import and assets.import for new clips."
		case "effect":
			spec["notes"] = "Parameters also accepts a Lua table with overrides for the assigned effect."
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
