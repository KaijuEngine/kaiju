package authoring

import (
	"encoding/json"
	"strings"
	"testing"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	response "kaijuengine.com/engine_entity_data/engine_entity_data_material"
	"kaijuengine.com/matrix"
)

func TestTerrainVTStageAuthoring(t *testing.T) {
	root := fixture(t)
	d := open(t, root, "")
	d.Name = "Contact"
	state, err := ms.FromPreset("terrain-vt-receiver")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(struct{ Studio ms.State }{state})
	if err != nil {
		t.Fatal(err)
	}
	if err = d.WriteStudio(t.Context(), "Content/Stone.material", "stone", "", raw); err != nil {
		t.Fatal(err)
	}
	rock := call(t, d, "stage.create", args{"name": "Stone", "kind": "cube", "material": "stone", "components": args{"terrainVT": args{}}}).(args)
	fields := rock["components"].(args)["terrainVT"].(args)
	if fields["Volume"] != "Terrain" || fields["Writer"] != false || fields["Receiver"] != true || fields["Enabled"] != true ||
		fields["Minimum"] != (matrix.Vec3{-32, -16, -32}) || fields["Maximum"] != (matrix.Vec3{32, 16, 32}) {
		t.Fatalf("defaults: %#v", fields)
	}
	call(t, d, "stage.create", args{"name": "Ground", "kind": "plane", "components": args{"terrainVT": args{"Writer": true, "Receiver": false}}})
	if err = d.Save(); err != nil {
		t.Fatal(err)
	}
	d = open(t, root, "Contact")
	if d.Stage.Entities[0].DataBinding[0].RegistraionKey != response.TerrainVTKey() {
		t.Fatal("component identity")
	}
	validate := func(want string) {
		t.Helper()
		report, err := d.ValidateProject(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if want == "" {
			if !report.Valid || report.Materials != 1 || report.EditableMaterials != 1 {
				t.Fatalf("valid receiver rejected: %+v", report)
			}
			return
		}
		for _, issue := range report.Issues {
			if issue.Code == "terrainVT.binding" && strings.Contains(issue.Message, want) {
				return
			}
		}
		t.Fatalf("expected %q in %+v", want, report.Issues)
	}
	validate("")
	for _, bad := range []args{{"Minimum": matrix.Vec3{100, 0, 0}}, {"Volume": "  "}, {"Receiver": false}} {
		if _, err = d.Call("stage.set", args{"id": "Stone", "components": args{"terrainVT": bad}}); err == nil {
			t.Fatal("accepted invalid config", bad)
		}
	}
	call(t, d, "stage.set", args{"id": "Ground", "components": args{"terrainVT": args{"Maximum": matrix.Vec3{64, 16, 32}}}})
	validate("participants")
	call(t, d, "stage.set", args{"id": "Stone", "components": args{"terrainVT": args{"Maximum": matrix.Vec3{64, 16, 32}}}})
	validate("vtMin")
	call(t, d, "stage.set", args{"id": "Stone", "components": args{"terrainVT": args{"Enabled": false}}})
	validate("")
	if err = d.Save(); err != nil {
		t.Fatal(err)
	}
	d = open(t, root, "Contact")
	if d.Stage.Entities[0].DataBinding[0].Fields["Enabled"] != false {
		t.Fatal("lost enabled override")
	}
	for _, id := range []string{"Stone", "Ground"} {
		call(t, d, "stage.set", args{"id": id, "components": args{"terrainVT": args{"Enabled": true, "Maximum": matrix.Vec3{32, 16, 32}}}})
	}
	if err = d.Save(); err != nil {
		t.Fatal(err)
	}
	d = open(t, root, "Contact")
	validate("")
}
