package authoring

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/matrix"
)

func fixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, dir := range []string{"database", "Content"} {
		if err := os.Mkdir(filepath.Join(root, dir), 0755); err != nil {
			t.Fatal(err)
		}
	}
	write(t, root, "database/project.json", "{}")
	return root
}

func write(t *testing.T, root, name, data string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, name), []byte(data), 0644); err != nil {
		t.Fatal(err)
	}
}

func open(t *testing.T, root, name string) *Document {
	t.Helper()
	doc, err := Open(root, name)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(doc.Close)
	return doc
}

func call(t *testing.T, d *Document, name string, a args) any {
	t.Helper()
	result, err := d.Call(name, a)
	if err != nil {
		t.Fatalf("%s(%v): %v", name, a, err)
	}
	return result
}

func TestExistingStageRefreshesDebugAndFillsOnlyEmptyEntry(t *testing.T) {
	root := fixture(t)
	d := open(t, root, "")
	d.Name = "Velvet"
	if err := d.Save(); err != nil {
		t.Fatal(err)
	}
	for _, entry := range []string{"", "other"} {
		write(t, root, "database/project.json", fmt.Sprintf(`{"entryPointStage":%q,"future":42}`, entry))
		write(t, root, "Content/Stone.material", `{"ContentID":"wall"}`)
		write(t, root, ".kaiju/debug/entryPointStage", "stale")
		existing := open(t, root, "Velvet")
		if err := existing.Save(); err != nil {
			t.Fatal(err)
		}
		want := entry
		if want == "" {
			want = d.Stage.Id
		}
		got, err := d.Files.ReadFile(".kaiju/debug/entryPointStage")
		if err != nil || string(got) != want {
			t.Fatalf("entry %q, want %q: %v", got, want, err)
		}
		data, err := d.Files.ReadFile("database/project.json")
		var settings map[string]any
		if err != nil || json.Unmarshal(data, &settings) != nil || settings["entryPointStage"] != want || settings["future"] != float64(42) {
			t.Fatalf("settings overwritten: %s, %v", data, err)
		}
		data, err = d.Files.ReadFile(".kaiju/debug/paths.json")
		var paths map[string]string
		if err != nil || json.Unmarshal(data, &paths) != nil || paths["wall"] != "Content/Stone.material" || paths[d.Stage.Id] != d.source.path {
			t.Fatalf("stale paths: %s, %v", data, err)
		}
	}
	write(t, root, "database/lighting.json", "{")
	if err := d.Save(); err == nil || !strings.Contains(err.Error(), "lighting.json") {
		t.Fatalf("missing stale asset diagnostic: %v", err)
	}
}

