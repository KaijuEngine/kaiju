package project

import (
	"bytes"
	"encoding/json"
	"testing"

	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/engine/stages"
	tween "kaijuengine.com/engine_entity_data/engine_entity_data_tween_transform"
)

// The release loader initializes typed bindings from a POD archive, unlike
// debug games that resolve the field map at runtime.
func TestTimelineArchive(t *testing.T) {
	p := Project{}
	p.ensureBuiltInEntityDataBindings()
	p.entityDataMap = map[string]*codegen.GeneratedType{}
	for i := range p.entityData {
		g := &p.entityData[i]
		p.entityDataMap[g.RegisterKey] = g
	}
	const clip = `{"name":"Lift","mode":"loop","speed":1,"autoplay":true,"keyframes":[{"time":0,"position":[1,0,0],"rotation":[0,0,0],"scale":[1,1,1],"interpolation":"linear"},{"time":2,"position":[1,4,0],"interpolation":"linear"}]}`
	binding := stages.EntityDataBinding{RegistraionKey: tween.TimelineBindingKey(), Fields: map[string]any{"Clip": clip}}
	stage := stages.Stage{Entities: []stages.EntityDescription{{Id: "lift", DataBinding: []stages.EntityDataBinding{binding}}}}
	raw, err := json.Marshal(stage.ToMinimized())
	if err != nil {
		t.Fatal(err)
	}
	packed, err := p.stageArchiveSerializer(nil, raw)
	if err != nil {
		t.Fatal(err)
	}
	var decoded stages.Stage
	if err := pod.NewDecoder(bytes.NewReader(packed)).Decode(&decoded); err != nil {
		t.Fatal(err)
	}
	bindings := decoded.Entities[0].RawDataBinding
	if len(bindings) != 1 {
		t.Fatal(bindings)
	}
	data, ok := bindings[0].(engine.EntityData)
	if !ok {
		t.Fatalf("decoded type %T", bindings[0])
	}
	e := engine.NewEntity(nil)
	data.Init(e, &engine.Host{})
	player := tween.TimelineFor(e)
	if player == nil || !player.Playing() || player.Duration() != 2 || player.Name() != "Lift" {
		t.Fatal(player)
	}
}
