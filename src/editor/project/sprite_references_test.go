package project

import (
	"encoding/json"
	"testing"

	"kaijuengine.com/engine/stages"
	sprite "kaijuengine.com/engine_entity_data/engine_entity_data_sprite"
)

func TestSpriteRegionReferences(t *testing.T) {
	p := guidProject(t)
	var stage stages.Stage
	for _, name := range []string{"left", "right"} {
		stage.Entities = append(stage.Entities, stages.EntityDescription{Id: name, Name: name, DataBinding: []stages.EntityDataBinding{
			{RegistraionKey: sprite.BindingKey(), Fields: map[string]any{"Sprite": "lights", "Region": name}},
		}})
	}
	data, err := json.Marshal(stage.ToMinimized())
	if err != nil {
		t.Fatal(err)
	}
	guidAsset(t, p, "Stage", "harbor", string(data), "")
	for id, n := range map[string]int{"lights": 2, "lights#region=left": 1, "lights#region=unknown": 0, "other#region=left": 0} {
		refs, err := p.FindReferences(id)
		if err != nil {
			t.Fatal(err)
		}
		if n == 0 && len(refs) != 0 || n > 0 && (len(refs) != 1 || len(refs[0].SubReference) != n || refs[0].SubReference[0].Name != "left") {
			t.Fatalf("%s: %+v", id, refs)
		}
	}
}
