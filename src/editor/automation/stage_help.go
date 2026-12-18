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
			spec["notes"] = "Parameters also accepts a Lua table with overrides for the assigned effect. Set Ordered2D=true, SortingLayer and Order for sprite-sorted particles and trails. Sprite and Region optionally replace the sheet for sprite layers."
		case "camera":
			example = "return s:create('camera',{name='Frame',fields={Type=1,IsMainCamera=true,ReferenceWidth=320,ReferenceHeight=180,PixelsPerUnit=20,FitMode=5,PixelPerfect=true,IntegerScale=true}})"
			spec["notes"] = "Orthographic FitMode values are 0 legacy, 1 expand, 2 preserve height, 3 preserve width, 4 crop and 5 letterbox. Inspect stage.framing at the intended output size."
		case "ui":
			example = "return s:create('ui',{name='Screen',fields={Document='Content/Line.kui'}})"
			spec["notes"] = "Set Document to a saved KUI asset. Data accepts a JSON object of properties. Target an element id with ui.ID.reveal, ui.ID.opacity or ui.ID.portrait in a sequence."
		case "shape2d":
			example = "return s:create('shape2d',{name='Hotspot',fields={Kind='circle',Radius=1,Priority=2}})"
			spec["notes"] = "Shape2D supports rectangle, circle, capsule, polygon, edge and chain. Points are local {x,y} pairs. Query shapes with stage.query2d even without a physics body."
		case "light2d":
			example = "return s:create('light2d',{name='Lamp',fields={Kind='point',Intensity=2,Radius=4,Layers='0,1',Shadows=true,Softness=.2}})"
			spec["notes"] = "Use global, point, cone or polygon with sprite-lit and sprite-normal materials. A polygon requires a polygon shape2d on this entity. Layers accepts comma-separated sorting layer numbers."
		case "occluder2d":
			example = "return s:create('occluder2d',{name='Screen',fields={Opacity=.8},components={shape2d={Kind='rectangle',Size={1,2}}}})"
			spec["notes"] = "Attach shape2d to block light from local emitters with Shadows enabled. Layers selects the receiving sorting layers."
		case "body2d":
			example = "return s:create('body2d',{name='Crate',fields={Kind='dynamic'},components={shape2d={Kind='rectangle',Size={1,1}}}})"
			spec["notes"] = "Attach shape2d on the same entity. Choose static, kinematic or dynamic. Use Layer and Mask bitfields, Trigger for sensors and OneWay for pass-through surfaces."
		case "tileCollider":
			example = "return s:create('tileCollider',{parent=kaiju.params().grid,components={tileLayer={Tileset='Content/Terrain.sprite'}}})"
			spec["notes"] = "Add to a tileLayer under a grid. Set CollisionOnly for a separate painted map. The tile collision key selects a shared shape, or solid for the full cell."
		case "grid":
			example = "return s:create('grid',{name='Map',fields={CellSize={1,1},Origin={0,0}}})"
			spec["notes"] = "Parent tileLayer entities directly to this grid. Cell (0,0) starts at Origin, with positive Y up."
		case "tileLayer":
			example = "return s:create('tileLayer',{name='Ground',parent=kaiju.params().grid,fields={Tileset='Content/Terrain.sprite'}})"
			spec["notes"] = "Choose a sprite with tiles from Sprite Studio. Use stage.paint_tiles for edits and stage.tile for inspection."
		case "sprite":
			example = "return s:create('sprite',{name='Portrait',fields={Sprite=kaiju.params().asset,Region=kaiju.params().region}})"
			spec["notes"] = "Use a sprite document and stable region ID, or Texture for a whole image. Set LayerName, SortingGroup and SortY to control overlap. Parallax defaults to {1,1} for world placement."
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
