package automation

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/engine/component_schema"
)

func TestStageHelpMatchesBindings(t *testing.T) {
	for _, mode := range []string{"headless", "editor"} {
		t.Run(mode, func(t *testing.T) {
			o, _ := testSession()
			s := Session(mode, o, Permissions{})
			var usage string
			for _, op := range s.Help("stage.create") {
				if op.Name == "stage.create" {
					usage = op.Usage
				}
			}
			for _, name := range authoring.StageKinds() {
				if !strings.Contains(usage, name) {
					t.Errorf("stage.create omitted %s", name)
				}
				ops := s.Help("kaiju.stage.create." + name)
				if len(ops) != 1 || ops[0].Mode != mode || ops[0].Name != "stage.create" || len(ops[0].Topics) != 1 {
					t.Fatalf("unexpected discovery for %s: %+v", name, ops)
				}
				spec := ops[0].Topics[0]
				if spec["name"] != name || spec["example"] == nil {
					t.Fatalf("bad example for %s: %v", name, spec)
				}
				if name == "template" || name == "mesh" {
					if !reflect.DeepEqual(spec["required"], []string{name}) {
						t.Errorf("missing required asset: %s", name)
					}
					continue
				}
				if name == "tileLayer" {
					if !reflect.DeepEqual(spec["required"], []string{"parent", "fields.Tileset"}) {
						t.Error("tileLayer requires a grid parent and tileset")
					}
					continue
				}
				if name == "tileCollider" {
					if !reflect.DeepEqual(spec["required"], []string{"parent", "components.tileLayer.Tileset"}) {
						t.Error("tile collider needs an attached layer and a grid")
					}
					continue
				}
				create := Args{"kind": name}
				if name == "body2d" || name == "occluder2d" {
					if !reflect.DeepEqual(spec["required"], []string{"components.shape2d"}) {
						t.Error("body or occluder needs an attached shape")
					}
					create["components"] = Args{"shape2d": Args{}}
				}
				result, err := o.Current.Call("stage.create", create)
				if err != nil {
					t.Fatalf("%s: %v", name, err)
				}
				if !reflect.DeepEqual(spec["fields"], result.(Args)["fields"]) {
					t.Errorf("default mismatch: %s", name)
				}
				if values, ok := spec["fields"].(Args); ok {
					schema := spec["schema"].(component_schema.Component)
					for key := range values {
						if _, found := schema.Field(key); !found {
							t.Errorf("missing schema for %s.%s", name, key)
						}
					}
				}
			}
			h := s.Handler()
			r, err := h(t.Context(), "help", json.RawMessage(`{"query":"audio"}`))
			if err != nil {
				t.Fatal(err)
			}
			var found bool
			for _, op := range r.Data.([]session.Operation) {
				if op.Name == "stage.create" && len(op.Topics) == 2 {
					found = true
				}
			}
			if !found {
				t.Fatal("missing grouped audio help")
			}
			before := o.Current
			run(t, h, `
				local sound=kaiju.help.search("stage.create.sound")[1].topics[1]
				local specs=kaiju.stage.components{query="sound",limit=1}
				assert(#specs==1 and specs[1].schema.id==sound.schema.id)
				assert(sound.fields.Volume==1 and sound.fields.Loop==false)
				local fields={}
				for _,field in ipairs(sound.schema.fields) do fields[field.name]=field end
				assert(fields.SoundId.type=="content" and fields.SoundId.contentType=="Sound")
				assert(fields.Volume.min==0 and fields.Volume.max==1)
				assert(#kaiju.help.search("stage.create.gameplay")==0)
				assert(#kaiju.help.search("stage.create.reference")[1].topics==1)
			`)
			if o.Current != before {
				t.Fatal("help edited the Stage")
			}
			if _, err := h(t.Context(), "inspect", json.RawMessage(`{"query":"stage.create.sound"}`)); err == nil {
				t.Fatal("a help topic became dispatchable")
			}
			for _, op := range s.Help("session") {
				if op.Name == "session" && !slices.Equal(op.Capabilities, s.Capabilities) {
					t.Fatal("session metadata mismatch")
				}
			}
			for _, op := range s.Help("stage.save") {
				if op.Name == "stage.save" && !slices.Equal(op.Requires, []string{"save"}) {
					t.Fatal("missing save requirement")
				}
			}
		})
	}
}
