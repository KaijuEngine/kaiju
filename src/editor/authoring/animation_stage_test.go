package authoring

import (
	"kaijuengine.com/editor/authoring/animationdoc"
	"kaijuengine.com/engine/systems/animation"
	"kaijuengine.com/matrix"
	"testing"
)

func TestAnimationWorkspaceParentLocalPose(t *testing.T) {
	d := open(t, fixture(t), "")
	p := call(t, d, "stage.create", args{"kind": "cube", "name": "Base", "rotation": matrix.Vec3{0, 0, 90}, "scale": matrix.Vec3{2, 2, 2}}).(args)
	child := call(t, d, "stage.create", args{"kind": "cube", "name": "Lid", "parent": p["id"], "position": matrix.Vec3{0, 2, 0}}).(args)
	call(t, d, "stage.create", args{"kind": "cube", "name": "Background"})
	m, err := animationdoc.NewDraft(animation.Clip{Name: "Lift", Duration: 2, Tracks: []animation.Track{
		{Property: "rotation", Axis: "z", Keys: []animation.Key{{Value: -90}}},
		{Target: "Lid", Property: "position", Axis: "x", Keys: []animation.Key{{Value: 1}}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	links := map[string]string{"Lid": child["id"].(string)}
	view, err := d.AnimationAt(t.Context(), "Base", m, 1, true, links)
	if err != nil {
		t.Fatal(err)
	}
	lid, _ := view.find("Lid")
	original, _ := d.find("Lid")
	if got := lid.transform().WorldPosition(); got.Subtract(matrix.Vec3{4, 0, 0}).Length() > .001 {
		t.Fatal("unexpected world pose", got)
	}
	if original.get().Position != (matrix.Vec3{0, 2, 0}) || d.Stage.Entities[1].Mesh == "" || view.Stage.Entities[1].Mesh != "" {
		t.Fatal("preview not isolated")
	}
	a := AnimationAsset{Model: m, Path: "Content/Lift.kanim"}
	if _, err = a.Save(t.Context(), d); err != nil {
		t.Fatal(err)
	}
	if err = d.AssignAnimation("Base", a.ID, "Lift", links); err != nil {
		t.Fatal(err)
	}
	if err = d.AssignAnimation("Base", a.ID, "Lift", links); err != nil {
		t.Fatal(err)
	}
	targets, err := d.AnimationTargets(t.Context(), "Base")
	if err != nil || len(targets) != 2 || targets[1].ID != links["Lid"] || targets[1].Fields[0].Value < .999 {
		t.Fatal(targets, err)
	}
	if err = d.AssignAnimation("Base", a.ID, "Other", map[string]string{"Other": "Missing"}); err == nil {
		t.Fatal("accepted missing entity")
	}
	if len(d.Stage.Entities[0].Children) != 1 {
		t.Fatal("failed assignment mutated Stage")
	}
}
