package authoring

import (
	"reflect"
	"testing"

	"kaijuengine.com/matrix"
)

func TestMergeConcurrentEdits(t *testing.T) {
	base := &Document{}
	create := func(d *Document, name string) string {
		return call(t, d, "stage.create", args{"name": name}).(args)["id"].(string)
	}
	a, b := create(base, "A"), create(base, "B")
	current, proposal := base.Clone(), base.Clone()
	call(t, current, "stage.set", args{"id": a, "name": "Renamed"})
	call(t, proposal, "stage.set", args{"id": a, "position": []any{1, 2, 3}})
	call(t, proposal, "stage.delete", args{"id": b})
	c := create(proposal, "C")
	d := create(current, "D")
	want := map[string][]string{"added": {c}, "modified": {a}, "removed": {b}}
	if diff := Changes(base, proposal); !reflect.DeepEqual(want, diff) {
		t.Fatalf("diff %v", diff)
	}
	merged, err := Merge(base, proposal, current, nil)
	if err != nil {
		t.Fatal(err)
	}
	root := merged.Stage.Entities
	if len(root) != 3 || root[0].Name != "Renamed" || root[0].Position != (matrix.Vec3{1, 2, 3}) || root[1].Id != d || root[2].Id != c {
		t.Fatal(root)
	}
	call(t, merged, "stage.set", args{"id": a, "name": "Merged"})
	if current.Stage.Entities[0].Name != "Renamed" || proposal.Stage.Entities[0].Name != "A" {
		t.Fatal("merge modified input")
	}
	selective, err := Merge(base, proposal, current, []string{a})
	if err != nil {
		t.Fatal(err)
	}
	if len(selective.Stage.Entities) != 3 || selective.Stage.Entities[1].Id != b || selective.Stage.Entities[2].Id != d {
		t.Fatal(selective.Stage)
	}
	if _, err = Merge(base, proposal, current, []string{d}); err == nil {
		t.Fatal("unknown selection accepted")
	}
	call(t, current, "stage.set", args{"id": a, "position": []any{4, 5, 6}})
	if _, err = Merge(base, proposal, current, nil); err == nil {
		t.Fatal("overlapping edits accepted")
	}
	call(t, current, "stage.set", args{"id": b, "name": "Changed"})
	if _, err = Merge(base, proposal, current, []string{b}); err == nil {
		t.Fatal("removed edited entity")
	}
}

func TestMergeRejectsBrokenHierarchy(t *testing.T) {
	base := &Document{}
	a := call(t, base, "stage.create", args{"name": "A"}).(args)["id"].(string)
	b := call(t, base, "stage.create", args{"name": "B"}).(args)["id"].(string)
	current, proposal := base.Clone(), base.Clone()
	call(t, current, "stage.set", args{"id": a, "parent": b})
	call(t, proposal, "stage.set", args{"id": b, "parent": a})
	if _, err := Merge(base, proposal, current, nil); err == nil {
		t.Fatal("cycle accepted")
	}
	removal := base.Clone()
	call(t, removal, "stage.delete", args{"id": b})
	if _, err := Merge(base, removal, current, nil); err == nil {
		t.Fatal("orphan accepted")
	}
	parent := call(t, proposal, "stage.create", args{"name": "New parent"}).(args)["id"].(string)
	child := call(t, proposal, "stage.create", args{"name": "New child", "parent": parent}).(args)["id"].(string)
	if _, err := Merge(base, proposal, base, []string{child}); err == nil {
		t.Fatal("partial subtree accepted")
	}
	merged, err := Merge(base, proposal, base, []string{parent, child})
	if err != nil {
		t.Fatal(err)
	}
	if got := call(t, merged, "stage.get", args{"id": child}).(args)["parent"]; got != parent {
		t.Fatal(got)
	}
}

func TestMergeRejectsBrokenComponentLinks(t *testing.T) {
	base := &Document{}
	proposal := base.Clone()
	body := call(t, proposal, "stage.create", args{"kind": "rigidbody"}).(args)["id"].(string)
	joint := call(t, proposal, "stage.create", args{"kind": "Box3DDistanceJoint", "fields": args{"ConnectedEntityId": body}}).(args)["id"].(string)
	if _, err := Merge(base, proposal, base, []string{joint}); err == nil {
		t.Fatal("missing referenced body accepted")
	}
	if _, err := Merge(base, proposal, base, nil); err != nil {
		t.Fatal(err)
	}
}
