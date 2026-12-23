//go:build debug && editor

package integration_testing

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/editor/editor_embedded_content"
	"kaijuengine.com/editor/editor_workspace/stage_workspace"
	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/motion/motiondoc"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	component "kaijuengine.com/engine_entity_data/engine_entity_data_motion"
	"kaijuengine.com/matrix"
)

func init() { tests["motion-inspector"] = integrationTestMotionInspector }

// Submit through Stage Details and compare its live GPU preview with the
// expected pose. Both the edited value and Reset must survive a Stage reopen.
func integrationTestMotionInspector(h *engine.Host) {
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
	asset, err := content_database.CreateDocumentAt(fs, ed.Cache(), "Content/Status.kmotion", []byte(motionStatusSource))
	must(err)
	db := h.AssetDatabase().(*editor_embedded_content.EditorContent)
	db.Pfs = fs
	db.SetProjectContentIndex(ed.Cache().List())
	must(ed.contentPreview.Initialize(ed))
	ed.Project().LoadBuiltInBindings()
	var details *document.Document
	prev := markup.InspectDocument
	markup.InspectDocument = func(path string, doc *document.Document) {
		if filepath.Base(path) == "stage_workspace_details.go.html" {
			details = doc
		}
	}
	w := new(stage_workspace.StageWorkspace)
	must(w.Initialize(ed))
	markup.InspectDocument = prev
	w.Open()
	h.Updater.AddUpdate(w.Update)
	manager := ed.StageView().Manager()
	must(manager.SetStageId("IndicatorTest", ed.Cache()))
	e := manager.AddEntity("Indicator", matrix.Vec3Zero())
	entry := new(entity_data_binding.EntityDataEntry).ReadEntityDataBindingType(
		codegen.GeneratedTypeFromValue(component.BindingKey(), component.MotionEntityData{}))
	e.AddDataBinding(entry)
	must(entry.TrySetFieldByName("Id", asset.Id()))
	must(entry.TrySetFieldByName("Autoplay", false))
	must(entry.TrySetFieldByName("StartTime", .25))
	manager.ClearSelection()
	manager.SelectEntity(e)
	id := manager.Snapshot().Id
	row := func() *document.Element {
		if list, ok := details.GetElementById("boundEntityDataList"); ok {
			for _, group := range list.Children {
				for _, r := range group.Children[1].Children {
					if r.Attribute("data-parameter") == "y" {
						return r
					}
				}
			}
		}
		must(fmt.Errorf("motion-inspector: no parameter input"))
		return nil
	}
	reopen := func(want float64) {
		must(manager.SaveStage(ed.Cache(), fs))
		manager.ClearSelection()
		must(manager.LoadStage(id, h, ed.Cache(), ed.Project()))
		manager.SelectEntity(manager.List()[0])
		cc, err := ed.Cache().Read(id)
		must(err)
		raw, err := fs.ReadFile(cc.ContentPath())
		must(err)
		stage, err := stages.Deserialize(raw)
		must(err)
		game := engine.NewHost("motion-inspector", nil, db)
		obj := stage.Load(game).Roots[0]
		game.AdvanceSimulation(.25)
		p := component.PlaybackFor(obj)
		if p == nil || p.Parameters()["y"] != want || p.Time() != .25 {
			must(fmt.Errorf("motion-inspector: expected paused game with position %g", want))
		}
		game.DestroyEntity(obj)
		game.AdvanceSimulation(0)
	}
	steps := []float64{160, 80, 80, 160, 160}
	var verify func(int)
	verify = func(step int) {
		want := steps[step]
		parameter := row()
		input := parameter.Children[1].Children[0].UI
		if text := input.ToInput().Text(); text != strconv.Itoa(int(want)) {
			must(fmt.Errorf("motion-inspector: field %q, expected %g", text, want))
		}
		preview, ok := details.GetElementById("motionPreview")
		if !ok || !preview.UI.IsActive() {
			must(fmt.Errorf("motion-inspector: missing preview"))
		}
		tex := preview.UI.ToPanel().Background()
		if tex == nil || max(tex.Width, tex.Height) != 512 {
			must(fmt.Errorf("motion-inspector: preview texture unavailable"))
		}
		clip, err := motiondoc.Load(db, asset.Id(), map[string]any{"y": want})
		must(err)
		pose, err := clip.Canvas.PreviewAt(context.Background(), tex.Width, tex.Height, .25)
		must(err)
		clip.Canvas.Close()
		checkMotionAttachment(h, tex, pose)
		img, err := captureScreenshotImage(h)
		must(err)
		if dir := os.Getenv("KAIJU_MOTION_OUTPUT"); dir != "" {
			must(writeScreenshotImage(img, filepath.Join(dir, fmt.Sprintf("motion-inspector-%d.png", step))))
		}
		rect := elementBoundsRectangle(h, img.Bounds(), preview.UI)
		center := rect.Min.Add(rect.Max).Div(2)
		pixel := img.RGBAAt(center.X, center.Y)
		fmt.Printf("motion-inspector %d: position %g, preview %v, center %v\n", step, want, rect, pixel)
		if rect.Empty() || (pixel.G > 160) != (want == 160) {
			must(fmt.Errorf("motion-inspector: unexpected visible preview"))
		}
		switch step {
		case 0:
			input.ToInput().SetTextWithoutEvent("80")
			input.ExecuteEvent(ui.EventTypeSubmit)
		case 1, 3:
			reopen(want)
		case 2:
			parameter.Children[len(parameter.Children)-1].UI.ExecuteEvent(ui.EventTypeClick)
		case 4:
			w.Close()
			ed.cleanup()
			os.Exit(0)
		}
		h.RunAfterFrames(12, func() { verify(step + 1) })
	}
	h.RunAfterFrames(14, func() { verify(0) })
}
