package authoring

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/editor/project"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/engine_entity_data/content_id"
	"kaijuengine.com/localization"
)

func TestValidateProjectIssues(t *testing.T) {
	root := fixture(t)
	write(t, root, "Content/.kaiju.json", `{"id":"content","files":{
 "Native.material":{"id":"native"},"Broken.material":{"id":"bad"},
 "Lost.png":{"id":"lost"},"Other.stage":{"id":"other"}}}`)
	write(t, root, "Content/Native.material", `{"Shader":"pbr.shader","Textures":[{"Texture":"lost"}]}`)
	write(t, root, "Content/Broken.material", `{"Studio":{}}`)
	write(t, root, "Content/Untracked.material", `{}`)
	write(t, root, "Content/Other.stage", `{"Id":"other","Entities":[{"Id":"broken","Mesh":9}]}`)
	d := open(t, root, "")
	type Follower struct {
		Target engine.EntityId
		Sound  content_id.Sound
		Speed  float32
	}
	d.Bindings = project.ComponentBindings{codegen.GeneratedTypeFromValue("follow", Follower{})}
	d.Stage.Entities = []stages.EntityDescription{{Id: "car", Name: "Car", Material: "other", Mesh: "gone", DataBinding: []stages.EntityDataBinding{
		{RegistraionKey: "missing"},
		{RegistraionKey: "follow", Fields: args{"Target": "lost", "Sound": "native", "Speed": "oops", "obsolete": 1}},
		{RegistraionKey: "follow", Version: 23},
	}}}
	before, _ := json.Marshal(d.Stage)
	report, err := d.ValidateProject(t.Context())
	if err != nil || report.Valid || report.EditableMaterials != 0 || report.Materials != 2 {
		t.Fatalf("%+v %v", report, err)
	}
	after, _ := json.Marshal(d.Stage)
	if string(before) != string(after) {
		t.Fatal("changed authoring snapshot")
	}
	seen := map[string]int{}
	for _, i := range report.Issues {
		seen[i.Code]++
		if i.Code == "entity.reference" && (i.Field != "Target" || i.Entity != "car" || i.Component != "follow") {
			t.Fatal(i)
		}
	}
	want := map[string]int{"source.missing": 1, "source.unindexed": 1, "stage.invalid": 1, "material.noGraph": 1, "material.invalid": 1, "asset.reference": 3, "mesh.invalid": 1, "entity.reference": 1, "component.field": 2, "component.version": 1, "component.missing": 1}
	if !reflect.DeepEqual(seen, want) {
		t.Fatalf("%v: %+v", seen, report.Issues)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := d.ValidateProject(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestValidateProjectTemplateAssignment(t *testing.T) {
	root := fixture(t)
	write(t, root, "Content/.kaiju.json", `{"id":"content","files":{
 "Camera.material":{"id":"effect"},"Tree.template":{"id":"tree"}}}`)
	state, err := ms.FromPreset("camera-effect")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(struct{ Studio ms.State }{state})
	if err != nil {
		t.Fatal(err)
	}
	write(t, root, "Content/Camera.material", string(raw))
	write(t, root, "Content/Tree.template", `{"Id":"root","Children":[{"Id":"leaves","Material":"effect"}]}`)
	d := open(t, root, "")
	report, err := d.ValidateProject(t.Context())
	if err != nil || report.Valid || report.Templates != 1 || len(report.Issues) != 1 {
		t.Fatalf("%+v %v", report, err)
	}
	issue := report.Issues[0]
	if issue.Code != "material.assignment" || issue.Entity != "leaves" || issue.Path != "Content/Tree.template" {
		t.Fatal(issue)
	}
	m, err := localization.Load(os.DirFS("../editor_embedded_content/editor_content/editor/locales"), "manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, lang := range m.Languages() {
		if err := m.SetLocale(lang.Tag); err != nil {
			t.Fatal(err)
		}
		display, err := d.ValidateProjectForDisplay(t.Context(), m)
		if err != nil || len(display.Issues) != 1 {
			t.Fatal(lang.Tag, err, display.Issues)
		}
		got := display.Issues[0]
		if !strings.Contains(got.Message, `"effect"`) || (got.Message == issue.Message) != (lang.Tag == "en") {
			t.Fatalf("%s: %q", lang.Tag, got.Message)
		}
		display.Issues[0].Message = issue.Message
		if !reflect.DeepEqual(report, display) {
			t.Fatalf("%s changed report data", lang.Tag)
		}
	}
	again, err := d.ValidateProject(t.Context())
	if err != nil || !reflect.DeepEqual(again, report) {
		t.Fatal("display locale affected machine report", err)
	}

}

func TestValidateProjectStudio(t *testing.T) {
	root := fixture(t)
	write(t, root, "Content/.kaiju.json", `{"id":"content","files":{"Glass.material":{"id":"glass"}}}`)
	state, err := ms.FromPreset("toon-glass")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(struct{ Studio ms.State }{state})
	if err != nil {
		t.Fatal(err)
	}
	write(t, root, "Content/Glass.material", string(raw))
	d := open(t, root, "")
	report, err := d.ValidateProject(t.Context())
	if err != nil || !report.Valid || report.EditableMaterials != 1 || len(report.RoundTrips) != 1 {
		t.Fatalf("%+v %v", report, err)
	}
	saved, err := d.Files.ReadFile("Content/Glass.material")
	if err != nil || string(saved) != string(raw) {
		t.Fatal("probe modified the source", err)
	}
}

func TestNestedReferenceValidation(t *testing.T) {
	type links struct {
		Rows []struct {
			Target engine.EntityId
			Clip   content_id.Sound
		}
	}
	d := open(t, fixture(t), "")
	d.Bindings = project.ComponentBindings{codegen.GeneratedTypeFromValue("links", links{})}
	d.Stage.Entities = []stages.EntityDescription{{Id: "owner", DataBinding: []stages.EntityDataBinding{
		{RegistraionKey: "links", Fields: args{"Rows": []any{args{"Target": "missing", "Clip": "bad"}}}},
	}}}
	report, err := d.ValidateProject(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, issue := range report.Issues {
		got[issue.Field] = issue.Code
	}
	if got["Rows[1].Target"] != "entity.reference" || got["Rows[1].Clip"] != "asset.reference" {
		t.Fatal(report.Issues)
	}
}
