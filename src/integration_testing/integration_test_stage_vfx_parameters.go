//go:build editor

package integration_testing

import (
	"fmt"
	"os"
	"path/filepath"
	"weak"

	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/editor/editor_embedded_content"
	"kaijuengine.com/editor/editor_stage_manager/data_binding_renderer"
	"kaijuengine.com/editor/editor_workspace/stage_workspace"
	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	effect "kaijuengine.com/engine_entity_data/engine_entity_data_effect"
	"kaijuengine.com/matrix"
	"kaijuengine.com/vfx"
)

func init() { tests["stage-vfx-parameters"] = stageVFXParameters }

func stageVFXParameters(host *engine.Host) {
	ed, err := newWorkspaceTestEditor(host)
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
	raw, err := vfx.PresetSource("arcane-charge")
	must(err)
	source, plan, err := vfx.DecodePlan(raw)
	must(err)
	item, err := content_database.CreateDocumentAt(fs, ed.Cache(), "Content/charge.vfx", raw)
	must(err)
	db := host.AssetDatabase().(*editor_embedded_content.EditorContent)
	db.Pfs = fs
	db.SetProjectContentIndex(ed.Cache().List())
	must(ed.contentPreview.Initialize(ed))
	var details *document.Document
	markup.InspectDocument = func(path string, d *document.Document) {
		if filepath.Base(path) == "stage_workspace_details.go.html" {
			details = d
		}
	}
	w := new(stage_workspace.StageWorkspace)
	must(w.Initialize(ed))
	markup.InspectDocument = nil
	w.Open()
	host.SetFrameRateLimit(60)
	host.Updater.AddUpdate(w.Update)
	m := ed.StageView().Manager()
	g := codegen.GeneratedTypeFromValue(effect.BindingKey(), effect.EffectEntityData{})
	de := new(entity_data_binding.EntityDataEntry).ReadEntityDataBindingType(g)
	de.SetFieldByName("Id", item.Id())
	host.RunAfterFrames(6, func() {
		e := m.AddEntity("Arcane Charge", matrix.Vec3Zero())
		e.AddDataBinding(de)
		data_binding_renderer.Attached(de, weak.Make(host), m, e)
		m.ClearSelection()
		m.SelectEntity(e)
		cam := ed.StageView().Camera().Camera().(*cameras.TurntableCamera)
		cam.SetYawPitchZoom(0, -22, 4)
		cam.SetLookAt(matrix.Vec3{0, 1, 0})
	})
	host.RunAfterFrames(25, func() {
		list, ok := details.GetElementById("boundEntityDataList")
		if !ok || len(list.Children) < 2 {
			must(fmt.Errorf("missing effect binding in Stage details"))
		}
		rows := map[string]*document.Element{}
		for _, row := range list.Children[1].Children[1].Children {
			rows[row.Attribute("data-parameter")] = row
		}
		for _, def := range plan.Parameters() {
			if rows[def.Name] == nil {
				must(fmt.Errorf("missing Stage control %q", def.Name))
			}
		}
		check := func(charge, drift matrix.Float) {
			values, err := effect.Overrides(plan, de.FieldValueByName("Parameters").(string))
			must(err)
			if values.Value(plan.Parameters()[0]).Default != charge || values.Value(plan.Parameters()[2]).Vector[0] != drift {
				must(fmt.Errorf("expected charge %g drift %g, got %v", charge, drift, values))
			}
		}
		submit := func(input *document.Element, text string) {
			input.UI.ToInput().SetTextWithoutEvent(text)
			input.UI.ExecuteEvent(ui.EventTypeSubmit)
		}
		row := rows["charge"]
		submit(row.Children[1].Children[0], "1.5")
		check(1.5, .22)
		submit(rows["drift"].Children[4].Children[0], "-0.65")
		check(1.5, -.65)
		row.Children[len(row.Children)-1].UI.ExecuteEvent(ui.EventTypeClick)
		check(1, -.65)
		ed.History().Undo()
		check(1.5, -.65)
		// Simulate a saved edit from the VFX workspace. The existing Stage
		// binding should adopt the new default and keep its two overrides.
		source.Parameters[1].Color = matrix.Color{1, .08, .72, 1}
		updated, err := source.Encode()
		must(err)
		must(ed.Cache().WriteDocument(fs, item.Id(), updated))
		ed.Events().OnContentChangesSaved.Execute(item.Id())
		check(1.5, -.65)
		for _, row := range list.Children[1].Children[1].Children {
			if row.Attribute("data-parameter") == "tint" && row.Children[6].Children[0].UIPanel.Color() != source.Parameters[1].Color {
				must(fmt.Errorf("Stage still shows the old tint after a saved VFX edit"))
			}
		}
		ed.History().Redo()
		check(1, -.65)
		ed.History().Undo()
		check(1.5, -.65)
		body, _ := details.GetElementById("detailsBody")
		body.UIPanel.SetScrollY(1000)
	})
	host.RunAfterFrames(155, func() {
		img, err := captureScreenshotImage(host)
		must(err)
		must(writeScreenshotImage(img, "integration_test_vfx_stage.png"))
		// A panel with transparent empty pixels loses additive emission even
		// though the inspector swatch and the entity icon are still visible.
		lit := 0
		for y := range img.Rect.Dy() {
			for x := img.Rect.Dx() / 4; x < 3*img.Rect.Dx()/4; x++ {
				c := img.RGBAAt(x, y)
				if c.R > 120 && c.B > 100 && c.G < c.R/2 {
					lit++
				}
			}
		}
		if lit < 100 {
			must(fmt.Errorf("expected magenta Arcane Charge in the empty Stage, saw %d pixels", lit))
		}
		ed.cleanup()
		os.Exit(0)
	})
}
