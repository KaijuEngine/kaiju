package shader_designer

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"kaijuengine.com/editor/editor_events"
	"kaijuengine.com/editor/editor_workspace/shader_output"
	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/platform/windowing"
	"kaijuengine.com/rendering"
)

type shaderTestEditor struct {
	ShaderDesignerEditorInterface
	pfs    *project_file_system.FileSystem
	cache  *content_database.Cache
	events editor_events.EditorEvents
}

func (e *shaderTestEditor) ProjectFileSystem() *project_file_system.FileSystem { return e.pfs }
func (e *shaderTestEditor) Cache() *content_database.Cache                     { return e.cache }
func (e *shaderTestEditor) Events() *editor_events.EditorEvents                { return &e.events }

func newShaderTestEditor(t *testing.T) *shaderTestEditor {
	t.Helper()
	root, err := project_file_system.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	cache := content_database.New()
	return &shaderTestEditor{pfs: &root, cache: &cache}
}

func newShaderPanel(t *testing.T, data rendering.ShaderData) (*ShaderDesigner, func(string) *document.Element) {
	t.Helper()
	html, err := os.ReadFile("../../../editor_embedded_content/editor_content/" + dataInputHTML)
	if err != nil {
		t.Fatal(err)
	}
	host := engine.NewHost("Shader Designer", nil, assets.NewMockDB(map[string][]byte{dataInputHTML: html}))
	host.Window = windowing.NewHeadless(1280, 720)
	man := &ui.Manager{}
	man.Init(host)
	t.Cleanup(man.Shutdown)
	win := &ShaderDesigner{}
	win.Initialize(host, man, newShaderTestEditor(t))
	t.Cleanup(win.Destroy)
	win.ShowShaderWindow("", data)
	return win, func(id string) *document.Element {
		t.Helper()
		e, ok := win.shaderDoc.GetElementById(id)
		if !ok {
			t.Fatalf("missing control %q", id)
		}
		return e
	}
}

func TestShaderPropertyControls(t *testing.T) {
	data := rendering.ShaderData{
		Name: "Example", SamplerLabels: []string{"Diffuse"},
		Properties: []rendering.ShaderProperty{
			{ID: "loc12", Location: 12, Label: "Tint", Type: "vec4", Default: []float64{1, 1, 1, 1}, Visible: true, Active: true},
			{ID: "loc13", Location: 13, Label: "Intensity", Type: "float", Default: []float64{3}, Visible: true},
		},
		LayoutGroups: []rendering.ShaderLayoutGroup{{Type: "Vertex", Layouts: []rendering.ShaderLayout{
			{Location: 12, Name: "tint", Binding: -1, Source: "in", Type: "vec4"},
			{Location: 14, Name: "projection", Binding: -1, Source: "in", Type: "mat4"},
		}}},
	}
	win, field := newShaderPanel(t, data)
	rows := win.shaderDoc.GetElementsByClass("interfaceRow")
	if len(rows) != 2 || !strings.Contains(rows[1].InnerLabel().Text(), "Unsupported") {
		t.Fatal("missing compiled input diagnostic")
	}
	if _, ok := win.shaderDoc.GetElementById("property-loc13-color"); ok {
		t.Fatal("scalar should not have a color control")
	}
	win.liveShader = &shaderWatch{}
	field("property-loc12-label").UI.ToInput().SetTextWithoutEvent("Paint")
	field("property-loc12-label").UI.ExecuteEvent(ui.EventTypeChange)
	if !win.liveShader.dirty {
		t.Fatal("property changes must mark the live edit dirty")
	}
	field("property-loc12-default-1").UI.ToInput().SetTextWithoutEvent("0.25")
	field("property-loc12-color").UI.ToCheckbox().SetCheckedWithoutEvent(true)
	field("property-loc13-visible").UI.ToCheckbox().SetCheckedWithoutEvent(false)
	field("sampler-label-0").UI.ToInput().SetTextWithoutEvent("Albedo")
	next := data
	if err := win.readShaderProperties(&next); err != nil {
		t.Fatal(err)
	}
	if !next.Properties[0].Color || next.Properties[0].Label != "Paint" || !slices.Equal(next.Properties[0].Default, []float64{1, 0.25, 1, 1}) ||
		next.Properties[1].Visible || next.Properties[1].Active || next.SamplerLabels[0] != "Albedo" {
		t.Fatalf("wrong draft %+v", next)
	}
	field("property-loc13-default-0").UI.ToInput().SetTextWithoutEvent("-")
	field("shaderSave").UI.ExecuteEvent(ui.EventTypeClick)
	if !strings.Contains(field("shaderStatus").InnerLabel().Text(), "loc13") || win.shader.Properties[0].Default[1] != 1 ||
		win.shader.Properties[0].Label != "Tint" || win.shader.SamplerLabels[0] != "Diffuse" || field("property-loc12-label").UI.ToInput().Text() != "Paint" {
		t.Fatal("failed save lost pending edits or mutated the published defaults")
	}
}

