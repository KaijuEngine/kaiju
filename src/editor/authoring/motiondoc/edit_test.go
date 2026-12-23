package motiondoc

import (
	"bytes"
	"testing"
)

func TestMotionEdits(t *testing.T) {
	raw := []byte(`{"version":1,"width":32,"height":32,"duration":2,"shapes":[{"type":"rect","id":"bar","height":3,"width":10},{"type":"group","id":"row","children":[]}]}`)
	d, err := New(raw)
	if err != nil {
		t.Fatal(err)
	}
	rev := d.Revision()
	next, err := d.Apply(rev, []Edit{
		{Op: "shape.move", ID: "bar", Parent: "row"},
		{Op: "shape.add", ID: "dot", Parent: "row", Before: "bar", Values: fields{"type": "circle", "radius": 4}},
		{Op: "track.add", ID: "move", Values: fields{"target": "dot", "property": "x", "from": 0, "to": "$goal", "startAt": "hit", "duration": 1}},
		{Op: "event.add", ID: "note", Values: fields{"at": "hit"}},
		{Op: "moment.add", ID: "hit", Values: fields{"time": .25}},
		{Op: "parameter.set", ID: "goal", Values: fields{"type": "number", "default": 20}},
	})
	if err != nil {
		t.Fatal(err)
	}
	source, err := next.Source()
	if err != nil {
		t.Fatal(err)
	}
	children := source["shapes"].([]any)[0].(fields)["children"].([]any)
	if children[0].(fields)["id"] != "dot" || children[1].(fields)["id"] != "bar" {
		t.Fatal(children)
	}
	if rev != d.Revision() || !bytes.Equal(d.Data(), raw) {
		t.Fatal("changed prior revision")
	}
	for _, bad := range []Edit{
		{Op: "track.update", ID: "move", Values: fields{"id": "new"}},
		{Op: "shape.move", ID: "row", Parent: "row"},
		{Op: "shape.move", ID: "dot", Before: "bar"},
		{Op: "shape.remove", ID: "dot"},
		{Op: "parameter.remove", ID: "goal"},
		{Op: "moment.remove", ID: "hit"},
		{Op: "shape.add", ID: "dot", Values: fields{"type": "circle", "radius": 4}},
	} {
		if _, err := next.Apply(next.Revision(), []Edit{{Op: "shape.update", ID: "bar", Values: fields{"width": 6}}, bad}); err == nil {
			t.Fatalf("accepted %+v", bad)
		}
	}
	edited, err := next.Apply(next.Revision(), []Edit{
		{Op: "event.remove", ID: "note"},
		{Op: "track.update", ID: "move", Unset: []string{"startAt"}, Values: fields{"start": .5}},
		{Op: "moment.remove", ID: "hit"},
	})
	if err != nil {
		t.Fatal(err)
	}
	before, err := edited.Undo()
	if err != nil || before.Revision() != next.Revision() {
		t.Fatal("failed undo", err)
	}
	alternative, err := before.Apply(before.Revision(), []Edit{{Op: "shape.update", ID: "bar", Values: fields{"width": 9}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = alternative.Redo(); err == nil {
		t.Fatal("retained obsolete branch")
	}
	if redo, err := before.Redo(); err != nil || redo.Revision() != edited.Revision() {
		t.Fatal("branch altered original history")
	}
	if _, err = alternative.Apply(rev, []Edit{{Op: "event.remove", ID: "note"}}); err == nil {
		t.Fatal("stale revision accepted")
	}
}