func TestHeadlessOpenSaveAndConflict(t *testing.T) {
	root := fixture(t)
	write(t, root, "Content/Stone.material", `{"ContentID":"wall"}`)
	write(t, root, "Content/wood.png", "unimported")
	d := open(t, root, "")
	if _, err := os.Stat(filepath.Join(root, ".kaiju")); !os.IsNotExist(err) {
		t.Fatalf("open created .kaiju: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "Content", db.ManifestName)); !os.IsNotExist(err) {
		t.Fatalf("open wrote manifest: %v", err)
	}
	if cc := call(t, d, "assets.get", args{"id": "Stone"}).(args); cc["id"] != "wall" {
		t.Fatal(cc)
	}
	d.Name = "Demo"
	call(t, d, "stage.create", args{"kind": "cube", "material": "wall", "name": "Block", "position": []any{int64(1), 2.0, 3}})
	call(t, d, "stage.create", args{"kind": "camera", "fields": args{"FOV": 75}})
	call(t, d, "stage.create", args{"kind": "light"})
	release, err := AcquireEditorLock(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Save(); err == nil {
		t.Fatal("save succeeded despite live editor lock")
	}
	release()
	if err := d.Save(); err != nil {
		t.Fatal(err)
	}
	if latest := open(t, root, ""); latest.Stage.Id != d.Stage.Id {
		t.Fatal("new stage did not become the entry point")
	}
	for _, name := range []string{"", "Demo", d.Stage.Id, "Demo.stage", "Content/Demo.stage"} {
		reopened := open(t, root, name)
		if reopened.Stage.Id != d.Stage.Id || len(reopened.Stage.Entities) != 3 {
			t.Fatalf("reopen %q: %+v", name, reopened.Stage)
		}
		cube := reopened.Stage.Entities[0]
		if cube.Material != "wall" || cube.Position != (matrix.Vec3{1, 2, 3}) {
			t.Fatal(cube)
		}
		if got := call(t, reopened, "stage.get", args{"id": "Camera"}).(args)["fields"].(args)["FOV"]; got != 75.0 {
			t.Fatalf("FOV %v", got)
		}
	}
	stale := open(t, root, "Demo")
	call(t, d, "stage.set", args{"id": "Block", "name": "Tower"})
	if err := d.Save(); err != nil {
		t.Fatal(err)
	}
	if err := stale.Save(); err == nil {
		t.Fatal("stale save overwrote external changes")
	}
}

func TestTreeEditsAndIsolation(t *testing.T) {
	d := &Document{}
	child := call(t, d, "stage.create", args{"kind": "cube", "name": "Block01"}).(args)
	parent := call(t, d, "stage.create", args{"name": "Group", "position": []any{3, 0, 0}}).(args)
	call(t, d, "stage.set", args{"id": child["id"], "parent": parent["id"], "worldPosition": []any{7, 0, 0}})
	check := call(t, d, "stage.get", args{"id": "Block01"}).(args)
	if check["position"] != (matrix.Vec3{4, 0, 0}) || check["parent"] != parent["id"] {
		t.Fatal(check)
	}
	if items := call(t, d, "stage.list", args{"query": "Block*", "center": []any{7, 0, 0}, "radius": 0}).([]args); len(items) != 1 {
		t.Fatal(items)
	}
	before := d.Clone()
	if _, err := d.Call("stage.set", args{"id": "Group", "parent": child["id"]}); err == nil {
		t.Fatal("cyclic parent accepted")
	}
	if _, err := d.Call("stage.set", args{"id": "Group", "name": "Broken", "position": []any{1, 2}}); err == nil {
		t.Fatal("invalid position accepted")
	}
	if !reflect.DeepEqual(before.Stage, d.Stage) {
		t.Fatal("failed edit changed stage")
	}
	copy := call(t, d, "stage.duplicate", args{"id": "Group", "name": "Duplicate"}).(args)
	if d.Stage.Entities[1].Children[0].Id == child["id"] {
		t.Fatal("duplicate retained id")
	}
	if _, err := d.Call("stage.get", args{"id": "Block01"}); err == nil {
		t.Fatal("ambiguous name accepted")
	}
	call(t, d, "stage.delete", args{"id": copy["id"]})
	call(t, d, "stage.set", args{"id": child["id"], "locked": true})
	if _, err := d.Call("stage.delete", args{"id": "Group"}); err == nil {
		t.Fatal("deleted locked child")
	}
	call(t, d, "stage.set", args{"id": child["id"], "locked": false, "parent": ""})
	call(t, d, "stage.delete", args{"id": "Group"})
	if len(d.Stage.Entities) != 1 || d.Stage.Entities[0].Id != child["id"] || len(before.Stage.Entities[0].Children) != 1 {
		t.Fatal("wrong tree structure")
	}
}

func TestBadStageRejected(t *testing.T) {
	root := fixture(t)
	stage := stages.StageJson{Id: "bad", Entities: []stages.EntityDescriptionJson{{Id: "a", Mesh: 100}}}
	b, _ := json.Marshal(stage)
	write(t, root, "Content/Bad.stage", string(b))
	if d, err := Open(root, "Bad"); err == nil {
		d.Close()
		t.Fatal("invalid stage accepted")
	}
}

func BenchmarkCreateCubes(b *testing.B) {
	for _, n := range []int{100, 1000, 10000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				d := &Document{}
				a := args{"kind": "cube"}
				for range n {
					if _, err := d.Call("stage.create", a); err != nil {
						b.Fatal(err)
					}
				}
			}
		})
	}
}

func TestComponentsAndAppearance(t *testing.T) {
	d := open(t, fixture(t), "")
	specs := call(t, d, "stage.components", nil).([]args)
	if len(specs) < 20 {
		t.Fatalf("missing binding specs: %v", specs)
	}
	for _, spec := range specs {
		kind := spec["name"].(string)
		result := call(t, d, "stage.create", args{"kind": kind}).(args)
		if !reflect.DeepEqual(result["fields"], spec["fields"]) {
			t.Fatalf("defaults mismatch for %s", kind)
		}
		// Supply geometry and endpoints required by the save-time navigation cook
		// after checking the unconfigured component defaults.
		switch kind {
		case "NavigationSurface":
			call(t, d, "stage.set", args{"id": result["id"], "fields": args{"Role": "ignore"}})
			call(t, d, "stage.create", args{"kind": "cube", "position": []any{6, -.5, 4}, "scale": []any{8, 1, 6},
				"components": args{"NavigationSurface": args{}}})
		case "NavigationLink":
			target := call(t, d, "stage.create", args{"kind": "entity", "position": []any{8, 0, 4}}).(args)
			call(t, d, "stage.set", args{"id": result["id"], "position": []any{4, 0, 4}, "fields": args{"Target": target["id"]}})
		case "NavigationRoute":
			call(t, d, "stage.create", args{"kind": "entity", "position": []any{6, 0, 4}, "parent": result["id"]})
		}
	}
	obj := call(t, d, "stage.create", args{
		"name": "Dynamic", "kind": "cube", "material": "basic.material",
		"shader":     args{"Color": []any{1, 0.5, 0, 1}},
		"components": args{"rigidbody": args{"BodyType": 2, "Extent": []any{1, 2, 3}}, "light": args{"Intensity": 3}},
	}).(args)
	ref := obj["id"]
	previous := d.Clone()
	for _, invalid := range []args{
		{"components": args{"rigidbody": args{"BodyType": "bad"}}},
		{"components": args{"light": args{"NotAField": 1}}},
		{"components": args{"bad": args{}}},
		{"shader": args{"Color": []any{1, 2}}},
		{"shader": args{"Other": 1}},
		{"textures": []any{"missing"}},
	} {
		invalid["id"] = ref
		if _, err := d.Call("stage.set", invalid); err == nil {
			t.Fatalf("accepted %v", invalid)
		}
		if !reflect.DeepEqual(previous.Stage, d.Stage) {
			t.Fatal("failed edit mutated stage")
		}
	}
	call(t, d, "stage.set", args{"id": ref, "components": args{"light": false}})
	if err := d.Save(); err != nil {
		t.Fatal(err)
	}
	loaded := open(t, d.Files.Name(), d.Name)
	current := call(t, loaded, "stage.get", args{"id": ref}).(args)
	components := current["components"].(args)
	if len(components) != 1 || components["rigidbody"].(args)["BodyType"] != 2.0 {
		t.Fatal(components)
	}
	if color := current["shader"].(args)["Color"]; !reflect.DeepEqual(color, []any{1.0, 0.5, 0.0, 1.0}) {
		t.Fatal(color)
	}
	if len(call(t, previous, "stage.get", args{"id": ref}).(args)["components"].(args)) != 2 {
		t.Fatal("component structure leaked into earlier snapshot")
	}
}

