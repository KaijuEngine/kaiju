package authoring

import (
	"kaijuengine.com/engine/systems/sequence"
	"kaijuengine.com/matrix"
	"reflect"
	"testing"
)

func TestSequenceRoundTripAndRebinding(t *testing.T) {
	root := fixture(t)
	d := open(t, root, "")
	owner := call(t, d, "stage.create", args{"kind": "entity", "name": "Director"}).(args)["id"].(string)
	child := call(t, d, "stage.create", args{"kind": "entity", "name": "Child", "parent": owner}).(args)["id"].(string)
	other := call(t, d, "stage.create", args{"kind": "entity", "name": "Other"}).(args)["id"].(string)
	doc := sequence.Document{Root: "shot", Clips: []sequence.Clip{
		{ID: "shot", Name: "Shot", Duration: 2, Mode: "once", Speed: 1, Children: []sequence.Child{{Target: child, Clip: "rise", Speed: 1}},
			Tracks: []sequence.Track{{Target: child, Property: "event", Keys: []sequence.Key{{Time: 1, Value: child}}}, {Target: other, Property: "transform.rotation", Keys: []sequence.Key{{Value: matrix.Vec3{0, 90, 0}}}}}},
		{ID: "rise", Name: "Rise", Duration: 2, Mode: "once", Speed: 1, Tracks: []sequence.Track{{Property: "transform.position", Keys: []sequence.Key{{Value: matrix.Vec3{}}, {Time: 2, Value: matrix.Vec3{0, 4, 0}}}}}},
	}}
	save := args{"id": owner, "document": doc}
	animate(t, d, "save_sequence", save)
	if err := d.Save(); err != nil {
		t.Fatal(err)
	}
	d = open(t, root, "")
	before := d.Clone()
	sample, err := d.AtTime(t.Context(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if call(t, sample, "stage.get", args{"id": child}).(args)["position"] != (matrix.Vec3{0, 2, 0}) || !reflect.DeepEqual(before.Stage, d.Stage) {
		t.Fatal("preview changed the authoring snapshot or failed to sample")
	}
	dup := call(t, d, "stage.duplicate", args{"id": owner, "name": "Copy"}).(args)
	copied := animate(t, d, "sequence", args{"id": dup["id"]}).(sequence.Document).Clips[0]
	target := copied.Children[0].Target
	if target == child || copied.Tracks[0].Target != target || copied.Tracks[0].Keys[0].Value != child || copied.Tracks[1].Target != other {
		t.Fatal("duplicated clip bindings", copied)
	}
	if _, err := d.find(target); err != nil {
		t.Fatal(err)
	}
	doc.Clips[0].Children[0].Target = other
	animate(t, d, "save_sequence", save)
	sample, err = d.AtTime(t.Context(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if call(t, sample, "stage.get", args{"id": other}).(args)["position"] != (matrix.Vec3{0, 2, 0}) {
		t.Fatal("rebind ignored")
	}
	call(t, d, "stage.set", args{"id": other, "locked": true})
	for _, id := range []string{other, "absent", "Other"} {
		doc.Clips[0].Children[0].Target = id
		if _, err := d.Animation("animation.save_sequence", save); err == nil {
			t.Fatal("accepted missing, unstable or locked target", id)
		}
	}
	saved := animate(t, d, "sequence", args{"id": owner}).(sequence.Document)
	if saved.Clips[0].Children[0].Target != other {
		t.Fatal("failed edits changed the document")
	}
	animate(t, d, "remove_sequence", args{"id": owner})
	if _, err := d.Animation("animation.sequence", args{"id": owner}); err == nil {
		t.Fatal("sequence retained after removal")
	}
}
