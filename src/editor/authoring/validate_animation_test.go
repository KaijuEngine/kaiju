package authoring

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	db "kaijuengine.com/editor/project/project_database/content_database"
	anim "kaijuengine.com/engine_entity_data/engine_entity_data_animation"
)

func TestAnimationSavedLinks(t *testing.T) {
	root := fixture(t)
	d := open(t, root, "")
	prop := call(t, d, "stage.create", args{"name": "Assembly"}).(args)
	child := call(t, d, "stage.create", args{"name": "Panel", "parent": prop["id"]}).(args)
	call(t, d, "stage.set", args{"id": prop["id"], "components": args{"animationTarget": args{"Slot": "panel", "Target": child["id"]}}})
	data, err := json.Marshal(d.Stage.Entities[0])
	if err != nil {
		t.Fatal(err)
	}
	cc, err := db.CreateDocumentAt(d.Files, d.Cache, "Content/Prop.template", data)
	if err != nil {
		t.Fatal(err)
	}
	d.Name = "Chamber"
	if err := d.Save(); err != nil {
		t.Fatal(err)
	}
	d = open(t, root, "Chamber")
	call(t, d, "stage.duplicate", args{"id": prop["id"]})
	call(t, d, "stage.create", args{"kind": "template", "template": cc.Id()})
	for i, e := range d.Stage.Entities {
		b := e.DataBinding[0]
		if b.RegistraionKey != anim.TargetBindingKey() || fmt.Sprint(b.Fields["Target"]) != e.Children[0].Id {
			t.Errorf("copy %d references %v, want %v", i, b.Fields["Target"], e.Children[0].Id)
		}
	}
}

func TestAnimationValidationLiveAndSaved(t *testing.T) {
	root := fixture(t)
	doc := open(t, root, "")
	clip, err := db.CreateDocumentAt(doc.Files, doc.Cache, "Content/Test.kanim", []byte(`{"name":"Test","duration":1}`))
	if err != nil {
		t.Fatal(err)
	}
	e := call(t, doc, "stage.create", args{"kind": "entity", "name": "Prop", "components": args{
		"animationPlayer": args{"Default": "Play"},
		"animationClip":   args{"Name": "Play", "Clip": clip.Id()},
	}}).(args)
	doc.Name = "Hinge"
	if err := doc.Save(); err != nil {
		t.Fatal(err)
	}
	check := func(d *Document, want string) {
		t.Helper()
		r, err := d.ValidateProject(t.Context())
		if err != nil || r.Animations != 1 || r.Valid != (want == "") {
			t.Fatal(r, err)
		}
		if want != "" {
			for _, issue := range r.Issues {
				if issue.Code == want && (want != "animation.binding" || issue.Entity == e["id"] && strings.Contains(issue.Message, "default")) {
					return
				}
			}
			t.Fatalf("missing %s: %+v", want, r.Issues)
		}
	}
	check(doc, "")
	call(t, doc, "stage.set", args{"id": e["id"], "components": args{"animationPlayer": args{"Default": "Gone"}}})
	check(doc, "animation.binding")
	check(open(t, root, "Hinge"), "")
	write(t, root, clip.Path, `{"name":"Broken","duration":-1}`)
	check(open(t, root, "Hinge"), "animation.invalid")
}
