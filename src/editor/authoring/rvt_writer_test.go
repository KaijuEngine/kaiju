package authoring

import (
	"encoding/json"
	"testing"

	response "kaijuengine.com/engine_entity_data/engine_entity_data_material"
)

func TestRVTWriterSettingsAuthoring(t *testing.T) {
	root := fixture(t)
	d := open(t, root, "")
	d.Name = "Projection"
	call(t, d, "stage.create", args{"name": "Overlay", "kind": "plane", "components": args{
		"terrainVT": args{"Receiver": false, "Writer": true, "MainPass": "from-volume", "SortPriority": 12, "SkipMips": 2, "MinCoverage": 3},
	}})
	if err := d.Save(); err != nil {
		t.Fatal(err)
	}
	d = open(t, root, "Projection")
	raw, err := json.Marshal(d.Stage.Entities[0].DataBinding[0].Fields)
	if err != nil {
		t.Fatal(err)
	}
	cfg := response.DefaultTerrainVT()
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.MainPass != "from-volume" || cfg.SortPriority != 12 || cfg.SkipMips != 2 || cfg.MinCoverage != 3 {
		t.Fatal("lost writer overrides", cfg)
	}
	for _, bad := range []args{{"MainPass": "unknown"}, {"SortPriority": -32769}, {"SkipMips": 8}, {"MinCoverage": -1}} {
		if _, err := d.Call("stage.set", args{"id": "Overlay", "components": args{"terrainVT": bad}}); err == nil {
			t.Fatal("accepted invalid writer settings", bad)
		}
	}
}
