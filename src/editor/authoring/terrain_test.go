package authoring

import (
	"os"
	"path/filepath"
	"testing"

	"kaijuengine.com/engine/terrain"
	"kaijuengine.com/matrix"
)

func TestTerrainSamples(t *testing.T) {
	root := fixture(t)
	write(t, root, "Content/.kaiju.json", `{"id":"content","files":{"Hill.terrain":{"id":"terrain"}}}`)
	asset, err := terrain.NewAsset(terrain.TerrainConfig{Resolution: 2, WorldSize: matrix.NewVec2(10, 10), MaxHeight: 10}, []matrix.Float{0, 0, 10, 10})
	if err != nil {
		t.Fatal(err)
	}
	data, err := asset.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(root, "Content/Hill.terrain"), data, 0644); err != nil {
		t.Fatal(err)
	}
	d := open(t, root, "")
	center := call(t, d, "terrain.sample", args{"id": "Hill", "x": 0, "z": 0}).(args)
	if center["height"] != matrix.Float(5) || center["inside"] != true {
		t.Fatal(center)
	}
	obj := call(t, d, "stage.create", args{"kind": "terrain", "position": []any{0, 2, 8}, "fields": args{"Id": "terrain"}}).(args)
	sample := call(t, d, "terrain.sample", args{"id": obj["id"], "x": 0, "z": 8}).(args)
	if sample["height"] != matrix.Float(7) || sample["inside"] != true || len(sample["weights"].([]matrix.Float)) == 0 {
		t.Fatal(sample)
	}
	out := call(t, d, "terrain.sample", args{"id": "terrain", "x": 16, "z": 0}).(args)
	if out["inside"] != false {
		t.Fatal(out)
	}
}
