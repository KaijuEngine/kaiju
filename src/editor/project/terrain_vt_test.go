package project

import (
	"bytes"
	"encoding/json"
	"testing"

	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/engine/stages"
	response "kaijuengine.com/engine_entity_data/engine_entity_data_material"
	"kaijuengine.com/matrix"
)

func TestTerrainVTComponentArchive(t *testing.T) {
	p := Project{}
	p.ensureBuiltInEntityDataBindings()
	binding := stages.EntityDataBinding{RegistraionKey: response.TerrainVTKey(), Fields: map[string]any{"Volume": "Canyon", "Writer": true, "Receiver": false, "Enabled": true, "Minimum": matrix.Vec3{-2, -3, -4}, "Maximum": matrix.Vec3One()}}
	stage := stages.Stage{Entities: []stages.EntityDescription{{Id: "ground", DataBinding: []stages.EntityDataBinding{binding}}}}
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
	raw := decoded.Entities[0].RawDataBinding[0]
	config, ok := raw.(response.TerrainVT)
	if !ok {
		ptr, ok := raw.(*response.TerrainVT)
		if !ok {
			t.Fatalf("unexpected archived type %T", raw)
		}
		config = *ptr
	}
	if !config.WritesTerrainVT() || config.UsesDynamicTextures() || config.Volume != "Canyon" || config.Minimum.Z() != -4 {
		t.Fatal("writer settings", config)
	}
	config.Receiver = true
	if !config.UsesDynamicTextures() {
		t.Fatal("receiver failed to opt in")
	}
	config.Enabled = false
	if config.UsesDynamicTextures() || config.WritesTerrainVT() {
		t.Fatal("disabled component still active")
	}
}
