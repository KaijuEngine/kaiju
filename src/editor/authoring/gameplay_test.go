package authoring

import (
	"encoding/json"
	"reflect"
	"testing"

	"kaijuengine.com/engine/stages"
)

func TestPatrolTemplateOverrides(t *testing.T) {
	root := fixture(t)
	source := open(t, root, "")
	guard := call(t, source, "stage.create", args{"kind": "patrol", "name": "Guard", "fields": args{"Speed": 2}}).(args)
	call(t, source, "stage.create", args{"kind": "waypoint", "name": "Gate", "parent": guard["id"], "fields": args{"Order": 1}})
	data, err := json.Marshal(struct {
		ContentID string
		stages.EntityDescription
	}{"guard-id", source.Stage.Entities[0]})
	if err != nil {
		t.Fatal(err)
	}
	write(t, root, "Content/Guard.template", string(data))
	d := open(t, root, "")
	a := call(t, d, "stage.create", args{"kind": "template", "template": "Guard", "name": "A", "components": args{"patrol": args{"Speed": 3}}}).(args)
	b := call(t, d, "stage.create", args{"kind": "template", "template": "Guard", "name": "B"}).(args)
	gate := d.Stage.Entities[0].Children[0].Id
	call(t, d, "stage.set", args{"id": gate, "position": []any{2, 0, -1}, "components": args{"waypoint": args{"Wait": 1.5}}})
	c := call(t, d, "stage.create", args{"kind": "cube", "components": args{"cover": args{"Size": []any{3, 1.5}}}}).(args)
	p := call(t, d, "stage.create", args{"kind": "pickup", "fields": args{"Kind": "key"}}).(args)
	if err := d.Save(); err != nil {
		t.Fatal(err)
	}
	loaded := open(t, root, d.Name)
	fields := func(id any, name string) args {
		e := call(t, loaded, "stage.get", args{"id": id}).(args)
		return e["components"].(args)[name].(args)
	}
	secondGate := loaded.Stage.Entities[1].Children[0].Id
	if fields(a["id"], "patrol")["Speed"] != 3.0 || fields(b["id"], "patrol")["Speed"] != 2.0 ||
		fields(gate, "waypoint")["Wait"] != 1.5 || fields(secondGate, "waypoint")["Wait"] != -1.0 ||
		loaded.Stage.Entities[0].Children[0].Position[2] != -1 || loaded.Stage.Entities[0].TemplateId != "guard-id" {
		t.Fatalf("template overrides failed: %+v", loaded.Stage.Entities[:2])
	}
	if !reflect.DeepEqual(fields(c["id"], "cover")["Size"], []any{3., 1.5}) || fields(p["id"], "pickup")["Kind"] != "key" {
		t.Fatal("lost cover or pickup")
	}
}
