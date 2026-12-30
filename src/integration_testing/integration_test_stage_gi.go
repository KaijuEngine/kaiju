//go:build debug && editor

package integration_testing

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"weak"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/editor/editor_embedded_content"
	"kaijuengine.com/editor/editor_stage_manager/data_binding_renderer"
	"kaijuengine.com/editor/editor_workspace/stage_workspace"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	light "kaijuengine.com/engine_entity_data/engine_entity_data_light"
	"kaijuengine.com/matrix"
	shaders "kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/lighting"
)

func init() { tests["stage-gi"] = integrationTestStageGI }

// Exercise real Stage inspector controls, reopen the saved scene, and feed
// the same document to the offline baker and the Play component loader.
func integrationTestStageGI(h *engine.Host) {
	ed, err := newWorkspaceTestEditor(h)
	if err != nil {
		panic(err)
	}
	must := func(err error) {
		if err != nil {
			ed.cleanup()
			panic(err)
		}
	}
	fs := ed.ProjectFileSystem()
	db := h.AssetDatabase().(*editor_embedded_content.EditorContent)
	db.Pfs = fs
	db.SetProjectContentIndex(ed.Cache().List())
	must(ed.contentPreview.Initialize(ed))
	ed.Project().LoadBuiltInBindings()
	var details *document.Document
	prev := markup.InspectDocument
	markup.InspectDocument = func(path string, d *document.Document) {
		if filepath.Base(path) == "stage_workspace_details.go.html" {
			details = d
		}
	}
	w := new(stage_workspace.StageWorkspace)
	must(w.Initialize(ed))
	markup.InspectDocument = prev
	w.Open()
	h.Updater.AddUpdate(w.Update)
	m := ed.StageView().Manager()
	must(m.SetStageId("ProbeRoom", ed.Cache()))
	cube, ok := w.CreatePrimitive(rendering.PrimitiveMeshTexturableCube)
	if !ok {
		must(fmt.Errorf("stage-gi: could not create cube"))
	}
	volume := m.AddEntity("Probe override", matrix.Vec3Zero())
	sun := m.AddEntity("Sun", matrix.Vec3Up())
	entry := func(key string, value any) *entity_data_binding.EntityDataEntry {
		return new(entity_data_binding.EntityDataEntry).ReadEntityDataBindingType(codegen.GeneratedTypeFromValue(key, value))
	}
	cube.AddDataBinding(entry(light.GIContributionKey(), light.GIContribution{}))
	volume.AddDataBinding(entry(light.GIVolumeKey(), light.GIVolume{}))
	sun.AddDataBinding(entry(light.BindingKey(), light.LightEntityData{}))
	cubeID, volumeID, sunID := cube.StageData.Description.Id, volume.StageData.Description.Id, sun.StageData.Description.Id
	id := m.StageId()
	reopen := func() {
		must(m.SaveStage(ed.Cache(), fs))
		m.ClearSelection()
		must(m.LoadStage(id, h, ed.Cache(), ed.Project()))
		// Mirror the editor's post-load binding pass in this synchronous test.
		for _, e := range m.List() {
			for _, entry := range e.DataBindings() {
				data_binding_renderer.Attached(entry, weak.Make(h), m, e)
			}
		}
	}
	selectEntity := func(id string) {
		e, ok := m.EntityById(id)
		if !ok {
			must(fmt.Errorf("stage-gi: lost entity %s", id))
		}
		m.ClearSelection()
		m.SelectEntity(e)
	}
	option := func(label, from, to string) {
		list, _ := details.GetElementById("boundEntityDataList")
		for _, row := range list.Children[1].Children[1].Children {
			if row.Children[0].InnerLabel().Text() != label {
				continue
			}
			control := row.Children[7].Children[0].UI.ToSelect()
			if control.Value() != from {
				must(fmt.Errorf("stage-gi: %s was %q, expected %q", label, control.Value(), from))
			}
			control.PickOptionByLabel(to)
			if control.Value() != to {
				must(fmt.Errorf("stage-gi: missing %s option %q", label, to))
			}
			return
		}
		must(fmt.Errorf("stage-gi: missing %s inspector control", label))
	}
	inspect := func(want string) {
		field, _ := details.GetElementById("detailsGI")
		field.UI.ExecuteEvent(ui.EventTypeClick)
		if got := field.InnerLabel().Text(); !strings.HasPrefix(got, want+" (") {
			must(fmt.Errorf("stage-gi: expected %s contribution, got %q", want, got))
		}
		e, _ := m.EntityById(cubeID)
		if shaders.StandardShaderDataFlagsTest(e.StageData.ShaderData, shaders.ShaderDataStandardFlagNoBakedGI) != (want == "disabled") {
			must(fmt.Errorf("stage-gi: wrong receiver state in Stage"))
		}
	}
	checkPlay := func(disabled bool, volumeMode string, live int) {
		cc, err := ed.Cache().Read(id)
		must(err)
		raw, err := fs.ReadFile(cc.ContentPath())
		must(err)
		stage, err := stages.Deserialize(raw)
		must(err)
		doc := authoring.Document{Stage: stage, Files: fs, Cache: ed.Cache()}
		scene, err := doc.GIScene(context.Background(), lighting.Config{}, "", false)
		must(err)
		if len(scene.Instances) != live || len(scene.Lights) != 1-live || len(scene.Volumes) != 1 || scene.Volumes[0].Mode != volumeMode {
			must(fmt.Errorf("stage-gi: reopened scene has %d instances, %d lights and volumes %+v", len(scene.Instances), len(scene.Lights), scene.Volumes))
		}
		active := func() int { return len(h.Lighting().Lights.Capture(nil).Lights) }
		before := active()
		// Stage and Play share one GPU host here. Give the independent Play
		// instances their own IDs to keep the editor's selection intact.
		for i := range stage.Entities {
			stage.Entities[i].Id = "play-" + stage.Entities[i].Id
		}
		loaded := stage.Load(h)
		if got := active() - before; got != live {
			must(fmt.Errorf("stage-gi: expected %d live lights, got %d", live, got))
		}
		sd := loaded.Roots[0].ShaderData()
		if sd == nil || shaders.StandardShaderDataFlagsTest(sd, shaders.ShaderDataStandardFlagNoBakedGI) != disabled {
			must(fmt.Errorf("stage-gi: wrong receiver state in Play"))
		}
		for _, obj := range loaded.Roots {
			h.DestroyEntity(obj)
		}
		fmt.Printf("stage-gi: disabled=%t, volume=%s, live lights=%d, baked lights=%d\n", disabled, volumeMode, live, len(scene.Lights))
	}
	capture := func(name string) {
		if dir := os.Getenv("KAIJU_GI_OUTPUT"); dir != "" {
			img, err := captureScreenshotImage(h)
			must(err)
			must(writeScreenshotImage(img, filepath.Join(dir, name+".png")))
		}
	}
	steps := []func(){
		reopen,
		func() { selectEntity(cubeID) },
		func() { option("Mode", "automatic", "disabled"); inspect("disabled") },
		func() { capture("disabled"); selectEntity(volumeID) },
		func() { option("Mode", "include", "density") },
		func() { capture("density"); selectEntity(sunID) },
		func() { option("Bake Mode", "realtime", "baked") },
		func() { capture("baked"); reopen(); checkPlay(true, "density", 0) },
		func() { selectEntity(sunID) },
		func() { option("Bake Mode", "baked", "realtime"); selectEntity(volumeID) },
		func() { option("Mode", "density", "include"); selectEntity(cubeID) },
		func() { option("Mode", "disabled", "automatic"); inspect("static") },
		func() { capture("automatic"); reopen(); checkPlay(false, "include", 1) },
		func() { w.Close(); ed.cleanup(); os.Exit(0) },
	}
	var run func(int)
	run = func(i int) {
		steps[i]()
		h.RunAfterFrames(8, func() { run(i + 1) })
	}
	h.RunAfterFrames(12, func() { run(0) })
}