func TestShaderPropertyPanelRebuild(t *testing.T) {
	if _, err := exec.LookPath("glslc"); err != nil {
		t.Skip("glslc is not available")
	}
	win, field := newShaderPanel(t, rendering.ShaderData{Name: "Example", Vertex: "test.vert", Fragment: "test.frag"})
	write := func(path, code string) {
		t.Helper()
		if err := win.ed.ProjectFileSystem().WriteFile(path, []byte(code), 0644); err != nil {
			t.Fatal(err)
		}
	}
	write("test.vert", `#version 450
layout(location=8) in mat4 model;
layout(location=12) in vec4 tint;
#ifdef INTEGER
layout(location=13) in int intensity;
#else
layout(location=13) in float intensity;
#endif
layout(location=0) out vec4 color;
void main(){
    gl_Position=model*vec4(0,0,0,1);
    color=tint;
#ifndef UNUSED
    color *= float(intensity);
#endif
}`)
	write("test.frag", `#version 450
layout(location=0) in vec4 color;
layout(location=0) out vec4 result;
layout(binding=1) uniform sampler2D textures[2];
layout(binding=2) uniform sampler2D shadows[20];
void main(){ result=color * texture(textures[1],vec2(0.5)); }`)
	watch := &shaderWatch{}
	win.liveShader = watch
	field("shaderSave").UI.ExecuteEvent(ui.EventTypeClick)
	if win.liveShader != watch || field("shaderLive").InnerLabel().Text() != "Stop live" || len(win.shader.Properties) != 2 {
		t.Fatalf("bad live refresh: %s", field("shaderStatus").InnerLabel().Text())
	}
	id := win.shader.id
	field("sampler-label-1").UI.ToInput().SetTextWithoutEvent("Mask")
	if _, ok := win.shaderDoc.GetElementById("sampler-label-2"); ok {
		t.Fatal("engine shadow slots appeared as editable material textures")
	}
	field("property-loc12-label").UI.ToInput().SetTextWithoutEvent("Hue")
	field("property-loc13-default-0").UI.ToInput().SetTextWithoutEvent("1.25")
	win.shader.VertexFlags = "-O"
	field("shaderSave").UI.ExecuteEvent(ui.EventTypeClick)
	raw, err := win.ed.ProjectFileSystem().ReadFile(win.ed.Cache().SourcePath(id))
	if err != nil {
		t.Fatal(err)
	}
	var shader rendering.ShaderData
	if err = json.Unmarshal(raw, &shader); err != nil {
		t.Fatal(err)
	}
	if len(shader.SamplerLabels) != 2 || shader.SamplerLabels[1] != "Mask" {
		t.Fatalf("texture labels did not survive save: %v", shader.SamplerLabels)
	}
	if len(shader.Properties) != 2 || shader.Properties[0].Label != "Hue" || shader.Properties[1].Default[0] != 1.25 || shader.VertexFlags != "-O" ||
		win.shader.id != id || field("property-loc12-label").UI.ToInput().Text() != "Hue" {
		t.Fatalf("property edits did not survive optimized rebuild: %+v", shader.Properties)
	}
	win.shader.VertexFlags = "-O -DUNUSED"
	field("shaderSave").UI.ExecuteEvent(ui.EventTypeClick)
	headings := win.shaderDoc.GetElementsByClass("propertyHeading")
	if win.shader.Properties[1].Active || !strings.Contains(headings[1].InnerLabel().Text(), "Inactive") {
		t.Fatal("expected the optimized-out input to remain listed as inactive")
	}
	field("property-loc13-default-0").UI.ToInput().SetTextWithoutEvent("2")
	win.shader.VertexFlags = "-O -DINTEGER"
	field("shaderSave").UI.ExecuteEvent(ui.EventTypeClick)
	if !strings.Contains(field("shaderStatus").InnerLabel().Text(), "location 13") || win.shader.Properties[1].Default[0] != 1.25 {
		t.Fatal("incompatible type replaced the saved property")
	}
	win.shader.VertexFlags = "-O"
	field("shaderSave").UI.ExecuteEvent(ui.EventTypeClick)
	if !win.shader.Properties[1].Active || win.shader.Properties[1].Default[0] != 2 {
		t.Fatal("lost the inactive input's pending edit after a failed build")
	}
}

