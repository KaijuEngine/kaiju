/******************************************************************************/
/* render_graph_workspace_outputs_test.go                                     */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package render_graph_workspace

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_events"
	"kaijuengine.com/editor/editor_settings"
	"kaijuengine.com/editor/editor_stage_manager/editor_stage_view"
	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/editor/memento"
	"kaijuengine.com/editor/project"
	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/editor/project/project_database/content_previews"
	"kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine"
	"kaijuengine.com/rendering"
)

func TestRenderGraphBuildPublishesReflectedPair(t *testing.T) {
	if _, err := exec.LookPath("glslc"); err != nil {
		t.Skip("glslc is not available")
	}
	pfs, err := project_file_system.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer pfs.Close()
	dir := project_file_system.SrcShaderFolder
	if err := pfs.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"kaiju.glsl", "shadow_filter.glsl"} {
		data, err := os.ReadFile("../../editor_embedded_content/editor_content/renderer/src/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if err := pfs.WriteFile(dir+"/"+name, data, 0644); err != nil {
			t.Fatal(err)
		}
	}
	cache := content_database.New()
	ed := &renderGraphOutputTestEditor{pfs: &pfs, cache: &cache, events: &editor_events.EditorEvents{}}
	graph, err := content_database.SaveDocument("Test", "", []byte("{}"), content_database.RenderGraph{}, &pfs, &cache)
	if err != nil {
		t.Fatal(err)
	}
	w := &RenderGraphWorkspace{ed: ed, currentGraphID: graph.Id(), currentName: "Test"}
	w.Host = &engine.Host{}
	doc := defaultRenderGraphCompilerDocument()
	out, err := compileRenderGraphDocumentOutput(doc)
	if err != nil {
		t.Fatal(err)
	}
	if err = w.buildRenderGraphOutputs(doc, out); err != nil {
		t.Fatal(err)
	}
	first := w.generated
	w.currentName = "Renamed"
	if err = w.buildRenderGraphOutputs(doc, out); err != nil {
		t.Fatal(err)
	}
	if first != w.generated || first.ShaderID == "" || first.MaterialID == "" {
		t.Fatalf("unstable graph outputs %+v, %+v", first, w.generated)
	}
	read := func(id string) []byte {
		t.Helper()
		data, err := pfs.ReadFile(cache.SourcePath(id))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	saved := read(first.ShaderID)
	var shader rendering.ShaderData
	if err = json.Unmarshal(saved, &shader); err != nil {
		t.Fatal(err)
	}
	compiled := shader.Compile()
	if compiled.Name != renderGraphGeneratedShaderName(graph.Id()) || compiled.DrawInstanceDataName() != "pbr" || compiled.LayoutVersion != rendering.ShaderLayoutVersion || compiled.InstanceLayout == nil {
		t.Fatalf("expected a reflected PBR shader, got %q %q v%d", compiled.Name, compiled.DrawInstanceDataName(), compiled.LayoutVersion)
	}
	for stage, id := range map[string]string{"Vertex": first.VertexSpvID, "Fragment": first.FragmentSpvID} {
		layout := compiled.SelectLayout(stage)
		if layout == nil || layout.SHA256 != fmt.Sprintf("%x", sha256.Sum256(read(id))) {
			t.Fatalf("%s does not describe the saved binary", stage)
		}
	}
	before := read(first.VertexSpvID)
	out.VertexSource += "\n// New version\n"
	out.FragmentSource += "\n#error broken second stage\n"
	if err = w.buildRenderGraphOutputs(doc, out); err == nil {
		t.Fatal("accepted invalid fragment")
	}
	if !bytes.Equal(before, read(first.VertexSpvID)) || !bytes.Equal(saved, read(first.ShaderID)) || w.generated != first {
		t.Fatal("failed build modified last good assets")
	}
	src, err := pfs.ReadFile(first.VertexSourcePath)
	if err != nil || strings.Contains(string(src), "New version") {
		t.Fatalf("vertex source changed on failed build: %v", err)
	}
}

func TestRenderGraphGeneratedShaderAndMaterialUseCompiledTextureSlots(t *testing.T) {
	textures := append(renderGraphDefaultTextureSlots(), rendering.MaterialTextureData{
		Label:   "Mask",
		Texture: "mask.png",
		Filter:  "Nearest",
	})
	labels := renderGraphSamplerLabels(textures)
	shader := renderGraphShaderData("abc", RenderGraphGenerated{}, labels)
	if !slices.Equal(shader.SamplerLabels, labels) {
		t.Fatalf("shader sampler labels = %#v, want %#v", shader.SamplerLabels, labels)
	}

	material := renderGraphGeneratedMaterialData("shader-id", textures)
	if material.Shader != "shader-id" {
		t.Fatalf("material shader = %q, want shader-id", material.Shader)
	}
	if len(material.Textures) != len(textures) {
		t.Fatalf("material texture count = %d, want %d", len(material.Textures), len(textures))
	}
	if material.Textures[4].Label != "Mask" || material.Textures[4].Texture != "mask.png" ||
		material.Textures[4].Filter != "Nearest" {
		t.Fatalf("material custom texture = %#v, want Mask/mask.png/Nearest", material.Textures[4])
	}
	textures[4].Label = "Changed"
	if material.Textures[4].Label != "Mask" {
		t.Fatal("generated material texture slots should be copied from compiler output")
	}
}

type renderGraphOutputTestEditor struct {
	pfs    *project_file_system.FileSystem
	cache  *content_database.Cache
	events *editor_events.EditorEvents
}

var _ editor_workspace.WorkspaceEditorInterface = (*renderGraphOutputTestEditor)(nil)

func (e *renderGraphOutputTestEditor) Host() *engine.Host { return nil }
func (e *renderGraphOutputTestEditor) Cache() *content_database.Cache {
	return e.cache
}
func (e *renderGraphOutputTestEditor) ContentPreviewer() *content_previews.ContentPreviewer {
	return nil
}
func (e *renderGraphOutputTestEditor) Actions() *editor_action.Service { return nil }
func (e *renderGraphOutputTestEditor) Settings() *editor_settings.Settings {
	return nil
}
func (e *renderGraphOutputTestEditor) Events() *editor_events.EditorEvents {
	return e.events
}
func (e *renderGraphOutputTestEditor) History() *memento.History { return nil }
func (e *renderGraphOutputTestEditor) Project() *project.Project { return nil }
func (e *renderGraphOutputTestEditor) ProjectFileSystem() *project_file_system.FileSystem {
	return e.pfs
}
func (e *renderGraphOutputTestEditor) StageView() *editor_stage_view.StageView { return nil }
func (e *renderGraphOutputTestEditor) BlurInterface()                          {}
func (e *renderGraphOutputTestEditor) FocusInterface()                         {}
func (e *renderGraphOutputTestEditor) IsInputFocused() bool                    { return false }
func (e *renderGraphOutputTestEditor) SelectWorkspace(string) error            { return nil }
func (e *renderGraphOutputTestEditor) Workspace(string) (editor_workspace.Workspace, bool) {
	return nil, false
}
func (e *renderGraphOutputTestEditor) Workspaces() []editor_workspace.Workspace {
	return nil
}
func (e *renderGraphOutputTestEditor) UpdateSettings()       {}
func (e *renderGraphOutputTestEditor) ShowReferences(string) {}
