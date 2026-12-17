//go:build editor

package integration_testing

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/editor/editor_embedded_content"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/editor/editor_workspace"
	studio "kaijuengine.com/editor/editor_workspace/material_workspace"
	"kaijuengine.com/editor/editor_workspace/stage_workspace"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/materials"
	"kaijuengine.com/matrix"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
)

func init() { tests["material-studio-apply"] = materialStudioApply }

type studioApplyEditor struct {
	*workspaceTestEditor
	stage stage_workspace.StageWorkspace
}

func (ed *studioApplyEditor) Workspace(id string) (editor_workspace.Workspace, bool) {
	if id == ed.stage.ID() {
		return &ed.stage, true
	}
	return nil, false
}

// Drive the actual Material Studio Save and Apply buttons against the editor
// asset database. Undo must restore the previous native draw and its overrides
// while redo uses a new reflected record and the saved material's defaults.
func materialStudioApply(host *engine.Host) {
	base, err := newWorkspaceTestEditor(host)
	if err != nil {
		panic(err)
	}
	ed := &studioApplyEditor{workspaceTestEditor: base}
	fail := func(s string) { ed.cleanup(); panic("material-studio-apply: " + s) }
	must := func(err error) {
		if err != nil {
			fail(err.Error())
		}
	}
	db := host.AssetDatabase().(*editor_embedded_content.EditorContent)
	db.Pfs = ed.ProjectFileSystem()
	ed.Events().OnContentAdded.Add(func([]string) { db.SetProjectContentIndex(ed.Cache().List()) })
	must(ed.contentPreview.Initialize(ed))
	var details *document.Document
	markup.InspectDocument = func(path string, doc *document.Document) {
		if filepath.Base(path) == "stage_workspace_details.go.html" {
			details = doc
		}
	}
	stage := &ed.stage
	must(stage.Initialize(ed))
	markup.InspectDocument = nil
	stage.Open()
	material := new(studio.Workspace)
	must(material.Initialize(ed))
	host.SetFrameRateLimit(60)
	host.Updater.AddUpdate(stage.Update)
	host.Updater.AddUpdate(material.Update)
	get := func(d *document.Document, id string) *document.Element {
		e, ok := d.GetElementById(id)
		if !ok {
			fail("missing " + id)
		}
		return e
	}
	var entity *editor_stage_manager.StageEntity
	var first *rendering.PropertyDrawInstance
	var opacity rendering.Parameter[matrix.Float]
	var stride int
	var old, restored *shader_data_registry.ShaderDataPBR
	var id, name, oldID string
	originalColor := matrix.NewColor(.7, .33, .1, 1)
	label := func() string { return get(details, "detailsMaterial").InnerLabel().Text() }
	requireStudio := func() *rendering.PropertyDrawInstance {
		draw, ok := entity.StageData.ShaderData.(*rendering.PropertyDrawInstance)
		if !ok || draw.IsDestroyed() || len(draw.Properties()) == 0 || entity.StageData.Description.Material != id {
			fail("invalid reflected stage draw: " + get(material.Doc, "message").InnerLabel().Text())
		}
		if len(stages.DescribeShaderData(draw)) != 0 || !ed.History().HasPendingChanges() {
			fail("expected inherited defaults and unsaved Stage changes")
		}
		return draw
	}
	frame := 0
	start := time.Now()
	var advance func()
	advance = func() {
		frame++
		switch frame {
		case 5:
			if stage.ApplyStudioMaterial("none") == nil {
				fail("accepted an empty selection")
			}
			var ok bool
			entity, ok = stage.CreatePrimitive(rendering.PrimitiveMeshSphere)
			if !ok || ed.StageView().Manager().LastSelected() != entity {
				fail("sphere was not selected")
			}
			oldID = entity.StageData.Description.Material
			old, ok = entity.StageData.ShaderData.(*shader_data_registry.ShaderDataPBR)
			if !ok || oldID != "pbr_opaque.material" {
				fail("expected a new sphere to use opaque PBR")
			}
			old.VertColors = originalColor
		case 10:
			stage.Close()
			ed.History().SetSavePosition()
			material.Open()
			get(material.Doc, "save").UI.ExecuteEvent(ui.EventTypeClick)
		case 11:
			status := get(material.Doc, "message").InnerLabel().Text()
			if !strings.HasPrefix(status, "Saved ") {
				if time.Since(start) > 30*time.Second {
					fail("save timeout: " + status)
				}
				frame--
				break
			}
			entries := ed.Cache().ListByType("Material")
			if len(entries) != 1 {
				fail("expected one published material")
			}
			id, name = entries[0].Id(), entries[0].Config.Name
			if ed.History().HasPendingChanges() {
				fail("studio edits polluted Stage history")
			}
			entity.StageData.PendingMaterialChange = true
			if stage.ApplyStudioMaterial(id) == nil {
				fail("replaced pending material")
			}
			entity.StageData.PendingMaterialChange = false
			get(material.Doc, "apply").UI.ExecuteEvent(ui.EventTypeClick)
			first = requireStudio()
			if !old.IsDestroyed() {
				fail("retained old native draw")
			}
			// Applying the same ID must not add a second undo step.
			must(stage.ApplyStudioMaterial(id))
			material.Close()
			stage.Open()
		case 17:
			if label() != name {
				fail("inspector lost material " + label())
			}
			ed.History().Undo()
			var ok bool
			restored, ok = entity.StageData.ShaderData.(*shader_data_registry.ShaderDataPBR)
			if !ok || restored.VertColors != originalColor || !first.IsDestroyed() || entity.StageData.Description.Material != oldID || ed.History().HasPendingChanges() {
				fail("undo lost original instance, override or history position")
			}
		case 23:
			if label() != oldID {
				fail("undo left stale Stage controls: " + label())
			}
			ed.History().Redo()
			if requireStudio() == first || !restored.IsDestroyed() {
				fail("redo reused a retired draw")
			}
		case 29:
			if label() != name {
				fail("redo left stale Stage controls: " + label())
			}
			first = requireStudio()
			stride = first.Size()
			opacity, err = first.FloatParameter("opacity")
			must(err)
			must(opacity.Set(.42))
			stage.Close()
			material.Open()
		case 34:
			// Save a new layout under the existing asset ID. The live Stage
			// should retain both the instance and its current override.
			info, err := material.AutomationState()
			must(err)
			state := info["state"].(ms.State)
			doc := &state.Doc
			doc.Parameters = append(doc.Parameters, materials.Parameter{ID: "fade", Type: materials.Float, Default: []matrix.Float{.75}})
			doc.Nodes = append(doc.Nodes, materials.Node{ID: "fade", Op: "param", Ref: "fade"},
				materials.Apply("faded", "mul", doc.Outputs["opacity"], "fade"))
			doc.Outputs["opacity"] = "faded"
			must(material.Publish(state, id, info["revision"].(string), info["baseRevision"].(string), studio.PreviewOptions{}))
			must(material.Save(false))
			start = time.Now()
		case 35:
			status := get(material.Doc, "message").InnerLabel().Text()
			if !strings.HasPrefix(status, "Saved ") {
				if time.Since(start) > 30*time.Second {
					fail("structural save timeout: " + status)
				}
				frame--
				break
			}
			if first != entity.StageData.ShaderData || first.Size() != stride+4 || first.IsDestroyed() {
				fail("structural save lost the Stage instance or kept its old layout: " + status)
			}
			if v, ok := first.Property("opacity"); !ok || v != matrix.Float(.42) {
				fail("lost opacity override on structural save")
			}
			must(opacity.Set(.55))
			material.Close()
			stage.Open()
		case 41:
			fmt.Println("material-studio-apply: published, applied, restored native overrides, redid and reloaded", name)
			material.Shutdown()
			stage.Close()
			stage.Shutdown()
			ed.cleanup()
			os.Exit(0)
		}
		host.RunAfterFrames(1, advance)
	}
	host.RunAfterFrames(1, advance)
}
