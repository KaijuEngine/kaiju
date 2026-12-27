package publish

import (
	"encoding/json"
	ms "kaijuengine.com/editor/authoring/materialstudio"
	mt "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/matrix"
	"testing"
)

func TestWaterStageRoundTrip(t *testing.T) {
	root := newProject(t)
	d := openProject(t, root)
	m, err := mt.Grid(8, 8, 8, 8)
	if err != nil {
		t.Fatal(err)
	}
	s, err := mt.New("Basin", m)
	if err != nil {
		t.Fatal(err)
	}
	op := mt.DefaultOperation("water")
	op.Label, op.WaterMaterial = "Stream", "water"
	op.Points = []matrix.Vec3{{-4, 0, 0}, {4, 0, 0}}
	if err := s.Apply(op); err != nil {
		t.Fatal(err)
	}
	if _, err := Publish(d, &s.Doc); err == nil {
		t.Fatal("accepted unresolved material")
	}
	state, err := ms.FromPreset("terrain-water")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(struct{ Studio ms.State }{state})
	if err != nil {
		t.Fatal(err)
	}
	if err := d.WriteStudio(t.Context(), "Content/water.material", "water", "", raw); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(d.Files.Root, ""); err != nil {
		t.Fatal(err)
	}
	result, err := Publish(d, &s.Doc)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.WaterAssets) != 1 || len(result.Assets) != 1 || result.Sections != 1 || len(d.Stage.Entities[0].Children) != 2 {
		t.Fatalf("publish %+v", result)
	}
	body := &d.Stage.Entities[0].Children[1]
	id := body.Id
	if body.Name != "Stream" || body.Material != "water" || body.Mesh != result.WaterAssets[0] || len(body.DataBinding) != 0 {
		t.Fatal("incorrect Stage water child", body)
	}
	body.Position[2] = 3
	if err := d.Save(); err != nil {
		t.Fatal(err)
	}
	opened := openProject(t, root)
	loaded, err := mt.Open(opened.Files.Root, mt.DefaultPath("Basin"))
	if err != nil {
		t.Fatal(err)
	}
	op.WaterWidth = 3
	if err := loaded.OperationAction(0, "update", op); err != nil {
		t.Fatal(err)
	}
	updated, err := Publish(opened, &loaded.Doc)
	if err != nil {
		t.Fatal(err)
	}
	body = &opened.Stage.Entities[0].Children[1]
	if body.Id != id || body.Position.Z() != 3 || updated.WaterAssets[0] == result.WaterAssets[0] {
		t.Fatal("failed stable water edit", body)
	}
	if err := loaded.OperationAction(0, "hide", mt.Operation{}); err != nil {
		t.Fatal(err)
	}
	if _, err := Publish(opened, &loaded.Doc); err != nil || len(opened.Stage.Entities[0].Children) != 1 {
		t.Fatal("stale water child", err)
	}
}
