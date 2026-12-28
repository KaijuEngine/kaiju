package data_binding_renderer

import (
	"testing"

	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/editor/codegen/entity_data_binding"
	material "kaijuengine.com/engine_entity_data/engine_entity_data_material"
)

func TestRVTWriterInspectorSettings(t *testing.T) {
	g := codegen.GeneratedTypeFromValue(material.TerrainVTKey(), material.TerrainVT{})
	d := &entity_data_binding.EntityDataEntry{}
	raw := map[string]any{"Asset": "one", "WriterAsset2": "two", "Writer": true, "Receiver": false, "MainPass": "from-volume", "SortPriority": -12, "SkipMips": 2, "MinCoverage": 4}
	if err := d.LoadSaved(g, 1, raw, true); err != nil {
		t.Fatal(err)
	}
	config := readTerrainVT(d)
	if config.Asset != "one" || config.WriterAsset2 != "two" || config.MainPass != "from-volume" || config.SortPriority != -12 || config.SkipMips != 2 || config.MinCoverage != 4 {
		t.Fatalf("missing inspector options: %+v", config)
	}
}
