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
		navigation := strings.HasPrefix(kind, "Navigation") && query == "navigation"
		if !strings.EqualFold(query, kind) && !(audio && query == "audio") && !navigation {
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
		case "NavigationSettings":
			example = "return s:create('NavigationSettings',{name='Navigation',fields={DefaultProfile='walker',SectorSize=0,Budget=128}})"
			spec["notes"] = "Create exactly one settings component in a Stage with navigation. SectorSize zero disables streaming. Use a positive multiple of 16 to stream."
		case "NavigationProfile":
			example = "return s:create('NavigationProfile',{name='Walker profile',fields={Name='walker',Radius=.2,Height=1,Grade=1.1,Step=.11,Speed=2}})"
		case "NavigationSurface":
			example = "return s:create('cube',{scale={10,1,10},components={NavigationSurface={Role='walkable',Source='mesh'}}})"
			spec["notes"] = "Attach to a mesh or a static collider. Use navigation.bake_stage() to preview changes."
		case "NavigationCut", "NavigationSilhouette":
			example = fmt.Sprintf("return s:create(%q,{position={4,.5,2},scale={.4,2,4}})", kind)
			spec["notes"] = "The entity's world scale is the full box size. A static cut is permanent. Dynamic silhouettes accept fields.Owner as an entity ID and fields.Disabled to start open."
		case "NavigationLink":
			example = "local e=s:create('entity',{position={6,0,2}}) return s:create('NavigationLink',{position={4,0,2},fields={Target=e.id,Radius=.5,Bidirectional=true}})"
		case "NavigationAgent":
			example = "return s:create('NavigationAgent',{name='Walker',position={2,0,2},fields={Profile='walker'}})"
			spec["notes"] = "Use fields.Route for automatic movement or send game.move_to in Play."
		case "NavigationRoute":
			example = "local r=s:create('NavigationRoute',{name='Patrol'}) s:create('entity',{parent=r.id,position={1,0,2}}) s:create('entity',{parent=r.id,position={5,0,2}}) return r.id"
			spec["notes"] = "Child entities define stops in order."
		case "NavigationWater":
			example = "return s:create('NavigationWater',{scale={8,1,4},fields={Depth=2,Current={.1,0}}})"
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
		case "motion":
			example = "return s:create('motion',{name='Banner',fields={Id=kaiju.params().asset,Autoplay=true,Mode='inherit'}})"
			spec["notes"] = "Choose an imported .kmotion asset. Output='screen' draws an overlay. For Output='texture' attach motion to a mesh and choose Width, Height and zero-based Slot on its own material. Mode accepts inherit, once, loop or pingpong. StartTime is in seconds. Speed may be negative for reverse playback. Parameters replaces the table of overrides by parameter name (numbers, text, hex colors). Read the current table before editing. Omit a key to restore its default."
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
