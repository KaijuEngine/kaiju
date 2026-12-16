package authoring

import (
	"encoding/json"
	"reflect"
	"testing"

	"kaijuengine.com/engine/stages"
)

func TestCameraRigTemplateOverrides(t *testing.T) {
	root := fixture(t)
	source := open(t, root, "")
	rig := call(t, source, "stage.create", args{"kind": "camera", "name": "Rig", "fields": args{"Width": 2}}).(args)
	call(t, source, "stage.create", args{"kind": "light", "name": "Lamp", "parent": rig["id"]})
	data, err := json.Marshal(struct {
		ContentID string
		stages.EntityDescription
	}{"rig-id", source.Stage.Entities[0]})
	if err != nil {
		t.Fatal(err)
	}
	write(t, root, "Content/Rig.template", string(data))
	d := open(t, root, "")
	a := call(t, d, "stage.create", args{"kind": "template", "template": "Rig", "name": "A", "components": args{"camera": args{"Width": 3}}}).(args)
	b := call(t, d, "stage.create", args{"kind": "template", "template": "Rig", "name": "B"}).(args)
	lamp := d.Stage.Entities[0].Children[0].Id
	call(t, d, "stage.set", args{"id": lamp, "position": []any{2, 0, -1}, "components": args{"light": args{"Intensity": 1.5}}})
	c := call(t, d, "stage.create", args{"kind": "cube", "components": args{"light": args{"Ambient": []any{1, .5, 0}}}}).(args)
	p := call(t, d, "stage.create", args{"kind": "sound", "fields": args{"Trigger": "cue"}}).(args)
	if err := d.Save(); err != nil {
		t.Fatal(err)
	}
	loaded := open(t, root, d.Name)
	fields := func(id any, name string) args {
		e := call(t, loaded, "stage.get", args{"id": id}).(args)
		return e["components"].(args)[name].(args)
	}
	secondLamp := loaded.Stage.Entities[1].Children[0].Id
	if fields(a["id"], "camera")["Width"] != 3.0 || fields(b["id"], "camera")["Width"] != 2.0 ||
		fields(lamp, "light")["Intensity"] != 1.5 || fields(secondLamp, "light")["Intensity"] != 5.0 ||
		loaded.Stage.Entities[0].Children[0].Position[2] != -1 || loaded.Stage.Entities[0].TemplateId != "rig-id" {
		t.Fatalf("template overrides failed: %+v", loaded.Stage.Entities[:2])
	}
	if !reflect.DeepEqual(fields(c["id"], "light")["Ambient"], []any{1., .5, 0.}) || fields(p["id"], "sound")["Trigger"] != "cue" {
		t.Fatal("lost light or sound fields")
	}
}