func TestShaderBundleRollback(t *testing.T) {
	ed := newShaderTestEditor(t)
	saved := 0
	ed.events.OnContentChangesSaved.Add(func(string) { saved++ })
	spv, err := content_database.SaveDocument("Original", "", []byte("before"), content_database.Spv{}, ed.pfs, ed.cache)
	if err != nil {
		t.Fatal(err)
	}
	if err := ed.pfs.WriteFile("graph.vert", []byte("old"), 0644); err != nil {
		t.Fatal(err)
	}
	var added string
	injected := errors.New("late publication error")
	err = shader_output.Publish(ed, func(b *shader_output.Bundle) error {
		if err := b.Source("graph.vert", []byte("replacement")); err != nil {
			return err
		}
		if err := b.Source("graph.frag", []byte("new")); err != nil {
			return err
		}
		if _, err := b.Asset(spv.Id(), "Renamed", []byte("after"), content_database.Spv{}); err != nil {
			return err
		}
		var err error
		added, err = b.Asset("", "New", []byte("new"), content_database.Spv{})
		if err != nil {
			return err
		}
		return injected
	})
	if !errors.Is(err, injected) || saved != 0 || ed.cache.SourcePath(added) != "" || ed.pfs.FileExists("graph.frag") || ed.cache.SourcePath(spv.Id()) != spv.Path {
		t.Fatalf("incomplete rollback, saved %d, %v", saved, err)
	}
	for path, want := range map[string]string{"graph.vert": "old", spv.Path: "before"} {
		if got, err := ed.pfs.ReadFile(path); err != nil || string(got) != want {
			t.Fatalf("%s: got %q, %v", path, got, err)
		}
	}
}

func TestShaderDesignerComputeRebuild(t *testing.T) {
	if _, err := exec.LookPath("glslc"); err != nil {
		t.Skip("glslc is not available")
	}
	ed := newShaderTestEditor(t)
	win := ShaderDesigner{host: &engine.Host{}, ed: ed}
	win.shader.ShaderData = rendering.ShaderData{Name: "Example", Compute: "test.comp", ComputeFlags: "-DX=2 -DY=3", EnableDebug: true}
	write := func(name, source string) {
		t.Helper()
		if err := ed.pfs.WriteFile(name, []byte(source), 0644); err != nil {
			t.Fatal(err)
		}
	}
	write("test.comp", `#version 450
#include "config.glsl"
layout(local_size_x=X,local_size_y=Y,local_size_z=Z) in;
void main(){}
`)
	write("config.glsl", "#define Z 4\n")
	if err := win.buildShader(); err != nil {
		t.Fatal(err)
	}
	id, spv := win.shader.id, win.shader.ComputeSpv
	var watch shaderWatch
	watch.refresh(win.shader.ShaderData, ed.pfs.FullPath)
	if watch.changed() {
		t.Fatal("unchanged shader prompted a rebuild")
	}
	write("config.glsl", "#define Z 5\n")
	later := time.Now().Add(time.Second)
	if err := os.Chtimes(ed.pfs.FullPath("config.glsl"), later, later); err != nil {
		t.Fatal(err)
	}
	if !watch.changed() {
		t.Fatal("compute include modification went unnoticed")
	}
	if err := win.buildShader(); err != nil {
		t.Fatal(err)
	}
	read := func(id string) []byte {
		t.Helper()
		buf, err := ed.pfs.ReadFile(ed.cache.SourcePath(id))
		if err != nil {
			t.Fatal(err)
		}
		return buf
	}
	src, code := read(id), read(spv)
	var shader rendering.ShaderData
	if err := json.Unmarshal(src, &shader); err != nil {
		t.Fatal(err)
	}
	compiled := shader.Compile()
	if id != win.shader.id || spv != shader.ComputeSpv || compiled.WorkGroups() != [3]uint32{2, 3, 5} || compiled.SelectLayout("Compute").SHA256 != fmt.Sprintf("%x", sha256.Sum256(code)) {
		t.Fatalf("expected recompiled shader with original IDs, got %+v", shader)
	}
	write("test.comp", "#error invalid\n")
	if err := win.buildShader(); err == nil || !bytes.Equal(src, read(id)) || !bytes.Equal(code, read(spv)) {
		t.Fatal("bad compute shader replaced last working shader")
	}
}
