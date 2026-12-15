package project

import (
	"bytes"
	"encoding/json"
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/engine/stages"
	response "kaijuengine.com/engine_entity_data/engine_entity_data_material"
)

func TestResponseComponentArchive(t *testing.T) {
	p := Project{}
	p.ensureBuiltInEntityDataBindings()
	input, err := response.Update("", response.Binding{Response: "charge", Component: "game.Player", Field: "Power"}, false)
	if err != nil {
		t.Fatal(err)
	}
	binding := stages.EntityDataBinding{RegistraionKey: response.BindingKey(), Fields: map[string]any{"Bindings": input}}
	stage := stages.Stage{Entities: []stages.EntityDescription{{Id: "hero", DataBinding: []stages.EntityDataBinding{binding}}}}
	data, err := json.Marshal(stage.ToMinimized())
	if err != nil {
		t.Fatal(err)
	}
	packed, err := bindingsByID(p.entityData).stageArchiveSerializer(nil, data)
	if err != nil {
		t.Fatal(err)
	}
	var decoded stages.Stage
	if err := pod.NewDecoder(bytes.NewReader(packed)).Decode(&decoded); err != nil {
		t.Fatal(err)
	}
	h := &engine.Host{}
	h.WorkGroup().Init()
	e := h.NewEntity()
	var load engine.ComponentLoad
	if !load.Bind(h, e, decoded.Entities[0].RawDataBinding[0]) {
		t.Fatal("POD binding failed")
	}
	load.Finish(h)
	link, ok := engine.GetComponent[response.MaterialResponse](e)
	if !ok || link.Bindings != input {
		t.Fatal("lost response mapping")
	}
}