func TestInstantiateTemplate(t *testing.T) {
	root := fixture(t)
	write(t, root, "Content/Chair.template", `{"ContentID":"seat","Id":"old","Name":"Chair","Scale":[1,1,1],"Children":[{"Id":"leg","Name":"Leg","Scale":[1,1,1]}]}`)
	write(t, root, "Content/Table.material", `{"ContentID":"table","Shader":"lit.shader"}`)
	write(t, root, "database/project.json", `{"Name":"Preserved","Other":123}`)
	d := open(t, root, "")
	a := call(t, d, "stage.create", args{"kind": "template", "template": "Chair", "name": "A"}).(args)
	b := call(t, d, "stage.create", args{"kind": "template", "template": "seat", "name": "B"}).(args)
	if a["id"] == b["id"] || a["id"] == "old" || a["template"] != "seat" {
		t.Fatal(a, b)
	}
	if d.Stage.Entities[0].Children[0].Id == d.Stage.Entities[1].Children[0].Id {
		t.Fatal("shared child IDs")
	}
	if meta := call(t, d, "assets.get", args{"id": "Table"}).(args); meta["size"] == nil || meta["material"] == nil {
		t.Fatal(meta)
	}
	if err := d.Save(); err != nil {
		t.Fatal(err)
	}
	reopened := open(t, root, "")
	if reopened.Stage.Entities[0].TemplateId != "seat" {
		t.Fatal("template id lost")
	}
	data, err := os.ReadFile(filepath.Join(root, "database", "project.json"))
	if err != nil {
		t.Fatal(err)
	}
	var settings args
	if err := json.Unmarshal(data, &settings); err != nil || settings["Other"] != 123.0 || settings["Name"] != "Preserved" {
		t.Fatal(settings, err)
	}
}

func BenchmarkMoveCubes(b *testing.B) {
	for _, n := range []int{100, 1000, 10000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			d := &Document{}
			for range n {
				if _, err := d.Call("stage.create", args{"kind": "cube"}); err != nil {
					b.Fatal(err)
				}
			}
			a := args{"position": matrix.Vec3{1, 2, 3}}
			b.ReportAllocs()
			for b.Loop() {
				for i := range d.Stage.Entities {
					a["id"] = d.Stage.Entities[i].Id
					if _, err := d.Call("stage.set", a); err != nil {
						b.Fatal(err)
					}
				}
			}
		})
	}
}

func TestNestedIndexAfterAppendsAndMoves(t *testing.T) {
	d := &Document{}
	root := call(t, d, "stage.create", args{"name": "Root"}).(args)
	left := call(t, d, "stage.create", args{"name": "Left", "parent": root["id"]}).(args)
	child := call(t, d, "stage.create", args{"name": "Child", "parent": left["id"]}).(args)
	right := call(t, d, "stage.create", args{"name": "Right", "parent": root["id"]}).(args)
	for range 100 {
		call(t, d, "stage.create", nil)
	}
	call(t, d, "stage.set", args{"id": child["id"], "parent": right["id"]})
	call(t, d, "stage.delete", args{"id": left["id"]})
	v := call(t, d, "stage.get", args{"id": child["id"]}).(args)
	if v["parent"] != right["id"] || v["name"] != "Child" {
		t.Fatal(v)
	}
	clone := d.Clone()
	call(t, clone, "stage.delete", args{"id": root["id"]})
	if _, err := clone.Call("stage.get", args{"id": child["id"]}); err == nil {
		t.Fatal("stale handle accepted")
	}
	call(t, d, "stage.get", args{"id": child["id"]})
}
