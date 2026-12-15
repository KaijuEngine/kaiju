package automation

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/editor/memento"
	"kaijuengine.com/editor/project"
	"kaijuengine.com/engine"
	"kaijuengine.com/materials"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/materialbuild"
)

func TestMaterialProgramPropertiesLua(t *testing.T) {
	if _, err := exec.LookPath("glslc"); err != nil {
		t.Skip("requires glslc")
	}
	docBytes, err := os.ReadFile("../../../docs/examples/materials/toon_glass.json")
	if err != nil {
		t.Fatal(err)
	}
	source, err := materials.Decode(docBytes)
	if err != nil {
		t.Fatal(err)
	}
	data, err := materialbuild.Build(t.Context(), source, materialbuild.Options{
		ID: "glass", IncludeDir: "../editor_embedded_content/editor_content/renderer/src", Blend: "transparent",
	})
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	write := func(name string, value any) {
		t.Helper()
		raw, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(root, name)
		if err = os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(path, raw, 0644); err != nil {
			t.Fatal(err)
		}
	}
	write("database/project.json", struct{}{})
	write("Content/Glass.material", struct {
		ContentID string
		rendering.MaterialData
	}{"glass", data})
	doc, err := authoring.Open(root, "")
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()
	offline := &Offline{Current: doc}
	h := Session("headless", offline, Permissions{}).Handler()
	run(t, h, `
local e=kaiju.stage.current():create("cube",{name="Bottle",material="glass"})
assert(#e.shaderProperties==4 and e.shader["rim.power"]==4)
e.shader={["rim.power"]=6,tint={0,1,0}}
assert(e.shader["rim.power"]==6 and e.shader.tint[2]==1)
`)
	if len(offline.Current.Stage.Entities) != 1 {
		t.Fatal("missing bottle in committed stage")
	}
	fields := offline.Current.Stage.Entities[0].ShaderData
	if len(fields) != 2 {
		t.Fatalf("persisted %d fields, expected only the two overrides", len(fields))
	}
}

func TestShaderPropertiesLua(t *testing.T) {
	root := t.TempDir()
	write := func(name, data string) {
		t.Helper()
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0644); err != nil {
			t.Fatal(err)
		}
	}
	write("database/project.json", "{}")
	write("Content/Custom.material", `{"ContentID":"custom-material","Shader":"custom-shader"}`)
	s := rendering.ShaderData{
		Name: "Custom", LayoutVersion: rendering.ShaderLayoutVersion, PropertyVersion: rendering.ShaderPropertyVersion,
		LayoutGroups: []rendering.ShaderLayoutGroup{{Type: "Vertex", Layouts: []rendering.ShaderLayout{
			{Source: "in", Location: 12, Binding: -1, Type: "vec4"},
			{Source: "in", Location: 13, Binding: -1, Type: "float"},
			{Source: "in", Location: 14, Binding: -1, Type: "uint"},
		}}, {Type: "Fragment"}},
		Properties: []rendering.ShaderProperty{
			{ID: "loc12", Location: 12, Type: "vec4", Label: "Tint", Active: true, Visible: true, Color: true, Default: []float64{1, 1, 1, 1}},
			{ID: "loc13", Location: 13, Type: "float", Label: "Intensity", Active: true, Visible: true, Default: []float64{0.5}},
			{ID: "loc14", Location: 14, Type: "uint", Label: "Reserved", Active: true, Default: []float64{9}},
		},
	}
	if err := s.ResolveInstanceLayout(); err != nil {
		t.Fatal(err)
	}
	saveShader := func() {
		raw, err := json.Marshal(struct {
			ContentID string
			rendering.ShaderData
		}{"custom-shader", s})
		if err != nil {
			t.Fatal(err)
		}
		write("Content/Custom.shader", string(raw))
	}
	saveShader()
	open := func() *Offline {
		doc, err := authoring.Open(root, "")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(doc.Close)
		return &Offline{Current: doc}
	}
	o := open()
	h := Session("headless", o, Permissions{Save: true}).Handler()
	run(t, h, `
local s=kaiju.stage.current()
local e=s:create("cube",{name="A",material="custom-material"})
assert(e.shader.loc13==0.5 and #e.shaderProperties==2)
local d=e:describe()
assert(#d.shaderProperties==2 and d.shaderProperties[1].ID=="loc12")
assert(d.shader.loc13==0.5 and d.shader.loc14==nil)
e.shader={loc12={1,0,0,1}}
local b=e:duplicate()
b.name="B"
b:set{shader={loc12={0,0,1,1},loc13=0.75}}
assert(b.shader.loc14==nil and b.shader.loc13==0.75)
local listed=s:find("B")[1]
assert(#listed.shaderProperties==2 and listed.shader.loc14==nil)
assert(e:describe().shader.loc12[1]==1)
`)
	run(t, h, `kaiju.stage.current():get("A").shader={loc13=0.25}`)
	run(t, h, `kaiju.history.undo()`)
	run(t, h, `assert(kaiju.stage.current():get("A").shader.loc13==0.5)`)
	run(t, h, `kaiju.history.redo()`)
	for _, bad := range []string{"loc14=0", "loc12={1,0}", "loc17=4", "Intensity=0.5"} {
		script := "kaiju.stage.current():get('A').shader={loc13=1," + bad + "}"
		raw, _ := json.Marshal(Args{"script": script})
		if _, err := h(t.Context(), "execute", raw); err == nil {
			t.Fatalf("accepted %s", bad)
		}
	}
	run(t, h, `kaiju.stage.current():save("Example")`)
	s.Properties[1].Label = "Brightness"
	saveShader()
	h = Session("headless", open(), Permissions{}).Handler()
	run(t, h, `
local s=kaiju.stage.current()
local a=s:get("A")
assert(a.shaderProperties[2].Label=="Brightness")
assert(a.shader.loc13==0.25 and a.shader.loc12[1]==1)
local b=s:get("B")
assert(b.shader.loc13==0.75 and b.shader.loc12[3]==1)
`)

	// Exercise the editor's snapshot and in-place transaction on the same
	// draw the inspector was editing, without needing a GPU or a window.
	var manager editor_stage_manager.StageManager
	var history memento.History
	history.Initialize(8)
	manager.Initialize(engine.NewHost("shader test", nil, nil), &history, nil)
	entity := manager.AddEntity("Live", matrix.Vec3Zero())
	entity.StageData.Description.Mesh = o.Current.Stage.Entities[0].Mesh
	entity.StageData.Description.Material = "custom-material"
	draw, err := rendering.NewPropertyDrawInstance(s.Compile())
	if err != nil {
		t.Fatal(err)
	}
	entity.StageData.ShaderData = draw
	if err := draw.SetProperty("loc13", 0.125); err != nil {
		t.Fatal(err)
	}
	snapshot := &Offline{Current: &Document{Stage: manager.Snapshot(), Cache: o.Current.Cache, Files: o.Current.Files}}
	run(t, Session("editor", snapshot, Permissions{}).Handler(), `
local e=kaiju.stage.current():get("Live")
assert(e.shader.loc13==0.125 and e.shaderProperties[2].Label=="Brightness")
e.shader={loc13=0.875}
`)
	if err := manager.ApplyStage(&project.Project{}, snapshot.Current.Stage); err != nil {
		t.Fatal(err)
	}
	check := func(want float32) {
		t.Helper()
		if got, _ := draw.Property("loc13"); got != want || entity.StageData.ShaderData != draw {
			t.Fatalf("editor draw has %v, expected %v on the original instance", got, want)
		}
	}
	check(0.875)
	history.Undo()
	check(0.125)
	history.Redo()
	check(0.875)
}
